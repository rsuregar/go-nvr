# PRD: NETRA, Platform CCTV Multi-Gedung v3.2

Tanggal: 2026-12-27. Status: **disetujui pemilik 2026-12-27**.
Menggantikan v3.1. Alasan tiap perubahan ada di [hasil bedah v3.1](docs/superpowers/specs/2026-12-27-prd-v3.1-review.md).

Tanda: **(P)** = diputuskan pemilik proyek. **(U)** = pilihan perancang, boleh dikoreksi. Tanpa tanda = bawaan PRD v3.1.

## Identitas produk (P)

| | |
|---|---|
| Nama | **NETRA** (Sanskerta: mata, penglihatan) |
| Kategori | Intelligent Vision & Surveillance |
| Keterangan | Intelligent Vision System |
| Pemilik | Al Akhyar Islamic School |
| Tagline | See to Protect. |
| Filosofi | Melihat untuk menjaga, mengamati untuk melindungi. |
| Domain | netra.alakhyar.sch.id |

Belum dibuat: logo, ikon aplikasi, dan splash screen NETRA. Nama teknis di dalam kode (`cctv-server`, `cctv-agent`, variabel `CCTV_*`) tidak diubah.

## Keadaan terbaru (27 Des 2026, menggantikan angka yang berbeda di bawah)

- Kamera: SMP-SMA 30-40, SD 20-30, SD-Yayasan 10, TK 20; total 80-100.
- Drive: Google Workspace Edu, jatah bisa dinaikkan ke 10-15 TB. Batas unggah Google 750 GB per akun per hari.
- Tiap kamera punya microSD; tiap STB akan diberi HDD eksternal.
- Dengan 15 GB per kamera per hari, 80 kamera = 1,2 TB per hari: **melebihi batas unggah**. Pada sekitar 0,5 Mbps (H.265, definisi diturunkan) menjadi 430-540 GB per hari, dan 15 TB cukup 25-30 hari. Ukur bitrate kamera asli sebelum memutuskan.
- Satu STB diperkirakan kuat sekitar 8 kamera (belum diukur). Gedung dengan banyak kamera sebaiknya memakai mini PC (Intel N100, RAM 8 GB). Tetap satu agen per gedung.

## 1. Tujuan

Pantau dan rekam CCTV EZVIZ C6N di 4 gedung dengan 4 ISP berbeda, tanpa langganan cloud vendor. Rekaman disimpan di Google Drive 5 TB milik sendiri.

Tiga aplikasi untuk pemakai **(P)**:

| Aplikasi | Untuk apa |
|---|---|
| Web dashboard | Kelola gedung, kamera, user, dan izin. Juga pantau live dan putar rekaman. |
| App HP (Android) | Pantau live, putar rekaman, unduh klip. |
| App Google TV / Android TV | Layar pantau: beberapa kamera sekaligus, dikendalikan remote. |

### Berhasil bila
- Live view terbuka di web, HP, dan TV hanya untuk user yang berhak.
- Rekaman 30 hari terakhir **(P)** bisa dicari, diputar, dan di-seek di perangkat yang mendukung codec kameranya (lihat 8.1).
- Internet gedung atau VPS putus: rekaman tetap jalan, lalu terkirim setelah pulih.
- STB mati lebih dari 2,5 menit atau kamera berhenti merekam 10 menit: Telegram memberi tahu.

### Tidak dikerjakan
- iOS, deteksi gerak/AI, suara dua arah, gerakkan kamera (PTZ), notifikasi push di HP.
- Rilis ke Play Store **(U)**. APK bertanda tangan dipasang manual. APK dibangun di Mac lalu diunggah ke GitHub Release **(P, 27 Des 2026)**; GitHub Actions hanya dijalankan manual supaya kuota tidak habis.
- Aplikasi desktop Windows/macOS belum sekarang; lihat 8.4.

### Tidak boleh terjadi
- Kamera bisa ditonton tanpa login.
- Rekaman hilang diam-diam. Setiap potongan yang terpaksa dibuang harus dilaporkan.
- Satu STB dicuri membuka rekaman gedung lain.

## 2. Batasan

