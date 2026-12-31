#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
arches=${SOLOMAST_ARCHES:-amd64 arm64}
base=${SOLOMAST_RELEASE_BASE:-}
[[ -z $base || $base =~ ^https://[a-zA-Z0-9./:_-]+$ ]] || exit 1
[[ $arches =~ ^(amd64|arm64)(\ (amd64|arm64))?$ ]] || exit 1
mkdir -p dist
stage=$(mktemp -d "$PWD/dist/.build-XXXXXXXX")
trap 'rm -rf -- "$stage"' EXIT
checksum() {
  if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi
}
# Pin the upstream source, including its license, independently of the build cache.
pg_version=17.12
pg_digest=9cf136a703d8ee2f83465c43be4e9e8e7930c82b0bfba13be7e2537be769ac55
archive="dist/postgresql-$pg_version.tar.bz2"
mkdir "$stage/src"
if [[ -f $archive ]] && [[ $(checksum "$archive" | awk '{print $1}') == "$pg_digest" ]]; then
  cp "$archive" "$stage/src/postgresql.tar.bz2"
else
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 12 --max-time 300 \
    "https://ftp.postgresql.org/pub/source/v$pg_version/postgresql-$pg_version.tar.bz2" -o "$stage/src/postgresql.tar.bz2"
fi
(cd "$stage/src"; echo "$pg_digest  postgresql.tar.bz2" | checksum -c -)
cp "$stage/src/postgresql.tar.bz2" "$archive"
pnpm build:web
amd64= arm64=
for arch in $arches; do
  name=solomast-linux-$arch
  dir=$stage/$name
  mkdir "$dir"
  export CGO_ENABLED=0 GOOS=linux GOARCH=$arch
  go build -trimpath -buildvcs=false -tags embed_web -ldflags='-s -w' -o "$dir/panel" ./cmd/panel
  for binary in solomast device helper mesh-relay; do
    go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$dir/$binary" "./cmd/$binary"
  done
  docker buildx build --platform "linux/$arch" -f deploy/linux/postgres.Dockerfile \
    --output "type=local,dest=$dir" "$stage/src"
  cp deploy/linux/{install.sh,host.sh,web.sh,platform.sh,database.sh,smoke.sh,*.service,*.socket,*.timer} "$dir/"
  (
    cd "$dir"
    # The certificate lookup runs as the panel account even with a private builder umask.
    chmod 0755 . panel
    echo "$arch" > architecture
    checksum architecture panel solomast device helper mesh-relay postgres.tar *.service *.socket *.timer *.sh > SHA256SUMS
    cd ..
    COPYFILE_DISABLE=1 tar --format=ustar -czf "$name.tar.gz" "$name"
  )
  digest=$(checksum "$stage/$name.tar.gz" | awk '{print $1}')
  printf -v "$arch" '%s' "$digest"
  echo "$digest  $name.tar.gz"
done
sed -e "s|@AMD64@|$amd64|" -e "s|@ARM64@|$arm64|" -e "s|@RELEASE_BASE@|${base%/}|" \
  deploy/linux/quick_start.sh > "$stage/quick_start.sh"
mv "$stage/"*.tar.gz "$stage/quick_start.sh" dist/
if [[ -n $base ]]; then echo "bash -c \"\$(curl -fsSL ${base%/}/quick_start.sh)\"";fi
