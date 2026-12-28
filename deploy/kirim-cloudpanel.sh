#!/usr/bin/env bash
# Dijalankan di Mac: memasang atau memperbarui server NETRA di akun situs CloudPanel. Tanpa sudo:
# program dan database-nya sendiri tinggal di ~/netra dan dinyalakan crontab akun itu.
# nginx dan sertifikat diurus CloudPanel.
#
#   deploy/kirim-cloudpanel.sh netra [port] [email-pemilik] [--live]
#
# --live : ikut memasang MediaMTX (diunduh dari GitHub, sidik jarinya diperiksa) untuk nonton
#          langsung. Cukup sekali; kiriman berikutnya membiarkannya.
#
# netra  : tujuan ssh akun situs
# port   : port "Reverse Proxy Url" di CloudPanel; wajib pada pemasangan pertama
set -euo pipefail
cd "$(dirname "$0")/.."
stop() { echo "$*" >&2; exit 1; }
mtx=v1.20.1
mtx_sha=81b143f55a5d23d4a8c028d52869c14ea4a59919900528698fcc97a747fd69c6 # mediamtx_..._linux_amd64.tar.gz
live=
args=()
for a in "$@"; do
  case $a in --live) live=1 ;; *) args+=("$a") ;; esac
done
set -- ${args[@]+"${args[@]}"}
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
cp deploy/mediamtx-netra.yml "$out/mediamtx.yml"
cp deploy/atur-live-netra.sh "$out/atur-live.sh"
if [ -n "$live" ]; then
  unduh=$(mktemp -d "${TMPDIR:-/tmp}/netra-unduh.XXXXXX")
  trap 'rm -rf "$out" "$unduh"' EXIT
  curl -fsSL -o "$unduh/mediamtx.tar.gz" \
    "https://github.com/bluenviron/mediamtx/releases/download/$mtx/mediamtx_${mtx}_linux_amd64.tar.gz"
  echo "$mtx_sha  $unduh/mediamtx.tar.gz" | shasum -a 256 -c - >/dev/null || stop "sidik jari MediaMTX tidak cocok"
  tar -C "$unduh" -xzf "$unduh/mediamtx.tar.gz" mediamtx
  cp "$unduh/mediamtx" "$out/mediamtx"
fi
# Disalin ke folder sementara dulu: program yang sedang jalan tidak bisa ditimpa, hanya diganti.
COPYFILE_DISABLE=1 tar --no-xattrs --exclude=.claude -C "$out" -cf - . | ssh "$host" 'set -e
  mkdir -p ~/netra/tmp && chmod 700 ~/netra && cd ~/netra
  rm -rf baru && mkdir baru && tar -C baru -xf -
  rm -rf web && mv -f baru/* . && rmdir baru
  chmod 755 netra-server
  [ ! -f mediamtx ] || chmod 755 mediamtx'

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
[ -z "$email" ] || printf '%s\n' "$email" >pemilik.txt
bash atur-live.sh || echo "live belum menyala (lihat pesan di atas); bagian lain tetap terpasang" >&2
# Dibaca dulu sampai habis, baru ditulis: baris cron milik orang lain tidak boleh hilang.
old=$(crontab -l 2>/dev/null | grep -v 'netra/jalan.sh' || true)
printf '%s\n' ${old:+"$old"} "* * * * * bash $HOME/netra/jalan.sh" "@reboot bash $HOME/netra/jalan.sh" | crontab -
pkill -u "$(id -un)" -f 'netra-server serve' || true # cron menyalakan versi baru dalam semenit
pkill -u "$(id -un)" -f 'mediamtx mediamtx.yml' || true
REMOTE
echo "Terpasang di ~/netra. Server menyala sendiri dalam semenit."
