# Sourced after manifest verification by the Debian installer.
source ./web.sh
hosting=
allow_root=0
allow_apps=
edit_hosting=0
mode=
upgrade=0
rebind=0
adopt_identity=0
device_state=/var/lib/solomast-device
terminal=
address=
panel_host=
panel_port=
panel_bind=
panel_cert=
accept_acme=0
wizard=0
edit_web=0
if [[ $# == 0 ]];then wizard=1;fi
while (( $# )); do
  case "$1" in
    --mode) mode=$2; shift ;;
    --hosting)
      [[ ${2:-} == restricted || ${2:-} == full ]] || fail '托管模式必须为 restricted 或 full。'
      hosting=$2; shift ;;
    --apps) allow_apps=1 ;;
    --no-apps) allow_apps=0 ;;
    --allow-root) allow_root=1 ;;
    --upgrade) upgrade=1 ;;
    --rebind) rebind=1 ;;
    --adopt-identity) adopt_identity=1 ;;
    --terminal) terminal=1 ;;
    --address) address=$2; shift ;;
    --panel-host) panel_host=$2; shift ;;
    --panel-cert) panel_cert=$2; shift ;;
    --accept-acme-terms) accept_acme=1 ;;
    --panel-port) panel_port=$2; shift ;;
    --local-only) panel_bind=127.0.0.1 ;;
    --remote) panel_bind=0.0.0.0 ;;
    *) fail "Unknown option: $1" ;;
  esac
  shift
done
if [[ -z $mode && -e $config/mode ]]; then mode=$(cat "$config/mode"); fi
if [[ -z $mode && -e $device_config/standalone ]]; then mode=device; fi
if [[ ${device_only:-0} == 1 ]]; then
  mode=${mode:-device}
  [[ $mode == device ]] || fail 'Ubuntu 22.04 仅支持受管设备模式。'
fi
if [[ $adopt_identity == 1 ]]; then
  [[ $mode == device && $rebind == 0 && $upgrade == 0 && ! -e $device_config && ! -e $bin && ! -L $bin && ! -e $config ]] ||
    fail '仅在首次安装受管设备时可迁移原身份。'
fi
if [[ $wizard == 1 ]]; then
  echo
  echo 'SoloMast 安装向导'
  if [[ -e $config/installed || -e $device_config/standalone ]]; then
    echo '检测到已有安装，保留原有账户、数据和设备身份。'
    if [[ $mode != device ]];then
      echo '  1. 查看 HTTPS 地址和证书指纹'
      echo '  2. 配置 HTTPS 并升级'
    fi
    echo '  3. 按原配置升级或修复'
    if [[ $mode == both || $mode == device ]]; then echo '  4. 更改本机托管范围并升级'; fi
    echo '  0. 退出'
    read -rp '请选择 [0] ' answer || fail '已取消。自动升级请使用 --upgrade。'
    case "$answer" in
      0|"") exit 0 ;;
      1) [[ $mode != device ]] || fail '该设备不运行面板。'; panel_defaults;show_web;exit 0 ;;
      2) [[ $mode != device ]] || fail '该设备不运行面板。';edit_web=1;upgrade=1 ;;
      3) upgrade=1 ;;
      4) [[ $mode == both || $mode == device ]] || fail '该主机未安装设备服务。'; edit_hosting=1;upgrade=1 ;;
      *) fail '无效的选项。' ;;
    esac
  fi
fi
if [[ -z $mode ]];then
  echo '  1. 主面板 + 管理本机（推荐）'
  echo '  2. 仅主面板'
  echo '  3. 仅受管设备'
  echo '  0. 退出'
  read -rp '请选择安装方式 [1] ' answer || fail "Specify --mode both, panel or device."
  case "$answer" in
    1|"") mode=both ;;
    2) mode=panel ;;
    3) mode=device ;;
    0) exit 0 ;;
    *) fail '无效的安装方式。' ;;
  esac
  edit_web=1
fi
[[ $mode =~ ^(both|panel|device)$ ]] || fail "Invalid mode."
if [[ $allow_root == 1 && $hosting != full ]]; then fail '--allow-root 必须与 --hosting full 一起使用。'; fi
if [[ $mode == panel && -n $hosting$terminal$allow_apps ]]; then fail '仅主面板不提供本机托管和终端。'; fi
if [[ $mode != device ]];then
  panel_defaults
  if [[ $edit_web == 1 ]];then web_prompts;fi
  choose_panel_certificate
  if [[ $edit_web == 1 && ! -s $config/address && -z $address ]];then
    read -rp '是否允许其他设备接入此面板？[y/N] ' answer || fail '已取消。'
    if [[ $answer == y || $answer == Y ]];then
      read -rp "设备网关地址 [$panel_host] " address || fail '已取消。'
      address=${address:-$panel_host}
      address=${address%:18443}:18443
    fi
  fi
