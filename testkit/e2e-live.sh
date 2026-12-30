#!/usr/bin/env bash
# Uji live ujung ke ujung: kamera palsu -> agen -> MediaMTX -> Caddy (izin) -> penonton.
# Memakai deploy/Caddyfile dan deploy/mediamtx.yml yang sama dengan yang dipasang di VPS.
#
#   testkit/e2e-live.sh [--netra] [--keep]
#
# --netra: susunan server bersama (netra): tanpa Caddy, STB lewat terowongan HTTPS, MediaMTX
# dikunci LIVE_SECRET, memakai deploy/mediamtx-netra.yml.
#
# Emulator Android dengan --netra: CCTV_E2E_ICE_HOST=10.0.2.2, supaya gambar WebRTC sampai ke sana.
#
# Perlu: go, ffmpeg, ffprobe, mediamtx, caddy, mariadb, jq, curl, htpasswd.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
[ -n "${TEST_DB_SOCKET:-}" ] || exec "$root/testkit/testdb.sh" "$root/testkit/$(basename "$0")" "$@"
keep= netra=
for arg in "$@"; do
  case $arg in --keep) keep=1 ;; --netra) netra=1 ;; *) echo "pilihan tidak dikenal: $arg" >&2; exit 2 ;; esac
done

web=18443 api=18080 drive=18090 cam1=18554 cam2=18555 rtsp=18854 hls=18888 whep=18889 mtxapi=19997 udp=18189
base="http://127.0.0.1:$web"
[ -z "$netra" ] || base="http://127.0.0.1:$api" # server sendiri yang melayani penonton
secret=rahasia-siar-e2e-0123456789abcdef          # hanya untuk tes ini
email=admin@contoh.test password=rahasia-e2e-saja-123 # hanya untuk database sementara ini

listening() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
for port in $web $api $drive $cam1 $cam2 $rtsp $hls $whep $mtxapi; do
  ! listening "$port" || { echo "port $port sedang dipakai, hentikan dulu programnya" >&2; exit 1; }
done

work=$(mktemp -d)
pids=()
cleanup() {
  rc=$?
  trap '' INT TERM
  for p in ${pids[@]+"${pids[@]}"}; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  if [ $rc -ne 0 ]; then
    for log in server agent mediamtx caddy cam1 cam2; do
      [ -f "$work/$log.log" ] && { echo "--- $log.log"; tail -15 "$work/$log.log"; }
    done >&2
  fi
  rm -rf "$work"
  exit $rc
}
trap cleanup EXIT
trap 'exit 0' INT TERM

fail() { echo "GAGAL: $*" >&2; exit 1; }
until_ok() {
  local end=$((SECONDS + $1)) what=$2
  shift 2
  until "$@"; do
    [ $SECONDS -lt $end ] || fail "$what"
    sleep 1
  done
}

(cd "$root/vps-backend" && go build -o "$work/" ./cmd/cctv-server ./cmd/fakedrive)
(cd "$root/edge-stb-agent" && go build -o "$work/" ./cmd/cctv-agent)

sql() { mariadb --no-defaults -uroot -S "$TEST_DB_SOCKET" -N "$@"; }
sql -e 'create database cctv'
sql cctv <"$root/database/schema.sql"
hash=$(htpasswd -nbBC 12 x "$password" | cut -d: -f2)
sql cctv -e "insert into users(name,email,password_hash,is_super_admin) values('Admin Tes','$email','$hash',1)"

