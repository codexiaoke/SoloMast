#!/usr/bin/env bash
set -euo pipefail
[[ $EUID == 0 ]] || { echo '请使用 root 执行安装命令'; exit 1; }
base='@RELEASE_BASE@'
file=solomast-linux-amd64.tar.gz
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
echo "@DIGEST@  $file" | sha256sum -c -
tar -xzf "$file"
bash solomast-linux-amd64/install.sh "$@"
