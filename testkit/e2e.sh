#!/usr/bin/env bash
# Uji ujung ke ujung: kamera palsu -> agen -> Drive -> server -> pemutaran.
#
#   testkit/e2e.sh [h264|h265] [aac|g711|none] [--keep] [--real-drive]
#
# --keep        biarkan semua menyala untuk dicoba di browser (Ctrl-C untuk berhenti)
# --real-drive  pakai Google Drive asli (DRIVE_CLIENT_FILE, DRIVE_TOKEN_FILE);
#               yang dihapus hanya folder CCTV-e2e-* buatan tes ini
#
# Perlu: go, ffmpeg, ffprobe, mediamtx, mariadb, jq, curl, htpasswd.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
[ -n "${TEST_DB_SOCKET:-}" ] || exec "$root/testkit/testdb.sh" "$root/testkit/e2e.sh" "$@"

codec=h264 audio=aac keep= real=
for arg in "$@"; do
  case $arg in
    h264 | h265) codec=$arg ;;
    aac | g711 | none) audio=$arg ;;
    --keep) keep=1 ;;
    --real-drive) real=1 ;;
    *) echo "opsi tidak dikenal: $arg" >&2; exit 2 ;;
  esac
done

web_port=18080 drive_port=18090 cam_port=18554
base="http://127.0.0.1:$web_port"
email=admin@contoh.test password=rahasia-e2e-saja-123 # hanya untuk database sementara ini
rootname=CCTV
if [ -n "$real" ]; then
  : "${DRIVE_CLIENT_FILE:?wajib untuk --real-drive}" "${DRIVE_TOKEN_FILE:?wajib untuk --real-drive}"
  rootname="CCTV-e2e-$(date +%Y%m%d-%H%M%S)"
fi