"$work/fakedrive" -addr "127.0.0.1:$drive" >"$work/drive.log" 2>&1 &
pids+=("$!")
until_ok 5 "Drive palsu tidak menyala" listening $drive
DB_DSN="root@unix($TEST_DB_SOCKET)/cctv" LISTEN_ADDR="127.0.0.1:$api" WEB_DIR="$root/web-dashboard/public" \
  COOKIE_SECURE=false ALLOW_LOOPBACK_RTSP=1 DRIVE_FAKE_URL="http://127.0.0.1:$drive" \
  LIVE_PUBLISH_URL="rtsp://127.0.0.1:$rtsp" MEDIAMTX_API="http://127.0.0.1:$mtxapi" \
  MEDIAMTX_HLS="${netra:+http://127.0.0.1:$hls}" MEDIAMTX_WEBRTC="${netra:+http://127.0.0.1:$whep}" \
  LIVE_TUNNEL="$netra" LIVE_SECRET="${netra:+$secret}" \
  "$work/cctv-server" serve >"$work/server.log" 2>&1 &
pids+=("$!")
until_ok 10 "server tidak menyala" listening $api

CCTV_RTSP="127.0.0.1:$rtsp" MTX_RTSPADDRESS="127.0.0.1:$rtsp" MTX_HLSADDRESS="127.0.0.1:$hls" \
  MTX_WEBRTCADDRESS="127.0.0.1:$whep" MTX_APIADDRESS="127.0.0.1:$mtxapi" MTX_WEBRTCLOCALUDPADDRESS="127.0.0.1:$udp" \
  MTX_AUTHHTTPADDRESS="http://127.0.0.1:$api/api/live/mediamtx-auth" MTX_WEBRTCADDITIONALHOSTS="${CCTV_E2E_ICE_HOST:-127.0.0.1}" \
  mediamtx "$root/deploy/mediamtx${netra:+-netra}.yml" >"$work/mediamtx.log" 2>&1 &
pids+=("$!")
if [ -z "$netra" ]; then
# CCTV_E2E_SITE=:18443 membuat alamat lain (emulator Android: 10.0.2.2) ikut dilayani.
# Tetap hanya di mesin ini: server uji memakai sandi yang tertulis di repo.
awk '{print} /^\tadmin /{print "\tdefault_bind 127.0.0.1"}' "$root/deploy/Caddyfile" >"$work/Caddyfile"
grep -q default_bind "$work/Caddyfile" || fail "default_bind tidak tersisip"
CADDY_ADMIN=off CCTV_SITE="${CCTV_E2E_SITE:-$base}" CCTV_API="127.0.0.1:$api" CCTV_HLS="127.0.0.1:$hls" CCTV_WHEP="127.0.0.1:$whep" \
  XDG_DATA_HOME="$work/caddy" XDG_CONFIG_HOME="$work/caddy" \
  caddy run --config "$work/Caddyfile" --adapter caddyfile >"$work/caddy.log" 2>&1 &
pids+=("$!")
fi
until_ok 10 "MediaMTX tidak menyala" listening $rtsp
until_ok 10 "penonton tidak dilayani" listening "${base##*:}"

login() { # login <jar> <email>
  curl -sSf --max-time 10 -c "$1" -H 'Content-Type: application/json' \
    -d "{\"email\":\"$2\",\"password\":\"$password\"}" "$base/api/auth/login" >/dev/null || fail "login $2"
}
post() { curl -sSf --max-time 10 -b "$work/admin" -X "${3:-POST}" -H 'Content-Type: application/json' -d "$2" "$base$1"; }
login "$work/admin" "$email"
building() { # building <slug> <ip>  -> "id kunci"
  post /api/workspaces "{\"slug\":\"$1\",\"name\":\"$1\",\"wireguard_ip\":\"$2\"}" | jq -r '"\(.id) \(.edge_key)"'
}
read -r ws key < <(building gedung-1 127.0.0.1)
read -r ws2 _ < <(building gedung-2 10.10.0.99)
camera() { # camera <gedung> <kode> <port>  -> id
  post "/api/workspaces/$1/cameras" "{\"code\":\"$2\",\"name\":\"$2\",\"rtsp_url\":\"rtsp://127.0.0.1:$3/ch1/main\"}" | jq .id
}
c1=$(camera "$ws" gerbang $cam1)
c2=$(camera "$ws" parkir $cam2)
c3=$(camera "$ws2" lobi $cam1)

