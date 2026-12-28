#!/usr/bin/env bash
# Memasang atau memperbarui agen NETRA di STB (Armbian) atau mini PC di satu gedung.
#
#   sudo deploy/pasang-stb.sh /mnt/storage/cctv
#
# Folder data WAJIB berada di HDD/SSD eksternal yang sudah dipasang (mount) lewat /etc/fstab.
# Alamat server dan kunci STB ditanyakan sekali; kunci tidak tampil di layar.
set -euo pipefail
umask 022 # akun layanan harus bisa membaca yang dipasang, apa pun umask root
AKAR=${AKAR:-} # hanya untuk testkit/uji-pasang.sh
pkg=$(cd "$(dirname "$0")/.." && pwd)
die() { echo "gagal: $*" >&2; exit 1; }

data=${1:-}
[[ $data =~ ^/[A-Za-z0-9._/-]+$ ]] || die "pakai: sudo $0 /mnt/storage/cctv"
[ -n "$AKAR" ] || [ "$(id -u)" = 0 ] || die "jalankan dengan sudo"
case $(uname -m) in
x86_64) arch=amd64 ;;
aarch64) arch=arm64 ;;
*) die "arsitektur $(uname -m) tidak didukung (perlu 64 bit)" ;;
esac
[ -f "$pkg/bin/cctv-agent-$arch" ] || die "jalankan dari paket hasil deploy/bangun.sh"

# HDD yang tidak terpasang tidak boleh membuat rekaman diam-diam memenuhi disk sistem.
probe=$AKAR$data
while [ ! -e "$probe" ]; do probe=$(dirname "$probe"); done
mount=$(findmnt -n -o TARGET --target "$probe")
fs=$(findmnt -n -o FSTYPE --target "$probe")
[ "$mount" != / ] || die "$data ada di disk sistem. Pasang HDD dulu (panduan-stb.md bagian 5)"
case $fs in tmpfs | ramfs | overlay) die "$data ada di memori ($fs), bukan HDD" ;; esac

apt-get update -q
apt-get install -y -q ffmpeg ca-certificates
version=$(ffmpeg -version | sed -n '1s/^ffmpeg version n\{0,1\}\([0-9]*\).*/\1/p')
[ "${version:-0}" -ge 5 ] || die "perlu FFmpeg 5 atau lebih baru (ada: ${version:-tidak diketahui})"

cfg=$AKAR/etc/cctv-agent/config.json
mkdir -p "$AKAR/etc/cctv-agent" "$AKAR/opt/cctv" "$AKAR/etc/systemd/system" "$AKAR$data"
if [ ! -f "$cfg" ]; then
  read -rp "Alamat server (https://...): " server
  read -rsp "Kunci STB (dari web, menu Kelola): " key
  echo
  [[ $server =~ ^https://[A-Za-z0-9.:-]+/?$ ]] || die "alamat server harus https://..."
  [[ $key =~ ^[A-Za-z0-9_-]+$ ]] || die "kunci STB tidak benar"
  (umask 077 && printf '{\n  "server_url": "%s",\n  "edge_key": "%s",\n  "data_dir": "%s",\n  "segment_seconds": 300\n}\n' \
    "${server%/}" "$key" "$data" >"$cfg")
fi

id -u cctv-agent >/dev/null 2>&1 || useradd --system --user-group --home-dir /nonexistent --shell /usr/sbin/nologin cctv-agent
chown -R cctv-agent:cctv-agent "$AKAR/etc/cctv-agent" "$AKAR$data"
chmod 700 "$AKAR$data"
install -m 755 "$pkg/bin/cctv-agent-$arch" "$AKAR/opt/cctv/cctv-agent.baru"
mv "$AKAR/opt/cctv/cctv-agent.baru" "$AKAR/opt/cctv/cctv-agent"
sed "s#@DATA@#$data#g" "$pkg/deploy/systemd/cctv-agent.service" >"$AKAR/etc/systemd/system/cctv-agent.service"

systemctl daemon-reload
systemctl enable cctv-agent
systemctl restart cctv-agent
echo "Selesai. Lihat catatan agen: sudo journalctl -u cctv-agent -f"
echo "Periksa hasilnya: panduan-stb.md bagian 7. Server yang memakai WireGuard: panduan-pasang.md."