listening() { (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null; }
for port in $web_port $drive_port $cam_port; do
  ! listening $port || { echo "port $port sedang dipakai, hentikan dulu programnya" >&2; exit 1; }
done

work=$(mktemp -d)
agent= server= fake= cam=
stop() { # stop <pid>
  [ -n "$1" ] || return 0
  kill "$1" 2>/dev/null || true
  wait "$1" 2>/dev/null || true
}
cleanup() {
  rc=$?
  trap '' INT TERM
  stop "$agent"; stop "$cam"; stop "$server"
  if [ -n "$real" ] && [ -x "$work/e2ecleanup" ]; then
    "$work/e2ecleanup" -root "$rootname" || echo "hapus manual folder $rootname di Drive" >&2
  fi
  stop "$fake"
  if [ $rc -ne 0 ]; then
    for log in agent server cam; do
      [ -f "$work/$log.log" ] && { echo "--- $log.log"; tail -15 "$work/$log.log"; }
    done >&2
  fi
  rm -rf "$work"
  exit $rc
}
trap cleanup EXIT
trap 'exit 0' INT TERM

fail() { echo "GAGAL: $*" >&2; exit 1; }
# until_ok <detik> <keterangan> <perintah...>
until_ok() {
  local end=$((SECONDS + $1)) what=$2
  shift 2
  until "$@"; do
    [ $SECONDS -lt $end ] || fail "$what"
    sleep 1
  done
}

(cd "$root/vps-backend" && go build -o "$work/" ./cmd/cctv-server ./cmd/fakedrive ./cmd/e2ecleanup)
(cd "$root/edge-stb-agent" && go build -o "$work/" ./cmd/cctv-agent)

sql() { mariadb --no-defaults -uroot -S "$TEST_DB_SOCKET" -N "$@"; }
sql -e 'create database cctv'
sql cctv <"$root/database/schema.sql"
hash=$(htpasswd -nbBC 12 x "$password" | cut -d: -f2)
sql cctv -e "insert into users(name,email,password_hash,is_super_admin) values('Admin Tes','$email','$hash',1)"

export DB_DSN="root@unix($TEST_DB_SOCKET)/cctv" LISTEN_ADDR="127.0.0.1:$web_port" \
  WEB_DIR="$root/web-dashboard/public" COOKIE_SECURE=false ALLOW_LOOPBACK_RTSP=1 DRIVE_ROOT_NAME="$rootname"
if [ -z "$real" ]; then
  export DRIVE_FAKE_URL="http://127.0.0.1:$drive_port"
  "$work/fakedrive" -addr "127.0.0.1:$drive_port" >"$work/drive.log" 2>&1 &
  fake=$!
  until_ok 5 "Drive palsu tidak menyala" listening $drive_port
else
  unset DRIVE_FAKE_URL
fi

start_server() {
  "$work/cctv-server" serve >>"$work/server.log" 2>&1 &
  server=$!
  until_ok 10 "server tidak menyala" listening $web_port
}
start_server
# Gedung dan kamera dibuat lewat API yang sama dengan halaman Kelola.
get() { curl -sS --max-time 20 -b "$work/jar" "$@"; }
post() { curl -sSf --max-time 10 -b "$work/jar" -H 'Content-Type: application/json' -d "$2" "$base$1"; }
curl -sSf --max-time 10 -c "$work/jar" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$email\",\"password\":\"$password\"}" "$base/api/auth/login" >/dev/null || fail "login"
created=$(post /api/workspaces '{"slug":"gedung-1","name":"Gedung 1"}') || fail "buat gedung"
key=$(jq -r .edge_key <<<"$created")
post "/api/workspaces/$(jq -r .id <<<"$created")/cameras" \
  "{\"code\":\"gerbang\",\"name\":\"Gerbang\",\"rtsp_url\":\"rtsp://127.0.0.1:$cam_port/ch1/main\"}" >/dev/null || fail "buat kamera"

"$root/testkit/fakecam.sh" $codec $audio $cam_port >"$work/cam.log" 2>&1 &
cam=$!
until_ok 20 "kamera palsu tidak siap" grep -q READY "$work/cam.log"

printf '{"server_url":"%s","edge_key":"%s","data_dir":"%s","segment_seconds":10}\n' \
  "$base" "$key" "$work/data" >"$work/agent.json"
chmod 600 "$work/agent.json"
start_agent() {
  "$work/cctv-agent" -config "$work/agent.json" >>"$work/agent.log" 2>&1 &
  agent=$!
}
start_agent

from=$(jq -nr 'now-3600|todate') to=$(jq -nr 'now+7200|todate')
recordings() { get "$base/api/cameras/1/recordings?from=$from&to=$to"; }
# Waktu RFC3339 (boleh berpecahan) menjadi detik.
epoch='def t: .started_at | sub("\\.[0-9]+"; "") | fromdate;'
check() { recordings | jq -e "$@" >/dev/null; }
unique_starts() { check '[.[].started_at] | length == (unique | length)'; }

# 1. Rekaman muncul.
until_ok 60 "belum ada 2 rekaman dalam 60 detik" check 'length >= 2'
echo "ok 1 - dua rekaman muncul ($codec, $audio)"

# 2. Range.
id=$(recordings | jq '.[0].id')
code=$(get -o "$work/part" -w '%{http_code}' -H 'Range: bytes=0-99' "$base/api/recordings/$id/stream")
[ "$code" = 206 ] && [ "$(wc -c <"$work/part")" -eq 100 ] || fail "range: $code, $(wc -c <"$work/part") byte"
echo "ok 2 - range 206, 100 byte"

# 3. File utuh.
get -f -o "$work/full.mp4" "$base/api/recordings/$id/stream" || fail "unduh"
# Waktu gambar dipertahankan apa adanya: dibulatkan ke 1/fps, dua gambar RTSP yang berdempetan
# menjadi kembar dan muxer null mengeluh walau filenya sehat.
errors=$(ffmpeg -nostdin -v error -i "$work/full.mp4" -fps_mode passthrough -enc_time_base 1/90000 -f null - 2>&1) &&
  [ -z "$errors" ] || fail "file rusak: $errors"
echo "ok 3 - file utuh lolos ffmpeg"

# 4. Server mati 15 detik: tidak ada yang hilang, tidak ada yang dobel.
stop "$server"
down_from=$(jq -nr 'now|floor')
sleep 15
down_to=$(jq -nr 'now|floor')
start_server
until_ok 90 "rekaman selama server mati tidak muncul" \
  check --argjson a "$down_from" --argjson b "$down_to" "$epoch"' map(t) | any(. >= $a and . <= $b) and max >= $b'
check --argjson b "$down_to" "$epoch"' sort_by(t) | map(select(t <= $b)) as $r
  | [range(1; $r | length) | ($r[.] | t) - (($r[. - 1] | t) + $r[. - 1].duration_ms / 1000)] | max <= 3' ||
  fail "ada jeda di rekaman: $(recordings)"
unique_starts || fail "waktu mulai ganda"
echo "ok 4 - rekaman selama server mati muncul tanpa jeda dan tanpa dobel"

# 5. Hanya agen yang dibunuh paksa: FFmpeg lama harus dimatikan saat agen mulai lagi.
old=$(pgrep -P "$agent" ffmpeg || true)
[ -n "$old" ] || fail "tidak ada FFmpeg untuk diuji"
kill -9 "$agent"
wait "$agent" 2>/dev/null || true
agent=
kill -0 $old 2>/dev/null || fail "FFmpeg ikut mati, tidak ada yang diuji"
start_agent
gone() { ! kill -0 $old 2>/dev/null; }
until_ok 15 "FFmpeg lama masih hidup setelah agen mulai lagi" gone
echo "ok 5 - agen mati sendiri: FFmpeg yatim dimatikan"

# 6. Agen dibunuh paksa bersama FFmpeg-nya, seperti listrik mati.
newest() { find "$work/data/rec" -name '*.mp4' | sed 's|.*/||' | sort | tail -1; }
before=$(newest)
rotated() { [ "$(newest)" != "$before" ]; }
until_ok 15 "segmen baru tidak muncul" rotated
sleep 5
children=$(pgrep -P "$agent" || true)
kill -9 "$agent" $children
wait "$agent" 2>/dev/null || true
agent=
orphans=$(find "$work/data/rec" -name '*.mp4')
[ -n "$orphans" ] || fail "tidak ada sisa rekaman untuk diuji"
touch -t 202001010000 $orphans # seolah sudah lama ditinggal, agar tidak menunggu 60 detik
restarted=$(jq -nr 'now|floor')
start_agent
once() { # setiap sisa muncul tepat satu kali
  local f p
  for f in $orphans; do
    p=$(basename "$f" .mp4 | sed 's/^\(....\)\(..\)\(..\)T\(..\)\(..\)\(..\)Z$/\1-\2-\3T\4:\5:\6/')
    check --arg p "$p" 'map(select(.started_at | startswith($p))) | length == 1' || return 1
  done
}
until_ok 60 "sisa rekaman tidak muncul tepat satu kali" once
until_ok 60 "perekaman tidak lanjut" check --argjson a "$restarted" "$epoch"' any(.[]; t >= $a)'
unique_starts || fail "waktu mulai ganda"
if [ -z "$real" ]; then
  same_count() {
    [ "$(curl -sS "http://127.0.0.1:$drive_port/_files" | jq length)" = \
      "$(sql cctv -e "select count(*) from recordings where status='ready'")" ]
  }
  until_ok 30 "jumlah file di Drive beda dengan baris ready" same_count
  echo "ok 6 - agen mati paksa: sisa muncul sekali, rekam lanjut, file Drive = baris ready"
else
  echo "ok 6 - agen mati paksa: sisa muncul sekali, rekam lanjut (jumlah file Drive tidak dihitung)"
fi
# 7. Unggahan putus di tengah: disambung dari byte terakhir, tetap satu file per rekaman.
if [ -z "$real" ]; then
  resumed() { curl -sS --max-time 10 "http://127.0.0.1:$drive_port/_resumed"; }
  before_resume=$(resumed)
  curl -sSf --max-time 10 -X POST "http://127.0.0.1:$drive_port/_cut?bytes=1000" || fail "atur putus"
  resumed_more() { [ "$(resumed)" -gt "$before_resume" ]; }
  until_ok 120 "unggahan yang putus tidak disambung" resumed_more
  until_ok 30 "jumlah file di Drive beda dengan baris ready" same_count
  unique_starts || fail "waktu mulai ganda"
  echo "ok 7 - unggahan putus disambung dari tengah, file Drive = baris ready"
fi

# 8. Server mati, lalu agen dimulai ulang: tetap merekam dari config tersimpan.
stop "$server"
server=
stop "$agent"
start_agent
since=$(date -u +%Y%m%dT%H%M%SZ).mp4 restarted=$(jq -nr 'now|floor')
recording_again() { [[ "$(newest)" > "$since" ]]; }
until_ok 40 "agen tidak merekam tanpa server" recording_again
sleep 12
start_server
until_ok 120 "rekaman tanpa server tidak muncul" check --argjson a "$restarted" "$epoch"' any(.[]; t >= $a)'
unique_starts || fail "waktu mulai ganda"
echo "ok 8 - agen dimulai ulang saat server mati: tetap merekam, lalu terunggah"

# 9. Heartbeat sampai dan menyebut codec kamera.
want_codec=$codec
[ "$codec" = h265 ] && want_codec=hevc
beat() {
  [ "$(sql cctv -e "select count(*) from node_status where json_value(data,'\$.disk_total') > 0")" = 1 ] &&
    [ "$(sql cctv -e "select count(*) from cameras where main_codec='$want_codec' and last_error is null
      and last_recording_at > utc_timestamp() - interval 3 minute")" = 1 ]
}
until_ok 90 "heartbeat tidak sampai atau codec kamera salah" beat
echo "ok 9 - heartbeat: disk terisi, codec $want_codec, kamera merekam"
echo "E2E LULUS dalam $SECONDS detik"

if [ -n "$keep" ]; then
  echo "buka $base  email: $email  sandi: $password  (Ctrl-C untuk berhenti)"
  wait
fi
