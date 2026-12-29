#!/usr/bin/env bash
# Memasang atau memperbarui agen NETRA langsung di VPS (tanpa STB).
#
#   sudo deploy/pasang-agen-vps.sh [/var/lib/cctv-agent]
#
# Berbeda dari pasang-stb.sh, skrip ini tidak mewajibkan HDD eksternal dan mengizinkan
# server_url lokal (http://127.0.0.1:... atau http://localhost:...) selain https://...
# Alamat server dan kunci gedung (edge_key) ditanyakan sekali; kunci tidak tampil di layar.
set -euo pipefail
umask 022 # akun layanan harus bisa membaca yang dipasang, apa pun umask root
AKAR=${AKAR:-} # hanya untuk pengujian
pkg=$(cd "$(dirname "$0")/.." && pwd)
die() { echo "gagal: $*" >&2; exit 1; }

data=${1:-/var/lib/cctv-agent}
[[ $data =~ ^/[A-Za-z0-9._/-]+$ ]] || die "pakai: sudo $0 [/var/lib/cctv-agent]"
[ -n "$AKAR" ] || [ "$(id -u)" = 0 ] || die "jalankan dengan sudo"
case $(uname -m) in
x86_64) arch=amd64 ;;
aarch64) arch=arm64 ;;
*) die "arsitektur $(uname -m) tidak didukung (perlu 64 bit)" ;;
esac

bin_src="$pkg/bin/cctv-agent-$arch"
[ -f "$bin_src" ] || die "binary tidak ditemukan: $bin_src (jalankan deploy/bangun.sh dulu)"

apt-get update -q
apt-get install -y -q ffmpeg ca-certificates
version=$(ffmpeg -version | sed -n '1s/^ffmpeg version n\{0,1\}\([0-9]*\).*/\1/p')
[ "${version:-0}" -ge 5 ] || die "perlu FFmpeg 5 atau lebih baru (ada: ${version:-tidak diketahui})"

cfg=$AKAR/etc/cctv-agent/config.json
mkdir -p "$AKAR/etc/cctv-agent" "$AKAR/opt/cctv" "$AKAR/etc/systemd/system" "$AKAR$data"
if [ ! -f "$cfg" ]; then
  read -rp "Alamat server (https://... atau http://127.0.0.1:8080): " server
  read -rsp "Kunci gedung/STB (dari web, menu Kelola): " key
  echo
  [[ $server =~ ^(https://[A-Za-z0-9.:-]+|http://(127\.0\.0\.1|localhost)(:[0-9]+)?)/?$ ]] ||
    die "server_url harus https://... atau http://127.0.0.1:... / http://localhost:..."
  [[ $key =~ ^[A-Za-z0-9_-]+$ ]] || die "kunci gedung/STB tidak benar"
  (umask 077 && printf '{\n  "server_url": "%s",\n  "edge_key": "%s",\n  "data_dir": "%s",\n  "segment_seconds": 300\n}\n' \
    "${server%/}" "$key" "$data" >"$cfg")
fi

id -u cctv-agent >/dev/null 2>&1 || useradd --system --user-group --home-dir /nonexistent --shell /usr/sbin/nologin cctv-agent
chown -R cctv-agent:cctv-agent "$AKAR/etc/cctv-agent" "$AKAR$data"
chmod 600 "$cfg"
chmod 700 "$AKAR$data"
install -m 755 "$bin_src" "$AKAR/opt/cctv/cctv-agent.baru"
mv "$AKAR/opt/cctv/cctv-agent.baru" "$AKAR/opt/cctv/cctv-agent"
sed "s#@DATA@#$data#g" "$pkg/deploy/systemd/cctv-agent-vps.service" >"$AKAR/etc/systemd/system/cctv-agent.service"

systemctl daemon-reload
systemctl enable cctv-agent
systemctl restart cctv-agent
echo "Selesai. Lihat catatan agen: sudo journalctl -u cctv-agent -f"
echo "Panduan lengkap: docs/panduan-tanpa-stb.md"
