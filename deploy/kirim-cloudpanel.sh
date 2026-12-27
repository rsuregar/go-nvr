#!/usr/bin/env bash
# Dijalankan di Mac: memasang atau memperbarui server NETRA di akun situs CloudPanel. Tanpa sudo:
# program tinggal di ~/netra dan dinyalakan crontab akun itu. nginx dan sertifikat diurus CloudPanel.
#
#   deploy/kirim-cloudpanel.sh netra [port] [email-pemilik]
#
# netra  : tujuan ssh akun situs
# port   : port "Reverse Proxy Url" di CloudPanel; wajib pada pemasangan pertama
set -euo pipefail
cd "$(dirname "$0")/.."
stop() { echo "$*" >&2; exit 1; }
host=${1:-}
port=${2:-}
email=${3:-}
[ -n "$host" ] || stop "pakai: deploy/kirim-cloudpanel.sh tujuan-ssh [port] [email-pemilik]"
[[ $port =~ ^[0-9]*$ ]] || stop "port harus angka"
[[ -z $email || $email =~ ^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$ ]] || stop "email tidak sah"

out=$(mktemp -d "${TMPDIR:-/tmp}/netra-kirim.XXXXXX")
trap 'rm -rf "$out"' EXIT
(cd vps-backend && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$out/netra-server" ./cmd/cctv-server)
cp -R web-dashboard/public "$out/web"
cp database/schema.sql "$out/"
cp deploy/jalan-netra.sh "$out/jalan.sh"
# Disalin ke folder sementara dulu: program yang sedang jalan tidak bisa ditimpa, hanya diganti.
COPYFILE_DISABLE=1 tar --no-xattrs -C "$out" -cf - . | ssh "$host" 'set -e
  mkdir -p ~/netra/tmp && chmod 700 ~/netra && cd ~/netra
  rm -rf baru && mkdir baru && tar -C baru -xf -
  rm -rf web && mv -f baru/web baru/netra-server baru/schema.sql baru/jalan.sh . && rm -rf baru
  chmod 755 netra-server'

ssh "$host" "bash -s -- '$port' '$email'" <<'REMOTE'
set -euo pipefail
port=$1
email=$2
cd ~/netra
umask 077
if [ ! -f server.env ]; then
  [ -n "$port" ] || { echo "pemasangan pertama: sebutkan port Reverse Proxy" >&2; exit 1; }
  cat >server.env <<ENV
# Pengaturan server NETRA. Sesudah diubah: pkill netra-server (cron menyalakannya lagi).
LISTEN_ADDR=127.0.0.1:$port
PUBLIC_URL=https://netra.alakhyar.sch.id
WEB_DIR=$HOME/netra/web
TMPDIR=$HOME/netra/tmp
RETENTION_DAYS=30
# Google Drive belum disambungkan: rekaman tidak disimpan. Sesudah disambungkan, hapus baris DRIVE_OFF.
DRIVE_OFF=1
DRIVE_CLIENT_FILE=$HOME/netra/client_secret.json
DRIVE_TOKEN_FILE=$HOME/netra/token.json
DRIVE_ROOT_NAME=NETRA
ENV
fi
if [ -n "$port" ]; then
  sed "s|^LISTEN_ADDR=.*|LISTEN_ADDR=127.0.0.1:$port|" server.env >server.env.baru
  mv server.env.baru server.env
fi
[ -f sandi-db.txt ] || : >sandi-db.txt
chmod 600 sandi-db.txt
[ -z "$email" ] || printf '%s\n' "$email" >pemilik.txt
# Dibaca dulu sampai habis, baru ditulis: baris cron milik orang lain tidak boleh hilang.
old=$(crontab -l 2>/dev/null | grep -v 'netra/jalan.sh' || true)
printf '%s\n' ${old:+"$old"} "* * * * * bash $HOME/netra/jalan.sh" "@reboot bash $HOME/netra/jalan.sh" | crontab -
pkill -u "$(id -un)" -f 'netra-server serve' || true # cron menyalakan versi baru dalam semenit
REMOTE
echo "Terpasang di ~/netra. Server menyala sendiri dalam semenit setelah sandi-db.txt berisi."
