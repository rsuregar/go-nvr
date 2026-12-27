#!/usr/bin/env bash
# Kamera RTSP palsu: fakecam.sh <h264|h265> <aac|g711|none> [port]
# Mencetak READY saat rtsp://127.0.0.1:<port>/ch1/main bisa dibaca.
set -euo pipefail
usage() { echo "pakai: fakecam.sh <h264|h265> <aac|g711|none> [port]" >&2; exit 2; }
[ $# -ge 2 ] || usage
port=${3:-18554}
url="rtsp://127.0.0.1:$port/ch1/main"

case $1 in
  h264) video=(-c:v libx264 -preset ultrafast -tune zerolatency -bf 0 -g 30 -pix_fmt yuv420p) ;;
  h265) video=(-c:v libx265 -preset ultrafast -tune zerolatency -x265-params log-level=none:keyint=30:min-keyint=30:bframes=0 -pix_fmt yuv420p) ;;
  *) usage ;;
esac
case $2 in
  aac) audio_in=(-re -f lavfi -i sine=frequency=440:sample_rate=16000); audio=(-c:a aac -b:a 32k) ;;
  g711) audio_in=(-re -f lavfi -i sine=frequency=440:sample_rate=8000); audio=(-c:a pcm_alaw -ac 1) ;;
  none) audio_in=(); audio=() ;;
  *) usage ;;
esac

dir=$(mktemp -d)
pids=()
cleanup() {
  for p in ${pids[@]+"${pids[@]}"}; do kill "$p" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -rf "$dir"
}
trap cleanup EXIT
trap 'exit 0' INT TERM

cat >"$dir/mediamtx.yml" <<EOF
logLevel: error
rtsp: true
rtspTransports: [tcp]
rtspAddress: 127.0.0.1:$port
rtmp: false
hls: false
webrtc: false
srt: false
moq: false
paths:
  all_others:
EOF
mediamtx "$dir/mediamtx.yml" >&2 &
server=$!
pids+=("$server")
for _ in $(seq 1 50); do
  (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null && break
  sleep 0.1
done
kill -0 "$server" 2>/dev/null || { echo "mediamtx gagal menyala" >&2; exit 1; }

# testsrc2 menampilkan penghitung waktu di gambar. FAKECAM_SOURCE=color=c=black: meniru gambar diam berbitrate rendah.
ffmpeg -nostdin -hide_banner -loglevel error -re -f lavfi -i "${FAKECAM_SOURCE:-testsrc2=}size=640x360:rate=15" \
  ${audio_in[@]+"${audio_in[@]}"} "${video[@]}" ${audio[@]+"${audio[@]}"} \
  -f rtsp -rtsp_transport tcp "$url" >&2 &
pids+=("$!")

ready=
for _ in $(seq 1 50); do
  if ffprobe -v error -rtsp_transport tcp -show_entries stream=codec_name -of csv=p=0 "$url" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.2
done
[ -n "$ready" ] || { echo "stream tidak bisa dibaca" >&2; exit 1; }
echo READY
wait
