#!/usr/bin/env bash
# Menjalankan perintah dengan MariaDB sementara: testkit/testdb.sh go test ./...
set -euo pipefail
[ $# -gt 0 ] || { echo "pakai: testdb.sh <perintah...>" >&2; exit 2; }

dir=$(mktemp -d /tmp/nvrdb.XXXXXX) # path pendek: batas panjang soket 104 byte
pid=
cleanup() {
  if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf "$dir"
}
trap cleanup EXIT

mariadb-install-db --no-defaults --datadir="$dir/data" \
  --auth-root-authentication-method=normal --skip-test-db >"$dir/install.log" 2>&1 \
  || { cat "$dir/install.log" >&2; exit 1; }
mariadbd --no-defaults --datadir="$dir/data" --socket="$dir/s" --skip-networking \
  --innodb-flush-log-at-trx-commit=0 >"$dir/server.log" 2>&1 &
pid=$!

for _ in $(seq 1 100); do
  mariadb --no-defaults -uroot -S "$dir/s" -e 'select 1' >/dev/null 2>&1 && break
  kill -0 "$pid" 2>/dev/null || { cat "$dir/server.log" >&2; exit 1; }
  sleep 0.1
done

export TEST_DB_DSN="root@unix($dir/s)/" TEST_DB_SOCKET="$dir/s"
rc=0
"$@" || rc=$?
exit "$rc"
