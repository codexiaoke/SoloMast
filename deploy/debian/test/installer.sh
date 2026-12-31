#!/usr/bin/env bash
# Run the interactive parser without touching an installed host.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ -e /etc/solomast-device || -e /srv/solomast ]]; then
  echo 'Run these tests on a development host without an installed device.'
  exit 1
fi
device_config=/etc/solomast-device
panel_program=public_for_test
public_for_test() { [[ $1 == check-certificate-host && $2 == panel.example.org ]]; }
parse_mode() (
  set --
  # macOS does not provide the Debian user database lookup command.
  if ! command -v getent >/dev/null; then
    getent() { return 2; }
  fi
  config=/nonexistent-solomast-test
  bin=/nonexistent-solomast-test
  fail() { exit 1; }
  source ./host.sh
  echo "$mode|$address|$panel_host|$panel_port|$panel_bind|$hosting|$terminal"
)
test_code() {
  python3 -c 'import json,base64; print(base64.urlsafe_b64encode(json.dumps({"address":"panel.example.com:18443","workspace":"sample","token":"test"*8}).encode()).rstrip(b"=").decode())'
}
expect_mode() {
  local output
  output=$(printf '%s\n' "$1" | parse_mode)
  [[ $(tail -1 <<<"$output") == "$2" ]]
}
reject_input() {
  if printf '%s\n' "$1" | parse_mode >/dev/null 2>&1; then exit 1; fi
}
pair=$(test_code)
expect_mode $'\n192.0.2.10\n\n\nn\n\nn' 'both||192.0.2.10|18080|0.0.0.0|restricted|'
expect_mode $'2\npanel.example.com\n24443\n2\ny\n' 'panel|panel.example.com:18443|panel.example.com|24443|127.0.0.1||'
expect_mode $'2\nhttps://bad.example\n10.0.0.1\n18443\n99999\n20000\n1\nn' 'panel||10.0.0.1|20000|0.0.0.0||'
expect_mode $'3\n1\nn\n'"$pair"$'\ny' 'device|||||restricted|'
expect_mode $'1\n192.0.2.10\n\n\nn\n2\ny\ny\nn' 'both||192.0.2.10|18080|0.0.0.0|full|1'
expect_mode $'3\n2\ny\nn\nn\n'"$pair"$'\ny' 'device|||||full|'
reject_input $'1\n192.0.2.10\n\n\nn\n9'
reject_input $'3\n2\ny\ny\nn\n'"$pair"$'\nn'
reject_input $'2\nexample.org:9999'
reject_input $'3\n1\nn\n'"$pair"$'\nn'
reject_input $'3\n1\nn\ninvalid\ny'
reject_input $'3\n1\nn\n'"$pair"$'!\ny'
reject_input $'3\n1\nn\n'"$(printf '%04100d' 1)"$'\ny'
# Ubuntu may install a remote device but must never enter the panel installer.
(
  device_only=1
  set -- --mode device --hosting full --allow-root --terminal
  config=/nonexistent-solomast-test
  bin=/nonexistent-solomast-test
  fail() { exit 1; }
  if ! command -v getent >/dev/null; then getent() { return 2; }; fi
  source ./host.sh <<< "$pair"$'\ny'
  [[ $mode == device && $allow_root == 1 && $terminal == 1 ]]
)
for invalid in panel both; do
  if (device_only=1; set -- --mode "$invalid" --panel-host panel.example.org; config=/nonexistent-solomast-test; fail() { exit 1; }; source ./host.sh) >/dev/null 2>&1; then
    echo 'Ubuntu accepted a panel installation.' >&2
    exit 1
  fi
done
echo 'PASS Ubuntu device-only installation'
source ./web.sh
for invalid in 0.0.0.0 127.0.0.999 'example.com/path' -x 'ok,,bad' 'a..b' 'x:443';do
  if valid_web_host "$invalid";then exit 1;fi
done
for invalid in 443 18443 55432 99999 01234;do
  if valid_web_port "$invalid";then exit 1;fi
done
echo "PASS interactive modes, HTTPS host and port validation, pairing consent and invalid input"

