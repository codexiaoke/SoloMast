#!/usr/bin/env bash
set -euo pipefail
[[ $EUID == 0 && -f /etc/solomast/installed ]] || { echo "Run as root on the installed host."; exit 1; }
source "$(dirname "$0")/database.sh"
config=/etc/solomast
database_defaults
cd /opt/solomast
pid=$(systemctl show solomast-panel.service --property=MainPID --value)
for kind in artifacts backups; do
  grep -zFxq "SOLOMAST_${kind^^}_DIR=/var/lib/solomast/$kind" "/proc/$pid/environ"
  runuser -u solomast -- test -w "/var/lib/solomast/$kind" || {
    echo "Missing persistent panel storage for $kind." >&2
    exit 1
  }
done
echo "PASS persistent release and backup directories"
if [[ $(cat /etc/solomast/mode) == both ]]; then
  # The panel can be healthy while systemd keeps restarting the device before pairing.
  curl --unix-socket /run/solomast-device/device.sock --noproxy '*' -fsS --max-time 3 \
    http://localhost/v1/status > /dev/null
  echo "PASS local device control socket"
fi
db=smoke_$(openssl rand -hex 10)
runuser -u "$pg_user" -- "$pgbin/createdb" -h "$pg_socket" -p 55432 -O solomast "$db"
# No administrator, test credential or project from this check belongs in the real database.
trap 'runuser -u "$pg_user" -- "$pgbin/dropdb" -h "$pg_socket" -p 55432 "$db"' EXIT
runuser -u solomast -- env "SOLOMAST_DATABASE_URL=host=$pg_socket port=55432 user=solomast dbname=$db sslmode=disable" python3 - <<'PY'
import contextlib, http.cookiejar, json, os, re, secrets, socket, ssl, subprocess, tempfile, time
from pathlib import Path
from urllib import error, request

with socket.socket() as sock:
    sock.bind(("127.0.0.1", 0))
    addr = "127.0.0.1:%d" % sock.getsockname()[1]
os.environ.update(SOLOMAST_LISTEN_ADDR=addr, SOLOMAST_MASTER_KEY=secrets.token_hex(32))
tmp = tempfile.TemporaryDirectory()
cert, key, entry = (Path(tmp.name) / name for name in ("panel.crt", "panel.key", "setup.entry"))
subprocess.run(["openssl","req","-x509","-newkey","ec","-pkeyopt","ec_paramgen_curve:prime256v1",
                "-days","1","-nodes","-keyout",str(key),"-out",str(cert),"-subj","/CN=SoloMast Smoke",
                "-addext","basicConstraints=critical,CA:FALSE","-addext","subjectAltName=IP:127.0.0.1"],check=True)
entry.write_text(secrets.token_hex(24))
os.environ.update(SOLOMAST_TLS_CERT_FILE=str(cert), SOLOMAST_TLS_KEY_FILE=str(key),
                  SOLOMAST_SETUP_ENTRY_FILE=str(entry))
base = "https://" + addr
cookies = http.cookiejar.CookieJar()
opener = request.build_opener(request.ProxyHandler({}), request.HTTPCookieProcessor(cookies),
                              request.HTTPSHandler(context=ssl.create_default_context(cafile=str(cert))))

def call(path, data=None, token=None):
    req = request.Request(base + path, None if data is None else json.dumps(data).encode(),
                          {"Content-Type":"application/json"})
    if token:
        req.add_header("Authorization", "Bearer " + token)
    with opener.open(req, timeout=8) as result:
        return json.load(result)

@contextlib.contextmanager
def panel():
    proc = subprocess.Popen(["./panel"], stdout=subprocess.DEVNULL)
    try:
        for _ in range(60):
            if proc.poll() is not None:
                raise RuntimeError("Panel exited")
            try:
                if call("/api/v1/health")["database"] == "ok":
                    break
            except error.URLError:
                time.sleep(.2)
        else:
            raise RuntimeError("Startup timed out")
        yield
    finally:
        proc.terminate()
        proc.wait(timeout=20)

subprocess.run(["./solomast", "migrate", "up"], check=True)
credentials = {"username":"tester", "password":secrets.token_hex(18)+"Aa9!"}
with panel():
    with opener.open(base + "/projects/test/envs", timeout=5) as response:
        html = response.read().decode()
    for asset in re.findall(r'["\x27](/assets/[^"\x27]+)["\x27]', html):
        with opener.open(base + asset, timeout=5) as response:
            assert response.status == 200 and not response.headers["Content-Type"].startswith("text/html")
    assert "/assets/" in html and not call("/api/v1/auth/bootstrap-status")["bootstrapped"]
    try:
        call("/api/v1/auth/bootstrap", credentials)
        raise AssertionError("Setup accepted without the installation link")
    except error.HTTPError as failure:
        assert failure.code == 403
    with opener.open(base + "/entry/" + entry.read_text(), timeout=5) as response:
        assert response.status == 200
    owner = call("/api/v1/auth/bootstrap", credentials)
    assert any(c.name == "solomast_session" and c.secure for c in cookies)
    ws = "/api/v1/workspaces/" + owner["defaultWorkspace"]["id"]
    assert call(ws + "/devices")["secure"]
    print("PASS HTTPS, guarded setup, Secure session and device management")
    project = call(ws + "/projects", {"name":"Smoke", "stage":"building"})["id"]
    agent = call(ws + "/agents", {"name":"Smoke Agent", "clientType":"codex", "permissionMode":"develop",
                                  "allProjects":False, "projectIds":[project]})
    rpc = {"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"solomast_save_environment",
           "arguments":{"projectId":project,"environment":"test","service":"api","currentVersion":"v1"}}}
    assert not call("/mcp",rpc,agent["token"])["result"].get("isError")
    print("PASS web assets, bootstrap, project and MCP write")

with panel():
    call("/api/v1/auth/login", credentials)
    inventory = call(ws + "/projects/" + project + "/environments")
    assert inventory["services"][0]["currentVersion"] == "v1"
    rpc["params"] = {"name":"solomast_read_environments","arguments":{"projectId":project}}
    response = call("/mcp",rpc,agent["token"])
    assert json.loads(response["result"]["content"][0]["text"]) == inventory
    call(ws + "/agents/" + agent["agent"]["id"] + "/revoke", {})
    try:
        call("/mcp",rpc,agent["token"])
        raise AssertionError("Revoked credential accepted")
    except error.HTTPError as failure:
        assert failure.code == 401
    print("PASS restart, login, REST/MCP readback and revocation")
PY
