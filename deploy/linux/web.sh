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
  cert_previous=self
  if [[ -s $config/web.cert-source && $panel_host == "$old_host" && $panel_bind == 0.0.0.0 ]]; then
    read -r cert_previous < "$config/web.cert-source"
  fi
  panel_cert=${panel_cert:-$cert_previous}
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
panel_binding='^wks_[0-9a-hjkmnp-tv-z]{26}/web_[0-9a-hjkmnp-tv-z]{26}$'
choose_panel_certificate() {
  local input default=1 binding=""
  if [[ $panel_bind == 127.0.0.1 || $panel_host != "$old_host" ]] && [[ $edit_web == 1 ]];then
    cert_previous=self
    panel_cert=self
  fi
  if [[ $edit_web == 1 && $panel_bind == 0.0.0.0 ]] && "$panel_program" check-certificate-host "$panel_host" 2>/dev/null;then
    if command -v ss >/dev/null && [[ -n $(ss -H -lnt 'sport = :80') ]];then
      echo '80 端口已被占用。已有同地址的自动续签证书时，建议选 2 直接复用。'
      if [[ $mode == both ]];then
        echo '选 1 将尝试通过本机已托管的 OpenResty 或 Nginx 验证，不会停止现有服务。'
      else
        echo '仅主面板模式需要空闲的 80 端口才能独立申请。'
      fi
    fi
    echo '1. 自动申请并续签（需要公网能访问 80 端口）'
    echo '2. 绑定已有的自动续签证书  3. 自签证书'
    if [[ $cert_previous =~ $panel_binding ]];then
      binding=$cert_previous
      default=2
    elif [[ -f $config/installed ]];then
      # Older databases may not have hosting resources yet. Keep manual selection available.
      binding=$(runuser -u solomast -- env -i "SOLOMAST_DATABASE_URL=$panel_database" \
        "$panel_program" suggest-panel-certificate "$panel_host" 2>/dev/null) || binding=""
      if [[ $binding =~ $panel_binding ]];then
        echo "发现匹配的自动续签证书，选 2 可复用  $binding"
      else
        binding=""
      fi
    fi
    read -rp "面板证书 [$default] " input || fail '安装已取消。'
    case "${input:-$default}" in
      1)
        panel_cert=auto
        if [[ $cert_previous != auto ]];then
          echo 'Let’s Encrypt 订户协议  https://letsencrypt.org/repository/'
          read -rp '同意协议并为这个地址申请证书？[y/N] ' input || fail '安装已取消。'
          if [[ $input == y || $input == Y ]];then accept_acme=1;else panel_cert=self;fi
        fi ;;
      2)
        read -rp "工作空间 ID/证书 ID${binding:+ [$binding]} " input || fail '安装已取消。'
        panel_cert=${input:-$binding}
        [[ $panel_cert == */* ]] || fail '请指定已托管的证书。' ;;
      3) panel_cert=self ;;
      *) fail '请选择 1、2 或 3。' ;;
    esac
  fi
  [[ $panel_cert != self ]] || return 0
  [[ $panel_bind == 0.0.0.0 ]] && "$panel_program" check-certificate-host "$panel_host" ||
    fail '公信证书需要公网 IPv4 或域名，并启用远程访问。'
  if [[ $panel_cert == auto ]];then
    [[ $accept_acme == 1 || $cert_previous == auto ]] || fail '确认订户协议后请指定 --accept-acme-terms。'
  else
    [[ $panel_cert =~ $panel_binding ]] ||
      fail '请指定 auto、self 或 工作空间 ID/证书 ID。'
  fi
}

configure_panel_certificate() {
  unit_dir=$(dirname "$unit")
  if [[ $panel_cert != self ]];then
    panel_unit solomast-panel-cert.service > "$unit_dir/solomast-panel-cert.service.next"
    chmod 0644 "$unit_dir/solomast-panel-cert.service.next"
    mv "$unit_dir/solomast-panel-cert.service.next" "$unit_dir/solomast-panel-cert.service"
    install -m 0644 solomast-panel-cert.timer "$unit_dir/"
    install -d -m 0755 "$unit_dir/solomast-panel-cert.service.d"
    {
      echo '[Service]'
      echo "Environment=SOLOMAST_PANEL_TLS_HOST=$panel_host"
      echo "Environment=SOLOMAST_PANEL_TLS_SOURCE=$panel_cert"
      if [[ $panel_cert == auto ]];then
        echo 'Environment=SOLOMAST_PANEL_ACME_TERMS=1'
        echo 'AmbientCapabilities=CAP_NET_BIND_SERVICE'
      else
        printf 'Environment="SOLOMAST_DATABASE_URL=%s"\n' "$panel_database"
        echo "LoadCredential=master.key:$config/master.key"
        echo 'Environment=SOLOMAST_MASTER_KEY_FILE=%t/credentials/%n/master.key'
      fi
    } > "$unit_dir/solomast-panel-cert.service.d/source.conf"
  else
    rm -f "$unit_dir/solomast-panel-cert.service.d/source.conf"
  fi
  echo "$panel_cert" > "$config/web.cert-source"
}

start_panel_certificate() {
  if [[ $panel_cert == self ]];then
    if [[ -e $unit_dir/solomast-panel-cert.timer ]];then
      systemctl disable --now solomast-panel-cert.timer
      systemctl stop solomast-panel-cert.service
    fi
    return 0
  fi
  systemctl enable --now solomast-panel-cert.timer
  if ! systemctl start solomast-panel-cert.service;then
    echo '未能更新公信证书，保留现有 HTTPS 入口，每小时重试。'
    if [[ $panel_cert == auto ]];then
      echo '请检查公网 80 端口，或确认本机托管的 OpenResty / Nginx 网关已启用并允许应用管理。'
    else
      echo '请检查绑定的证书是否有效、覆盖面板地址并启用了自动续签。'
    fi
    echo '查看原因  journalctl -u solomast-panel-cert.service -u solomast-panel.service'
  fi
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
  configure_panel_certificate
  install -d -m 0755 "$unit.d"
  {
    echo '[Service]'
    echo "Environment=SOLOMAST_LISTEN_ADDR=$panel_bind:$panel_port"
    echo "LoadCredential=web.crt:$config/web.crt"
    echo "LoadCredential=web.key:$config/web.key"
    echo "LoadCredential=setup.entry:$config/setup.entry"
    echo 'Environment=SOLOMAST_TLS_CERT_FILE=%t/credentials/%n/web.crt'
    echo 'Environment=SOLOMAST_TLS_KEY_FILE=%t/credentials/%n/web.key'
    echo 'Environment=SOLOMAST_SETUP_ENTRY_FILE=%t/credentials/%n/setup.entry'
    echo 'Environment=SOLOMAST_COOKIE_SECURE=1'
    if [[ $panel_cert != self ]];then echo "Environment=SOLOMAST_PANEL_TLS_HOST=$panel_host";fi
    if [[ $panel_cert == auto && $mode == both ]];then
      echo 'Environment=SOLOMAST_PANEL_ACME_TERMS=1'
      echo 'RuntimeDirectory=solomast-panel'
      echo 'RuntimeDirectoryMode=0700'
      echo 'StateDirectory=solomast-panel-tls'
      echo 'StateDirectoryMode=0700'
    fi
  } > "$unit.d/https.conf"
  printf '%s %s %s\n' "$panel_host" "$panel_port" "$panel_bind" > "$config/web.conf"
}
web_get() {
  curl --cacert "$config/web.crt" --noproxy '*' -fsS --max-time 3 --resolve "localhost:$panel_port:127.0.0.1" "https://localhost:$panel_port/api/v1/$1"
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
  if [[ $panel_cert != self ]] && curl --noproxy '*' -fsS --max-time 5 --connect-to "$panel_host:$panel_port:127.0.0.1:$panel_port" "$base/api/v1/health" >/dev/null 2>&1;then
    echo '面板公信证书已验证，自动更新已开启。'
    openssl s_client -connect "127.0.0.1:$panel_port" -servername "$panel_host" </dev/null 2>/dev/null |
      openssl x509 -noout -issuer -enddate -sha256 -fingerprint
    return
  fi
  echo '浏览器可能提示自签名证书不受信任。请核对服务器证书指纹。'
  openssl x509 -in "$config/web.crt" -noout -sha256 -fingerprint
}
