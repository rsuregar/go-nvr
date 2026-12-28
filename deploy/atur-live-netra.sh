#!/usr/bin/env bash
# Dijalankan di server, di dalam ~/netra, oleh kirim-cloudpanel.sh. Bila mediamtx sudah ada di
# folder ini, menulis pengaturan live ke server.env. Rahasianya dibuat di server dan tetap di sana.
set -euo pipefail
umask 077
[ -x mediamtx ] || exit 0 # live belum dipasang

public=$(sed -n 's|^PUBLIC_URL=https://||p' server.env)
secret=$(sed -n 's/^LIVE_SECRET=//p' server.env)
if [ -z "$secret" ]; then
  # Server ini dipakai bersama: pintu yang akan dipakai harus kosong, supaya tidak mengganggu.
  used=$(ss -H -lntu)
  for port in 8554 8885 8889 9997 8189; do
    ! grep -qE ":$port([[:space:]]|$)" <<<"$used" ||
      { echo "port $port sudah dipakai program lain; live tidak dinyalakan" >&2; exit 1; }
  done
  secret=$(openssl rand -hex 32)
fi
# Alamat publik server: STB menyiarkan langsung ke sana (tanpa CDN), dengan sertifikat yang dikenali.
ip=$(ip -4 route get 1.1.1.1 | sed -n 's/.* src \([0-9.]*\).*/\1/p')
pin=$(openssl s_client -connect "$ip:443" -servername "$public" </dev/null 2>/dev/null |
  openssl x509 -outform der | sha256sum | cut -d' ' -f1)

{
  grep -vE '^(LIVE_|MEDIAMTX_|MTX_WEBRTCADDITIONALHOSTS=)' server.env
  cat <<ENV
LIVE_PUBLISH_URL=rtsp://127.0.0.1:8554
LIVE_TUNNEL=1
LIVE_TUNNEL_ADDR=$ip:443
LIVE_TUNNEL_PIN=$pin
LIVE_SECRET=$secret
MEDIAMTX_API=http://127.0.0.1:9997
MEDIAMTX_HLS=http://127.0.0.1:8885
MEDIAMTX_WEBRTC=http://127.0.0.1:8889
MTX_WEBRTCADDITIONALHOSTS=$ip
ENV
} >server.env.baru
mv server.env.baru server.env
echo "live dinyalakan"
