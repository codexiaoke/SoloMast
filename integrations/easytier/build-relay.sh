#!/bin/sh
# Build from a clean, pinned source archive so the operator's checkout is untouched.
set -eu
src=${1:?path to the EasyTier repository}
out=${2:?absolute path to a new output directory}
case "$out" in /*) ;; *) exit 2 ;; esac
case "${3:-release}" in
  release) profile=release; target=release ;;
  debug) profile=dev; target=debug ;;
  *) exit 2 ;;
esac
here=$(CDPATH='' cd "$(dirname "$0")" && pwd)
revision=2d5d1c9ee8538dbed4e3111f4f19e73a279a7d3c
mkdir "$out"
git -C "$src" archive --format=tar "$revision" > "$out/source.tar"
tar -xf "$out/source.tar" -C "$out"
rm "$out/source.tar"
cd "$out"
patch -p1 --fuzz=0 < "$here/meter.patch"
cp "$here/relay_budget.rs" easytier-core/src/
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$out/target}"
# Upstream's Linux defaults require mold. Use the host linker unless explicitly overridden.
export RUSTFLAGS="${RUSTFLAGS:--C debuginfo=0}"
cargo build --profile "$profile" --locked -p easytier --bin easytier-core --no-default-features \
  --features management,smoltcp,ring-crypto,linux-netlink
"$CARGO_TARGET_DIR/$target/easytier-core" --solomast-meter-version
