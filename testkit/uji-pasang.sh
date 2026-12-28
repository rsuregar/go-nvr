#!/usr/bin/env bash
# Menjalankan skrip pasang ke folder sementara (AKAR) dengan perintah sistem tiruan.
# Yang diuji: keputusan dan berkas yang ditulis. Yang TIDAK diuji: apt, systemd, dan Linux asli.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/cctv-pasang.XXXXXX")
trap 'rm -rf "$work"' EXIT
fail() { echo "GAGAL: $*" >&2; exit 1; }
mode() { stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1"; }

# Paket pasang tiruan, susunannya sama dengan hasil deploy/bangun.sh.
pkg=$work/paket
mkdir -p "$pkg/bin" "$pkg/database"
cp -R "$repo/deploy" "$pkg/deploy"
cp -R "$repo/web-dashboard/public" "$pkg/web"
cp "$repo/database/schema.sql" "$pkg/database/"
for b in cctv-server-amd64 cctv-agent-amd64 cctv-agent-arm64; do echo "$b" >"$pkg/bin/$b"; done

stubs=$work/tiruan
mkdir -p "$stubs" "$work/mtx"
printf 'mediamtx tiruan\n' >"$work/mtx/mediamtx"
chmod +x "$work/mtx/mediamtx"
stub() { printf '#!/usr/bin/env bash\n%s\n' "$2" >"$stubs/$1" && chmod +x "$stubs/$1"; }
for c in apt-get systemctl useradd chown; do stub $c "echo \"$c \$*\" >>\"$work/catatan\""; done
stub id 'exit 1'
stub uname 'echo "${PALSU_ARCH:-x86_64}"'
stub ip 'echo "${PALSU_WG-    inet 10.10.0.1/24 scope global wg0}"'
stub ffmpeg 'echo "ffmpeg version ${PALSU_FFMPEG:-6.1.1} Copyright"'
stub findmnt 'case "$*" in *FSTYPE*) echo "${PALSU_FS:-ext4}" ;; *) echo "${PALSU_MOUNT:-/mnt/storage}" ;; esac'
# -e: perintah ada di argumen; tanpa -e: skema lewat stdin.
stub mariadb "echo mariadb \\$* >>\"$work/catatan\"; case \"\$*\" in *'SHOW TABLES'*) cat \"$work/tabel\" 2>/dev/null || true ;; *' -e '* | '-e '*) echo \"\$*\" >>\"$work/sql\" ;; *) cat >>\"$work/sql\" ;; esac"
stub curl "out=
url=
while [ \$# -gt 0 ]; do case \$1 in -o) out=\$2; shift ;; http*) url=\$1 ;; esac; shift; done
echo \"curl \$url\" >>\"$work/catatan\"
case \$url in
*checksums.sha256) (cd \"$work\" && shasum -b -a 256 mediamtx_*_linux_amd64.tar.gz | sed \"s/^\${PALSU_SUM:-}/000000/\") >\"\$out\" ;;
*) tar -czf \"$work/\${url##*/}\" -C \"$work/mtx\" mediamtx && cp \"$work/\${url##*/}\" \"\$out\" ;;
esac"
export PATH="$stubs:$PATH"

vps() { AKAR=$work/vps "$pkg/deploy/pasang-vps.sh" "$@" >"$work/keluaran" 2>&1; }
stb() { AKAR=$work/stb "$pkg/deploy/pasang-stb.sh" "$@" >"$work/keluaran" 2>&1; }
says() { grep -q -- "$1" "$work/keluaran" || { cat "$work/keluaran"; fail "keluaran tidak menyebut: $1"; }; }
has() { grep -q -- "$2" "$1" || { cat "$1"; fail "$1 tidak berisi: $2"; }; }

# --- VPS
! vps || fail "tanpa domain harus ditolak"
says "pakai:"
! PALSU_WG= vps cctv.contoh.sch.id || fail "tanpa WireGuard harus ditolak"
says "wg0"
! PALSU_SUM=[0-9a-f]\\{6\\} vps cctv.contoh.sch.id || fail "MediaMTX dengan checksum salah harus ditolak"
[ ! -e "$work/vps/opt/cctv/mediamtx" ] || fail "MediaMTX salah ikut terpasang"

# Root dengan umask ketat tidak boleh membuat program tidak terbaca akun layanan.
(umask 077 && vps cctv.contoh.sch.id) || { cat "$work/keluaran"; fail "pasang VPS"; }
[ "$(mode "$work/vps/opt/cctv")" = 755 ] || fail "/opt/cctv harus terbaca: $(mode "$work/vps/opt/cctv")"
has "$work/catatan" 'useradd --system --user-group'
[ "$(grep -n -m1 'enable --now mariadb' "$work/catatan" | cut -d: -f1)" -lt "$(grep -n -m1 '^mariadb ' "$work/catatan" | cut -d: -f1)" ] ||
  fail "MariaDB harus menyala sebelum dipakai"
for f in opt/cctv/cctv-server opt/cctv/mediamtx opt/cctv/web/index.html etc/cctv/mediamtx.yml etc/caddy/Caddyfile \
  etc/systemd/system/cctv-server.service etc/systemd/system/mediamtx.service usr/local/bin/cctv; do
  [ -e "$work/vps/$f" ] || fail "tidak terpasang: $f"
done
env=$work/vps/etc/cctv/server.env
[ "$(mode "$env")" = 600 ] || fail "server.env harus 600: $(mode "$env")"
for key in $(sed -n 's/^\([A-Z_]*\)=.*/\1/p' "$env"); do
  [ "$key" = TMPDIR ] || grep -q "\"$key\"" "$repo/vps-backend/internal/config/config.go" || fail "server.env: $key tidak dikenal server"
done
has "$work/vps/etc/cctv/mediamtx.env" 'MTX_WEBRTCADDITIONALHOSTS=cctv.contoh.sch.id'
has "$work/vps/etc/systemd/system/caddy.service.d/cctv.conf" 'CCTV_SITE=cctv.contoh.sch.id'
has "$work/sql" 'CREATE TABLE IF NOT EXISTS workspaces'
has "$work/sql" 'IDENTIFIED VIA unix_socket'
says "token.json" # server belum dinyalakan: izin Drive belum ada
! grep -q 'restart.*cctv-server' "$work/catatan" || fail "server dinyalakan tanpa token.json"

# Dijalankan lagi (memperbarui): pengaturan dan data tidak disentuh, server dinyalakan.
echo 'TELEGRAM_CHAT_ID=123' >>"$env"
echo users >"$work/tabel"
: >"$work/sql"
touch "$work/vps/var/lib/cctv/token.json" "$work/vps/var/lib/cctv/client_secret.json"
vps cctv.contoh.sch.id || { cat "$work/keluaran"; fail "pasang VPS ulang"; }
has "$env" 'TELEGRAM_CHAT_ID=123'
! grep -q 'CREATE TABLE' "$work/sql" || fail "skema dimuat lagi ke database berisi"
has "$work/catatan" 'restart.*cctv-server'

# --- STB
data=$work/stb/mnt/storage/cctv
input() { printf '%s\n' https://cctv.contoh.sch.id KUNCI-uji_123; }
! input | stb || fail "tanpa folder data harus ditolak"
! input | PALSU_MOUNT=/ stb /mnt/storage/cctv || fail "folder di disk sistem harus ditolak"
says "HDD"
! input | PALSU_FS=tmpfs stb /mnt/storage/cctv || fail "folder di memori harus ditolak"
! input | PALSU_FFMPEG=4.4.2 stb /mnt/storage/cctv || fail "FFmpeg lama harus ditolak"
says "FFmpeg 5"
! printf '%s\n' http://cctv.contoh.sch.id KUNCI | stb /mnt/storage/cctv || fail "server tanpa https harus ditolak"

(umask 077 && input | PALSU_ARCH=aarch64 stb /mnt/storage/cctv) || { cat "$work/keluaran"; fail "pasang STB"; }
for d in "$work/stb/mnt" "$work/stb/mnt/storage" "$work/stb/opt/cctv"; do
  [ "$(mode "$d")" = 755 ] || fail "$d harus bisa dilewati akun agen: $(mode "$d")"
done
[ "$(cat "$work/stb/opt/cctv/cctv-agent")" = cctv-agent-arm64 ] || fail "biner STB salah arsitektur"
cfg=$work/stb/etc/cctv-agent/config.json
[ "$(mode "$cfg")" = 600 ] || fail "config.json harus 600: $(mode "$cfg")"
[ -d "$data" ] || fail "folder data tidak dibuat"
has "$work/stb/etc/systemd/system/cctv-agent.service" 'RequiresMountsFor=/mnt/storage/cctv'
has "$work/stb/etc/systemd/system/cctv-agent.service" 'ReadWritePaths=/mnt/storage/cctv'
! grep -q KUNCI-uji_123 "$work/keluaran" || fail "kunci STB tercetak di layar"

stb /mnt/storage/cctv </dev/null || { cat "$work/keluaran"; fail "pasang STB ulang tanpa tanya"; }
has "$cfg" 'KUNCI-uji_123'

# Berkas pengaturan yang ditulis skrip benar-benar diterima agen.
(cd "$repo/edge-stb-agent" && go build -o "$work/agen" ./cmd/cctv-agent)
# Hanya server diganti (ke port mati di mesin ini) dan folder data dipindah ke folder tes.
sed -e "s#\"/mnt/storage/cctv\"#\"$data\"#" -e "s#https://cctv.contoh.sch.id#http://127.0.0.1:1#" "$cfg" >"$work/config.json"
chmod 600 "$work/config.json"
"$work/agen" -config "$work/config.json" >"$work/agen.log" 2>&1 &
agen=$!
for _ in $(seq 1 50); do grep -q 'agen jalan' "$work/agen.log" && break; sleep 0.2; done
kill "$agen" 2>/dev/null || true
wait "$agen" 2>/dev/null || true
has "$work/agen.log" 'agen jalan'

echo "UJI PASANG LULUS"