- **Pemilik sedang di luar negeri (P)**: tidak ada kamera untuk dites. Semua bagian harus bisa dites dengan kamera palsu (bab 10).
- Codec dan path RTSP C6N yang sebenarnya **belum diketahui**. Sistem harus jalan untuk H.264 maupun H.265.
- Drive 5 TB dengan perkiraan 15 GB per kamera per hari: 30 hari aman untuk **10 kamera total** (4,5 TB). Kamera ke-11 mengisi 99% dan tidak menyisakan ruang. File lain di akun yang sama ikut mengurangi jatah.
- Upload gedung minimal 1,4 Mbps per kamera untuk rekaman, ditambah live view dan cadangan.
- STB: Armbian ARM64, wajib SSD/HDD eksternal. Tidak kuat encode ulang video.
- VPS: Ubuntu/Debian, 4 vCPU, 8 GB RAM, MariaDB dan FFmpeg.

## 3. Pilihan cara unggah

| Cara | Untung | Rugi |
|---|---|---|
| **A. VPS memberi alamat unggah per file (dipilih)** | Token Drive hanya di VPS. Video tidak lewat VPS. | VPS mati, unggah menunggu di disk STB. |
| B. Token Drive di tiap STB (v3.1) | Unggah tidak bergantung VPS. | Satu STB dicuri membuka semua rekaman. |
| C. Video lewat VPS | STB sederhana. | Kuota dan disk VPS terpakai dua kali. |

Pemilik menyerahkan pilihan ke perancang; dipilih A karena STB mudah diambil orang **(U)**.

**Harus dibuktikan di awal Tahap 1:** alamat unggah Drive bisa dipakai tanpa header token. Dokumentasi Google tidak tegas menyebutnya. Bila gagal, cadangannya cara C dalam bentuk mengalir: STB mengirim ke VPS dan VPS langsung meneruskan ke Drive tanpa menyimpan ke disk. Token tidak pernah diberikan ke STB, karena token bisa membaca rekaman semua gedung. Biayanya kuota VPS: 10 kamera sekitar 4,5 TB masuk dan 4,5 TB keluar per bulan.

## 4. Arsitektur

```text
[Gedung 1..4]
 Kamera C6N --RTSP lokal--> STB (cctv-agent)
                             |- rekam main-stream ke disk
                             |- unggah langsung ----------------> Google Drive 5 TB
                             |- live sub-stream --WireGuard--+         ^
                             '- API lewat HTTPS ----------+  |         | token hanya di VPS
[VPS]                                                     v  v         |
 Caddy (HTTPS) --> cctv-server (Go) <--> MariaDB     MediaMTX          |
   |                 '--------------------------------------------------+
   '-- /live, /webrtc: tanya cctv-server dulu, baru diteruskan ke MediaMTX
        |
        +--> Web dashboard    +--> App HP    +--> App TV    +--> Telegram
```

- `cctv-server` hanya mendengar di `127.0.0.1:8080`. MediaMTX: RTSP di `10.10.0.1:8554`, HLS dan WebRTC di `127.0.0.1`. UDP `8189` dan `51820` terbuka ke internet.
- WireGuard juga menjadi jalan SSH ke STB untuk perbaikan jarak jauh.

## 5. Agen STB (`edge-stb-agent`)

**E1. Sinkron config.** `GET /api/edge/config` tiap 60 detik, header `Authorization: Bearer <kunci STB>`. Worker kamera dinyalakan, dimatikan, atau diulang sesuai perubahan. Config terakhir disimpan di disk (izin file 0600), jadi STB yang restart saat VPS mati tetap merekam.

**E2. Periksa kamera.** Sebelum mulai, agen menjalankan `ffprobe` pada main dan sub, lalu melaporkan codec ke VPS. Bila path pada URL ditolak kamera, agen mencoba path lain di alamat yang sama: `/ch1/main`, lalu `/h264/ch1/main/av_stream` (dan padanan sub-nya), dan melaporkan path yang berhasil. Perintah `cctv-agent probe <url>` menampilkan hasil yang sama untuk teknisi.

**E3. Rekam.** Segmen 5 menit, `-c:v copy -c:a aac -b:a 64k -map 0:v:0 -map 0:a:0?`, format **fragmented MP4** agar file selamat saat listrik mati. Nama file memakai UTC. FFmpeg mati atau file berhenti bertambah 30 detik: ulang dalam 5 detik.

**E4. Jam.** Tunggu NTP sampai 2 menit. Bila gagal, tetap merekam tetapi rekaman diberi tanda `time_uncertain`, dan tanda itu tampil di aplikasi. Bila NTP pulih sebelum STB restart, waktu segmen yang belum terunggah dikoreksi dengan selisih jamnya dan tandanya dilepas.

