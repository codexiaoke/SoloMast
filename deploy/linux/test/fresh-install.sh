#!/usr/bin/env bash
# Run beside a release on a clean systemd test host. Leave the installation ready for setup.
set -euo pipefail
[[ $EUID == 0 && ! -e /etc/solomast && ! -e /etc/solomast-device ]] || {
  echo "This test requires root and a fresh host." >&2
  exit 1
}
umask 077
bash quick_start.sh --mode both --hosting restricted --panel-host 127.0.0.1 --local-only | sed '/\/entry\//d'
check() {
  curl --cacert /etc/solomast/web.crt --noproxy '*' -fsS --max-time 3 \
    https://127.0.0.1:18080/api/v1/health | grep -q '"database":"ok"'
  curl --unix-socket /run/solomast-device/device.sock --noproxy '*' -fsS --max-time 3 \
    http://localhost/v1/status | grep -q '"hostRole":"edge_node"'
  [[ -S /run/solomast-postgres/.s.PGSQL.55432 && -z $(ss -H -lnt 'sport = :55432') ]]
  [[ $(stat -c '%U:%a' /var/lib/solomast-postgres) == solomast-pg:700 ]]
  [[ $(cat /var/lib/solomast-postgres/PG_VERSION) == 17 ]]
}
check
before=$(sha256sum /etc/solomast/{master.key,pair,web.key,setup.entry} /var/lib/solomast-postgres/PG_VERSION)
bash quick_start.sh --upgrade | sed '/\/entry\//d'
check
sha256sum --check --status <<< "$before"
echo "PASS fresh install, private database, HTTPS, local device and upgrade under umask 077"
