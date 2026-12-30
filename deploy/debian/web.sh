# The device issuer is never used as the management server's private key.
panel_defaults() {
  old_host= old_port=18080 old_bind=0.0.0.0
  if [[ -s $config/web.conf ]]; then
    read -r old_host old_port old_bind < "$config/web.conf"
  elif [[ -e $config/installed ]]; then
    # Legacy loopback installations may already sit behind a TCP forwarder.
    old_bind=127.0.0.1
  fi
  if [[ -z $panel_host ]]; then panel_host=$old_host; fi
  if [[ -z $panel_host ]]; then
    panel_host=$(hostname -I 2>/dev/null | awk '{for(i=1;i<=NF;i++) if ($i ~ /^[0-9.]+$/) {print $i;exit}}' || true)
  fi
  panel_host=${panel_host:-127.0.0.1}
  panel_port=${panel_port:-$old_port}
  panel_bind=${panel_bind:-$old_bind}
}
valid_web_host() {
  local name=$1 label
  local -a labels
  [[ -n $name && ${#name} -le 253 && $name != .* && $name != *. && $name != *..* ]] || return 1
  IFS=. read -ra labels <<<"$name"
  if [[ $name =~ ^[0-9.]+$ ]]; then
    [[ ${#labels[@]} == 4 && $name != 0.0.0.0 ]] || return 1
    for label in "${labels[@]}";do
      [[ $label =~ ^(0|[1-9][0-9]{0,2})$ && $label -le 255 ]] || return 1
    done
  else
    for label in "${labels[@]}";do
      [[ $label =~ ^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$ ]] || return 1
    done
  fi
}
valid_web_port() {
  [[ $1 =~ ^[1-9][0-9]{3,4}$ && $1 -ge 1024 && $1 -le 65535 && $1 != 18443 && $1 != 55432 ]]
}
web_prompts() {
  local input default=1
  echo
  echo '面板访问 · HTTPS'
  echo '云服务器如显示内网地址，请填写公网 IPv4 或已解析的域名。'
  while true;do
    read -rp "访问地址 [$panel_host] " input || fail '安装已取消。'
    if valid_web_host "${input:-$panel_host}";then panel_host=${input:-$panel_host};break;fi
    echo '请只填写 IPv4 或域名，无需协议、端口和路径。'
  done
  while true;do
    read -rp "HTTPS 端口 [$panel_port] " input || fail '安装已取消。'
    if valid_web_port "${input:-$panel_port}";then panel_port=${input:-$panel_port};break;fi
    echo '请输入 1024 到 65535 的端口，18443 和 55432 已保留。'
  done
  if [[ $panel_bind == 127.0.0.1 ]];then default=2;fi
  echo '1. 允许远程访问（请在防火墙中限制来源）  2. 仅本机或现有 TCP 转发'
  read -rp "监听范围 [$default] " input || fail '安装已取消。'
  case "${input:-$default}" in
    1) panel_bind=0.0.0.0 ;;
    2) panel_bind=127.0.0.1 ;;
    *) fail '请选择 1 或 2。' ;;
  esac
}
check_web() {
  valid_web_host "$panel_host" || fail '面板地址必须是 IPv4 或域名。'
  valid_web_port "$panel_port" || fail '无效的面板端口。'
  [[ $panel_bind == 0.0.0.0 || $panel_bind == 127.0.0.1 ]] || fail '无效的面板监听范围。'
  if [[ ! -e $config/installed || $panel_port != "$old_port" ]];then
    local occupied
    occupied=$(ss -H -lnt "sport = :$panel_port") || fail '无法检查端口，请安装 iproute2。'
    [[ -z $occupied ]] || fail "端口 $panel_port 已占用，请选择其他端口。"
  fi
}
configure_web() {
  local san=DNS:localhost,IP:127.0.0.1
  if [[ $panel_host =~ ^[0-9.]+$ ]];then san+=",IP:$panel_host";else san+=",DNS:$panel_host";fi
  if [[ $old_host != "$panel_host" || ! -s $config/web.key || ! -s $config/web.crt ]] ||
     ! openssl x509 -in "$config/web.crt" -noout -checkend 2592000 >/dev/null;then
    (umask 077; openssl req -new -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 365 \
      -subj '/CN=SoloMast Panel' -addext 'basicConstraints=critical,CA:FALSE' -addext 'extendedKeyUsage=serverAuth' \
      -addext "subjectAltName=$san" -keyout "$config/web.key.next" -out "$config/web.crt.next")
    mv "$config/web.key.next" "$config/web.key"
    mv "$config/web.crt.next" "$config/web.crt"
  fi
  [[ -s $config/setup.entry ]] || (umask 077; openssl rand -hex 24 > "$config/setup.entry")
  install -d -m 0755 "$unit.d"
  {
    echo '[Service]'
    echo "Environment=SOLOMAST_LISTEN_ADDR=$panel_bind:$panel_port"
    echo "LoadCredential=web.crt:$config/web.crt"
    echo "LoadCredential=web.key:$config/web.key"
    echo "LoadCredential=setup.entry:$config/setup.entry"
    echo 'Environment=SOLOMAST_TLS_CERT_FILE=%d/web.crt'
    echo 'Environment=SOLOMAST_TLS_KEY_FILE=%d/web.key'
    echo 'Environment=SOLOMAST_SETUP_ENTRY_FILE=%d/setup.entry'
    echo 'Environment=SOLOMAST_COOKIE_SECURE=1'
  } > "$unit.d/https.conf"
  printf '%s %s %s\n' "$panel_host" "$panel_port" "$panel_bind" > "$config/web.conf"
}
web_get() {
  curl --cacert "$config/web.crt" --noproxy '*' -fsS --max-time 3 "https://127.0.0.1:$panel_port/api/v1/$1"
}
show_web() {
  local base="https://$panel_host:$panel_port" status
  [[ -f $config/web.crt ]] || fail '旧版面板尚未启用 HTTPS，请先选择升级。'
  status=$(web_get auth/bootstrap-status) || fail '无法读取 HTTPS 面板状态。'
  echo
  echo 'SoloMast · HTTPS'
  if [[ $panel_bind == 127.0.0.1 ]];then
    echo "仅监听本机。直接访问或通过 SSH 转发时使用 https://127.0.0.1:$panel_port/"
  else
    echo "请仅向可信来源放行 TCP $panel_port。"
  fi
  if [[ $status == *'"bootstrapped":false'* ]];then
    echo "首次初始化链接（请保密）  $base/entry/$(cat "$config/setup.entry")"
  elif [[ $status == *'"bootstrapped":true'* ]];then
    echo "面板地址  $base/"
  else
    fail '无法确认管理员初始化状态。'
  fi
  echo '浏览器可能提示自签名证书不受信任。请核对服务器证书指纹。'
  openssl x509 -in "$config/web.crt" -noout -sha256 -fingerprint
}
