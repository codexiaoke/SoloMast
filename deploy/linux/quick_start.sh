#!/usr/bin/env bash
set -euo pipefail
[[ $EUID == 0 ]] || { echo '请使用 root 执行安装命令'; exit 1; }
for tool in tar gzip sha256sum; do
  command -v "$tool" >/dev/null || { echo "请先安装基础命令 $tool，再运行安装器。" >&2; exit 1; }
done
base='@RELEASE_BASE@'
case $(uname -m) in
  x86_64) arch=amd64; digest='@AMD64@' ;;
  aarch64|arm64) arch=arm64; digest='@ARM64@' ;;
  *) echo '安装包仅支持 x86_64 和 aarch64。' >&2; exit 1 ;;
esac
[[ -n $digest ]] || { echo "本次构建未包含 $arch，请下载对应架构的安装包和脚本。" >&2; exit 1; }
file=solomast-linux-$arch.tar.gz
temp=$(mktemp -d)
trap 'rm -rf -- "$temp"' EXIT
if [[ $base == https://* ]]; then
  curl --proto '=https' --proto-redir '=https' -fsSL --connect-timeout 12 --max-time 300 -o "$temp/$file" "$base/$file"
elif [[ -z $base && -n ${BASH_SOURCE[0]:-} ]]; then
  cp -- "$(dirname "${BASH_SOURCE[0]}")/$file" "$temp/$file"
else
  echo '请将离线包和 quick_start.sh 放在同一目录，运行 bash quick_start.sh'
  exit 1
fi
cd "$temp"
echo "$digest  $file" | sha256sum -c -
tar -xzf "$file"
bash "solomast-linux-$arch/install.sh" "$@"
