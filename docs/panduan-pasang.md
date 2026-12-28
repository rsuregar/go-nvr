# Panduan pasang NETRA

Urutannya: periksa satu kamera, hitung ruang Drive, pasang VPS, lalu pasang gedung satu per satu.

> Belum pernah dicoba di VPS, STB, kamera EZVIZ, atau Google Drive asli. Yang sudah diuji: seluruh alur dengan kamera dan Drive tiruan, dan skrip pasang dengan perintah sistem tiruan. Pasang satu gedung dulu dan pantau seminggu.

## 0. Periksa satu kamera dulu

Ini menentukan jadi tidaknya. Lakukan sebelum membeli STB atau menyewa VPS.

1. Di aplikasi EZVIZ: **Settings > LAN Live View > Start Scanning > pilih kamera > ikon gir > Local Server Settings**, lalu nyalakan RTSP.
2. Matikan **Image Encryption** untuk kamera itu.
3. Catat **kode verifikasi** di stiker kamera dan IP kamera.
4. Dari laptop di jaringan yang sama (perlu FFmpeg):

```bash
ffprobe -rtsp_transport tcp 'rtsp://admin:KODE@192.168.1.20:554/ch1/main'
```

Berhasil bila muncul baris `Video: h264` atau `Video: hevc`.

