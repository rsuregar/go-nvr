#!/usr/bin/env bash
# Dijalankan CI selagi emulator menyala: testkit/uji-emulator.sh mobile|tv
# Server uji (testkit/e2e-live.sh --keep) sudah hidup di port 18443; emulator menjangkaunya lewat 10.0.2.2.
# Susunan netra: CCTV_E2E_ICE_HOST=10.0.2.2 ... --netra --keep, lalu UJI_SERVER=http://10.0.2.2:18080.
set -euo pipefail
app=$1
id=id.gonvr.cctv
[ "$app" = mobile ] || id=id.gonvr.cctv.tv
root=$(cd "$(dirname "$0")/.." && pwd)

adb install -r "$root"/android-app/"$app"/build/outputs/apk/debug/*.apk
adb install -r "$root"/android-app/"$app"/build/outputs/apk/androidTest/debug/*.apk
adb shell pm clear "$id" >/dev/null # tes selalu mulai dari layar masuk, juga sesudah percobaan yang gagal
hasil=$(adb shell am instrument -w \
  -e server "${UJI_SERVER:-http://10.0.2.2:18443}" -e email admin@contoh.test -e password rahasia-e2e-saja-123 \
  "$id.test/androidx.test.runner.AndroidJUnitRunner")
echo "$hasil"
mkdir -p "$root/layar"
adb pull "/sdcard/Android/data/$id/files/shots/." "$root/layar/" || true
# am instrument selalu keluar 0; hasilnya dibaca dari teksnya.
if ! grep -q '^OK (' <<<"$hasil"; then
  adb logcat -d -t 500 >"$root/layar/logcat.txt"
  exit 1
fi
