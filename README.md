# NETRA

CCTV multi-gedung Al Akhyar Islamic School. See to Protect.

Rekaman kamera di tiap gedung diunggah ke Google Drive dan diputar lewat web.
Spesifikasi: [PRD v3.2](PRD_Master_CCTV_Platform_v3.2.md). Yang sudah jadi: Tahap 1 (rekam, unggah, putar ulang di web), Tahap 2 (tahan banting), dan Tahap 3 (user, gedung, kamera, izin).

| Folder | Isi |
|---|---|
| `vps-backend/` | Server: API, database, penghubung ke Drive |
| `edge-stb-agent/` | Agen di STB: rekam, rapikan, unggah |
| `web-dashboard/` | Halaman web (`public/` yang disajikan) |
| `database/` | Skema MariaDB |
| `testkit/` | Database tes, kamera palsu, uji ujung ke ujung |

## Memasang

[Panduan pasang](docs/panduan-pasang.md): VPS, STB per gedung, kamera EZVIZ, aplikasi HP dan TV. Paket pasang dibuat dengan `deploy/bangun.sh`.

## Menjalankan tes

Perlu Go 1.26, FFmpeg 5+, MediaMTX, MariaDB, Node, `jq`, `curl`, `htpasswd`.

```bash
(cd vps-backend && ../testkit/testdb.sh go test ./...)
(cd edge-stb-agent && go test ./...)
(cd web-dashboard && node --test)
testkit/e2e.sh              # kamera H.264 + AAC, sekitar 4 menit
testkit/e2e.sh h265 g711    # kamera H.265 + G.711
testkit/e2e.sh --keep       # biarkan menyala untuk dicoba di browser
testkit/uji-pasang.sh       # skrip pasang, dengan perintah sistem tiruan
```

## Menghubungkan Google Drive

Langkah rinci: [panduan Google Drive](docs/panduan-google-drive.md).

1. Di Google Cloud Console buat proyek, aktifkan **Google Drive API**.
2. Layar persetujuan OAuth: status **In production** (status *Testing* membuat token mati setelah 7 hari).
3. Scope: `https://www.googleapis.com/auth/drive.file` (server hanya bisa melihat file buatannya sendiri).
4. Buat OAuth Client bertipe **Desktop app**, unduh sebagai `client_secret.json`.
5. Di komputer yang punya browser:

```bash
cd vps-backend
go run ./cmd/cctv-server drive-login
go run ./cmd/cctv-server drive-check
```

`drive-login` menyimpan `token.json`. Salin ke VPS, izin `600`. Kedua file itu rahasia dan tidak pernah dikirim ke STB.

Uji ujung ke ujung dengan Drive asli (hanya folder `CCTV-e2e-*` buatan tes yang dihapus):

```bash
DRIVE_CLIENT_FILE=$PWD/vps-backend/client_secret.json DRIVE_TOKEN_FILE=$PWD/vps-backend/token.json testkit/e2e.sh --real-drive --keep
```

## Server

Muat `database/schema.sql` ke database (boleh diulang), lalu:

```bash
export DB_DSN='cctv:PASSWORD@tcp(127.0.0.1:3306)/cctv'
go run ./cmd/cctv-server create-admin --name "Nama" --email anda@contoh.id
WEB_DIR=../web-dashboard/public go run ./cmd/cctv-server serve
```

Selanjutnya lewat web, menu **Kelola**:

1. Tambah gedung. Kunci STB hanya tampil sekali; isikan ke `edge_key` di pengaturan agen.
2. Tambah kamera: cukup IP dan kode verifikasi EZVIZ, URL tersusun sendiri.
3. Tambah user, lalu beri izin per gedung, per kamera, atau per kelompok.
4. Kelompok (opsional, hanya Super Admin): daftar kamera dari gedung mana saja, misalnya "Parkir". Satu kamera boleh di beberapa kelompok. Yang diberi akses kelompok melihat semua isinya, termasuk kamera yang ditambahkan belakangan.

| Peran | Boleh |
|---|---|
| Super Admin | semuanya |
| Admin gedung | kamera di gedungnya, URL RTSP, memberi izin penonton |
| Penonton | menonton; mengunduh hanya bila dicentang |

Sesi web berakhir 7 hari sejak terakhir dipakai. Menu **Perangkat** mencabut perangkat yang sedang masuk.

**Memperbarui server lama:** muat lagi `database/schema.sql`; hanya tabel yang belum ada yang dibuat. Pemasangan lewat `deploy/kirim-cloudpanel.sh` melakukannya sendiri saat server dinyalakan.

**Peringatan Telegram (opsional):** buat bot lewat @BotFather, kirim satu pesan ke bot itu, lalu isi `TELEGRAM_TOKEN` dan `TELEGRAM_CHAT_ID` (keduanya atau tidak sama sekali). Uji dengan `cctv-server alert-test`. Server memberi tahu bila STB atau kamera berhenti, antrean unggah menumpuk, token Drive ditolak, atau Drive hampir penuh.

**Pantau server dari luar:** `GET /healthz` menjawab 200 bila server dan database sehat.

Klip kejadian disusun di folder sementara sistem (`TMPDIR`); sisakan beberapa ratus MB di sana.

**Hapus otomatis:** tiap jam server menghapus permanen rekaman yang lebih tua dari `RETENTION_DAYS` (bawaan 30, paling besar 3650). Bila Drive terisi 95% atau lebih, rekaman **tertua dihapus lebih awal** sampai di bawah 95%, kecuali yang berumur kurang dari 24 jam. Ini juga berlaku bila Drive penuh oleh file lain, jadi sisakan ruang.

Pengaturan lain: `LISTEN_ADDR` (bawaan `127.0.0.1:8080`), `DRIVE_CLIENT_FILE`, `DRIVE_TOKEN_FILE`, `DRIVE_ROOT_NAME` (bawaan `NETRA`), `DRIVE_OFF=1` (jalan tanpa Google Drive; rekaman tidak disimpan).
`COOKIE_SECURE=false` hanya untuk mencoba tanpa HTTPS.

## Agen di STB

```bash
cd edge-stb-agent
make build-arm64   # hasil: bin/cctv-agent-arm64
```

Salin `config.example.json` ke `/etc/cctv-agent/config.json`, isi alamat server dan kunci STB, lalu `chmod 600`. STB perlu FFmpeg 5 atau lebih baru.

Periksa kamera saat memasang (mencetak alamat yang jalan dan codecnya):

```bash
cctv-agent probe 'rtsp://admin:KODE@192.168.1.20:554/ch1/main'
```

Saat ada gangguan, agen:

- tetap merekam dari config tersimpan (`data_dir/cameras.json`) walau server mati atau listrik baru menyala;
- melanjutkan unggahan yang putus dari byte terakhir;
- membuang potongan tertua yang belum terunggah bila sisa disk di bawah 10%, dan menghitungnya;
- memberi tanda pada rekaman bila jam belum tersinkron setelah menunggu 2 menit, lalu mengoreksi waktunya;
- melapor ke server tiap 60 detik (antrean, disk, codec, error kamera).