**E5. Rapikan.** Segmen selesai diubah ke MP4 `+faststart` tanpa encode ulang, `-tag:v hvc1` bila H.265. File yang tidak bisa diperbaiki dipindah ke folder `rusak/` dan dilaporkan.

**E6. Unggah.** Bab 7.

**E7. Disk hampir penuh.** Sisa di bawah 10%: hapus segmen tertua yang belum terunggah, catat jumlahnya, kirim di heartbeat. VPS mengirim alert.

**E8. Live.** `-c:v copy -c:a libopus -b:a 32k` ke `rtsp://10.10.0.1:8554/{workspace}/{kamera}`. **Hanya saat ditonton** (diubah 27 Des 2026 atas permintaan pemilik): STB menanyakan `GET /api/edge/live` tiap 2 detik dan menyiarkan kamera yang sedang ditonton saja. Aplikasi berhenti menonton sesudah waktu idle yang dipilih penonton (bawaan 5 menit; 10, 30, 60 menit, atau nyala terus). Akibatnya live butuh beberapa detik untuk muncul.

**E9. Heartbeat** tiap 60 detik: IP lokal, IP WireGuard, sisa disk, jumlah antrean unggah, jumlah segmen terbuang, dan per kamera: sedang merekam atau tidak, codec main, codec sub, error terakhir. Kode RTSP tidak pernah masuk log.

## 6. Server pusat (`vps-backend`)

### 6.1 Login dan sesi
- `POST /api/auth/login` memeriksa bcrypt. Percobaan dibatasi per IP dan per email.
- **Token sesi acak di database, bukan JWT (U).** TV dan HP login berbulan-bulan, jadi akses harus bisa dicabut kapan saja. Hanya hash yang disimpan.
- Web: cookie `HttpOnly; Secure; SameSite=Strict`. HP dan TV: header `Bearer`. Masa hidup sejak terakhir dipakai: web 7 hari, HP dan TV 90 hari.
- **Login TV dengan kode (U)**, karena mengetik password dengan remote menyusahkan: TV menampilkan kode 8 huruf, user yang sudah login membuka `/pair` di web, mengetik kode, lalu menyetujui. Kode berlaku 10 menit, sekali pakai, disimpan di memori server (bukan tabel): bila server dimulai ulang, TV meminta kode baru. Hak TV sama dengan akun yang menyetujui, tetapi sesi TV **hanya boleh menonton**: tidak bisa mengubah data, melihat URL RTSP, atau mengunduh.
- User melihat daftar perangkatnya dan bisa mencabut. Super Admin bisa mencabut milik siapa pun.
- Super Admin pertama dibuat dengan `cctv-server create-admin`, bukan di `schema.sql`.

### 6.2 Peran

| Aksi | Super Admin | Admin gedung | Viewer gedung | Izin per kamera |
|---|---|---|---|---|
| Kelola user, gedung, kunci STB | ya | tidak | tidak | tidak |
| Kelola kamera, lihat URL RTSP | ya | ya | tidak | tidak |
| Beri izin viewer di gedungnya | ya | ya | tidak | tidak |
| Live dan playback | semua | gedungnya | gedungnya | kamera itu |
| Unduh dan klip | ya | ya | bila `can_download` | bila `can_download` |

Izin gedung dan izin kamera digabung: yang paling longgar berlaku. Kamera tanpa izin dibalas 404, bukan 403.

### 6.3 Endpoint

| Kelompok | Endpoint |
|---|---|
| Sesi | `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/me`, `GET/DELETE /api/me/devices` |
| TV | `POST /api/auth/device`, `POST /api/auth/device/token`, `POST /api/auth/device/approve` |
| User | `GET/POST /api/users`, `PATCH/DELETE /api/users/{id}` |
| Gedung | `GET/POST /api/workspaces`, `PATCH/DELETE /api/workspaces/{id}`, `POST /api/workspaces/{id}/edge-key` |
| Kamera | `GET/POST /api/workspaces/{id}/cameras`, `PATCH/DELETE /api/cameras/{id}` |
| Izin | `GET/PUT/DELETE /api/permissions` |
| Rekaman | `GET /api/cameras/{id}/recordings?from&to`, `GET /api/recordings/{id}/stream`, `GET /api/recordings/{id}/download` |
| Klip | `GET /api/cameras/{id}/clip?start=<RFC3339>&duration=<1..300>` |
| Live | `GET /api/live/auth` (dipanggil Caddy) |
| STB | `GET /api/edge/config`, `POST /api/edge/heartbeat`, `POST /api/edge/uploads`, `POST /api/edge/uploads/{id}/complete` |

