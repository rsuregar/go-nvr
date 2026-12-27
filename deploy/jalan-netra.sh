#!/usr/bin/env bash
# Dipanggil cron tiap menit dan saat server menyala ulang: menjalankan server NETRA bila belum jalan.
# Tinggal di ~/netra bersama programnya. Diam saja selama sandi-db.txt masih kosong.
set -euo pipefail
cd "$(dirname "$0")"
umask 077
exec 9>kunci
flock -n 9 || exit 0 # sudah jalan: kuncinya dipegang server
pass=$(tr -d '\r\n' <sandi-db.txt 2>/dev/null || true)
[ -n "$pass" ] || exit 0

exec >>server.log 2>&1
set -a
. ./server.env
set +a
user=${DB_USER:-netra}
base=${DB_NAME:-netra}
export DB_DSN="$user:$pass@tcp(127.0.0.1:3306)/$base"
db() { MYSQL_PWD=$pass mysql --no-defaults -h 127.0.0.1 -u "$user" "$@" "$base"; }
tables=$(db -N -e 'SHOW TABLES')
[ -n "$tables" ] || db <schema.sql
# Link "buat kata sandi" pemilik dibuat sekali. Hapus link-sandi.txt untuk meminta yang baru.
if [ ! -f link-sandi.txt ] && [ -s pemilik.txt ]; then
  ./netra-server invite --name Pemilik --email "$(cat pemilik.txt)" >link-sandi.baru
  mv link-sandi.baru link-sandi.txt
fi
exec ./netra-server serve
