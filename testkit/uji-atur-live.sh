#!/usr/bin/env bash
# Menguji deploy/atur-live-netra.sh di folder sementara; perintah khas server diganti tiruan.
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/uji-atur.XXXXXX")
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin" "$work/netra"
stub() { printf '#!/bin/sh\n%s\n' "$2" >"$work/bin/$1"; chmod +x "$work/bin/$1"; }
stub ss 'cat "$STUB_PORTS"'
stub ip 'echo "1.1.1.1 via 10.0.0.1 dev eth0 src 203.0.113.7 uid 1000"'
stub sha256sum 'shasum -a 256'
stub openssl 'case $1 in rand) echo 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef ;; *) echo sertifikat ;; esac'
pin=$(echo sertifikat | shasum -a 256 | cut -d' ' -f1)
export STUB_PORTS="$work/ports" PATH="$work/bin:$PATH"
fail() { echo "GAGAL: $*" >&2; exit 1; }
cd "$work/netra"
printf 'LISTEN_ADDR=127.0.0.1:8888\nPUBLIC_URL=https://netra.contoh.test\nDRIVE_OFF=1\n' >server.env
cp server.env asli
run() { bash "$root/deploy/atur-live-netra.sh"; }

: >"$STUB_PORTS"
run
cmp -s server.env asli || fail "tanpa mediamtx server.env tidak boleh berubah"
echo "ok 1 - live tidak dipasang: tidak ada yang berubah"

touch mediamtx && chmod +x mediamtx
echo 'udp UNCONN 0 0 0.0.0.0:8189 0.0.0.0:*' >"$STUB_PORTS"
! run 2>/dev/null || fail "port terpakai harus menghentikan"
cmp -s server.env asli || fail "port terpakai: server.env tidak boleh berubah"
echo "ok 2 - port dipakai program lain: dibatalkan"

echo 'tcp LISTEN 0 4096 127.0.0.1:18554 0.0.0.0:*' >"$STUB_PORTS"
run
for line in DRIVE_OFF=1 LIVE_PUBLISH_URL=rtsp://127.0.0.1:8554 LIVE_TUNNEL=1 \
  LIVE_TUNNEL_ADDR=203.0.113.7:443 "LIVE_TUNNEL_PIN=$pin" MTX_WEBRTCADDITIONALHOSTS=203.0.113.7 \
  MEDIAMTX_HLS=http://127.0.0.1:8885 MEDIAMTX_WEBRTC=http://127.0.0.1:8889 MEDIAMTX_API=http://127.0.0.1:9997; do
  grep -qx "$line" server.env || fail "tidak ada: $line"
done
grep -qE '^LIVE_SECRET=[0-9a-f]{64}$' server.env || fail "rahasia tidak dibuat"
echo "ok 3 - pemasangan pertama menulis pengaturan"

sed 's/^LIVE_SECRET=.*/LIVE_SECRET=lama-lama-lama-lama-lama-lama-lama/' server.env >x && mv x server.env
echo 'tcp LISTEN 0 4096 127.0.0.1:8554 0.0.0.0:*' >"$STUB_PORTS" # MediaMTX sendiri sudah jalan
run
grep -qx 'LIVE_SECRET=lama-lama-lama-lama-lama-lama-lama' server.env || fail "rahasia lama diganti"
[ "$(grep -c '^LIVE_TUNNEL_PIN=' server.env)" = 1 ] || fail "baris menumpuk"
echo "ok 4 - dijalankan lagi: rahasia tetap, baris tidak menumpuk"
