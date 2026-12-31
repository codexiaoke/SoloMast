# Legacy installations keep their distribution-managed cluster, socket and unit.
database_defaults() {
  pg_unit=solomast-postgres.service
  pg_user=solomast-pg
  pg_socket=/run/solomast-postgres
  data=/var/lib/solomast-postgres
  pgbin=/opt/solomast/pgsql/bin
  if [[ -f $config/installed && ! -e $config/bundled-postgres ]]; then
    pg_unit=postgresql@17-solomast.service
    pg_user=postgres
    pg_socket=/var/run/postgresql
    data=/var/lib/postgresql/17/solomast
    pgbin=/usr/lib/postgresql/17/bin
  fi
  panel_database="host=$pg_socket port=55432 user=solomast dbname=solomast sslmode=disable"
  pg=(runuser -u "$pg_user" -- "$pgbin/psql" -X -v ON_ERROR_STOP=1 -h "$pg_socket" -p 55432 -d postgres -Atq)
}
panel_unit() {
  if [[ $pg_user == postgres ]]; then
    # Keep the original Debian unit byte-for-byte for the upgrade integrity check.
    sed -e "s|solomast-postgres\.service|$pg_unit|g" -e "s|/run/solomast-postgres|$pg_socket|g" \
      -e 's|%t/credentials/%n/|%d/|g' "$1"
  else
    cat "$1"
  fi
}
verify_cluster() {
  [[ "$("${pg[@]}" -c 'SHOW data_directory')" == "$data" ]] || fail "Unexpected database directory."
  [[ -z "$("${pg[@]}" -c 'SHOW listen_addresses')" ]] || fail "Expected a socket-only database."
  [[ "$("${pg[@]}" -c "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname='solomast'")" == solomast ]] ||
    fail "Unexpected database owner."
}
check_database_paths() {
  if getent passwd "$pg_user" >/dev/null || getent group "$pg_user" >/dev/null || systemctl cat "$pg_unit" >/dev/null 2>&1; then
    fail "Existing SoloMast database account or unit."
  fi
  for target in "$data" "$pg_socket" "/etc/systemd/system/$pg_unit" "/etc/systemd/system/$pg_unit.d"; do
    [[ ! -e $target && ! -L $target ]] || fail "Existing database path: $target."
  done
}
# Keep the data directory separate from the immutable, root-owned release files.
stage_postgres() {
  pg_stage=$(mktemp -d "$bin/.postgres-XXXXXXXX")
  if command -v tar >/dev/null; then
    tar --no-same-owner -xpf postgres.tar -C "$pg_stage"
  else
    python3 -I -m tarfile -e postgres.tar "$pg_stage"
  fi
  chmod 0755 "$pg_stage"
  "$pg_stage/bin/postgres" --version | grep -Eq '^postgres \(PostgreSQL\) 17\.[0-9]+$' ||
    fail '无法运行安装包内的 PostgreSQL 17。'
}
create_database() {
  stage_postgres
  mv "$pg_stage" "$bin/pgsql"
  useradd --system --user-group --no-create-home --home-dir /nonexistent --shell "$nologin" "$pg_user"
  install -d -m 0700 -o "$pg_user" -g solomast "$data"
  (cd / && runuser -u "$pg_user" -- "$pgbin/initdb" -D "$data" --locale=C --encoding=UTF8 \
    --locale-provider=builtin --builtin-locale=C.UTF-8 --auth-local=peer --auth-host=scram-sha-256)
  cat >> "$data/postgresql.conf" <<'CONF'
listen_addresses = ''
port = 55432
unix_socket_directories = '/run/solomast-postgres'
shared_buffers = '64MB'
max_connections = 50
CONF
  install -m 0644 "$pg_unit" /etc/systemd/system/
  systemctl daemon-reload
  systemctl enable --now "$pg_unit"
  "${pg[@]}" -c 'CREATE ROLE solomast LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE'
  "${pg[@]}" -c 'CREATE DATABASE solomast OWNER solomast'
  verify_cluster
  install -m 0600 /dev/null "$config/bundled-postgres"
}
upgrade_database() {
  [[ $(cat "$data/PG_VERSION") == 17 ]] || fail "Expected PostgreSQL 17."
  if [[ $pg_user == solomast-pg ]]; then
    same_content "/etc/systemd/system/$pg_unit" "$pg_unit" || fail "Inspect modified database unit."
  fi
  systemctl start "$pg_unit"
  verify_cluster
  [[ $pg_user == solomast-pg && $upgrade == 1 ]] || return 0
  if grep '  postgres.tar$' "$config/installed" | sha256sum --status -c -; then return 0; fi
  stage_postgres
  # A minor update needs a clean stop. Never initialize or move PGDATA during an upgrade.
  [[ ! -e $bin/pgsql.previous && ! -L $bin/pgsql.previous ]] || fail 'Inspect previous database upgrade.'
  systemctl stop solomast-panel.service "$pg_unit"
  mv "$bin/pgsql" "$bin/pgsql.previous"
  mv "$pg_stage" "$bin/pgsql"
  if ! systemctl start "$pg_unit"; then
    mv "$bin/pgsql" "$pg_stage"
    mv "$bin/pgsql.previous" "$bin/pgsql"
    systemctl start "$pg_unit" solomast-panel.service
    fail '已恢复原 PostgreSQL 程序，请查看数据库服务日志。'
  fi
  verify_cluster
  rm -rf -- "$bin/pgsql.previous"
}
