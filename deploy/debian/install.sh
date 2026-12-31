#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
fail() { echo "SoloMast: $*" >&2; exit 1; }
[[ $EUID == 0 ]] || fail "Run this installer as root."
. /etc/os-release
[[ $(uname -m) == x86_64 && -d /run/systemd/system ]] || fail "This build requires amd64 with systemd."
case "$ID:$VERSION_ID" in
  debian:13) device_only=0 ;;
  ubuntu:22.04) device_only=1 ;;
  *) fail "Supported hosts: Debian 13 or Ubuntu 22.04 (device only)." ;;
esac
sha256sum --check --quiet SHA256SUMS
exec 9>/run/solomast-install.lock
flock -n 9 || fail "Another installation is running."

config=/etc/solomast
device_config=/etc/solomast-device
bin=/opt/solomast
unit=/etc/systemd/system/solomast-panel.service
cluster=/etc/postgresql/17/solomast
data=/var/lib/postgresql/17/solomast
pg_unit=postgresql@17-solomast.service
pgbin=/usr/lib/postgresql/17/bin
pg=(runuser -u postgres -- "$pgbin/psql" -X -v ON_ERROR_STOP=1 -h /var/run/postgresql -p 55432 -d postgres -Atq)
echo "$PRETTY_NAME $(uname -m), $(nproc) CPUs, $(awk '/MemTotal/ {print int($2/1024)}' /proc/meminfo) MiB RAM"
df -h /opt /var
for service in nginx caddy apache2 docker postgresql; do
  if systemctl is-active --quiet "$service"; then echo "Existing service: $service"; fi
done

healthy() {
  web_get health 2>/dev/null |
    grep -q '"database":"ok"'
}
verify_cluster() {
  [[ "$("${pg[@]}" -c 'SHOW data_directory')" == "$data" ]] || fail "Unexpected database directory."
  [[ -z "$("${pg[@]}" -c 'SHOW listen_addresses')" ]] || fail "Expected a socket-only database."
  [[ "$("${pg[@]}" -c "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname='solomast'")" == solomast ]] ||
    fail "Unexpected database owner."
}

# PrivateTmp is discarded on stop, so copy live legacy files before the first restart.
start_panel() (
  local action=$1 state=/var/lib/solomast pid= src kind
  if [[ $action == restart ]] && systemctl is-active --quiet solomast-panel.service; then
    pid=$(systemctl show solomast-panel.service --property=MainPID --value)
    [[ $pid =~ ^[1-9][0-9]*$ && -d /proc/$pid/root/tmp ]] || fail "Cannot inspect running panel storage."
  fi
  # Also handle a retry after writing the drop-in but before restarting the old process.
  if [[ ! -f $unit.d/storage.conf ]] || { [[ -n $pid ]] && ! grep -zFxq \
      "SOLOMAST_ARTIFACTS_DIR=$state/artifacts" "/proc/$pid/environ"; }; then
    if [[ -n $pid ]]; then
      if [[ -e $state || -L $state ]]; then
        [[ -d $state && ! -L $state && $(stat -c %U "$state") == solomast ]] || fail "Unexpected panel storage owner."
      else
        install -d -m 0700 -o solomast -g solomast "$state"
      fi
      # Pause the panel during the copy. systemd sends SIGCONT when stopping it for restart.
      trap 'kill -CONT "$pid" 2>/dev/null || true' EXIT
      kill -STOP "$pid"
      for kind in artifacts backups; do
        src=/proc/$pid/root/tmp/solomast-$kind
        [[ -d $src ]] || continue
        [[ ! -L $src && ! -L $state/$kind ]] || fail "Unexpected panel storage link."
        runuser -u solomast -- cp -a --update=none -T "$src" "$state/$kind"
        runuser -u solomast -- diff -qr --no-dereference "$src" "$state/$kind" ||
          fail "Check existing $kind before upgrading."
      done
    fi
    cat > "$unit.d/storage.conf.next" <<'EOF'
[Service]
StateDirectory=solomast
StateDirectoryMode=0700
Environment=SOLOMAST_ARTIFACTS_DIR=/var/lib/solomast/artifacts
Environment=SOLOMAST_BACKUPS_DIR=/var/lib/solomast/backups
EOF
    mv "$unit.d/storage.conf.next" "$unit.d/storage.conf"
    systemctl daemon-reload
  fi
  if [[ $action == restart ]]; then
    if ! cmp -s SHA256SUMS "$config/installed"; then
      replace_binary solomast
      replace_binary panel
    fi
    systemctl restart solomast-panel.service
    trap - EXIT
  else
    systemctl enable --now solomast-panel.service
  fi
)

panel_program=./panel
source ./host.sh
if [[ $mode != panel ]]; then
  echo "本机托管  $hosting_label"
  if [[ $terminal != 1 ]]; then echo '交互终端  关闭'
  elif [[ $allow_root == 1 ]]; then echo '交互终端  root · 使用主机网络'
  else echo '交互终端  普通账户 · 无外部网络'; fi
fi
if [[ $mode != device ]]; then
  check_web
  echo
  echo "面板地址  https://$panel_host:$panel_port/"
  echo "监听地址  $panel_bind:$panel_port"
  echo "面板证书  $panel_cert"
  if [[ -n $address ]];then echo "设备网关  $address";fi
