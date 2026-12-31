#!/usr/bin/env bash
# Simulate a minimal host without a package index or diffutils.
set -euo pipefail
cd "$(dirname "$0")/.."
source ./platform.sh
source ./database.sh
fail() { echo "$*" >&2; exit 1; }
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
config=$tmp/config
unit=$tmp/panel.service
mkdir "$tmp/bin" "$config"
for tool in curl openssl ss ps pacman; do ln -s /bin/sh "$tmp/bin/$tool"; done
(
  PATH=$tmp/bin
  for mode in device panel both; do
    plan_dependencies
    (( ${#packages[@]} == 0 ))
  done
)
echo "PASS no package installation on fresh minimal hosts"
if ! command -v sha256sum >/dev/null; then
  sha256sum() { shasum -a 256 "$@"; }
fi
printf 'original\n' > "$tmp/manifest"
same_content "$tmp/manifest" <(printf 'original\n')
if same_content "$tmp/manifest" <(printf 'modified\n'); then exit 1; fi
if same_content "$tmp/missing" "$tmp/missing" 2>/dev/null; then exit 1; fi
touch "$config/installed"
(
  PATH=$tmp/bin
  mode=panel
  plan_dependencies >/dev/null
  [[ ${packages[*]} == diffutils ]]
)
echo "PASS manifest and legacy storage checks without cmp"
(
  cd "$tmp"
  mkdir -p pg/bin
  printf '#!/bin/sh\necho "postgres (PostgreSQL) 17.12"\n' > pg/bin/postgres
  chmod +x pg/bin/postgres
  COPYFILE_DISABLE=1 tar --format=ustar -cf postgres.tar -C pg .
  bin=$PWD/bin
  command() {
    if [[ $* == "-v tar" ]]; then return 1; fi
    builtin command "$@"
  }
  stage_postgres
  [[ -x $pg_stage/bin/postgres ]]
)
echo "PASS bundled PostgreSQL extraction without tar"
# A container may deliver credentials and still prevent the helper from proving the peer's identity.
systemd-run() { printf 'CapEff:\t%s\n' "$mock_caps"; }
mock_caps=00000000a92425fb
mode=device
allow_root=1
if (check_credentials) >/dev/null 2>&1; then echo "accepted unusable root access"; exit 1; fi
allow_root=0
check_credentials
allow_root=1
mock_caps=00000000a92c25fb
check_credentials
echo "PASS administrator peer verification preflight"
