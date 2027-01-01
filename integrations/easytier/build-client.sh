#!/bin/sh
# Build from a clean upstream snapshot so local changes cannot enter the client.
set -eu
src=${1:?path to a local EasyTier repository}
out=${2:?absolute path to a new build directory}
case "$out" in /*) ;; *) exit 2 ;; esac
case "${3:-build}" in
  build) profile=release; target=release ;;
  debug) profile=dev; target=debug ;;
  prepare) target= ;;
  *) exit 2 ;;
esac
here=$(CDPATH='' cd "$(dirname "$0")" && pwd)
revision=2d5d1c9ee8538dbed4e3111f4f19e73a279a7d3c
mkdir "$out"
git -C "$src" archive --format=tar "$revision" > "$out/source.tar"
tar -xf "$out/source.tar" -C "$out"
rm "$out/source.tar"
cd "$out"
git apply --no-index --whitespace=error "$here/udp-failover.patch"
git apply --no-index --whitespace=error "$here/relay-quality.patch"
cp "$here/relay_quality.rs" easytier-core/src/peers/route/
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) SOLOMAST_WINDOWS_TUN=1 ;;
  Linux) export RUSTFLAGS="${RUSTFLAGS:--C debuginfo=0}" ;;
esac
core="${CARGO_TARGET_DIR:-target}/$target/easytier-core"
if [ "${SOLOMAST_WINDOWS_TUN:-0}" = 1 ]; then
  git apply --no-index --whitespace=error "$here/windows-tun.patch"
  core="$core.exe"
fi
[ -n "$target" ] || exit 0
# EasyTier gates its TCP port-forwarding gateway behind the socks5 build feature.
cargo build --locked --profile "$profile" -p easytier --bin easytier-core --no-default-features \
  --features management,tun,ring-crypto,socks5
test "$("$core" --solomast-client-version)" = solomast-relay-quality-v2
if [ "${SOLOMAST_WINDOWS_TUN:-0}" = 1 ]; then
  "$core" --solomast-managed-tun --version
else
  "$core" --version
fi