"$root/testkit/fakecam.sh" h264 aac $cam1 >"$work/cam1.log" 2>&1 &
pids+=("$!")
"$root/testkit/fakecam.sh" h265 g711 $cam2 >"$work/cam2.log" 2>&1 &
pids+=("$!")
until_ok 20 "kamera palsu 1 tidak siap" grep -q READY "$work/cam1.log"
until_ok 20 "kamera palsu 2 tidak siap" grep -q READY "$work/cam2.log"

printf '{"server_url":"%s","edge_key":"%s","data_dir":"%s","segment_seconds":10}\n' \
  "$base" "$key" "$work/data" >"$work/agent.json"
chmod 600 "$work/agent.json"
"$work/cctv-agent" -config "$work/agent.json" >"$work/agent.log" 2>&1 &
pids+=("$!")

cookie() { awk '$6=="nvr_session"{print $7}' "$1"; }
codecs() { # codecs <jar> <jalur>
  ffprobe -v error -rw_timeout 15000000 -headers "Cookie: nvr_session=$(cookie "$1")"$'\r\n' \
    -show_entries stream=codec_name -of csv=p=0 "$base$2" 2>/dev/null | grep . | sort -u | paste -sd, - || true
}
is() { [ "$(codecs "$1" "$2")" = "$3" ]; }
status() { # status <jar|-> <jalur> [opsi curl]
  local jar=$1 path=$2
  shift 2
  [ "$jar" = - ] && jar=/dev/null
  curl -sS --path-as-is --max-time 20 -L -o /dev/null -w '%{http_code}' -b "$jar" -c "$work/discard" "$@" "$base$path"
}
expect() { # expect <kode> <jar|-> <jalur> [opsi curl]
  local want=$1 got
  shift
  got=$(status "$@") || true
  [ "$got" = "$want" ] || fail "$2: $got, mau $want"
}

a=/live/gedung-1/gerbang/index.m3u8 b=/live/gedung-1/parkir/index.m3u8
publishing() { curl -sS --max-time 5 ${netra:+-u "netra:$secret"} "http://127.0.0.1:$mtxapi/v3/paths/list" | jq '[.items[] | select(.ready)] | length'; }
quiet() { [ "$(publishing)" = 0 ]; }
sleep 8 # agen sudah mengambil config
quiet || fail "STB menyiarkan padahal tidak ada penonton"
echo "ok 0 - tanpa penonton, STB tidak menyiarkan"
until_ok 60 "siaran H.264 tidak sampai" is "$work/admin" $a h264,opus
echo "ok 1 - H.264 tampil bersuara lewat HLS"
until_ok 60 "siaran H.265 tidak sampai" is "$work/admin" $b hevc,opus
echo "ok 2 - H.265 diteruskan apa adanya, bersuara"
if [ -z "$netra" ]; then
  until_ok 60 "versi H.264 dari H.265 tidak jalan" is "$work/admin" /live/gedung-1/parkir_h264/index.m3u8 h264,opus
  echo "ok 3 - versi _h264 diolah saat diminta"
