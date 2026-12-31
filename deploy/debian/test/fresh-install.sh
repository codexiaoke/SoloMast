#!/usr/bin/env bash
# Run beside a release on a clean Debian test host. Leave the installation ready for setup.
set -euo pipefail
[[ $EUID == 0 && ! -e /etc/solomast && ! -e /etc/solomast-device ]] || {
  echo "This test requires root and a fresh host." >&2
  exit 1
}
umask 077
bash quick_start.sh --mode both --hosting restricted --panel-host 127.0.0.1 --local-only | sed '/\/entry\//d'
runuser -u postgres -- test -r /etc/postgresql/17/solomast/conf.d/solomast.conf
curl --cacert /etc/solomast/web.crt --noproxy '*' -fsS --max-time 3 \
  https://127.0.0.1:18080/api/v1/health | grep -q '"database":"ok"'
curl --unix-socket /run/solomast-device/device.sock --noproxy '*' -fsS --max-time 3 \
  http://localhost/v1/status | grep -q '"hostRole":"edge_node"'
echo "PASS fresh panel and device installation with umask 077"
