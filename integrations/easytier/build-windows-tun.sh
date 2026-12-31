#!/bin/sh
# Run under Git Bash on a Windows build machine with the upstream Rust toolchain.
set -eu
src=${1:?path to a local EasyTier repository}
out=${2:?absolute path to a new build directory}
case "$out" in /*) ;; *) exit 2 ;; esac
here=$(CDPATH='' cd "$(dirname "$0")" && pwd)
revision=2d5d1c9ee8538dbed4e3111f4f19e73a279a7d3c
mkdir "$out"
git -C "$src" archive --format=tar "$revision" > "$out/source.tar"
tar -xf "$out/source.tar" -C "$out"
rm "$out/source.tar"
cd "$out"
git apply --no-index --whitespace=error "$here/windows-tun.patch"
case "${3:-build}" in
  prepare) exit 0 ;;
  build) ;;
  *) exit 2 ;;
esac
cargo build --locked --release -p easytier --bin easytier-core --no-default-features \
  --features management,tun,smoltcp,ring-crypto
"${CARGO_TARGET_DIR:-target}/release/easytier-core.exe" --solomast-managed-tun --version
