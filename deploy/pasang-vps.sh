#!/usr/bin/env bash
# Memasang atau memperbarui server NETRA di VPS Ubuntu/Debian. Aman dijalankan berulang:
# pengaturan, database, dan token yang sudah ada tidak disentuh.
#
#   sudo deploy/pasang-vps.sh cctv.sekolah.sch.id
#
# WireGuard (wg0 = 10.10.0.1) harus sudah menyala. Lihat docs/panduan-pasang.md.
set -euo pipefail
umask 022 # akun layanan harus bisa membaca yang dipasang, apa pun umask root
AKAR=${AKAR:-} # hanya untuk testkit/uji-pasang.sh
pkg=$(cd "$(dirname "$0")/.." && pwd)
mtx_version=v1.20.1
die() { echo "gagal: $*" >&2; exit 1; }

domain=${1:-}
[[ $domain =~ ^[a-z0-9.-]+\.[a-z]+$ ]] || die "pakai: sudo $0 cctv.domain-anda.sch.id"
[ -n "$AKAR" ] || [ "$(id -u)" = 0 ] || die "jalankan dengan sudo"
[ "$(uname -m)" = x86_64 ] || die "paket server hanya untuk VPS x86_64"
[ -f "$pkg/bin/cctv-server-amd64" ] || die "jalankan dari paket hasil deploy/bangun.sh"
ip -4 addr show dev wg0 2>/dev/null | grep -q 'inet 10\.10\.0\.1/' ||
  die "wg0 belum beralamat 10.10.0.1: pasang WireGuard dulu (docs/panduan-pasang.md)"

apt-get update -q
apt-get install -y -q mariadb-server ffmpeg caddy curl ca-certificates

tmp=$(mktemp -d "${TMPDIR:-/tmp}/cctv.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$AKAR/opt/cctv" "$AKAR/etc/cctv" "$AKAR/etc/caddy" "$AKAR/etc/systemd/system/caddy.service.d" \
  "$AKAR/var/lib/cctv/tmp" "$AKAR/usr/local/bin"

# MediaMTX tidak ada di apt. Versi dipatok dan checksum-nya dicocokkan sebelum dipasang.
if [ "$(cat "$AKAR/opt/cctv/mediamtx.versi" 2>/dev/null || true)" != "$mtx_version" ]; then
  file=mediamtx_${mtx_version}_linux_amd64.tar.gz
  url=https://github.com/bluenviron/mediamtx/releases/download/$mtx_version
  curl -fsSL -o "$tmp/$file" "$url/$file"
  curl -fsSL -o "$tmp/checksums.sha256" "$url/checksums.sha256"
  (cd "$tmp" && grep " [*]\{0,1\}$file\$" checksums.sha256 | sha256sum -c - >/dev/null) || die "checksum MediaMTX tidak cocok"
  tar -xzf "$tmp/$file" -C "$tmp" mediamtx
  install -m 755 "$tmp/mediamtx" "$AKAR/opt/cctv/mediamtx"
  echo "$mtx_version" >"$AKAR/opt/cctv/mediamtx.versi"
fi

id -u cctv >/dev/null 2>&1 || useradd --system --user-group --home-dir /var/lib/cctv --shell /usr/sbin/nologin cctv
install -m 755 "$pkg/bin/cctv-server-amd64" "$AKAR/opt/cctv/cctv-server.baru"
mv "$AKAR/opt/cctv/cctv-server.baru" "$AKAR/opt/cctv/cctv-server" # server lama boleh sedang jalan
rm -rf "$AKAR/opt/cctv/web"
cp -R "$pkg/web" "$AKAR/opt/cctv/web"
chmod -R a+rX "$AKAR/opt/cctv/web"
chown -R cctv:cctv "$AKAR/var/lib/cctv"
chmod 700 "$AKAR/var/lib/cctv"

env=$AKAR/etc/cctv/server.env
if [ ! -f "$env" ]; then
  (umask 077 && cat >"$env") <<'ENV'
# Pengaturan server NETRA. Sesudah diubah: sudo systemctl restart cctv-server
# Database memakai akun sistem "cctv" (unix_socket): tidak ada sandi yang disimpan.
DB_DSN='cctv@unix(/run/mysqld/mysqld.sock)/cctv'
WEB_DIR=/opt/cctv/web
DRIVE_CLIENT_FILE=/var/lib/cctv/client_secret.json
DRIVE_TOKEN_FILE=/var/lib/cctv/token.json
DRIVE_ROOT_NAME=NETRA
RETENTION_DAYS=30
LIVE_PUBLISH_URL=rtsp://10.10.0.1:8554
MEDIAMTX_API=http://127.0.0.1:9997
TMPDIR=/var/lib/cctv/tmp
# Peringatan Telegram (isi keduanya atau kosongkan keduanya):
# TELEGRAM_TOKEN=
# TELEGRAM_CHAT_ID=
ENV
fi

systemctl enable --now mariadb
mariadb -e "CREATE DATABASE IF NOT EXISTS cctv CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
  CREATE USER IF NOT EXISTS cctv@localhost IDENTIFIED VIA unix_socket;
  GRANT ALL PRIVILEGES ON cctv.* TO cctv@localhost;"
if [ -z "$(mariadb -N cctv -e 'SHOW TABLES')" ]; then
  mariadb cctv <"$pkg/database/schema.sql"
fi

install -m 644 "$pkg/deploy/mediamtx.yml" "$AKAR/etc/cctv/mediamtx.yml"
echo "MTX_WEBRTCADDITIONALHOSTS=$domain" >"$AKAR/etc/cctv/mediamtx.env"
[ ! -f "$AKAR/etc/caddy/Caddyfile" ] || [ -f "$AKAR/etc/caddy/Caddyfile.asal" ] ||
  cp "$AKAR/etc/caddy/Caddyfile" "$AKAR/etc/caddy/Caddyfile.asal"
install -m 644 "$pkg/deploy/Caddyfile" "$AKAR/etc/caddy/Caddyfile"
printf '[Service]\nEnvironment=CCTV_SITE=%s\n' "$domain" >"$AKAR/etc/systemd/system/caddy.service.d/cctv.conf"
install -m 644 "$pkg/deploy/systemd/cctv-server.service" "$pkg/deploy/systemd/mediamtx.service" "$AKAR/etc/systemd/system/"

# Perintah "sudo cctv ..." menjalankan cctv-server dengan pengaturan dan akun layanan.
cat >"$AKAR/usr/local/bin/cctv" <<'CLI'
#!/bin/sh
set -a
. /etc/cctv/server.env
set +a
cd /var/lib/cctv && exec runuser -u cctv -- /opt/cctv/cctv-server "$@"
CLI
chmod 755 "$AKAR/usr/local/bin/cctv"

systemctl daemon-reload
systemctl enable mediamtx cctv-server caddy
systemctl restart mediamtx caddy

if [ -f "$AKAR/var/lib/cctv/token.json" ] && [ -f "$AKAR/var/lib/cctv/client_secret.json" ]; then
  systemctl restart cctv-server
  echo "Selesai. Buka https://$domain"
else
  cat <<NEXT
Terpasang, tetapi server BELUM dinyalakan: izin Google Drive belum ada.
  1. Salin client_secret.json dan token.json ke /var/lib/cctv/ (docs/panduan-google-drive.md)
  2. sudo chown cctv:cctv /var/lib/cctv/*.json && sudo chmod 600 /var/lib/cctv/*.json
  3. sudo cctv drive-check
  4. sudo cctv create-admin --name "Nama Anda" --email anda@sekolah.sch.id
  5. sudo systemctl restart cctv-server
NEXT
fi
