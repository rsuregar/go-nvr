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
# Kunci 9 milik server, kunci 8 milik database.
stub flock 'case "$*" in *9) [ -z "${PALSU_SEDANG_JALAN:-}" ] ;; *) [ -z "${PALSU_DB_JALAN:-}" ] ;; esac'
# mysqld --initialize-insecure membuat datadir; tanpa itu ia "menyala".
stub mysqld "echo \"mysqld \$*\" >>'$work/catatan'
for a; do case \$a in --datadir=*) d=\${a#--datadir=} ;; esac; done
case \"\$*\" in *--initialize-insecure*) mkdir -p \"\$d\" ;; esac"
stub mysqldump "echo \"mysqldump \$*\" >>'$work/catatan'; echo isi-cadangan"
stub mysql "echo \"mysql \$*\" >>'$work/catatan'
case \"\$*\" in *' -e '*) ;; *) cat >>'$work/sql' ;; esac"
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
[ -f "$home/netra/web/index.html" ] && [ -f "$home/netra/schema.sql" ] || fail "web atau skema tidak disalin"
has "$work/crontab" 'pekerjaan-lain'
has "$work/crontab" '^\* \* \* \* \* .*netra/jalan.sh'
has "$work/crontab" '^@reboot .*netra/jalan.sh'
echo "ok - menyalin dan memasang crontab"

: >"$work/catatan"
jalan || { cat "$home/netra/server.log"; fail "jalan"; }
sleep 1 # database dinyalakan di latar belakang
has "$work/catatan" "mysqld --no-defaults --initialize-insecure --datadir=$home/netra/db.baru"
# Database tanpa sandi: tidak boleh terbuka lewat jaringan.
has "$work/catatan" "mysqld --no-defaults --datadir=$home/netra/db --socket=$home/netra/db.sock .*--skip-networking --mysqlx=OFF"
[ "$(mode "$home/netra")" = 700 ] || fail "folder netra harus 700"
has "$work/sql" 'CREATE TABLE IF NOT EXISTS password_links'
has "$work/catatan" 'netra-server invite --name Pemilik --email pemilik@contoh.test'
has "$work/catatan" 'netra-server serve'
has "$work/lingkungan" "DB_DSN=root@unix($home/netra/db.sock)/netra"
has "$home/netra/link-sandi.txt" '#sandi=TOKEN'
[ "$(mode "$home/netra/link-sandi.txt")" = 600 ] || fail "link-sandi.txt harus 600"
[ "$(ls "$home/netra/cadangan" | wc -l)" -eq 1 ] || fail "cadangan harian tidak dibuat"
echo "ok - membuat database sendiri, membuat link, mencadangkan, lalu menyalakan server"

: >"$work/catatan"
PALSU_SEDANG_JALAN=ya PALSU_DB_JALAN=ya jalan || fail "semua sudah jalan: harus diam"
! grep -q 'mysqld\|netra-server\|mysqldump' "$work/catatan" || fail "menyalakan atau mencadangkan dua kali"
: >"$work/catatan"
PALSU_SEDANG_JALAN=ya jalan || fail "database mati saat server jalan"
sleep 1
has "$work/catatan" 'mysqld --no-defaults --datadir='
! grep -q 'netra-server' "$work/catatan" || fail "menyalakan server kedua"
jalan || fail "jalan ulang"
! grep -q 'invite\|password_links\|initialize' "$work/catatan" || fail "link, skema, atau database dibuat lagi"
# Cadangan lama dibuang: hanya tujuh yang disimpan.
for i in 1 2 3 4 5 6 7 8; do echo x >"$home/netra/cadangan/netra-2020010$i.sql.gz"; done
rm "$home/netra/cadangan/netra-$(date +%Y%m%d).sql.gz"
PALSU_SEDANG_JALAN=ya PALSU_DB_JALAN=ya jalan || fail "cadangan"
[ "$(ls "$home/netra/cadangan" | wc -l)" -eq 7 ] || fail "cadangan lama tidak dibuang"
[ ! -e "$home/netra/cadangan/netra-20200101.sql.gz" ] || fail "yang tertua harus dibuang"
echo "ok - aman dipanggil tiap menit"

# Server dinyalakan lagi sesudah diperbarui: skema dimuat ulang agar tabel baru ikut ada.
: >"$work/sql"
jalan || fail "jalan sesudah diperbarui"
has "$work/sql" 'CREATE TABLE IF NOT EXISTS camera_groups'
echo "ok - tabel baru dibuat saat server dinyalakan"

# Kirim ulang: pengaturan dan sandi tetap, crontab tidak bertambah, server lama dimatikan.
: >"$work/catatan"
kirim netra@contoh || fail "kirim ulang"
has "$env" '^LISTEN_ADDR=127.0.0.1:8888$'
[ -d "$home/netra/db" ] || fail "database hilang saat kirim ulang"
[ "$(grep -c jalan.sh "$work/crontab")" = 2 ] || fail "baris crontab bertambah"
has "$work/catatan" 'pkill'
echo "ok - kirim ulang hanya memperbarui program"
echo "UJI PASANG CLOUDPANEL LULUS"