### 6.4 Playback
Server memeriksa izin, meneruskan header `Range` ke Drive, lalu menyalin status `200/206/416` dan header `Content-Type`, `Content-Length`, `Content-Range`, `Accept-Ranges`. ID file Drive tidak pernah dikirim ke klien.

### 6.5 Klip
`start` adalah **jam kejadian**, bukan posisi di file, dan klip boleh melewati batas segmen. Server mengunduh segmen terkait ke folder sementara, menyambung, memotong dengan `-c copy`, mengirim, lalu menghapus. Maksimal 2 klip bersamaan. Awal klip mundur ke keyframe terdekat; UI menyebutkan bahwa klip bisa mulai beberapa detik lebih awal. Bila ada bagian kosong, respons memberi tahu.

### 6.6 Live
- Caddy memakai `forward_auth` ke `/api/live/auth` untuk setiap permintaan `/live/*` dan `/webrtc/*`. Cookie atau Bearer diperiksa, begitu juga izin kamera.
- Awalan path harus dihapus **setelah** pemeriksaan (blok `route`), karena urutan bawaan Caddy menghapusnya lebih dulu.
- MediaMTX: publish hanya dari IP WireGuard gedung itu ke path gedung itu; baca hanya dari `127.0.0.1` dan `10.10.0.1`. VPS sendiri (`10.10.0.1`) hanya boleh publish ke path `_h264`.
- **Akses dicabut:** HLS berhenti di permintaan berikutnya. WebRTC yang sudah berjalan tidak lewat Caddy lagi, jadi server memutus semua sesi WebRTC pada kamera terkait lewat API MediaMTX (hanya lokal); penonton yang masih berhak tersambung ulang sendiri.
- **Sub-stream H.265:** path tambahan `{workspace}/{kamera}_h264` mengubahnya ke H.264 di VPS, hanya selama ada penonton. Kode kamera hanya boleh `a-z 0-9 -`, jadi akhiran itu tidak bentrok.
- Web mencoba WebRTC, lalu HLS. HP dan TV memakai HLS; bila perangkat tidak bisa memutar H.265, pindah ke path `_h264`.

### 6.7 Hapus otomatis
Tiap jam, rekaman lebih tua dari `RETENTION_DAYS=30` dihapus permanen dari Drive, lalu dari database. Umur dihitung dari waktu rekam; untuk `time_uncertain` dihitung dari waktu unggah, agar jam yang salah tidak membuat rekaman baru terhapus. Tidak lewat sampah Drive, karena isi sampah tetap memakan kuota. 

**Drive penuh (U):** terisi 90%, alert Telegram. Terisi 95%, rekaman CCTV **tertua dihapus lebih awal dari 30 hari** sampai kembali di bawah 95%, dan alert menyebut berapa hari yang tersisa. Tanpa ini, rekaman terbaru yang gagal masuk, padahal itu yang paling mungkin dibutuhkan. Aplikasi hanya bisa menghapus file buatannya sendiri, bukan file lain di Drive.

### 6.8 Alert Telegram
STB hilang lebih dari 150 detik, STB pulih, kamera aktif tidak merekam lebih dari 10 menit walau STB hidup **(U)**, kamera pulih, segmen terbuang, Drive 90% dan 95%, dan token Drive ditolak. Status alert disimpan di database, jadi restart server tidak mengirim ulang. VPS yang mati tidak bisa melapor sendiri; `GET /healthz` disediakan untuk pemantau luar bila pemilik mau memasangnya.

## 7. Alur unggah tanpa dobel dan tanpa hilang

1. STB: `POST /api/edge/uploads` berisi `segment_uid` (acak, dibuat agen sekali per segmen dan disimpan di samping file), kamera, waktu mulai, durasi, ukuran, dan md5.
2. VPS mencatat baris unik per `segment_uid` (bukan waktu mulai, karena jam STB bisa salah dan berulang), meminta ID file ke Drive **di awal**, membuka sesi unggah di `Root/{workspace}/{kamera}/{YYYY-MM-DD}/`, dan membalas alamat unggah. Bila rekaman sudah lengkap, dibalas `ready`.
3. STB mengirim file langsung ke Drive. Putus di tengah: lanjut dari byte terakhir. Sesi kedaluwarsa: minta lagi.
4. STB: `.../complete`. VPS mencocokkan ukuran dan md5 dengan Drive. Cocok menjadi `ready`; tidak cocok, file dihapus dan diulang.
5. STB menghapus file lokal **hanya setelah** `ready`.