elif [[ -n $panel_host$panel_port$panel_bind$panel_cert || $accept_acme == 1 ]];then
  fail '仅受管设备模式不提供面板地址。'
fi
if [[ -n $address && ! $address =~ ^[a-zA-Z0-9.-]+:18443$ ]]; then fail 'Expected hostname:18443.'; fi
if [[ $rebind == 1 ]]; then
  [[ $mode != panel && -f $device_config/installed && -f $device_config/config ]] || fail 'No installed device.'
  [[ $mode == device && -f $device_config/standalone || $mode == both && -f $config/pair ]] || fail 'Unexpected mode.'
  read -rp '请先在原面板解除绑定。确认重新配对本设备？[y/N] ' answer
  [[ $answer == y || $answer == Y ]] || fail 'Cancelled.'
fi
if [[ $mode != panel ]]; then
  current=restricted
  current_root=0
  if [[ -f $device_config/config ]]; then
    # Never source an environment file as root.
    stored=$(sed -n 's/^SOLOMAST_HOSTING=//p' "$device_config/config")
    current=${stored:-restricted}
    [[ $current == restricted || $current == full ]] || fail '请检查设备配置中的 SOLOMAST_HOSTING。'
    if [[ -z $allow_apps ]] && grep -qx 'SOLOMAST_APPS=1' "$device_config/config"; then allow_apps=1; fi
    if grep -qx 'SOLOMAST_TERMINAL=1' "$device_config/config"; then terminal=1; fi
    if [[ $current == full ]] && grep -qx 'SOLOMAST_ROOT=1' "$device_config/config"; then current_root=1; fi
  fi
  if [[ $edit_hosting == 1 || ( ! -f $device_config/config && ( $wizard == 1 || -t 0 ) ) ]]; then
    if [[ -z $hosting ]]; then
      default=1
      if [[ $current_root == 1 ]]; then default=2; fi
      echo '  1. 受限托管  文件限于 /srv/solomast，普通账户终端无法联网'
      echo '  2. 完全托管  root 文件管理、系统服务启停，可开启联网 root 终端'
      read -rp "选择本机托管范围 [$default] " answer || fail '已取消。'
      case "${answer:-$default}" in
        1) hosting=restricted ;;
        2)
          hosting=full
          echo '面板管理员将能控制整台服务器，包括修改系统配置和本机授权。'
          read -rp '确认授予 root 管理权限？[y/N] ' answer || fail '已取消。'
          [[ $answer == y || $answer == Y ]] || fail '未授权，保留原配置。'
          allow_root=1
          ;;
        *) fail '请选择 1 或 2。' ;;
      esac
    fi
    if [[ -z $terminal || $edit_hosting == 1 ]]; then
      prompt='启用普通账户终端（无法联网）？'
      if [[ $allow_root == 1 ]]; then prompt='启用 root 终端（使用主机网络）？'; fi
      read -rp "$prompt [y/N] " answer || fail '已取消。'
      terminal=
      if [[ $answer == y || $answer == Y ]]; then terminal=1; fi
    fi
    if [[ $allow_root == 1 && ( -z $allow_apps || $edit_hosting == 1 ) ]]; then
      read -rp '允许应用商店通过 Docker Compose 管理本机容器？[y/N] ' answer || fail '已取消。'
      allow_apps=0
      if [[ $answer == y || $answer == Y ]]; then allow_apps=1; fi
    fi
  fi
  hosting=${hosting:-$current}
  if [[ $hosting == full && $current_root == 1 ]]; then allow_root=1; fi
  if [[ $allow_root != 1 ]]; then allow_apps=0; fi
  hosting_label='受限托管 · 文件限于 /srv/solomast，终端只读'
  if [[ $allow_root == 1 ]]; then
    hosting_label='完全托管 · root 文件管理和系统服务启停，可控制整台服务器'
  elif [[ $hosting == full ]]; then
    hosting_label='普通账户托管 · 保留旧版权限，从 / 开始，无 root 权限'
  fi
  if [[ -f $device_config/config && ( $hosting != "$current" || $allow_root != "$current_root" ) ]]; then
    echo '切换托管范围将重启设备服务并结束已有终端。'
  fi
