#!/usr/bin/env bash
# Menjalankan deploy/pasang-cloudpanel.sh ke folder sementara (AKAR) dengan perintah sistem tiruan.
# Yang diuji: keputusan dan berkas yang ditulis. Yang TIDAK diuji: CloudPanel, MySQL, dan systemd asli.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/netra-pasang.XXXXXX")
trap 'rm -rf "$work"' EXIT
fail() { echo "GAGAL: $*" >&2; [ -f "$work/keluaran" ] && sed 's/^/    /' "$work/keluaran" >&2; exit 1; }
mode() { stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1"; }

# Paket pasang tiruan, susunannya sama dengan yang dikirim ke server.
pkg=$work/paket
mkdir -p "$pkg"
cp "$repo/deploy/pasang-cloudpanel.sh" "$pkg/pasang.sh"
cp -R "$repo/web-dashboard/public" "$pkg/web"
cp "$repo/database/schema.sql" "$pkg/"
echo netra-server >"$pkg/netra-server"

stubs=$work/tiruan
mkdir -p "$stubs"
stub() { printf '#!/usr/bin/env bash\n%s\n' "$2" >"$stubs/$1" && chmod +x "$stubs/$1"; }
for c in systemctl useradd chown clpctl; do stub $c "echo \"$c \$*\" >>\"$work/catatan\""; done
stub id '[ -n "${PALSU_USER:-}" ]'
stub ss 'printf "%s" "${PALSU_SS:-}"'
stub curl "echo \"curl \$*\" >>\"$work/catatan\""
stub runuser "echo \"runuser \$*\" >>\"$work/catatan\"; echo \"DB_DSN=\$DB_DSN PUBLIC_URL=\$PUBLIC_URL\" >>\"$work/lingkungan\"; echo 'https://contoh/#sandi=TOKEN'"
# Sandi lewat MYSQL_PWD; perintah lewat -e atau stdin.
stub mysql "echo \"mysql \$*\" >>\"$work/catatan\"
case \"\$*\" in *'SHOW TABLES'*) cat \"$work/tabel\" 2>/dev/null || true ;; *) cat >>\"$work/sql\"; grep -q 'CREATE TABLE' \"$work/sql\" && echo users >\"$work/tabel\" || true ;; esac"
export PATH="$stubs:$PATH"

domain=netra.alakhyar.sch.id
root=$work/akar
vhost=$root/etc/nginx/sites-enabled/$domain.conf
site() { mkdir -p "$(dirname "$vhost")"; printf 'server {\n  location / {\n    proxy_pass %s;\n  }\n}\n' "$1" >"$vhost"; }
pasang() { AKAR=$root bash "$pkg/pasang.sh" "$@" >"$work/keluaran" 2>&1; }
says() { grep -q -- "$1" "$work/keluaran" || fail "keluaran tidak menyebut: $1"; }
has() { grep -q -- "$2" "$1" || { cat "$1"; fail "$1 tidak berisi: $2"; }; }
env=$root/etc/netra/server.env

! pasang || fail "tanpa situs CloudPanel harus ditolak"
says "Reverse Proxy"
site 'http://10.0.0.5:3000'
! pasang || fail "proxy ke mesin lain harus ditolak"
site 'http://127.0.0.1:8090'
! PALSU_SS='LISTEN 0 511 127.0.0.1:8090 0.0.0.0:* users:(("node",pid=1,fd=3))' pasang || fail "port milik program lain harus ditolak"
says "8090"
[ ! -e "$env" ] && ! grep -q clpctl "$work/catatan" 2>/dev/null || fail "ditolak tetapi sudah mengubah server"
echo "ok - menolak sebelum mengubah apa pun"

site 'http://127.0.0.1:18080/'
pasang pemilik@contoh.test || fail "pasang"
[ "$(mode "$env")" = 600 ] || fail "server.env harus 600: $(mode "$env")"
has "$env" '^DRIVE_OFF=1'
has "$env" '^LISTEN_ADDR=127.0.0.1:18080$'
has "$env" "^PUBLIC_URL=https://$domain\$"
has "$work/catatan" "clpctl db:add --domainName=$domain --databaseName=netra --databaseUserName=netra"
# Sandi yang dipakai seterusnya tidak pernah ada di argumen program (terlihat di daftar proses).
temp=$(sed -n 's/.*--databaseUserPassword=//p' "$work/catatan")
final=$(sed -n "s/^DB_DSN='netra:\(.*\)@tcp.*/\1/p" "$env")
[ -n "$final" ] && [ "$final" != "$temp" ] || fail "sandi database tidak diganti"
has "$work/sql" "SET PASSWORD = '$final'"
! grep -q -- "$final" "$work/catatan" || fail "sandi database ada di argumen"
! grep -q -- "$final" "$work/keluaran" || fail "sandi database tercetak"
has "$work/sql" 'CREATE TABLE password_links'
has "$root/etc/systemd/system/netra.service" '^User=netra'
has "$work/catatan" 'useradd --system'
[ -f "$root/opt/netra/netra-server" ] && [ -f "$root/opt/netra/web/index.html" ] || fail "program atau web tidak disalin"
has "$work/catatan" 'runuser -u netra -- .*netra-server invite --name Pemilik --email pemilik@contoh.test'
has "$work/lingkungan" "PUBLIC_URL=https://$domain"
says "#sandi="
echo "ok - memasang dan mencetak link kata sandi"

# Dijalankan lagi: database dan sandinya tetap; port mengikuti CloudPanel.
: >"$work/catatan"
site 'http://localhost:18081'
PALSU_USER=ada pasang || fail "pasang ulang"
! grep -q 'clpctl\|useradd' "$work/catatan" || fail "pasang ulang membuat database atau user lagi"
[ "$(grep -c 'CREATE TABLE password_links' "$work/sql")" = 1 ] || fail "skema dimuat dua kali"
has "$env" '^LISTEN_ADDR=127.0.0.1:18081$'
has "$env" "netra:$final@"
! grep -q runuser "$work/catatan" || fail "tanpa email tidak boleh membuat link"
echo "ok - aman dijalankan ulang"
echo "UJI PASANG CLOUDPANEL LULUS"
