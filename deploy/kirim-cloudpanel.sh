#!/usr/bin/env bash
# Dijalankan di Mac: membangun server untuk Linux x86_64 lalu menyalinnya ke ~/netra-pasang di server.
# Tidak memasang apa pun; itu dijalankan pemilik di server dengan sudo.
#
#   deploy/kirim-cloudpanel.sh pengguna@server
set -euo pipefail
cd "$(dirname "$0")/.."
host=${1:?pakai: deploy/kirim-cloudpanel.sh pengguna@server}
out=$(mktemp -d "${TMPDIR:-/tmp}/netra-kirim.XXXXXX")
trap 'rm -rf "$out"' EXIT
(cd vps-backend && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o "$out/netra-server" ./cmd/cctv-server)
cp -R web-dashboard/public "$out/web"
cp database/schema.sql "$out/"
cp deploy/pasang-cloudpanel.sh "$out/pasang.sh"
COPYFILE_DISABLE=1 tar --no-xattrs -C "$out" -cf - . |
  ssh "$host" 'rm -rf ~/netra-pasang && mkdir -m 755 ~/netra-pasang && tar -C ~/netra-pasang -xf -'
echo "Terkirim. Di server: sudo bash ~/netra-pasang/pasang.sh <email-pemilik>"