Bila menu RTSP tidak ada, perbarui firmware kamera. EZVIZ menulis C6N mendukung ONVIF mulai firmware V5.3.2 build 231228 ([FAQ EZVIZ](https://support.ezviz.com/faq/article/Whether-EZVIZ-devices-support-ONVIF-protocol)). Bila tetap tidak bisa, kameranya yang diganti; sistem ini jalan dengan kamera RTSP apa pun.

## 1. Hitung ruang Drive

Ukur bitrate kamera asli, satu menit:

```bash
ffmpeg -rtsp_transport tcp -i 'rtsp://admin:KODE@192.168.1.20:554/ch1/main' -t 60 -c copy -y uji.mp4 && ls -l uji.mp4
```

Ukuran berkas (byte) dikali 1440 = pemakaian satu kamera sehari.

| Bitrate per kamera | Per kamera per hari | 80 kamera per hari | 100 kamera per hari | Hari yang muat di 15 TB (80 / 100 kamera) |
|---|---|---|---|---|
| 0,5 Mbps | 5,4 GB | 432 GB | 540 GB | 34 / 27 |
| 1 Mbps | 10,8 GB | 864 GB | 1,08 TB | 17 / 13 |
| 1,4 Mbps | 15 GB | 1,2 TB | 1,5 TB | 12 / 10 |

Google membatasi unggahan **750 GB per akun per hari** ([batas Workspace](https://support.google.com/a/answer/172541)). Di atas sekitar 0,7 Mbps untuk 100 kamera, unggahan tidak akan terkejar berapa pun ruang Drive-nya. Turunkan definisi atau bitrate di aplikasi EZVIZ, pakai H.265, lalu ukur lagi.

Internet gedung juga harus kuat mengunggah: jumlah kamera dikali bitrate, ditambah cadangan. Contoh 40 kamera × 0,5 Mbps = 20 Mbps **upload** terus-menerus.

Bila Drive hampir penuh (95%), rekaman tertua dihapus lebih awal dari 30 hari.

## 2. Yang perlu disiapkan

| | |
|---|---|
| VPS | Ubuntu 24.04 atau Debian 12, x86_64, 4 vCPU, 8 GB RAM, IP publik |
| Domain | misalnya `cctv.sekolah.sch.id`, record A ke IP VPS |
| Per gedung | STB Armbian 64 bit (sekitar 8 kamera, belum diukur) atau mini PC Intel N100, ditambah HDD eksternal |
| Kamera | IP tetap (atur *DHCP reservation* di gateway Ruijie) |
| Google | akun Workspace Edu dengan ruang 10-15 TB |

Buat paket pasang di komputer yang punya kode ini (perlu Go 1.26):

```bash
deploy/bangun.sh
```

Hasilnya `dist/cctv-rilis.tar.gz`. Salin ke VPS dan ke tiap STB, lalu buka:

```bash
tar -xzf cctv-rilis.tar.gz && cd cctv-rilis
```

## 3. VPS

### 3.1 Firewall

Buka: TCP 22, 80, 443; UDP 51820 (WireGuard) dan 8189 (video live). Di panel penyedia VPS juga. Bila memakai `ufw`, tambahkan `sudo ufw allow in on wg0`.

### 3.2 WireGuard

```bash
sudo apt update && sudo apt install -y wireguard
```

```bash
sudo sh -c 'cd /etc/wireguard && umask 077 && wg genkey | tee vps.key | wg pubkey > vps.pub'
```

Salin `deploy/wireguard/vps-wg0.conf.example` ke `/etc/wireguard/wg0.conf`, isi `PrivateKey` dengan isi `vps.key`. Hapus blok `[Peer]` gedung yang belum ada. Lalu:

```bash
sudo chmod 600 /etc/wireguard/wg0.conf && sudo systemctl enable --now wg-quick@wg0
```

### 3.3 Pasang server

```bash
sudo deploy/pasang-vps.sh cctv.sekolah.sch.id
```

Skrip memasang MariaDB, FFmpeg, Caddy, MediaMTX, dan server. Aman dijalankan lagi untuk memperbarui.

### 3.4 Google Drive

Ikuti [panduan-google-drive.md](panduan-google-drive.md) di laptop, lalu salin `client_secret.json` dan `token.json` ke `/var/lib/cctv/` di VPS:

```bash
sudo chown cctv:cctv /var/lib/cctv/*.json && sudo chmod 600 /var/lib/cctv/*.json
```

```bash
sudo cctv drive-check
```

### 3.5 Akun pertama, lalu nyalakan

```bash
sudo cctv create-admin --name "Nama Anda" --email anda@sekolah.sch.id
```

```bash
sudo systemctl restart cctv-server
```

Buka `https://cctv.sekolah.sch.id` dan masuk.

### 3.6 Peringatan Telegram (disarankan)

1. Di Telegram, buka **@BotFather**, kirim `/newbot`, simpan tokennya.
2. Kirim satu pesan ke bot itu.
3. Buka `https://api.telegram.org/botTOKEN/getUpdates` di browser dan catat angka `chat.id`.
4. Isi `TELEGRAM_TOKEN` dan `TELEGRAM_CHAT_ID` di `/etc/cctv/server.env`.

```bash
sudo cctv alert-test
```

```bash
sudo systemctl restart cctv-server
```

Server tidak bisa melapor bila VPS-nya sendiri mati. Untuk itu daftarkan `https://cctv.sekolah.sch.id/healthz` ke layanan pemantau luar.

## 3b. VPS yang sudah memakai CloudPanel

Pakai cara ini sebagai pengganti bagian 3 bila server sudah menjalankan situs lain lewat CloudPanel. Tanpa `sudo`: program dan database-nya tinggal di `~/netra` milik akun situs dan dinyalakan `crontab`-nya. Tidak perlu WireGuard dan tidak perlu membuka port.

1. Di CloudPanel: **Add Site → Create a Reverse Proxy**, domain `netra.alakhyar.sch.id`, Reverse Proxy Url `http://127.0.0.1:8888` (port lain boleh asal kosong), pasang sertifikatnya, dan beri kunci SSH untuk akun situs.
2. Di Mac: `deploy/kirim-cloudpanel.sh netra 8888 email@pemilik` (`netra` = tujuan ssh akun situs).
3. Sekitar semenit kemudian server menyala. Link "buat kata sandi" pemilik ada di `~/netra/link-sandi.txt` (berlaku 24 jam).

Database-nya MySQL tersendiri (`~/netra/db`, sekitar 160 MB memori), tanpa sandi, hanya lewat soket yang cuma bisa dibuka akun itu. Ia **tidak ikut cadangan CloudPanel**: cadangannya sendiri dibuat tiap hari di `~/netra/cadangan` (tujuh terakhir). Salin sesekali ke luar server.

Memperbarui: `deploy/kirim-cloudpanel.sh netra`. Lupa kata sandi atau link kedaluwarsa: hapus `link-sandi.txt`, lalu `pkill netra-server`; cron menyalakannya lagi dengan link baru. Bila tidak menyala, lihat `~/netra/server.log` dan `~/netra/db.log`.

Google Drive belum disambungkan (`DRIVE_OFF=1` di `server.env`), jadi rekaman belum disimpan.

### Nonton langsung (live)

Sekali saja: `deploy/kirim-cloudpanel.sh netra --live`. Skrip mengunduh MediaMTX (sidik jarinya diperiksa), menaruhnya di `~/netra`, membuat rahasia di `server.env`, lalu menyalakannya lewat cron yang sama. Kalau port 8554, 8885, 8889, 9997, atau 8189 sudah dipakai program lain, live tidak dinyalakan.

- STB menyiarkan lewat pintu HTTPS server, langsung ke alamat IP-nya (tidak lewat Cloudflare). Di Kelola, **kosongkan IP WireGuard** dan lewati bagian 4.4.
- Sub-stream kamera harus **H.264**: versi ubahan H.264 tidak dibuat di server bersama.
- Gambar WebRTC berjalan langsung antara server dan penonton di UDP 8189, tanpa port masuk yang dibuka. Di jaringan yang ketat pemutar memakai HLS (telat beberapa detik), yang lewat Cloudflare; aturan Cloudflare membatasi video lewat CDN-nya.
- Aplikasi HP dan TV juga memakai WebRTC, dengan HLS sebagai cadangan. Berlaku untuk APK yang dibangun sesudah perubahan ini.
- Mematikan live: hapus `~/netra/mediamtx`, hapus baris `LIVE_`, `MEDIAMTX_`, dan `MTX_` di `server.env`, lalu `pkill mediamtx` dan `pkill netra-server`.

Di belakang Cloudflare, CloudPanel sudah meneruskan alamat asli pengunjung, jadi tidak perlu mengubah Vhost. Batas salah masuk: 5 kali per akun dari satu alamat, 20 kali per alamat, dan 50 kali per akun dari semua alamat, dalam 15 menit.

## 4. Gedung

Memakai server netra? Ikuti [panduan-stb.md](panduan-stb.md), bukan bagian ini.

IP WireGuard yang dipakai:

| Gedung | IP |
|---|---|
| SMP-SMA | 10.10.0.11 |
| SD | 10.10.0.12 |
| SD-Yayasan | 10.10.0.13 |
| TK | 10.10.0.14 |

### 4.1 Di web

Menu **Kelola > Tambah gedung**, isi IP WireGuard sesuai tabel. **Kunci STB tampil satu kali**; salin. Lalu **Tambah kamera**: IP kamera dan kode verifikasi.

Sesudah kamera terdaftar, Super Admin bisa membuat **Kelola > Kelompok**: daftar kamera dari gedung mana saja (misalnya "Parkir"), lalu memberi akses lihat ke kelompok itu lewat **Bagikan akses**. Di **Beri akses**, beberapa kelompok bisa dicentang sekaligus untuk satu orang.

### 4.2 HDD di STB

`lsblk -f` menunjukkan nama HDD. Perintah format **menghapus seluruh isinya**; pastikan itu HDD yang benar, bukan kartu SD sistem.

```bash
sudo mkfs.ext4 /dev/sda1
```

Ambil UUID-nya (`sudo blkid /dev/sda1`), lalu tambahkan ke `/etc/fstab`:

```text
UUID=isi-uuid-di-sini /mnt/storage ext4 defaults,nofail,noatime 0 2
```

```bash
sudo mkdir -p /mnt/storage && sudo mount /mnt/storage
```

### 4.3 Pasang agen

```bash
sudo deploy/pasang-stb.sh /mnt/storage/cctv
```

Isikan alamat server dan kunci STB. Skrip menolak bila folder itu bukan di HDD. Bila suatu saat HDD gagal terpasang, agen sengaja tidak jalan dan Telegram melapor STB hilang.

Periksa satu kamera dari STB:

```bash
/opt/cctv/cctv-agent probe 'rtsp://admin:KODE@192.168.1.20:554/ch1/main'
```

```bash
sudo journalctl -u cctv-agent -f
```

### 4.4 WireGuard di STB (untuk live)

```bash
sudo apt install -y wireguard
```

```bash
sudo sh -c 'cd /etc/wireguard && umask 077 && wg genkey | tee stb.key | wg pubkey > stb.pub'
```

Salin `deploy/wireguard/stb-wg0.conf.example` ke `/etc/wireguard/wg0.conf`, isi kunci, domain, dan IP gedung.

```bash
sudo chmod 600 /etc/wireguard/wg0.conf && sudo systemctl enable --now wg-quick@wg0
```

Di **VPS**, tambahkan `[Peer]` gedung itu (isi `stb.pub`) ke `wg0.conf`, lalu muat tanpa memutus yang lain:

```bash
sudo bash -c 'wg syncconf wg0 <(wg-quick strip wg0)'
```

Uji dari VPS: `ping 10.10.0.11`. Sesudah tersambung, STB bisa diurus dari jauh lewat VPS: `ssh pengguna@10.10.0.11`.

## 5. Aplikasi HP dan TV

**Aplikasi belum dicoba di HP atau TV sungguhan.** Kodenya ada di `android-app/`. Aplikasi HP dan TV lulus uji alur di emulator.

Bangun di Mac (perlu Java 21 dan Android SDK):

```bash
gradle -p android-app :mobile:assembleDebug :tv:assembleDebug
```

APK-nya ada di `android-app/mobile/build/outputs/apk/debug/` dan `android-app/tv/build/outputs/apk/debug/`. Itu APK uji.

APK bertanda tangan juga dibuat di Mac. Sekali saja, buat kunci tanda tangan, lalu **cadangkan berkas dan sandinya**:

```bash
deploy/buat-kunci-android.sh
```

Tiap rilis (angka versi naik), APK dibangun lalu diunggah ke GitHub Release:

```bash
deploy/rilis-android.sh 1.0.0
```

GitHub Actions tidak jalan sendiri lagi (hemat kuota); bila perlu, jalankan manual dari tab **Actions**.

Pasang APK `mobile` di HP dan APK `tv` di TV. Isi alamat server `https://cctv.sekolah.sch.id`.

TV tidak meminta sandi: TV menampilkan kode, Anda membuka `https://cctv.sekolah.sch.id/pair` di HP atau laptop yang sudah masuk, mengetik kodenya, lalu menyetujui. TV hanya bisa menonton. Cabut aksesnya di menu **Perangkat**.

## 6. Periksa sesudah dipasang

- Menu Kelola: STB **hidup**, antrean tidak terus naik, `terbuang 0`.
- Menu Rekaman: rekaman muncul sekitar 6 menit sesudah agen menyala, dan bisa digeser.
- Menu Pantau: live muncul dalam beberapa detik.
- Cabut listrik STB sebentar: Telegram melapor, lalu melapor pulih.
- Cabut internet gedung 30 menit: rekaman menyusul sesudah tersambung.

## 7. Cadangan

Video ada di Drive, tetapi daftarnya ada di database VPS. Cadangkan tiap minggu, simpan di luar VPS (berisi hash sandi, jaga kerahasiaannya):

```bash
sudo sh -c 'umask 077 && mariadb-dump cctv | gzip > /root/cctv-db.sql.gz'
```

Cadangkan juga `/etc/cctv/server.env` dan `/var/lib/cctv/*.json`.

## Bila ada masalah

| Gejala | Lihat |
|---|---|
| Web tidak terbuka | `sudo journalctl -u caddy -u cctv-server`; apakah domain sudah mengarah ke VPS |
| Server mati terus | `sudo journalctl -u cctv-server`; biasanya `token.json` belum ada atau bukan milik `cctv` |
| STB tidak pernah terhubung | `sudo journalctl -u cctv-agent` di STB; kunci atau alamat salah |
| Kamera merah di Kelola | pesan error di bawah namanya; cek IP, kode, dan RTSP |
| Live tidak muncul, rekaman jalan | `wg show` di kedua sisi; IP WireGuard gedung di Kelola; `sudo journalctl -u mediamtx` |
| Live muncul di HLS tetapi tidak WebRTC | UDP 8189 belum terbuka |
| Antrean unggah terus naik | internet gedung kurang, atau batas 750 GB per hari tercapai |

Mengganti alamat server atau kunci di STB: ubah `/etc/cctv-agent/config.json`, lalu `sudo systemctl restart cctv-agent`.