# Exercise upgrades without editing the machine's systemd units or credentials.
config=$(mktemp -d)
trap 'rm -rf -- "$config"' EXIT
unit=$config/solomast-panel.service
fail() { exit 1; }
touch "$config/installed"
echo panel > "$config/mode"
(
  set --
  source ./host.sh <<< $'2\n192.0.2.10\n\n\nn'
  [[ $upgrade == 1 && $panel_bind == 127.0.0.1 && $panel_port == 18080 ]]
  check_web
  configure_web
)
grep -qx 'Environment=SOLOMAST_LISTEN_ADDR=127.0.0.1:18080' "$unit.d/https.conf"
grep -qx 'Environment=SOLOMAST_COOKIE_SECURE=1' "$unit.d/https.conf"
openssl verify -CAfile "$config/web.crt" -verify_ip 192.0.2.10 "$config/web.crt"
openssl verify -CAfile "$config/web.crt" -verify_ip 127.0.0.1 "$config/web.crt"
cp "$config/web.crt" "$config/previous.crt"
cp "$config/setup.entry" "$config/previous.entry"
(
  set --
  source ./host.sh <<< 3
  [[ $upgrade == 1 && $panel_host == 192.0.2.10 && $panel_bind == 127.0.0.1 ]]
  configure_web
  cmp "$config/previous.crt" "$config/web.crt"
)
(
  set -- --upgrade --panel-host panel.example.org --panel-port 28443 --remote
  source ./host.sh
  ss() { echo occupied; }
  if (check_web); then exit 1; fi
  ss() { :; }
  check_web
  configure_web
  grep -qx 'panel.example.org 28443 0.0.0.0' "$config/web.conf"
  openssl verify -CAfile "$config/web.crt" -verify_hostname panel.example.org "$config/web.crt"
  cmp "$config/previous.entry" "$config/setup.entry"
)
echo "PASS loopback upgrade, certificate reuse, host change and port conflict"

device_config=$config/device
mkdir "$device_config"
echo both > "$config/mode"
printf '%s\n' 'SOLOMAST_TERMINAL=1' 'SOLOMAST_LOCAL_ROOT=/etc/solomast-device/issuer.crt' > "$device_config/config"
(
  set -- --upgrade
  source ./host.sh
  [[ $hosting == restricted && $terminal == 1 ]]
)
(
  set -- --upgrade --hosting full
  source ./host.sh
  [[ $allow_root == 0 ]]
  configure_hosting
)
(
  set -- --upgrade
  source ./host.sh
  [[ $hosting == full && $allow_root == 0 ]]
)
if (set --; source ./host.sh <<< $'4\n2\nn'); then exit 1; fi
if grep -q '^SOLOMAST_ROOT=' "$device_config/config"; then exit 1; fi
(
  set --
  source ./host.sh <<< $'4\n2\ny\ny\nn'
  [[ $hosting == full && $upgrade == 1 && $terminal == 1 && $allow_root == 1 ]]
  configure_hosting
)
(
  set -- --upgrade
  source ./host.sh
  [[ $hosting == full && $allow_root == 1 ]]
  configure_hosting
)
[[ $(grep -c '^SOLOMAST_HOSTING=' "$device_config/config") == 1 ]]
grep -qx 'SOLOMAST_LOCAL_ROOT=/etc/solomast-device/issuer.crt' "$device_config/config"
grep -qx 'SOLOMAST_TERMINAL=1' "$device_config/config"
(
  set -- --hosting restricted --upgrade
  source ./host.sh
  configure_hosting
)
grep -qx 'SOLOMAST_HOSTING=restricted' "$device_config/config"
if (set -- --mode panel --hosting full; source ./host.sh); then exit 1; fi
if (set -- --hosting typo; source ./host.sh); then exit 1; fi
if (set -- --hosting; source ./host.sh); then exit 1; fi
if grep -q '^SOLOMAST_ROOT=' "$device_config/config"; then exit 1; fi
if (set -- --hosting restricted --allow-root; source ./host.sh); then exit 1; fi
if (set -- --allow-root; source ./host.sh); then exit 1; fi
(
  set --
  source ./host.sh <<< $'4\n2\ny\nn\ny'
  configure_hosting
  grep -qx 'SOLOMAST_ROOT=1' "$device_config/config"
  grep -qx 'SOLOMAST_APPS=1' "$device_config/config"
  if grep -q '^SOLOMAST_TERMINAL=' "$device_config/config"; then exit 1; fi
)
(
  set -- --hosting full --allow-root --terminal --upgrade
  source ./host.sh
  configure_hosting
  grep -qx 'SOLOMAST_ROOT=1' "$device_config/config"
  grep -qx 'SOLOMAST_TERMINAL=1' "$device_config/config"
)
echo 'PASS hosting choices, restricted legacy default, upgrade retention and downgrade'

