#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
name=solomast-linux-amd64
mkdir -p dist
stage=$(mktemp -d "$PWD/dist/.build-XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
mkdir "$stage/$name"
pnpm build:web
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
go build -trimpath -buildvcs=false -tags embed_web -ldflags='-s -w' -o "$stage/$name/panel" ./cmd/panel
go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$stage/$name/solomast" ./cmd/solomast
for binary in device helper; do
  go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$stage/$name/$binary" "./cmd/$binary"
done
cp deploy/debian/{install.sh,host.sh,web.sh,smoke.sh,*.service,*.socket,*.timer} "$stage/$name/"
cd "$stage/$name"
# The wizard runs the read-only certificate lookup as the panel user, even
# when the build machine uses a private umask. The outer staging tree stays private.
chmod 0755 . panel
checksum() {
  if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi
}
checksum panel solomast device helper *.service *.socket *.timer *.sh > SHA256SUMS
# Exclude macOS metadata so the tarball contains only the release manifest and its files.
cd "$stage"
COPYFILE_DISABLE=1 tar --format=ustar -czf "$name.tar.gz" "$name"
mv "$name.tar.gz" ../
cd ..
checksum "$name.tar.gz"
base=${SOLOMAST_RELEASE_BASE:-}
[[ -z $base || $base =~ ^https://[a-zA-Z0-9./:_-]+$ ]] || exit 1
digest=$(checksum "$name.tar.gz" | awk '{print $1}')
sed -e "s|@DIGEST@|$digest|" -e "s|@RELEASE_BASE@|${base%/}|" ../deploy/debian/quick_start.sh >quick_start.sh
if [[ -n $base ]]; then echo "bash -c \"\$(curl -fsSL ${base%/}/quick_start.sh)\"";fi
