#!/usr/bin/env bash
# Dijalankan PEMILIK di Mac: membangun APK bertanda tangan lalu mengunggahnya ke GitHub Release.
# Menggantikan build di GitHub Actions supaya kuota menit tidak habis.
#
#   deploy/rilis-android.sh 1.2.0 [berkas-kunci.jks]
#
# Perlu: Java 21, Android SDK, Gradle 8.11.1, dan GitHub CLI yang sudah masuk (gh auth login).
# Kunci dibuat sekali dengan deploy/buat-kunci-android.sh. Komit yang dibangun harus sudah didorong.
set -euo pipefail
cd "$(dirname "$0")/.."
stop() { echo "$*" >&2; exit 1; }

version=${1:-}
kunci=${2:-$HOME/cctv-android.jks}
[[ $version =~ ^[0-9]+\.[0-9]{1,2}\.[0-9]{1,2}$ ]] || stop "pakai: deploy/rilis-android.sh X.Y.Z [berkas-kunci.jks]"
[ -f "$kunci" ] || stop "kunci $kunci tidak ada; buat dulu: deploy/buat-kunci-android.sh"
kunci=$(cd "$(dirname "$kunci")" && pwd)/$(basename "$kunci")
[ -z "$(git status --porcelain)" ] || stop "ada perubahan yang belum dikomit"
git fetch -q origin
[ -n "$(git branch -r --contains HEAD)" ] || stop "komit ini belum didorong: git push"
command -v gh >/dev/null || stop "perlu GitHub CLI (gh)"
gh auth status >/dev/null 2>&1 || stop "GitHub CLI belum masuk: gh auth login"
! gh release view "v$version" >/dev/null 2>&1 || stop "rilis v$version sudah ada; naikkan versinya"

export JAVA_HOME=${JAVA_HOME:-/opt/homebrew/opt/openjdk@21/libexec/openjdk.jdk/Contents/Home}
export ANDROID_HOME=${ANDROID_HOME:-$HOME/Library/Android/sdk}
gradle=${GRADLE_BIN:-$(command -v gradle || find "$HOME/.gradle/wrapper/dists" -path '*/gradle-8.11.1/bin/gradle' 2>/dev/null | head -1)}
[ -n "$gradle" ] || stop "perlu Gradle 8.11.1"

# Nomor build harus naik terus, supaya Android mau memasang di atas versi lama.
IFS=. read -r major minor patch <<<"$version"
code=$((10#$major * 100000000 + 10#$minor * 1000000 + 10#$patch * 10000 + $(git rev-list --count HEAD) % 10000))

read -rsp "Sandi kunci: " pass
echo
run() { "$gradle" --no-daemon -p android-app "-PversionName=$version" "-PversionCode=$code" "$@"; }
run :core:testDebugUnitTest
# Bekas build lama dibuang, supaya yang diunggah pasti hasil kali ini.
rm -rf android-app/mobile/build/outputs/apk/release android-app/tv/build/outputs/apk/release
# Sandi lewat lingkungan, supaya tidak terlihat di daftar proses selama gradle berjalan.
env "ORG_GRADLE_PROJECT_android.injected.signing.store.file=$kunci" \
  "ORG_GRADLE_PROJECT_android.injected.signing.store.password=$pass" \
  "ORG_GRADLE_PROJECT_android.injected.signing.key.alias=cctv" \
  "ORG_GRADLE_PROJECT_android.injected.signing.key.password=$pass" \
  "$gradle" --no-daemon -p android-app "-PversionName=$version" "-PversionCode=$code" :mobile:assembleRelease :tv:assembleRelease

dist=$(mktemp -d "${TMPDIR:-/tmp}/cctv-apk.XXXXXX")
trap 'rm -rf "$dist"' EXIT
for app in mobile tv; do
  # Tanpa tanda tangan, gradle menamainya -release-unsigned.apk: berhenti di sini.
  apk=android-app/$app/build/outputs/apk/release/$app-release.apk
  [ -f "$apk" ] || stop "APK $app tidak bertanda tangan; tidak ada yang diunggah"
  cp "$apk" "$dist/netra-$app-v$version.apk"
done
(cd "$dist" && shasum -a 256 ./*.apk >SHA256SUMS)
gh release create "v$version" "$dist"/* --target "$(git rev-parse HEAD)" --title "v$version" --generate-notes
echo "Selesai: rilis v$version terunggah."