File lokal itu sendiri adalah antreannya, jadi folder `pending_webhooks/` di v3.1 tidak diperlukan. Karena ID ditentukan di awal, pengulangan tidak membuat file ganda.

## 8. Aplikasi

**Tampilan mengikuti aplikasi CCTV pada umumnya (P)**, agar pemakai tidak perlu belajar lagi. Diterjemahkan menjadi **(U)**:
- Tema gelap di ketiga aplikasi; video menjadi bagian terbesar layar.
- Daftar gedung dan kamera berbentuk pohon di kiri, dengan titik hijau (hidup) atau merah (mati) **dan** teks statusnya.
- Kotak kamera rapat, nama kamera dan jam di atas gambar, tombol susunan 1, 2, 4, 6, 9, 12, dan 16 kamera, klik ganda untuk layar penuh.
- Rekaman: garis waktu 24 jam di bawah video. Bagian berisi rekaman berwarna, bagian kosong polos, garis penanda menunjukkan posisi putar.
- HP: daftar kamera dengan gambar, tab bawah Pantau / Rekaman / Akun.

**Desain antarmuka (P):** UI dibuat sebagai canvas artifact Claude Design dengan gaya sendiri, bukan design system Al Akhyar. Layar pantau multikamera web, HP, dan TV [sudah disetujui](https://claude.ai/artifact/4mUbtKbpiBHhFoduHoV7PD) (2026-12-27): latar gelap `#0E1113`, sorot `#F2A93B`, huruf IBM Plex Sans. Halaman lain (Rekaman, Kelola, masuk) belum digambar; sementara mengikuti sketsa di bab ini dan gaya yang sama.

### 8.1 Web dashboard (`web-dashboard`)
HTML, Tailwind, dan JS biasa. CSS dibangun lebih dulu, tanpa CDN **(U)**.

```text
+----------------------------------------------------------+
| CCTV   Pantau  Rekaman  Kelola            Perangkat  Akun |
+------------+---------------------------------------------+
| Gedung 1 o | [kamera] [kamera]     1 2 4 6 9 12 16     |
| Gedung 2 o | [kamera] [kamera]                           |
| Gedung 3 x |  mati 12 menit          <  halaman 1/3  >  |
+------------+---------------------------------------------+
```

- **Pantau:** pilih gedung, pilih susunan, klik untuk penuh dan bersuara. Kotak kecil tanpa suara.

**Susunan multikamera (P)**, berlaku di web, HP, dan TV:

| Kamera per halaman | 1 | 2 | 4 | 6 | 9 | 12 | 16 |
|---|---|---|---|---|---|---|---|
| Layar mendatar (kolom x baris) | 1x1 | 2x1 | 2x2 | 3x2 | 3x3 | 4x3 | 4x4 |
| Layar tegak (HP) | 1x1 | 1x2 | 2x2 | 2x3 | 3x3 | 3x4 | 4x4 |

- Kamera lebih banyak dari susunan: dibagi per halaman, pindah dengan geser **(P)**, tombol panah, tombol keyboard, atau remote. Nomor halaman selalu terlihat.
- Hanya kamera di halaman yang tampak yang diputar; halaman lain berhenti, agar upload gedung dan perangkat tidak terbebani **(U)**.
- Ganti susunan: kamera pertama yang sedang tampak tetap tampak. Pilihan susunan diingat di perangkat **(U)**.
- TV dan HP murah bisa tidak sanggup memutar 9 video atau lebih sekaligus. Kotak yang gagal menampilkan pesan dan saran memakai susunan lebih kecil **(U)**.
- **Rekaman:** pilih kamera dan tanggal, garis waktu 24 jam yang menunjukkan bagian kosong, putar 1x/1,5x/2x/4x, potong klip.
- **Kelola:** gedung, kunci STB (tampil sekali), kamera, user, izin, status STB, codec kamera.
- H.265 yang tidak bisa diputar browser: tampil pesan yang menyarankan browser lain atau app HP, dan tombol unduh bila berhak. Rekaman tidak di-encode ulang di VPS karena 4 vCPU tidak cukup **(U)**. Bila codec C6N ternyata H.265, pilihan mengubah kamera ke H.264 dibahas ulang karena file menjadi lebih besar.
- Form kamera cukup diisi IP dan kode verifikasi; URL RTSP EZVIZ disusun otomatis dan tetap bisa diubah.

### 8.2 App HP (`android-app/mobile`)
Kotlin, Jetpack Compose, Media3 ExoPlayer. Login, daftar kamera dan status, live, rekaman per tanggal, kecepatan 1x-4x, unduh segmen dan klip. Tidak ada menu kelola; itu di web **(U)**.

### 8.3 App TV (`android-app/tv`)
Compose for TV, Media3. Muncul di layar utama Google TV dan Android TV.

```text
+----------------------+----------------------+
| Gedung 1 - Gerbang   | Gedung 1 - Lobi      |
+----------------------+----------------------+   kiri/kanan di tepi: ganti halaman
| Gedung 2 - Parkir    | Gedung 3 - Gudang    |   OK: layar penuh + suara
+----------------------+----------------------+   Kembali: ke kotak
```

- Pasang dengan kode, lalu langsung ke tampilan 2x2. Susunan lain (1 sampai 16) dipilih dari menu; aturan halaman sama dengan web. Bawaannya 4, karena banyak TV hanya sanggup memutar beberapa video sekaligus.
- Layar tidak mati selama memantau. Stream putus: sambung ulang sendiri dan tampilkan waktu putusnya.
- Rekaman: pilih kamera dan tanggal, putar dan seek dengan remote.
- Semua layar bisa dipakai hanya dengan tombol arah, OK, dan Kembali.

HP dan TV berbagi modul `android-app/core` (API, sesi, player). Android minimum 8.0 **(U)**.

### 8.4 Aplikasi desktop Windows/macOS (nanti)

Ditunda atas permintaan pemilik **(P, 27 Des 2026)**: dikerjakan sesudah web terpasang dan aplikasi HP serta TV beres.

- Rencana: Tauri 2 (stabil terbaru saat dicatat 2.13.1; 3.0 masih alpha) sebagai bungkus tipis yang membuka web dashboard dari server, sehingga tidak ada tampilan kedua yang harus dirawat **(U)**.
- Pemasang macOS dibangun di Mac. Pemasang Windows sebaiknya dibangun di mesin Windows atau runner Windows.
- Tanpa sertifikat penandatanganan, Windows dan macOS menampilkan peringatan saat pertama dibuka.
- Sementara itu web bisa dipasang sebagai aplikasi dari browser: Chrome atau Edge "Install page as app", Safari "Add to Dock".

## 9. Data (MariaDB)

Semua waktu disimpan UTC. Ditampilkan memakai zona waktu gedung, bawaan `Asia/Jakarta` **(U)**.

| Tabel | Kolom penting |
|---|---|
| `users` | `name`, `email` unik, `password_hash`, `is_super_admin`, `disabled_at` |
| `sessions` | `user_id`, `token_hash` unik, `kind` (web/mobile/tv), `device_name`, `last_used_at`, `expires_at` |
| `workspaces` | `slug` unik dan tidak bisa diubah, `name`, `timezone`, `edge_key_hash` |
| `cameras` | `workspace_id`, `camera_code`, `name`, `rtsp_url`, `rtsp_sub_url`, `is_active`, `main_codec`, `sub_codec`, `last_recording_at`, `last_error`; unik (`workspace_id`, `camera_code`) |
| `workspace_permissions` | `user_id`, `workspace_id`, `role`, `can_download` |
| `camera_permissions` | `user_id`, `camera_id`, `can_download` |
| `recordings` | `segment_uid` unik, `camera_id`, `started_at`, `duration_ms`, `file_size`, `md5`, `gdrive_file_id` unik, `status` (uploading/ready), `time_uncertain`, `uploaded_at`; indeks (`camera_id`, `started_at`) |
| `node_status` | `workspace_id`, data heartbeat, `last_seen_at` |
| `alerts` | `kind` dan `subject` (gedung, kamera, atau sistem) unik bersama, `alerted_at` |

Kamera yang punya rekaman tidak dihapus dari database, hanya dinonaktifkan, sampai rekamannya habis masa simpan. `rtsp_url` hanya menerima skema `rtsp://`.

## 10. Tes tanpa kamera asli

- **Kamera palsu:** FFmpeg dan MediaMTX menyiarkan RTSP buatan. Variasi: H.264, H.265, tanpa suara, suara G.711, dan putus tiba-tiba.
- **Drive palsu** untuk tes otomatis. Drive asli dites sekali di awal Tahap 1 dengan akun pemilik.
- **Ujian tahan banting:** matikan paksa agen saat merekam, putus VPS, putus di tengah unggah, disk penuh, kirim ulang permintaan yang sama.
- **Ujian izin:** tabel di 6.2 menjadi tes untuk setiap endpoint, termasuk live dan sesi TV.
- App HP dan TV dites di emulator.

### Yang tetap butuh orang di gedung
Menyalakan RTSP di aplikasi EZVIZ (Settings > LAN Live View > Start Scanning > kamera > gir > Local Server Settings), mematikan Image Encryption, memberi IP tetap, memasang Armbian ke STB, memasang disk, dan menjalankan satu skrip pasang. Setelah WireGuard tersambung, sisanya bisa dari jauh.

Menambah gedung juga berarti menambah peer WireGuard dan aturan MediaMTX di VPS. Itu langkah manual dengan panduan, bukan tombol di web **(U)**, karena hanya ada 4 gedung.

**Risiko terbesar:** sebagian kamera EZVIZ tidak punya tombol RTSP. Satu kamera sebaiknya diperiksa orang di gedung secepatnya. Hasilnya menjadi syarat Tahap 8, bukan Tahap 1-7, karena sistem berjalan dengan kamera RTSP apa pun. Bila C6N tidak bisa RTSP, kameranya yang diganti, bukan sistemnya.

## 11. Struktur repo

```text
go-nvr/
├── PRD_Master_CCTV_Platform_v3.2.md
├── database/schema.sql
├── edge-stb-agent/      Go, linux/arm64
├── vps-backend/         Go, linux/amd64
├── web-dashboard/
├── android-app/         core/  mobile/  tv/
├── testkit/             kamera palsu
├── deploy/              WireGuard, MediaMTX, Caddy, systemd
└── docs/                panduan pasang, rencana
```

Kode Go dibagi per tanggung jawab dalam paket kecil, bukan satu `main.go`.

## 12. Tahap kerja

| Tahap | Isi | Lolos bila |
|---|---|---|
| 1. Satu kamera sampai playback | Skema, login, agen merekam, unggah, playback web sederhana | Kamera palsu terekam, naik ke Drive asli, bisa di-seek di browser |
| 2. Tahan banting | Antrean, disk penuh, jam, heartbeat, hapus 30 hari | Ujian tahan banting bab 10 lolos |
| 3. Akses dan kelola | User, gedung, kamera, izin, perangkat, halaman Kelola | Ujian izin lolos |
| 4. Live di web | WireGuard, MediaMTX, Caddy, halaman Pantau | Tanpa izin ditolak; H.264 dan H.265 tampil bersuara |
| 5. Klip dan alert | Klip lintas segmen, Telegram | Klip benar; satu kejadian satu alert |
| 6. App HP | `core` dan `mobile` | Live, rekaman, klip jalan di emulator |
| 7. App TV | `tv` dan kode pasang | Semua layar bisa dengan remote; akses dicabut, gambar berhenti |
| 8. Pasang di gedung | Satu gedung dulu, lalu tiga lainnya | 4 gedung stabil 7 hari |
| 9. Desktop (nanti) | Aplikasi Windows/macOS dengan Tauri | Masuk, pantau, dan rekaman jalan dari aplikasi terpasang |

Tiap tahap menghasilkan sesuatu yang bisa dipakai dan punya rencana rinci sendiri.

## 13. Yang diperlukan dari pemilik

| Kapan | Apa |
|---|---|
| Tahap 1 | Project Google Cloud dengan OAuth **Desktop App**, scope `drive.file`, status **In production** (status Testing membuat token mati tiap 7 hari), dan login sekali |
| Tahap 4 | Akses VPS dan nama domain |
| Tahap 5 | Bot Telegram dan ID chat |
| Secepatnya | Satu orang di gedung untuk memeriksa satu kamera, jumlah kamera per gedung, kecepatan upload tiap gedung, model STB, dan ukuran disknya |

## 14. Diserahkan ke pembangun

Nama paket, tata letak detail dan warna UI, bentuk pesan error, ukuran potongan unggah, pustaka HLS dan WebRTC di web, serta parameter FFmpeg yang tidak disebut di sini.
