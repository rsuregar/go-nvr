# Tahap 5: Klip dan peringatan Telegram — rencana

> Pelaksanaan: superpowers:executing-plans (dikerjakan sendiri, satu pemeriksaan akhir).

**Goal:** user mengunduh potongan kejadian (klip) dan pemilik diberi tahu lewat Telegram saat ada masalah.
**Spec:** `PRD_Master_CCTV_Platform_v3.2.md` bab 6.5, 6.8, 9, 12. **Lolos bila:** klip benar; satu kejadian satu alert.

## Global Constraints
- Klip: `start` jam kejadian RFC3339, `duration` 1..300 detik, `-c copy`, boleh lintas segmen, paling banyak 2 bersamaan, file sementara selalu dihapus.
- Klip dan unduhan butuh `can_download`; sesi TV tidak boleh.
- Token Telegram hanya di variabel lingkungan, tidak pernah di log atau database.

## Review Focus
- Klip yang melewati jeda rekaman: panjang dan isinya benar, dan user diberi tahu ada bagian kosong.
- Klip gagal di tengah (Drive galat, penonton memutus): tidak ada file sementara tertinggal, jatah klip kembali.
- Server dimulai ulang saat ada gangguan: alert tidak dikirim ulang.
- Telegram tidak bisa dihubungi: alert dikirim lagi nanti, tidak dianggap sudah.
- Switch gedung mati (40 kamera sekaligus): satu pesan gabungan, bukan 40.

## Task 1: `GET /api/cameras/{id}/clip`
**Files:** `vps-backend/internal/api/clip.go`, `clip_test.go`, `routes()` + tabel izin.
Balasan `video/mp4` dengan `Content-Disposition` `{kode}-{YYYYMMDD-HHMMSS}-klip.mp4` (zona gedung). Kepala `X-Clip-Gap-Seconds` bila ada bagian kosong. Galat: 400 `invalid_request`, 403 `forbidden`, 404 `no_recording`, 429 `clip_busy`, 502 bila Drive gagal. Panjang isi = jumlah irisan segmen dengan jendela (`-t`), mulai pada `-ss` di segmen pertama. Tes memakai segmen MP4 asli buatan FFmpeg dan memeriksa durasi hasil.

## Task 2: tombol klip di halaman Rekaman
**Files:** `public/app.js`, `public/index.html`, `public/clip.js` + `clip.test.js` (jam dinding gedung → RFC3339). Dialog: jam mulai (diisi dari posisi putar), lama (30 dtk, 1, 2, 5 menit). Galat tampil di dialog.

## Task 3: alert Telegram
**Files:** `database/schema.sql` (`alerts(kind, subject, value, alerted_at)`), `store/alerts.go`, `internal/alert/{alert,telegram}.go` + tes, `config` (`TELEGRAM_TOKEN`, `TELEGRAM_CHAT_ID`, `TELEGRAM_API` hanya loopback untuk tes), `main.go` (tiap menit; perintah `alert-test`).
Kejadian: STB hilang >150 dtk dan pulih; kamera aktif tidak merekam >10 menit walau STB hidup (tidak dinilai 10 menit pertama sesudah STB pulih) dan pulih; segmen terbuang bertambah; antrean unggah menumpuk (lebih dari 12 segmen per kamera aktif, yaitu sekitar 1 jam) dan pulih; Drive 90% dan 95% (sebut umur rekaman tertua); token Drive ditolak. Semua pesan dalam satu putaran digabung; status disimpan hanya sesudah terkirim.

## Task 4: `GET /healthz`
200 bila database menjawab, 503 bila tidak. Tanpa masuk.
