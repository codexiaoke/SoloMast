#!/usr/bin/env bash
# Exercise dependency discovery and database selection without invoking a package manager.
set -euo pipefail
cd "$(dirname "$0")/.."
source ./platform.sh
source ./database.sh
fail() { exit 1; }
check_platform x86_64 249 amd64
check_platform aarch64 257 arm64
for args in 'x86_64 248 amd64' 'x86_64 255 arm64' 'riscv64 257 amd64' 'aarch64 unknown arm64'; do
  if (check_platform $args); then echo "unexpected platform: $args"; exit 1; fi
done
runuser() { :; }
getconf() { echo "$test_libc"; }
test_libc="glibc 2.31"
check_panel_libc
for test_libc in "glibc 2.30" "musl 1.2" "unknown"; do
  if (check_panel_libc); then exit 1; fi
done
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
config=$tmp
unit=$tmp/panel.service
for backend in apt-get dnf zypper pacman; do
  (
    mkdir "$tmp/$backend"
    ln -s /bin/sh "$tmp/$backend/$backend"
    PATH=$tmp/$backend
    ip=iproute2
    ps=procps
    if [[ $backend == dnf ]]; then ip=iproute; fi
    if [[ $backend == dnf || $backend == pacman ]]; then ps=procps-ng; fi
    for mode in panel device both; do
      plan_dependencies >/dev/null
      [[ $manager == "$backend" ]]
      case $mode in
        panel) [[ ${packages[*]} == "curl openssl $ip" ]] ;;
        device) [[ ${packages[*]} == "$ip $ps" ]] ;;
        both) [[ ${packages[*]} == "curl openssl $ip $ps" ]] ;;
      esac
    done
  )
done
echo "PASS systemd, architecture, glibc and role-specific package discovery"
database_defaults
[[ $pg_unit == solomast-postgres.service && $pg_user == solomast-pg ]]
[[ $panel_database == *"host=/run/solomast-postgres "* ]]
touch "$config/installed"
database_defaults
[[ $pg_user == postgres && $data == /var/lib/postgresql/17/solomast ]]
panel_unit solomast-panel.service > "$tmp/legacy.service"
grep -Fxq 'After=postgresql@17-solomast.service' "$tmp/legacy.service"
grep -Fxq 'Environment=SOLOMAST_MASTER_KEY_FILE=%d/master.key' "$tmp/legacy.service"
grep -Fxq "Environment=\"SOLOMAST_DATABASE_URL=$panel_database\"" "$tmp/legacy.service"
touch "$config/bundled-postgres"
database_defaults
[[ $pg_user == solomast-pg ]]
panel_unit solomast-panel.service | cmp -s - solomast-panel.service
# systemd 249 drops Environment lines using the later credential directory specifier.
if grep -F '%d/' ./*.service ./host.sh ./web.sh; then exit 1; fi
echo "PASS native and legacy PostgreSQL paths, certificate dependencies and credentials"
