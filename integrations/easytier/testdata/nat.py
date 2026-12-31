"""Verify real UDP traversal and relay recovery on three internal Docker networks."""

import json
import os
import secrets
import subprocess as sp
import time
import uuid
from pathlib import Path

BIN = Path(os.environ["SOLOMAST_TEST_MESH_CLIENT_DIR"]).resolve(strict=True)


def docker(*args, data=None, check=True):
    p = sp.run(
        ["docker", *args], input=data, capture_output=True, text=True, timeout=40
    )
    if check and p.returncode:
        raise RuntimeError(f"Docker operation failed: {args[:4]}")
    return p.stdout if check else p


net = "sm-et-" + secrets.token_hex(4)
nodes = []
nets = []


def new(suffix, zone, ip, tun=False, admin=False):
    name = net + "-" + suffix
    docker(
        "run",
        "-d",
        "--rm",
        "--name",
        name,
        "--network",
        nets[zone],
        "--ip",
        f"172.29.{zone + 50}.{ip}",
        "-v",
        str(BIN) + ":/app:ro",
        "-e",
        "SOLOMAST_CONFIG_DIR=/tmp/conf",
        *(["--cap-add", "NET_ADMIN"] if admin else []),
        *(["--device=/dev/net/tun"] if tun else []),
        "sm-test-private-nat:local",
        "sleep",
        "400",
    )
    nodes.append(name)
    return name


def run(n, *args, **kw):
    return docker("exec", "-i", n, *args, **kw)


def write(n, path, text):
    run(n, "sh", "-c", "umask 077; cat >" + path, data=text)


def cli(n, *args, **kw):
    r = run(n, "/app/solomast", "mesh", *args, **kw)
    if isinstance(r, str):
        print(n[-1], r.strip(), flush=True)
    return r


def verify():
    for zone in range(3):
        docker(
            "network",
            "create",
            "--internal",
            "--subnet",
            f"172.29.{50 + zone}.0/24",
            net + str(zone),
        )
        nets.append(net + str(zone))
    server = new("issuer", 0, 5)
    for j in [6, 7, 8]:
        stun = new("s" + str(j), 0, j)
        docker("exec", "-d", stun, "/app/probe", "stun")
    routers = []
    clients = []
    for z in [1, 2]:
        r = new("router" + str(z), 0, 10 + z, admin=True)
        routers.append(r)
        docker("network", "connect", "--ip", f"172.29.{50 + z}.2", nets[z], r)
        run(
            r,
            "sh",
            "-ec",
            f"""test "$(cat /proc/sys/net/ipv4/ip_forward)" = 1
iptables -t nat -A POSTROUTING -s 172.29.{50 + z}.0/24 -d 172.29.50.0/24 -j MASQUERADE
# Silently drop unsolicited datagrams so the router cannot claim a racing NAT tuple.
iptables -A INPUT -p udp -j DROP
iptables -P FORWARD DROP
iptables -A FORWARD -s 172.29.{50 + z}.0/24 -d 172.29.50.0/24 -j ACCEPT
iptables -A FORWARD -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT""",
        )
        c = new("client" + str(z), z, 3, tun=z == 1, admin=True)
        clients.append(c)
        run(c, "ip", "route", "replace", "default", "via", f"172.29.{50 + z}.2")
    a, b = clients
    for n in [a, b]:
        run(n, "sh", "-c", "umask 077; mkdir -p /tmp/conf/device-state/network-grants")
        write(
            n,
            "/tmp/conf/connection.json",
            json.dumps(dict(hostRole="dev_channel", panelUrl="https://panel.test")),
        )
        docker("exec", "-d", n, "/app/device")
    docker("exec", "-d", a, "/app/probe")
    instances = {}
    k = 81
    instance = str(uuid.uuid4())
    secret = secrets.token_hex(32)
    write(
        server,
        f"/tmp/{k}.toml",
        f'''instance_id = "{instance}"
listeners = ["tcp://0.0.0.0:{12000 + k}"]
ipv4 = "10.89.{k}.2/24"
stun_servers = []
stun_servers_v6 = []
tcp_stun_servers = []
credential_file = "/tmp/{k}.json"
[network_identity]
network_name = "lab-{k}"
network_secret = "{secret}"
[secure_mode]
enabled = true
[flags]
no_tun = true
bind_device = false
enable_ipv6 = false
disable_upnp = true
disable_p2p = true
disable_relay_data = false
''',
    )
    rpc = f"127.0.0.1:{13000 + k}"
    docker(
        "exec",
        "-d",
        server,
        "/app/easytier-core",
        "--state-dir",
        "/tmp",
        "--rpc-portal",
        rpc,
        "--rpc-portal-whitelist",
        "127.0.0.1/32",
        "-c",
        f"/tmp/{k}.toml",
    )
    time.sleep(1)
    for i, n in enumerate([a, b], 3):
        key = instances[n] = str(uuid.uuid4())
        cred = json.loads(
            run(
                server,
                "/app/easytier-cli",
                "-p",
                rpc,
                "-i",
                instance,
                "-o",
                "json",
                "credential",
                "generate",
                "--ttl",
                "600",
                "--credential-id",
                key,
                "--reusable",
                "false",
            )
        )
        g = dict(
            panelUrl="https://panel.test",
            instanceId=key,
            network=f"lab-{k}",
            label=f"Lab-{k}",
            address=f"10.89.{k}.{i}/24",
            credential=cred["credential_secret"],
            peers=[f"tcp://172.29.50.5:{12000 + k}"],
            localPort=12000 + k,
            destination=f"10.89.{k}.{2 if n == a else 3}:18181",
            stunServers=["172.29.50.6:3478", "172.29.50.7:3478", "172.29.50.8:3478"],
            validUntil=time.strftime(
                "%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 590)
            ),
            allowTun=True,
        )
        write(
            n, f"/tmp/conf/device-state/network-grants/mesh-{key}.json", json.dumps(g)
        )
        cli(n, "connect", key, "--tun" if n == a else "--observe", "--p2p")

    def probe():
        return run(
            b,
            "bash",
            "-c",
            "timeout 2 bash -c 'cat </dev/tcp/127.0.0.1/12081'",
            check=False,
        ).stdout

    def wait(state, seconds):
        end = time.monotonic() + seconds
        last = None
        while time.monotonic() < end:
            info = run(b, "/app/solomast", "mesh", "ls")
            data = probe()
            v = (
                info.split("path=")[-1].split(" next-hop")[0].split(" changed")[0],
                data,
            )
            if v != last:
                print(int(seconds + time.monotonic() - end), v, flush=True)
                last = v
            if (
                f"path={state} hops={1 if state == 'direct' else 2}" in info
                and data == "10.89.81.3:18181"
            ):
                return
            time.sleep(1)
        for r in routers:
            print(run(r, "iptables", "-t", "nat", "-v", "-n", "-L", "POSTROUTING"))
        raise ValueError("timeout " + state)

    wait("direct", 65)
    run(routers[0], "iptables", "-I", "FORWARD", "-p", "udp", "-j", "DROP")
    wait("relay", 50)
    run(routers[0], "iptables", "-D", "FORWARD", "-p", "udp", "-j", "DROP")
    wait("direct", 95)
    for n in [a, b]:
        cli(n, "disconnect", instances[n])
    print("PASS")


if __name__ == "__main__":
    try:
        verify()
    finally:
        for n in nodes:
            docker("rm", "-f", n, check=False)
        for name in nets:
            docker("network", "rm", name, check=False)