echo panel > "$config/mode"
printf '%s\n' 'panel.example.org 18080 0.0.0.0' > "$config/web.conf"
(
  set --
  source ./host.sh <<< $'2\n\n\n\n\ny\nn'
  [[ $panel_cert == auto ]]
  configure_web
  grep -qx 'Environment=SOLOMAST_PANEL_TLS_HOST=panel.example.org' "$unit.d/https.conf"
  grep -qx 'Environment=SOLOMAST_PANEL_ACME_TERMS=1' "$unit_dir/solomast-panel-cert.service.d/source.conf"
  if grep -q 'SOLOMAST_PANEL_ACME_TERMS\|RuntimeDirectory=' "$unit.d/https.conf";then exit 1;fi
)
(
  set -- --upgrade
  source ./host.sh
  [[ $panel_cert == auto ]]
)
(
  set -- --upgrade --panel-host different.example.org
  source ./host.sh
  [[ $panel_cert == self ]]
)
(
  set -- --upgrade --local-only
  source ./host.sh
  [[ $panel_cert == self ]]
)
(
  set -- --upgrade --panel-cert self
  source ./host.sh
  configure_web
  if grep -q SOLOMAST_PANEL_TLS_HOST "$unit.d/https.conf";then exit 1;fi
)
(
  set --
  source ./host.sh <<< $'2\n\n\n\n\n\nn'
  [[ $panel_cert == self ]]
)
if (set -- --upgrade --panel-cert auto; source ./host.sh);then exit 1;fi
if (set -- --upgrade --panel-cert bad; source ./host.sh);then exit 1;fi
if (set -- --upgrade --panel-host 10.0.0.1 --panel-cert auto --accept-acme-terms; source ./host.sh);then exit 1;fi
(
  set -- --upgrade --panel-cert auto --accept-acme-terms
  source ./host.sh
  [[ $panel_cert == auto ]]
)
(
  echo both > "$config/mode"
  ss() { echo occupied; }
  set --
  source ./host.sh <<< $'2\n\n\n\n1\ny\nn' > "$config/choices"
  grep -q '80 端口已被占用' "$config/choices"
  [[ $panel_cert == auto ]]
  configure_web
  grep -qx 'RuntimeDirectory=solomast-panel' "$unit.d/https.conf"
  grep -qx 'RuntimeDirectoryMode=0700' "$unit.d/https.conf"
  grep -qx 'StateDirectory=solomast-panel-tls' "$unit.d/https.conf"
  grep -qx 'Environment=SOLOMAST_PANEL_ACME_TERMS=1' "$unit.d/https.conf"
  if grep -q CAP_NET_BIND_SERVICE "$unit.d/https.conf";then exit 1;fi
)
(
  set -- --upgrade
  source ./host.sh
  [[ $panel_cert == auto ]]
  configure_web
  grep -qx 'RuntimeDirectory=solomast-panel' "$unit.d/https.conf"
)
(
  set -- --upgrade --panel-cert wks_00000000000000000000000000/web_00000000000000000000000000
  source ./host.sh
  configure_web
  if grep -q 'SOLOMAST_PANEL_ACME_TERMS\|RuntimeDirectory=' "$unit.d/https.conf";then exit 1;fi
  grep -q 'LoadCredential=master.key:' "$unit_dir/solomast-panel-cert.service.d/source.conf"
  if grep -q 'CAP_NET_BIND_SERVICE' "$unit_dir/solomast-panel-cert.service.d/source.conf";then exit 1;fi
)
echo 'PASS public certificate consent, workspace binding, upgrade and local fallback'

candidate=wks_00000000000000000000000001/web_00000000000000000000000001
(
  set -- --upgrade --panel-cert self
  source ./host.sh
  configure_web
)
(
  runuser() { echo "$candidate"; }
  set --
  source ./host.sh <<< $'2\n\n\n\n2\n\nn' > "$config/suggested"
  grep -q "$candidate" "$config/suggested"
  [[ $panel_cert == "$candidate" ]]
)
(
  runuser() { echo "$candidate"; }
  set --
  source ./host.sh <<< $'2\n\n\n\n\nn\nn'
  [[ $panel_cert == self ]]
)
(
  runuser() { echo 'invalid-output'; }
  set --
  source ./host.sh <<< $'2\n\n\n\n2\n'"$candidate"$'\nn' > "$config/manual"
  if grep -q 'invalid-output' "$config/manual";then exit 1;fi
  [[ $panel_cert == "$candidate" ]]
)
echo 'PASS managed certificate suggestion, explicit choice and manual fallback'
