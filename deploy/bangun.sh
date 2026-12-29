#!/usr/bin/env bash
# Menyusun paket pasang dist/cctv-rilis.tar.gz (server, agen, web, skema, skrip pasang).
set -euo pipefail
cd "$(dirname "$0")/.."
out=$PWD/dist/cctv-rilis
rm -rf "$out"
mkdir -p "$out/bin" "$out/database"
export CGO_ENABLED=0 GOOS=linux
(cd vps-backend && GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o "$out/bin/cctv-server-amd64" ./cmd/cctv-server)
for arch in amd64 arm64; do
  (cd edge-stb-agent && GOARCH=$arch go build -trimpath -ldflags='-s -w' -o "$out/bin/cctv-agent-$arch" ./cmd/cctv-agent)
done
cp -R web-dashboard/public "$out/web"
cp database/schema.sql "$out/database/"
cp -R deploy "$out/deploy"
cp docs/panduan-pasang.md docs/panduan-stb.md docs/panduan-tanpa-stb.md docs/panduan-google-drive.md "$out/"
COPYFILE_DISABLE=1 tar --exclude=.claude -czf dist/cctv-rilis.tar.gz -C dist cctv-rilis
echo "Jadi: dist/cctv-rilis.tar.gz"
