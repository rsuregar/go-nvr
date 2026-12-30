#!/usr/bin/env bash
# Dipanggil cron tiap menit dan saat server menyala ulang: menjalankan database dan server NETRA
# bila belum jalan. Tinggal di ~/netra bersama programnya.
set -euo pipefail
export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:${PATH:-}"
cd "$(dirname "$0")"
umask 077
exec >>server.log 2>&1
set -a
. ./server.env
set +a
mysqld=$(command -v mysqld || echo /usr/sbin/mysqld) # PATH cron tidak memuat /usr/sbin
sock=$PWD/db.sock

# Database milik akun ini sendiri, tanpa sandi: tidak mendengar di jaringan, dan soketnya ada di
# folder yang hanya bisa dibuka akun ini. Kuncinya dipegang mysqld selama hidup.
(
  exec 8>kunci-db
  flock -n 8 || exit 0
  if [ ! -d db ]; then
    rm -rf db.baru
    "$mysqld" --no-defaults --initialize-insecure --datadir="$PWD/db.baru" --log-error="$PWD/db.log"
    mv db.baru db
  fi
  rm -f "$sock" "$sock.lock" # sisa mati mendadak; kunci di atas menjamin tidak ada yang memakainya
  exec "$mysqld" --no-defaults --datadir="$PWD/db" --socket="$sock" --pid-file="$PWD/db.pid" \
    --log-error="$PWD/db.log" --skip-networking --mysqlx=OFF --skip-log-bin --performance-schema=OFF \
    --innodb-buffer-pool-size=64M
) &
db() { mysql --no-defaults -u root -S "$sock" "$@"; }
for _ in $(seq 60); do
  db -e 'select 1' >/dev/null 2>&1 && break
  sleep 1
done
db -e 'CREATE DATABASE IF NOT EXISTS netra'

# Cadangan sekali sehari, tujuh yang terakhir disimpan.
backup=cadangan/netra-$(date +%Y%m%d).sql.gz
if [ ! -f "$backup" ]; then
  mkdir -p cadangan
  mysqldump --no-defaults -u root -S "$sock" --single-transaction netra | gzip >"$backup.baru"
  mv "$backup.baru" "$backup"
  ls cadangan/*.sql.gz | sort -r | tail -n +8 | xargs -r rm --
fi

# Live: MediaMTX milik akun ini, bila sudah dipasang. Semua pintunya lokal kecuali UDP 8189.
if [ -x mediamtx ] && [ -n "${LIVE_SECRET:-}" ]; then
  (
    exec 7>kunci-media
    flock -n 7 || exit 0
    export MTX_AUTHHTTPADDRESS="http://$LISTEN_ADDR/api/live/mediamtx-auth"
    exec ./mediamtx mediamtx.yml
  ) &
fi

exec 9>kunci
flock -n 9 || exit 0 # server sudah jalan: kuncinya dipegang server
db netra <schema.sql # tiap server dinyalakan: tabel baru dari versi baru ikut dibuat
export DB_DSN="root@unix($sock)/netra"
# Link "buat kata sandi" pemilik dibuat sekali. Hapus link-sandi.txt untuk meminta yang baru.
if [ ! -f link-sandi.txt ] && [ -s pemilik.txt ]; then
  ./netra-server invite --name Pemilik --email "$(cat pemilik.txt)" >link-sandi.baru
  mv link-sandi.baru link-sandi.txt
fi
exec ./netra-server serve