fi
if [[ $wizard == 1 ]]; then
  case $mode in
    both) echo '安装内容  主面板、PostgreSQL 17、本机设备服务' ;;
    panel) echo '安装内容  主面板、PostgreSQL 17' ;;
    device) echo '安装内容  受管设备服务' ;;
  esac
  read -rp '确认继续？[Y/n] ' answer || fail '已取消。'
  [[ -z $answer || $answer == y || $answer == Y ]] || { echo '已取消。'; exit 0; }
fi
if [[ $mode == device ]]; then
  if [[ -e $device_config/installed ]] && ! cmp -s SHA256SUMS "$device_config/installed" && [[ $upgrade != 1 ]]; then fail "Use --upgrade."; fi
  install_host
  for i in {1..15}; do
    if [[ -s /var/lib/solomast-device/identity.json ]] && systemctl is-active --quiet solomast-device.service; then
      echo '设备身份已保存。可在面板「服务器与设备」查看连接状态。'
      exit 0
    fi
    sleep 1
  done
  fail '设备尚未配对，后台将继续尝试。请检查网关和接入码，过期后使用 --rebind。'
fi
if [[ -e "$config/installed" ]]; then
  if ! cmp -s SHA256SUMS "$config/installed" && [[ $upgrade != 1 ]]; then fail "Use --upgrade to replace a verified installation."; fi
  [[ -s "$config/master.key" && -f "$data/PG_VERSION" ]] || fail "Missing key or database. Restore the installation."
  for binary in panel solomast; do
    # A previous upgrade may have installed a verified binary before its restart failed.
    if ! grep "  $binary$" "$config/installed" | (cd "$bin"; sha256sum --status -c -); then
      [[ $upgrade == 1 ]] && grep "  $binary$" SHA256SUMS | (cd "$bin"; sha256sum -c -) || fail "Unexpected binary."
    fi
  done
  cmp -s "$unit" solomast-panel.service || fail "Inspect modified systemd unit."
  if [[ -f $config/mode && $(cat "$config/mode") == both && $mode == panel ]]; then fail "Disconnect the local device before switching to panel only."; fi
  systemctl start "$pg_unit"
  verify_cluster
  configure_web
  configure_gateway
  start_panel restart
  install -m 0600 SHA256SUMS "$config/installed"
else
  for target in "$bin" "$unit" "$config" "$cluster" "$data" /var/lib/solomast /run/postgresql/.s.PGSQL.55432 /www/server/panel /opt/1panel; do
    [[ ! -e "$target" && ! -L "$target" ]] || fail "Existing path: $target. No files replaced."
  done
  if getent passwd solomast >/dev/null || getent group solomast >/dev/null || systemctl cat solomast-panel.service >/dev/null 2>&1; then
    fail "Existing SoloMast account or systemd unit."
  fi
  [[ -z "$(ss -lntH '( sport = :18443 or sport = :55432 )')" ]] || fail "Port 18443 or 55432 already in use."
  [[ -z "$(find /etc/postgresql /var/lib/postgresql -mindepth 1 -maxdepth 3 -print -quit 2>/dev/null || true)" ]] ||
    fail "Existing PostgreSQL installation. This package is for a clean host."
  export DEBIAN_FRONTEND=noninteractive
  apt-get -qq update
  apt-get -y --no-install-recommends install postgresql-common curl openssl
  # Suppress the distribution's automatic main cluster only while installing the server package.
  (
    dir=/etc/postgresql-common/createcluster.d
    grep -q "^include_dir .*createcluster.d" /etc/postgresql-common/createcluster.conf || fail "Unsupported cluster defaults."
    mkdir -p "$dir"
    override=$(mktemp "$dir/solomast-XXXXXXXX.conf")
    trap 'rm -f "$override"' EXIT
    echo 'create_main_cluster = false' > "$override"
    apt-get -y --no-install-recommends install postgresql-17
  )
  [[ -z "$(pg_lsclusters -h)" ]] || fail "An unexpected database cluster exists."
  install -d -m 0700 "$config"
  (umask 077; openssl rand -hex 32 > "$config/master.key")
  useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin solomast
  install -d -m 0755 "$bin"
  install -m 0755 panel solomast "$bin/"
  install -m 0644 solomast-panel.service "$unit"
  # Do not expose a TCP listener even during first initialization.
  pg_createcluster --port 55432 --locale C.UTF-8 --encoding UTF8 17 solomast -- --auth-local=peer --auth-host=scram-sha-256
  # A restrictive root umask must not prevent PostgreSQL from reading its own settings.
  install -m 0640 -g postgres /dev/stdin "$cluster/conf.d/solomast.conf" <<'EOF'
listen_addresses = ''
shared_buffers = '64MB'
max_connections = 50
EOF
  systemctl daemon-reload
  systemctl enable --now "$pg_unit"
  "${pg[@]}" -c 'CREATE ROLE solomast LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE'
  "${pg[@]}" -c 'CREATE DATABASE solomast OWNER solomast'
  verify_cluster
  install -m 0600 SHA256SUMS "$config/installed"
  configure_web
  configure_gateway
  start_panel install
fi

for i in {1..30}; do
  if systemctl is-active --quiet solomast-panel.service && healthy; then
    if [[ $mode == both ]]; then install_host; fi
    start_panel_certificate
    show_web
    if [[ $mode == both ]]; then echo '登录后可在「运维 → 服务器与设备」查看本机。'; fi
    exit 0
  fi
  sleep 1
done
fail "Check systemctl status solomast-panel and journalctl -u solomast-panel."
