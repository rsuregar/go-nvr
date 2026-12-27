# Tahap 6: Aplikasi HP Android — rencana

> Pelaksanaan: superpowers:executing-plans (dikerjakan sendiri, satu pemeriksaan akhir).

**Goal:** dari HP: masuk, lihat daftar kamera dengan gambar, tonton live, putar rekaman per tanggal, unduh potongan dan klip.
**Spec:** `PRD_Master_CCTV_Platform_v3.2.md` bab 6.1, 8, 8.2, 10, 11. **Lolos bila:** live, rekaman, klip jalan di emulator.

## Global Constraints
- Kotlin, Jetpack Compose, Media3; min SDK 26, target/compile 35; AGP 8.7.2, Gradle 8.11.1, JDK 21 (sama dengan proyek acuan pemilik).
- Tidak ada Android SDK di Mac: bangun, tes, dan emulator hanya di GitHub Actions.
- HP masuk dengan `Authorization: Bearer`; token disimpan terenkripsi (Keystore). HTTP polos hanya di build debug.
- Warna rancangan: latar `#0E1113`, aksen `#F2A93B`. Tanpa menu kelola.
- Live berhenti sesudah waktu idle (bawaan 5 menit; 5/10/30/60/nyala terus).

## Review Focus
- Token kedaluwarsa atau dicabut saat aplikasi terbuka: kembali ke layar masuk, bukan layar kosong.
- HP tidak bisa H.265: otomatis memakai versi `_h264`.
- Aplikasi ke latar belakang: pemutar dan siaran STB berhenti.
- Alamat server salah ketik atau server mati: pesan jelas, bisa diubah.
- Rotasi layar: tidak masuk ulang, pemutar tidak bocor.

## Task 1: server — masuk dari perangkat dan gambar kamera
`POST /api/auth/login` dengan `"client":"mobile"` dan `device_name` membalas `{"token": "..."}` (sesi 90 hari, tanpa cookie). `GET /api/cameras/{id}/snapshot` → JPEG dari awal rekaman terbaru (Range ke Drive, FFmpeg ambil satu gambar, disimpan di memori 5 menit); 404 bila belum ada rekaman.

## Task 2: `android-app/core`
Klien API (OkHttp + kotlinx.serialization): masuk, `me`, gedung, kamera, rekaman, URL live HLS, unduh, klip; aturan urutan sumber live (`live/{g}/{k}/index.m3u8` lalu `_h264`); waktu idle; format waktu gedung. Tes unit JVM dengan MockWebServer.

## Task 3: `android-app/mobile`
Layar: masuk (alamat server, email, sandi), tab Pantau (daftar + gambar + status, kisi 1/2/4, live layar penuh), Rekaman (kamera, tanggal, garis waktu, 1x–4x, unduh potongan dan klip), Akun (idle, keluar). Ikon sendiri.

## Task 4: CI
`.github/workflows/ci.yml` (Go, web, e2e), `android.yml` (tes unit, APK debug/release bertanda tangan bila secret ada, emulator: server + MediaMTX + kamera palsu di runner, instrumented test masuk → live → rekaman → klip, tangkapan layar jadi artifact).

## Task 5: skrip kunci tanda tangan
`deploy/buat-kunci-android.sh`: pemilik menjalankannya sendiri (membuat keystore dan mengisi secret GitHub).
