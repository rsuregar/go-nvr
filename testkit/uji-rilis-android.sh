#!/usr/bin/env bash
# Menguji deploy/rilis-android.sh di repo sementara dengan gradle dan gh tiruan.
# Yang diuji: kapan skrip menolak, apa yang diberikan ke gradle, dan apa yang diunggah.
# Yang TIDAK diuji: pembangunan APK asli dan GitHub asli.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
work=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/cctv-rilis.XXXXXX")" && pwd) # TMPDIR Mac berakhiran /
trap 'rm -rf "$work"' EXIT
fail() { echo "GAGAL: $*" >&2; [ -f "$work/keluaran" ] && sed 's/^/    /' "$work/keluaran" >&2; exit 1; }

stubs=$work/tiruan
mkdir -p "$stubs"
cat >"$stubs/gradle" <<'S'
#!/usr/bin/env bash
echo "gradle $*" >>"$CATATAN"
env | grep '^ORG_GRADLE_PROJECT_' >>"$CATATAN" || true
case "$*" in *assembleRelease*) ;; *) exit 0 ;; esac
for app in mobile tv; do
  d=android-app/$app/build/outputs/apk/release
  mkdir -p "$d"
  echo "$app" >"$d/$app-release${PALSU_TANPA_TANDA:+-unsigned}.apk"
done
S
cat >"$stubs/gh" <<'S'
#!/usr/bin/env bash
echo "gh $*" >>"$CATATAN"
case "$1 $2" in
  "release view") [ -n "${PALSU_SUDAH_ADA:-}" ] ;;
  "release create")
    shift 3
    for f in "$@"; do if [ -f "$f" ]; then echo "unggah $(basename "$f")" >>"$CATATAN"; fi; done ;;
esac
S
chmod +x "$stubs/gradle" "$stubs/gh"

git init -q --bare "$work/asal.git"
git init -q "$work/repo"
cd "$work/repo"
git config user.email uji@contoh.test
git config user.name Uji
mkdir -p deploy android-app
cp "$repo/deploy/rilis-android.sh" deploy/
printf 'build/\n' >.gitignore
git add -A
git commit -qm awal
git remote add origin "$work/asal.git"
git push -q origin HEAD:main
echo kunci >"$work/kunci.jks"

export CATATAN=$work/catatan
run() { # run VERSI [KUNCI]; sandi lewat stdin
  : >"$CATATAN"
  printf 'sandi-uji-123\n' | PATH="$stubs:$PATH" GRADLE_BIN="$stubs/gradle" \
    bash deploy/rilis-android.sh "$@" >"$work/keluaran" 2>&1
}
refused() { # refused "alasan" VERSI [KUNCI]
  local why=$1; shift
  ! run "$@" || fail "diterima: $why"
  ! grep -q 'release create' "$CATATAN" || fail "tetap membuat rilis: $why"
}

refused "versi bukan X.Y.Z" 1.2 "$work/kunci.jks"
refused "tanpa versi"
refused "kunci tidak ada" 1.2.3 "$work/tidak-ada.jks"
! grep -q gradle "$CATATAN" || fail "membangun tanpa kunci"
echo baru >catatan.txt
refused "ada perubahan belum dikomit" 1.2.3 "$work/kunci.jks"
rm catatan.txt
git commit -q --allow-empty -m belum-didorong
refused "komit belum didorong" 1.2.3 "$work/kunci.jks"
git push -q origin HEAD:main
PALSU_SUDAH_ADA=1 refused "rilis sudah ada" 1.2.3 "$work/kunci.jks"
PALSU_TANPA_TANDA=1 refused "APK tidak bertanda tangan" 1.2.3 "$work/kunci.jks"
rm -rf android-app/*/build
echo "ok - menolak sebelum ada yang diunggah"

run 1.2.3 "$work/kunci.jks" || fail "rilis yang benar ditolak"
code=$((100000000 + 2 * 1000000 + 3 * 10000 + $(git rev-list --count HEAD)))
grep -q "gradle .*-PversionName=1.2.3 -PversionCode=$code .*:mobile:assembleRelease :tv:assembleRelease" "$CATATAN" || fail "versi untuk gradle"
grep -q ':core:testDebugUnitTest' "$CATATAN" || fail "tes unit tidak dijalankan"
grep -qx "ORG_GRADLE_PROJECT_android.injected.signing.store.file=$work/kunci.jks" "$CATATAN" || fail "berkas kunci"
grep -qx "ORG_GRADLE_PROJECT_android.injected.signing.store.password=sandi-uji-123" "$CATATAN" || fail "sandi lewat lingkungan"
! grep '^gradle ' "$CATATAN" | grep -q sandi-uji || fail "sandi terlihat di argumen gradle"
grep -q "gh release create v1.2.3 " "$CATATAN" || fail "rilis tidak dibuat"
grep -q -- "--target $(git rev-parse HEAD)" "$CATATAN" || fail "tag tidak menunjuk komit yang dibangun"
for f in netra-mobile-v1.2.3.apk netra-tv-v1.2.3.apk SHA256SUMS; do
  grep -qx "unggah $f" "$CATATAN" || fail "$f tidak diunggah"
done
! grep -q sandi-uji "$work/keluaran" || fail "sandi tercetak"
echo "ok - membangun, menandatangani, dan mengunggah"
echo "UJI RILIS ANDROID LULUS"
