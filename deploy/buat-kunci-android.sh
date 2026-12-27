#!/usr/bin/env bash
# Dijalankan PEMILIK, sekali: membuat kunci tanda tangan APK dan menyimpannya sebagai secret GitHub.
# Perlu: Java (keytool) dan GitHub CLI (gh) yang sudah masuk.
#
#   deploy/buat-kunci-android.sh [berkas.jks]
#
# Simpan berkas dan sandinya di tempat aman. Bila hilang, aplikasi di HP dan TV harus
# dihapus lalu dipasang ulang, karena kunci baru dianggap pembuat lain.
set -euo pipefail
file=${1:-$HOME/cctv-android.jks}
alias=cctv
command -v keytool >/dev/null || { echo "perlu Java (keytool)" >&2; exit 1; }
command -v gh >/dev/null || { echo "perlu GitHub CLI (gh)" >&2; exit 1; }
[ ! -e "$file" ] || { echo "$file sudah ada; tidak ditimpa" >&2; exit 1; }

read -rsp "Sandi kunci baru (minimal 8 huruf): " pass
echo
read -rsp "Ulangi: " again
echo
[ "$pass" = "$again" ] || { echo "sandi tidak sama" >&2; exit 1; }
[ ${#pass} -ge 8 ] || { echo "terlalu pendek" >&2; exit 1; }

export CCTV_KEY_PASS=$pass # lewat lingkungan, supaya sandi tidak terlihat di daftar proses
umask 077
keytool -genkeypair -keystore "$file" -alias "$alias" -keyalg RSA -keysize 4096 -validity 10000 \
  -storepass:env CCTV_KEY_PASS -keypass:env CCTV_KEY_PASS -dname "CN=CCTV"

base64 <"$file" | gh secret set ANDROID_KEYSTORE_BASE64
printf %s "$pass" | gh secret set ANDROID_KEYSTORE_PASSWORD
printf %s "$alias" | gh secret set ANDROID_KEY_ALIAS
printf %s "$pass" | gh secret set ANDROID_KEY_PASSWORD
echo "Selesai. Berkas kunci: $file (simpan salinannya)."
