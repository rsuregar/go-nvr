#!/usr/bin/env bash
# Memasang atau memperbarui server NETRA di server ber-CloudPanel. Tidak menyentuh nginx,
# sertifikat, atau situs lain: itu diurus CloudPanel. Aman dijalankan berulang.
# Buat dulu situs "Reverse Proxy" di CloudPanel, mis. ke http://127.0.0.1:18080.
#
#   sudo bash pasang.sh [email-pemilik] [nama]
#
# Dengan email: mencetak link sekali pakai untuk membuat kata sandi akun Super Admin itu.
set -euo pipefail
pkg=$(cd "$(dirname "$0")" && pwd)
AKAR=${AKAR:-} # hanya untuk uji: folder pengganti "/"
domain=${NETRA_DOMAIN:-netra.alakhyar.sch.id}
email=${1:-}
name=${2:-Pemilik}
stop() { echo "$*" >&2; exit 1; }
[ -n "$AKAR" ] || [ "$(id -u)" = 0 ] || stop "jalankan dengan sudo"

# Port diambil dari situs CloudPanel, jadi tidak ada angka yang harus disamakan dengan tangan.
vhost=$AKAR/etc/nginx/sites-enabled/$domain.conf
[ -f "$vhost" ] || stop "situs $domain belum ada: buat dulu situs Reverse Proxy di CloudPanel"
port=$(grep -oE 'proxy_pass[[:space:]]+http://(127\.0\.0\.1|localhost):[0-9]+' "$vhost" | grep -oE '[0-9]+$' | sort -u || true)
[[ $port =~ ^[0-9]+$ ]] || stop "Reverse Proxy Url situs $domain harus http://127.0.0.1:PORT (ubah di CloudPanel)"
listener=$(ss -Hltnp "sport = :$port")
if [ -n "$listener" ] && [[ $listener != *netra-server* ]]; then
  stop "port $port sudah dipakai program lain; ganti Reverse Proxy Url di CloudPanel, mis. http://127.0.0.1:18080"
fi

id netra >/dev/null 2>&1 || useradd --system --user-group --home-dir /var/lib/netra --shell /usr/sbin/nologin netra
mkdir -p "$AKAR/opt/netra" "$AKAR/etc/netra" "$AKAR/var/lib/netra/tmp" "$AKAR/etc/systemd/system" "$AKAR/usr/local/bin"
install -m 755 "$pkg/netra-server" "$AKAR/opt/netra/netra-server.baru"
mv "$AKAR/opt/netra/netra-server.baru" "$AKAR/opt/netra/netra-server" # server lama boleh sedang jalan
rm -rf "$AKAR/opt/netra/web"
cp -R "$pkg/web" "$AKAR/opt/netra/web"
chmod -R a+rX "$AKAR/opt/netra"
chown -R netra: "$AKAR/var/lib/netra"
chmod 700 "$AKAR/var/lib/netra"

env=$AKAR/etc/netra/server.env
db() { MYSQL_PWD=$1 mysql --no-defaults -h 127.0.0.1 -u netra "${@:2}" netra; }
set_line() { (umask 077 && sed "s|^$1=.*|$1=$2|" "$env" >"$env.baru") && mv "$env.baru" "$env"; }
if [ ! -f "$env" ]; then
  # Sandi sementara harus lewat argumen clpctl (terlihat sebentar di daftar proses), lalu langsung diganti.
  temp=Aa1_$(openssl rand -hex 20)
  final=Aa1_$(openssl rand -hex 20)
  clpctl db:add --domainName="$domain" --databaseName=netra --databaseUserName=netra --databaseUserPassword="$temp"
  (umask 077 && cat >"$env") <<ENV
# Pengaturan server NETRA. Sesudah diubah: sudo systemctl restart netra
DB_DSN='netra:$temp@tcp(127.0.0.1:3306)/netra'
LISTEN_ADDR=127.0.0.1:$port
PUBLIC_URL=https://$domain
WEB_DIR=/opt/netra/web
TMPDIR=/var/lib/netra/tmp
RETENTION_DAYS=30
# Google Drive belum disambungkan: rekaman tidak disimpan. Sesudah disambungkan, hapus baris DRIVE_OFF.
DRIVE_OFF=1
DRIVE_CLIENT_FILE=/var/lib/netra/client_secret.json
DRIVE_TOKEN_FILE=/var/lib/netra/token.json
DRIVE_ROOT_NAME=NETRA
ENV
  printf "SET PASSWORD = '%s';\n" "$final" | db "$temp"
  set_line DB_DSN "'netra:$final@tcp(127.0.0.1:3306)/netra'"
fi
set_line LISTEN_ADDR "127.0.0.1:$port"
password=$(sed -n "s/^DB_DSN='netra:\(.*\)@tcp.*/\1/p" "$env")
if [ -z "$(db "$password" -N -e 'SHOW TABLES')" ]; then
  db "$password" <"$pkg/schema.sql"
fi

cat >"$AKAR/etc/systemd/system/netra.service" <<'UNIT'
[Unit]
Description=Server NETRA
After=network-online.target mysql.service
Wants=network-online.target

[Service]
User=netra
EnvironmentFile=/etc/netra/server.env
WorkingDirectory=/var/lib/netra
ExecStart=/opt/netra/netra-server serve
Restart=always
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
ReadWritePaths=/var/lib/netra

[Install]
WantedBy=multi-user.target
UNIT

# Perintah "sudo netra ..." menjalankan netra-server dengan pengaturan dan akun layanan.
cat >"$AKAR/usr/local/bin/netra" <<'CLI'
#!/bin/sh
set -a
. /etc/netra/server.env
set +a
cd /var/lib/netra && exec runuser -u netra -- /opt/netra/netra-server "$@"
CLI
chmod 755 "$AKAR/usr/local/bin/netra"

systemctl daemon-reload
systemctl enable netra
systemctl restart netra
curl -fsS --retry 10 --retry-delay 1 --retry-connrefused "http://127.0.0.1:$port/healthz" >/dev/null ||
  stop "server tidak menyala; lihat: journalctl -u netra -n 30"
echo "Server NETRA menyala di 127.0.0.1:$port (https://$domain)."

if [ -n "$email" ]; then
  (
    set -a
    . "$env"
    set +a
    cd "$AKAR/var/lib/netra"
    runuser -u netra -- "$AKAR/opt/netra/netra-server" invite --name "$name" --email "$email"
  )
fi