else
  # Akun lain di server yang sama hanya punya alamat lokal ini, tanpa rahasia.
  door() { curl -sS --max-time 5 -o /dev/null -w '%{http_code}' "$@"; }
  [ "$(door "http://127.0.0.1:$mtxapi/v3/paths/list")" = 401 ] || fail "API MediaMTX terbuka"
  [ "$(door -X POST "http://127.0.0.1:$mtxapi/v3/config/paths/add/x" -d '{}')" = 401 ] || fail "API MediaMTX bisa diubah"
  [ "$(door -X POST -H 'Content-Type: application/sdp' -d x "http://127.0.0.1:$whep/gedung-1/gerbang/whep")" = 401 ] || fail "WebRTC terbuka"
  [ "$(door -L -c "$work/discard" -b "$work/discard" "http://127.0.0.1:$hls/gedung-1/gerbang/index.m3u8")" = 401 ] || fail "HLS terbuka"
  ! ffprobe -v error -rtsp_transport tcp "rtsp://127.0.0.1:$rtsp/gedung-1/gerbang" >/dev/null 2>&1 || fail "RTSP terbuka"
  echo "ok 3 - tanpa rahasia, semua pintu MediaMTX tertutup"
fi

expect 401 - $a
expect 401 - /webrtc/gedung-1/gerbang/whep -H 'Content-Type: application/sdp' -d x
if [ -z "$netra" ]; then hidden=404 from=(); else hidden=401 from=(-H 'X-Forwarded-For: 8.8.8.8'); fi # nginx menambah header itu
expect $hidden - /api/live/mediamtx-auth ${from[@]+"${from[@]}"} -H 'Content-Type: application/json' -d '{"action":"read","ip":"127.0.0.1"}'
echo "ok 4 - tanpa masuk ditolak; pemeriksa siaran tidak terbuka ke luar"

post /api/users "{\"name\":\"Penonton\",\"email\":\"lihat@contoh.test\",\"password\":\"$password\"}" >/dev/null
post /api/permissions "{\"email\":\"lihat@contoh.test\",\"camera_id\":$c1}" PUT >/dev/null
login "$work/viewer" lihat@contoh.test
expect 200 "$work/viewer" $a
expect 404 "$work/viewer" $b
expect 404 "$work/viewer" /live/gedung-1/parkir_h264/index.m3u8
expect 404 "$work/viewer" /live/gedung-2/lobi/index.m3u8
for trick in /live/gedung-1/gerbang/../parkir/index.m3u8 /live/gedung-1/gerbang/%2e%2e/parkir/index.m3u8 \
  /live/gedung-1/gerbang%2f..%2fparkir/index.m3u8 //live/gedung-1/parkir/index.m3u8; do
  expect 404 "$work/viewer" "$trick"
done
[ "$c2" != "$c1" ]
echo "ok 5 - hanya kamera yang diizinkan; jalur akal-akalan ditolak"

# STB gedung-1 (127.0.0.1) mencoba menyiarkan ke gedung-2.
publish() {
  ffmpeg -nostdin -v error -re -f lavfi -i testsrc2=size=64x64:rate=5 -t 2 -c:v libx264 -preset ultrafast \
    -f rtsp -rtsp_transport tcp "rtsp://127.0.0.1:$rtsp/$1" >/dev/null 2>&1
}
! publish gedung-2/lobi || fail "STB bisa menyiarkan ke gedung lain"
! publish gedung-1/tidak-ada || fail "bisa menyiarkan ke kamera yang tidak ada"
[ -z "$netra" ] || ! publish gedung-1/gerbang || fail "bisa menyiarkan tanpa sandi siar"
echo "ok 6 - menyiarkan ke gedung lain ditolak"

curl -sSf --max-time 10 -b "$work/admin" -X DELETE \
  "$base/api/permissions?camera_id=$c1&user_id=$(sql cctv -e "select id from users where email='lihat@contoh.test'")" >/dev/null
expect 404 "$work/viewer" $a
echo "ok 7 - izin dicabut: permintaan berikutnya ditolak"
until_ok 75 "siaran tidak berhenti sesudah penonton pergi" quiet
echo "ok 8 - penonton pergi: STB berhenti menyiarkan"
! grep -q 'penonton live tidak bisa' "$work/server.log" || fail "API MediaMTX tidak bisa dipakai server"
echo "E2E LIVE LULUS dalam $SECONDS detik"

if [ -n "$keep" ]; then
  # Contoh kelompok lintas gedung untuk mencoba tampilan web, HP, dan TV.
  post /api/groups "{\"name\":\"Parkiran\",\"camera_ids\":[$c2,$c3]}" >/dev/null
  echo "buka $base  email: $email  sandi: $password  (Ctrl-C untuk berhenti)"
  wait
fi
