# UI web baru Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Tanpa subagent (CLAUDE.md).

**Goal:** Web dashboard memakai rancangan canvas "CCTV - Pantau multikamera" (versi `1798380677-c8a4`) yang sudah disetujui pemilik.

**Architecture:** Tetap HTML + modul JS polos dan Tailwind 4. Hanya `web-dashboard/` yang berubah; API server tidak berubah. Hitungan tanpa DOM tetap di modul tersendiri dan diuji `node --test`.

**Spec:** papan `Main`, `Multikamera`, `Login`, `Kelola` (+`Kamera-Baru`, `Bagikan`, `Akun-Baru`, `Perangkat`) di canvas.

## Global Constraints

- CSP server `default-src 'self'; media-src 'self' blob:`: tanpa atribut `style` di HTML, tanpa font atau gambar dari luar, tanpa `data:`.
- Semua fungsi yang sudah ada tetap ada (waktu idle, layar penuh, kecepatan putar, unduh potongan, hapus user, dan lain-lain), walau tidak tergambar.
- Warna: latar `#0F1216`, panel `#171B21`, terangkat `#232932`, garis `#2A313A`/`#343D48`, redup `#9AA5B1`, aksen `#2F6BEF`, baik `#3BD49C`, buruk `#FF9A90`, penanda waktu `#FF5C7A`.
- Susunan bawaan: Pantau 6 (satu besar), Multikamera 16. Masing-masing diingat per peramban.

## Keputusan (rancangan tidak bisa diikuti persis)

- Font Plus Jakarta Sans belum disertakan (perlu unduhan paket); sementara memakai font sistem.
- "Maju 10 menit" tidak ada di Pantau: siaran langsung tidak punya masa depan. "Mundur 10 menit" dan klik garis waktu membuka Rekaman pada jam itu.
- "x/y hidup" ditulis "x/y merekam": itu yang benar-benar diketahui server.
- Tombol foto hanya untuk yang boleh mengunduh.

## Review Focus

- Kamera yang dicabut aksesnya saat halaman terbuka harus hilang dari kisi, pohon, dan panel bawah.
- Jeda tidak boleh membuat pengawas macet memutar ulang sumber.
- Penonton tanpa hak kelola: menu Kelola/Bagikan/Akun tidak tampil dan alamatnya kembali ke Pantau.
- Layar HP 390 px: tidak ada gulir mendatar; daftar kamera lewat tombol.
- 100 kamera: pohon bisa dicari, Bagikan tidak mendaftar semua kamera satu per satu.

### Task 1: Hitungan baru (TDD)

**Files:** `public/layout.js`, `public/timeline.js`, `public/access.js` (baru), `layout.test.js`, `timeline.test.js`, `access.test.js` (baru)

**Interfaces (Produces):**
- `grid(size, portrait) -> {cols, rows, big}`; `big` hanya untuk 6 mendatar (3x3, kotak pertama 2x2).
- `savedSize(text, fallback) -> number`
- `hourWindow(nowMs, hours) -> {from, to}` (ms), `to` = jam penuh berikutnya.
- `shareTargets(workspaces, cameras, permissions, selected) -> [{key, name}]`, `key` = `w:<id>` / `c:<id>`
- `shareRows(key, cameras, permissions) -> [{...permission, origin: 'gedung'|'kamera'|'warisan'}]`
- `roleText(user, permissions, names) -> string`

- [ ] Tulis tes, lihat gagal, tulis fungsinya, lihat lulus, commit.

### Task 2: Cangkang, warna, halaman masuk

**Files:** `src.css`, `public/index.html`, `public/ui.js`, `public/favicon.svg`
- [ ] Header (logo, tab Pantau/Multikamera/Rekaman/Kelola/Perangkat, tanggal-jam, menu akun + Keluar), halaman masuk dua panel dengan tombol Lihat, gaya dialog.

### Task 3: Pantau, Multikamera, Rekaman

**Files:** `public/live.js`, `public/sidebar.js` (baru), `public/clipdialog.js` (baru), `public/app.js`, `public/player.js`
**Interfaces:** `live.js`: `setCameras(cameras)`, `showLive(mode|null)`, `focusCamera(id)`; `onOpenRecording(fn(camera, ms))`.
- [ ] Pohon kamera dengan cari, chip gedung, kartu kamera (foto, layar penuh, penanda Live), panel bawah (kamera terpilih, jeda, mundur, klip, susunan, halaman, garis waktu), buka Rekaman pada jam tertentu.

### Task 4: Kelola, Bagikan, Akun, Perangkat

**Files:** `public/manage.js`, `public/devices.js`, `public/ui.js`
- [ ] Menu kiri, chip gedung, kartu keadaan STB, tabel kamera, Bagikan per gedung/kamera, tabel akun, Perangkat + Pasang TV.

### Verifikasi

- [ ] `node --test` lulus, `npm run build`.
- [ ] `testkit/e2e-live.sh --keep`, periksa tiap halaman di peramban (1440x900 dan 390x844) dan bandingkan dengan rancangan; konsol tanpa galat CSP.
- [ ] `testkit/e2e.sh` dan `testkit/e2e-live.sh` lulus.
