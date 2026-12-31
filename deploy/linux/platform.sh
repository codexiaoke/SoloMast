# Roles depend on system capabilities, not the distribution's package names.
require_tools() {
  local tool missing=""
  for tool in "$@"; do
    if ! command -v "$tool" >/dev/null; then missing+=" $tool"; fi
  done
  [[ -z $missing ]] || fail "请先通过系统软件源安装缺少的命令：$missing"
}
check_platform() {
  local machine=$1 version=$2 arch=$3
  case "$machine:$arch" in
    x86_64:amd64|aarch64:arm64|arm64:arm64) ;;
    *) fail "安装包架构 $arch 与当前主机 $machine 不匹配。" ;;
  esac
  # Credentials and the restricted terminal sandbox must not silently degrade.
  [[ $version =~ ^[0-9]+$ && $version -ge 249 ]] || fail '需要 systemd 249 或更高版本。'
}
check_credentials() {
  local caps
  # Some container managers override all units to silently disable these settings.
  caps=$(systemd-run --wait --quiet --pipe --collect -p LoadCredential=os:/etc/os-release -p NoNewPrivileges=yes \
    /bin/sh -ec 'test -s "$CREDENTIALS_DIRECTORY/os" && grep -Eq "^NoNewPrivs:[[:space:]]+1" /proc/self/status && grep "^CapEff:" /proc/self/status') ||
    fail '当前 systemd 无法交付凭据或限制权限，请检查容器环境和全局服务覆盖配置。'
  if [[ $mode != panel && $allow_root == 1 ]]; then
    # The helper must stat /proc/<peer>/exe across UIDs. CAP_SYS_PTRACE is Linux capability 19.
    caps=${caps##*[[:space:]]}
    [[ $caps =~ ^[[:xdigit:]]+$ ]] && (( (16#$caps & (1 << 19)) != 0 )) ||
      fail '完全托管需要 CAP_SYS_PTRACE 来核验设备进程身份。请检查系统权限或选择受限托管。'
  fi
}
check_panel_libc() {
  local libc
  require_tools getconf runuser
  libc=$(getconf GNU_LIBC_VERSION 2>/dev/null) || fail '主面板需要 glibc 2.31 或更高版本。'
  [[ $libc =~ ^glibc\ ([0-9]+)\.([0-9]+)$ ]] &&
    (( BASH_REMATCH[1] > 2 || BASH_REMATCH[1] == 2 && BASH_REMATCH[2] >= 31 )) ||
    fail '主面板需要 glibc 2.31 或更高版本。'
}
# sha256sum is already required for release verification, including on hosts without cmp.
same_content() {
  local left right
  left=$(sha256sum < "$1") || return 1
  right=$(sha256sum < "$2") || return 1
  [[ $left == "$right" ]]
}
# Collect packages before the confirmation, but defer all system changes until afterwards.
plan_dependencies() {
  local iproute=iproute2 procps=procps
  packages=()
  manager=
  if command -v apt-get >/dev/null; then manager=apt-get
  elif command -v dnf >/dev/null; then manager=dnf; iproute=iproute; procps=procps-ng
  elif command -v zypper >/dev/null; then manager=zypper
  elif command -v pacman >/dev/null; then manager=pacman; procps=procps-ng
  fi
  if [[ $mode != device ]]; then
    if [[ -f $config/installed && ! -f $unit.d/storage.conf ]] && ! command -v diff >/dev/null; then
      packages+=(diffutils)
    fi
    if ! command -v curl >/dev/null; then packages+=(curl); fi
    if ! command -v openssl >/dev/null; then packages+=(openssl); fi
  fi
  # The panel checks occupied ports and devices report live listeners and processes.
  if ! command -v ss >/dev/null; then packages+=("$iproute"); fi
  if [[ $mode != panel ]] && ! command -v ps >/dev/null; then packages+=("$procps"); fi
  if (( ${#packages[@]} )); then
    [[ -n $manager ]] || fail "请先安装依赖：${packages[*]}"
    echo "将使用 $manager 安装缺少的依赖  ${packages[*]}"
  fi
}
install_dependencies() {
  if (( ${#packages[@]} )); then
    case $manager in
      apt-get)
        apt-get -qq update
        DEBIAN_FRONTEND=noninteractive apt-get -y --no-install-recommends install "${packages[@]}" ;;
      dnf) dnf -y install "${packages[@]}" ;;
      zypper) zypper --non-interactive install --no-recommends "${packages[@]}" ;;
      pacman) pacman -S --needed --noconfirm "${packages[@]}" ;;
    esac
  fi
  require_tools ss
  if [[ $mode != panel ]]; then require_tools ps; fi
  if [[ $mode != device ]]; then require_tools curl openssl; fi
}
