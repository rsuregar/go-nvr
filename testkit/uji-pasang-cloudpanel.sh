#!/usr/bin/env bash
# Menguji deploy/kirim-cloudpanel.sh dan deploy/jalan-netra.sh dengan "server" berupa folder
# sementara dan perintah tiruan. Yang TIDAK diuji: cron, MySQL, dan Linux asli.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
work=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/netra-pasang.XXXXXX")" && pwd)
trap 'rm -rf "$work"' EXIT
fail() { echo "GAGAL: $*" >&2; [ -f "$work/keluaran" ] && sed 's/^/    /' "$work/keluaran" >&2; exit 1; }
mode() { stat -c %a "$1" 2>/dev/null || stat -f %Lp "$1"; }
has() { grep -q -- "$2" "$1" || { cat "$1"; fail "$1 tidak berisi: $2"; }; }

stubs=$work/tiruan
home=$work/rumah
mkdir -p "$stubs" "$home"
stub() { printf '#!/usr/bin/env bash\n%s\n' "$2" >"$stubs/$1" && chmod +x "$stubs/$1"; }
# ssh: perintah dijalankan di mesin ini dengan HOME tiruan.
stub ssh "shift; HOME='$home' exec bash -c \"\$*\""
stub go 'while [ $# -gt 0 ]; do [ "$1" = -o ] && { printf "#!/usr/bin/env bash\necho \"netra-server \$*\" >>\"%s/catatan\"\necho \"PUBLIC_URL=\$PUBLIC_URL LISTEN_ADDR=\$LISTEN_ADDR DB_DSN=\$DB_DSN\" >>\"%s/lingkungan\"\n[ \"\$1\" != invite ] || echo https://contoh/#sandi=TOKEN\n" "$PALSU_CATAT" "$PALSU_CATAT" >"$2"; chmod +x "$2"; }; shift; done'
stub crontab "if [ \"\$1\" = -l ]; then cat '$work/crontab' 2>/dev/null || exit 1; else cat >'$work/crontab'; fi"
stub pkill "echo \"pkill \$*\" >>'$work/catatan'"
stub flock '[ -z "${PALSU_SEDANG_JALAN:-}" ]'
stub mysql "echo \"mysql \$*\" >>'$work/catatan'
[ \"\$MYSQL_PWD\" = 'S4ndi/@:db' ] || exit 1
case \"\$*\" in *'SHOW TABLES'*) cat '$work/tabel' 2>/dev/null || true ;; *) cat >>'$work/sql'; echo users >'$work/tabel' ;; esac"
export PATH="$stubs:$PATH" PALSU_CATAT=$work
: >"$work/catatan"

kirim() { bash "$repo/deploy/kirim-cloudpanel.sh" "$@" >"$work/keluaran" 2>&1; }
jalan() { HOME=$home bash "$home/netra/jalan.sh" >"$work/keluaran" 2>&1; }
env=$home/netra/server.env

! kirim || fail "tanpa server harus ditolak"
! kirim netra@contoh || fail "pemasangan pertama tanpa port harus ditolak"
printf '0 3 * * * pekerjaan-lain\n' >"$work/crontab"
kirim netra@contoh 8888 pemilik@contoh.test || fail "kirim"
has "$env" '^LISTEN_ADDR=127.0.0.1:8888$'
has "$env" '^DRIVE_OFF=1'
has "$env" '^PUBLIC_URL=https://netra.alakhyar.sch.id$'
[ "$(mode "$home/netra/sandi-db.txt")" = 600 ] || fail "sandi-db.txt harus 600"
[ -f "$home/netra/web/index.html" ] && [ -f "$home/netra/schema.sql" ] || fail "web atau skema tidak disalin"
has "$work/crontab" 'pekerjaan-lain'
has "$work/crontab" '^\* \* \* \* \* .*netra/jalan.sh'
has "$work/crontab" '^@reboot .*netra/jalan.sh'
echo "ok - menyalin dan memasang crontab"

# Sandi database belum diisi: diam saja.
: >"$work/catatan"
jalan || fail "tanpa sandi harus diam"
! grep -q 'mysql\|netra-server' "$work/catatan" || fail "tanpa sandi tidak boleh menjalankan apa pun"
# Sandi diisi lewat File Manager (bisa berakhiran CRLF).
printf 'S4ndi/@:db\r\n' >"$home/netra/sandi-db.txt"
jalan || { cat "$home/netra/server.log"; fail "jalan"; }
has "$work/sql" 'CREATE TABLE password_links'
has "$work/catatan" 'netra-server invite --name Pemilik --email pemilik@contoh.test'
has "$work/catatan" 'netra-server serve'
has "$work/lingkungan" 'DB_DSN=netra:S4ndi/@:db@tcp(127.0.0.1:3306)/netra'
has "$home/netra/link-sandi.txt" '#sandi=TOKEN'
[ "$(mode "$home/netra/link-sandi.txt")" = 600 ] || fail "link-sandi.txt harus 600"
! grep -q 'S4ndi' "$work/catatan" || fail "sandi database ada di argumen program"
echo "ok - memuat skema, membuat link sekali, lalu menyalakan server"

: >"$work/catatan"
PALSU_SEDANG_JALAN=ya jalan || fail "server sudah jalan: harus diam"
[ ! -s "$work/catatan" ] || fail "menyalakan server kedua"
jalan || fail "jalan ulang"
! grep -q 'invite\|password_links' "$work/catatan" || fail "link atau skema dibuat lagi"
echo "ok - aman dipanggil tiap menit"

# Kirim ulang: pengaturan dan sandi tetap, crontab tidak bertambah, server lama dimatikan.
: >"$work/catatan"
kirim netra@contoh || fail "kirim ulang"
has "$env" '^LISTEN_ADDR=127.0.0.1:8888$'
has "$home/netra/sandi-db.txt" 'S4ndi'
[ "$(grep -c jalan.sh "$work/crontab")" = 2 ] || fail "baris crontab bertambah"
has "$work/catatan" 'pkill'
echo "ok - kirim ulang hanya memperbarui program"
echo "UJI PASANG CLOUDPANEL LULUS"
