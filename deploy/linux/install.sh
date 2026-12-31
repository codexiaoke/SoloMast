#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
fail() { echo "SoloMast: $*" >&2; exit 1; }
[[ $EUID == 0 ]] || fail "Run this installer as root."
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
sha256sum --check --quiet SHA256SUMS
source ./platform.sh
require_tools systemctl systemd-run flock getent useradd groupadd nologin install awk grep sed find
[[ -d /run/systemd/system && -x /usr/bin/systemctl ]] || fail '需要正在运行的 systemd。'
check_platform "$(uname -m)" "$(systemctl --version | awk 'NR == 1 {print $2}')" "$(cat architecture)"
nologin=$(command -v nologin)
exec 9>/run/solomast-install.lock
flock -n 9 || fail "Another installation is running."

config=/etc/solomast
device_config=/etc/solomast-device
bin=/opt/solomast
unit=/etc/systemd/system/solomast-panel.service
if [[ -f /etc/os-release ]]; then . /etc/os-release; fi
echo "${PRETTY_NAME:-Linux} $(uname -m), $(nproc) CPUs, $(awk '/MemTotal/ {print int($2/1024)}' /proc/meminfo) MiB RAM"
df -h / /var
for service in nginx caddy apache2 docker postgresql; do
  if systemctl is-active --quiet "$service"; then echo "Existing service: $service"; fi
done

healthy() {
  web_get health 2>/dev/null |
    grep -q '"database":"ok"'
}
# PrivateTmp is discarded on stop, so copy live legacy files before the first restart.
start_panel() (
  local action=$1 state=/var/lib/solomast pid= src kind
  if [[ $action == restart ]] && systemctl is-active --quiet solomast-panel.service; then
    pid=$(systemctl show solomast-panel.service --property=MainPID --value)
    # The service account can inspect its own PrivateTmp even on hosts without CAP_SYS_PTRACE.
    [[ $pid =~ ^[1-9][0-9]*$ ]] && runuser -u solomast -- test -d "/proc/$pid/root/tmp" ||
      fail "Cannot inspect running panel storage."
  fi
  # Also handle a retry after writing the drop-in but before restarting the old process.
  if [[ ! -f $unit.d/storage.conf ]] || { [[ -n $pid ]] && ! runuser -u solomast -- grep -zFxq \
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
        runuser -u solomast -- test -d "$src" || continue
        runuser -u solomast -- test ! -L "$src" && [[ ! -L $state/$kind ]] || fail "Unexpected panel storage link."
        require_tools diff
        runuser -u solomast -- cp -anT "$src" "$state/$kind"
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
    if ! same_content SHA256SUMS "$config/installed"; then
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
device_program=./device
source ./host.sh
if [[ $mode != panel ]]; then
  echo "本机托管  $hosting_label"
  if [[ $terminal != 1 ]]; then echo '交互终端  关闭'
  elif [[ $allow_root == 1 ]]; then echo '交互终端  root · 使用主机网络'
  else echo '交互终端  普通账户 · 无外部网络'; fi
fi
if [[ $mode != device ]]; then
  check_panel_libc
  echo
  echo "面板地址  https://$panel_host:$panel_port/"
  echo "监听地址  $panel_bind:$panel_port"
  echo "面板证书  $panel_cert"
  if [[ -n $address ]];then echo "设备网关  $address";fi
fi
plan_dependencies
if [[ $wizard == 1 ]]; then
  case $mode in
    both) echo '安装内容  主面板、PostgreSQL 17、本机设备服务' ;;
    panel) echo '安装内容  主面板、PostgreSQL 17' ;;
    device) echo '安装内容  受管设备服务' ;;
  esac
  read -rp '确认继续？[Y/n] ' answer || fail '已取消。'
  [[ -z $answer || $answer == y || $answer == Y ]] || { echo '已取消。'; exit 0; }
fi
check_credentials
install_dependencies
if [[ $mode == device ]]; then
  if [[ -e $device_config/installed ]] && ! same_content SHA256SUMS "$device_config/installed" && [[ $upgrade != 1 ]]; then fail "Use --upgrade."; fi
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
check_web
if [[ -e "$config/installed" ]]; then
  if ! same_content SHA256SUMS "$config/installed" && [[ $upgrade != 1 ]]; then fail "Use --upgrade to replace a verified installation."; fi
  [[ -s "$config/master.key" && -f "$data/PG_VERSION" ]] || fail "Missing key or database. Restore the installation."
  for binary in panel solomast; do
    # A previous upgrade may have installed a verified binary before its restart failed.
    if ! grep "  $binary$" "$config/installed" | (cd "$bin"; sha256sum --status -c -); then
      [[ $upgrade == 1 ]] && grep "  $binary$" SHA256SUMS | (cd "$bin"; sha256sum -c -) || fail "Unexpected binary."
    fi
  done
  same_content "$unit" <(panel_unit solomast-panel.service) || fail "Inspect modified systemd unit."
  if [[ -f $config/mode && $(cat "$config/mode") == both && $mode == panel ]]; then fail "Disconnect the local device before switching to panel only."; fi
  upgrade_database
  configure_web
  configure_gateway
  start_panel restart
  install -m 0600 SHA256SUMS "$config/installed"
else
  for target in "$bin" "$unit" "$config" "$unit.d" /var/lib/solomast /www/server/panel /opt/1panel; do
    [[ ! -e "$target" && ! -L "$target" ]] || fail "Existing path: $target. No files replaced."
  done
  if getent passwd solomast >/dev/null || getent group solomast >/dev/null || systemctl cat solomast-panel.service >/dev/null 2>&1; then
    fail "Existing SoloMast account or systemd unit."
  fi
  [[ -z "$(ss -lntH '( sport = :18443 or sport = :55432 )')" ]] || fail "Port 18443 or 55432 already in use."
  check_database_paths
  install -d -m 0700 "$config"
  (umask 077; openssl rand -hex 32 > "$config/master.key")
  useradd --system --user-group --no-create-home --home-dir /nonexistent --shell "$nologin" solomast
  install -d -m 0755 "$bin"
  install -m 0755 panel solomast "$bin/"
  install -m 0644 solomast-panel.service "$unit"
  create_database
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