fi
if [[ $adopt_identity == 1 ]]; then
  # Only a root-staged copy can be trusted across the confirmation and account creation.
  identity=$device_state/identity.json
  [[ -d $device_state && ! -L $device_state && $(stat -c '%u:%a' "$device_state") == 0:700 &&
     -f $identity && ! -L $identity && $(stat -c '%u:%a:%h' "$identity") == 0:600:1 &&
     -z $(find "$device_state" -mindepth 1 ! -name identity.json -print -quit) ]] ||
    fail '请将原身份单独存放在 root 所有的 /var/lib/solomast-device (0700)，文件 identity.json 权限为 0600。'
  ./device check-identity < "$identity" || fail '无法验证原设备身份。'
  echo "授权范围  $hosting_label"
  read -rp '已核对网关、设备 ID 和签发 CA 指纹，确认迁移并授权？[y/N] ' confirm
  [[ $confirm == y || $confirm == Y ]] || fail 'Cancelled.'
elif [[ $mode == device && ( ! -e $device_config/standalone || $rebind == 1 ) ]]; then
  [[ $rebind == 1 || ! -e $bin && ! -e $config && ! -e $device_config ]] || fail "Existing installation found."
  command -v python3 >/dev/null || fail 'Please install python3 to verify the destination.'
  read -rsp '请粘贴十分钟内有效的设备接入码 ' pair
  echo
  [[ ${#pair} -ge 80 && ${#pair} -le 4096 && $pair =~ ^[A-Za-z0-9_-]+$ ]] || fail "接入码格式不正确。"
  echo "$pair" | python3 -c '
import base64, json, re, sys
try:
    address = json.loads(base64.urlsafe_b64decode(sys.stdin.read().strip() + "==="))["address"]
    if not re.fullmatch("[a-zA-Z0-9.-]+:18443", address):
        raise ValueError
except (KeyError, ValueError, TypeError):
    sys.exit("接入码无效，请重新复制完整的接入码。")
print("目标面板", address)'
  echo "授权范围  $hosting_label"
  read -rp '允许该面板读取主机指标并按上述范围管理本机？[y/N] ' confirm
  [[ $confirm == y || $confirm == Y ]] || fail 'Cancelled.'
fi
if [[ $mode != panel && ! -f $device_config/config ]]; then
  for account in solomast-device solomast-console; do
    if getent passwd "$account" >/dev/null || getent group "$account" >/dev/null; then fail "Existing account: $account"; fi
  done
  if [[ $adopt_identity == 0 && ( -e $device_state || -L $device_state ) ]]; then fail "Existing host path: $device_state"; fi
  for target in "$device_config" /srv/solomast /etc/systemd/system/solomast-{device.service,helper.socket,terminal.socket,helper@.service,terminal@.service,root-terminal.socket,root-terminal@.service}; do
    [[ ! -e $target && ! -L $target ]] || fail "Existing host path: $target"
  done
fi
replace_binary() {
  install -m 0755 "$1" "$bin/$1.next"
  mv -f "$bin/$1.next" "$bin/$1"
}
configure_gateway() {
  if [[ ! -e $config/issuer.crt ]]; then
    (umask 077; openssl req -x509 -newkey ed25519 -nodes -days 3650 -keyout "$config/issuer.key" -out "$config/issuer.crt" -subj '/CN=SoloMast Device CA' -addext 'basicConstraints=critical,CA:TRUE' -addext 'subjectAltName=DNS:device.solomast.internal')
  fi
  if [[ -n $address ]]; then echo "$address" > "$config/address";fi
  if [[ -s $config/address ]]; then address=$(cat "$config/address");fi
  install -d -m 0755 "$unit.d"
  {
    echo '[Service]'
    echo "LoadCredential=issuer.key:$config/issuer.key"
    echo "LoadCredential=issuer.crt:$config/issuer.crt"
    echo 'Environment=SOLOMAST_DEVICE_CERT=%d/issuer.crt'
    echo 'Environment=SOLOMAST_DEVICE_KEY=%d/issuer.key'
    if [[ -n $address ]]; then
      echo 'Environment=SOLOMAST_DEVICE_LISTEN=0.0.0.0:18443'
      echo "Environment=SOLOMAST_DEVICE_ADDRESS=$address"
    else
      echo 'Environment=SOLOMAST_DEVICE_LISTEN=127.0.0.1:18443'
    fi
    if [[ $mode == both ]]; then
      [[ -s $config/pair && $rebind == 0 ]] || (umask 077; openssl rand -hex 32 > "$config/pair")
      echo "LoadCredential=pair:$config/pair"
      echo 'Environment=SOLOMAST_LOCAL_BIND=%d/pair'
    fi
  } > "$unit.d/devices.conf"
  echo "$mode" > "$config/mode"
  systemctl daemon-reload
}
configure_hosting() {
  local next
  next=$(mktemp "$device_config/config.XXXXXXXX")
  sed -E '/^SOLOMAST_(HOSTING|ROOT|TERMINAL|APPS)=/d' "$device_config/config" > "$next"
  echo "SOLOMAST_HOSTING=$hosting" >> "$next"
  if [[ $allow_root == 1 ]]; then echo 'SOLOMAST_ROOT=1' >> "$next"; fi
  if [[ $terminal == 1 ]]; then echo 'SOLOMAST_TERMINAL=1' >> "$next"; fi
  if [[ $allow_root == 1 && $allow_apps == 1 ]]; then echo 'SOLOMAST_APPS=1' >> "$next"; fi
  mv -f "$next" "$device_config/config"
}
install_host() {
  [[ $mode != panel ]] || return 0
  install -d -m 0755 "$bin"
  if [[ $rebind == 1 ]]; then
    systemctl stop solomast-device.service
    if [[ $mode == both ]]; then
      install -m 0600 "$config/pair" "$device_config/pair"
    else
      (umask 077; echo "$pair" > "$device_config/pair")
    fi
    if [[ -f /var/lib/solomast-device/identity.json ]]; then
      mv /var/lib/solomast-device/identity.json /var/lib/solomast-device/identity.previous
    fi
  fi
  if [[ ! -f $device_config/config ]]; then
    useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin solomast-device
    useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin solomast-console
    install -d -o solomast-device -g solomast-console -m 2750 /srv/solomast
    install -d -m 0755 "$device_config"
    touch "$device_config/services"
    if [[ $mode == both ]]; then
      install -m 0600 "$config/pair" "$device_config/pair"
      install -m 0644 "$config/issuer.crt" "$device_config/issuer.crt"
      echo "SOLOMAST_LOCAL_ROOT=$device_config/issuer.crt" > "$device_config/config"
    else
      if [[ $adopt_identity == 1 ]]; then
        # Keep the credential slot for future explicit rebinds without issuing a second identity.
        install -m 0600 /dev/null "$device_config/pair"
        chown solomast-device:solomast-device "$identity" "$device_state"
      else
        (umask 077; echo "$pair" > "$device_config/pair")
      fi
      touch "$device_config/standalone" "$device_config/config"
    fi
  fi
  # Grant socket access to the systemd process only, never to the login account.
  if [[ $allow_root == 1 ]] && ! getent group solomast-admin >/dev/null; then
    groupadd --system solomast-admin
  fi
  # Stop old listeners before replacing policy so a downgrade cannot retain a root PTY.
  if [[ -f $device_config/installed ]]; then
    systemctl stop solomast-device.service
    for socket in solomast-{terminal,root-terminal,helper}.socket; do
      if [[ -f /etc/systemd/system/$socket ]]; then systemctl disable --now "$socket"; fi
    done
    systemctl stop 'solomast-terminal@*.service' 'solomast-root-terminal@*.service' 'solomast-helper@*.service'
  fi
  configure_hosting
  replace_binary device
  replace_binary helper
  install -m 0644 solomast-device.service solomast-{terminal,root-terminal}{.socket,@.service} solomast-helper.socket /etc/systemd/system/
  local executor=helper console=terminal i
  if [[ $allow_root == 1 ]]; then
    executor=admin
    console=root-terminal
    sed -i '/^Group=solomast-device$/a SupplementaryGroups=solomast-admin' /etc/systemd/system/solomast-device.service
    sed -i 's/^SocketGroup=solomast-device$/SocketGroup=solomast-admin/' /etc/systemd/system/solomast-helper.socket
  elif [[ $hosting == full ]]; then
    # Legacy full installations retain ordinary accounts until local reauthorization.
    sed -i 's/^ProtectSystem=strict$/ProtectSystem=full/;s|^WorkingDirectory=/srv/solomast$|WorkingDirectory=/|' \
      /etc/systemd/system/solomast-{device,terminal@}.service
  fi
  install -m 0644 "solomast-$executor@.service" /etc/systemd/system/solomast-helper@.service
  systemctl daemon-reload
  if [[ $terminal == 1 ]]; then systemctl enable --now "solomast-$console.socket"; fi
  if [[ $allow_root == 1 || -s $device_config/services ]]; then systemctl enable --now solomast-helper.socket;fi
  systemctl enable solomast-device.service
  systemctl restart solomast-device.service
  # Local pairing needs an administrator first, but the control socket must already be live.
  for i in {1..10}; do
    if [[ -S /run/solomast-device/device.sock ]] && systemctl is-active --quiet solomast-device.service; then
      install -m 0600 SHA256SUMS "$device_config/installed"
      return 0
    fi
    sleep 1
  done
  fail '设备服务未就绪，请查看 journalctl -u solomast-device。'
}
