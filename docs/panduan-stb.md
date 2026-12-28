# Panduan pasang STB NETRA

Untuk server **netra.alakhyar.sch.id**. Tidak perlu WireGuard, tidak perlu membuka port di gateway Ruijie.

> Belum pernah dicoba di STB atau kamera EZVIZ asli. Yang sudah diuji: alur dengan kamera tiruan, dan skrip pasang dengan perintah sistem tiruan. Pasang **satu** STB dengan 4-8 kamera dulu, pantau seminggu, baru lanjut.

## Siapa mengerjakan apa

| Pemilik (cukup dari HP) | Teknisi di sekolah |
|---|---|
| Buat gedung dan kamera di web | Pasang Armbian di STB |
| Kirim **Kunci STB** ke teknisi | Pasang HDD |
| Periksa hasil di web | Pasang agen NETRA |

Kunci STB itu rahasia. Kirim lewat pesan pribadi, jangan di grup. Kalau bocor, tekan **Kunci STB baru** di web.

## 1. Yang perlu disiapkan

- STB **64 bit** yang bisa dipasangi Armbian berbasis **Debian 12** atau lebih baru (atau Ubuntu 24.04).
- HDD eksternal, sebaiknya punya listrik sendiri. **Isinya akan dihapus.**
- Kabel LAN. STB satu jaringan (VLAN) dengan kamera, di belakang gateway Ruijie.
- Internet di gedung.

### Membeli STB bekas IndiHome

Beli **satu unit dulu**. Tanyakan ke penjual sebelum membayar:

| Tanya | Yang benar |
|---|---|
| Model | HG680P atau B860H (chip Amlogic S905X) |
| RAM | 2 GB |
| Armbian berbasis apa | **Debian 12 (bookworm)** atau Ubuntu 24.04, polos tanpa desktop |
| LAN dan USB | jalan, sudah dites |
| Kelengkapan | adaptor listrik ikut |

- Debian 11 atau Ubuntu 22.04 **jangan dibeli**: FFmpeg-nya terlalu tua dan skrip pasang menolak.
- **CasaOS tidak perlu.** Agen NETRA menyala sendiri. CasaOS hanya menambah beban dan bisa memasang HDD ke folder lain.
- Barang bekas bisa berbeda dari spesifikasi. Sesudah sampai, cek `free -h` (RAM) dan `uname -m` (harus `aarch64`).

Spesifikasi model menurut [database ophub/amlogic](https://github.com/ophub/amlogic-s9xxx-armbian): 2 GB RAM, LAN 100 Mbps.

### Satu STB cukup untuk berapa kamera?

Perkiraan sekitar **8 kamera**, belum diukur.

| Gedung | Kamera | Saran |
|---|---|---|
| SMP-SMA | 30-40 | mini PC (Intel N100), atau beberapa STB |
| SD | 20-30 | mini PC, atau beberapa STB |
| SD-Yayasan | 10 | 1-2 STB |
| TK | 20 | mini PC, atau 3 STB |

Satu "gedung" di web hanya punya **satu** Kunci STB. Kalau satu gedung memakai dua STB, buat dua gedung (misalnya `smp-sma` dan `smp-sma-2`), lalu satukan kameranya lewat **Kelompok**.

### Ukuran HDD

Pada 0,5 Mbps, satu kamera memakai sekitar 5,4 GB sehari. Delapan kamera: sekitar 43 GB sehari, jadi HDD 1 TB menampung kira-kira 3 minggu. Kalau sisa disk di bawah 10%, rekaman tertua dibuang.

## 2. Siapkan kamera (teknisi)

Di aplikasi EZVIZ, untuk tiap kamera:

1. **Settings > LAN Live View > Start Scanning >** pilih kamera **> ikon gir > Local Server Settings**, nyalakan **RTSP**.
2. Matikan **Image Encryption**.
3. Pastikan video kedua (sub-stream) memakai **H.264**, bukan H.265. Tanpa itu live tidak muncul.
4. Di gateway Ruijie, kunci IP kamera (**DHCP reservation**).

Kirim ke pemilik: nama tempat, IP, dan **kode verifikasi** di stiker tiap kamera.

## 3. Daftarkan di web (pemilik)

1. Buka `https://netra.alakhyar.sch.id` > **Kelola**.
2. Di **Gedung siap pakai**, pilih gedungnya, lalu **Simpan**. IP WireGuard **kosongkan**.
3. **Salin Kunci STB.** Hanya tampil satu kali.
4. **+ Tambah kamera** untuk tiap kamera:
   - Nama: `gerbang-depan`, `parkir-motor`, `kelas-7a` (supaya mudah masuk Kelompok).
   - Kode: huruf kecil, angka, tanda hubung.
   - IP kamera dan kode verifikasi.

## 4. Siapkan STB (teknisi)

Pasang Armbian sesuai petunjuk untuk **model STB** yang dipakai (tiap model berbeda, tidak dibahas di sini). Lalu periksa:

```bash
uname -m
```

Harus `aarch64`.

```bash
cat /etc/os-release
```

Harus Debian 12 (bookworm) atau lebih baru, atau Ubuntu 24.04.

```bash
sudo timedatectl set-ntp true
```

```bash
timedatectl
```

Harus ada `System clock synchronized: yes`. Jam salah membuat tanggal rekaman salah.

## 5. Pasang HDD

Lihat nama HDD:

```bash
lsblk -f
```

Contoh di bawah memakai `/dev/sda1`. **Periksa lagi: perintah ini menghapus seluruh isinya.**

```bash
sudo mkfs.ext4 /dev/sda1
```

```bash
sudo blkid /dev/sda1
```

Salin angka UUID, lalu tambahkan satu baris ini ke `/etc/fstab` (`sudo nano /etc/fstab`):

```text
UUID=isi-uuid-di-sini /mnt/storage ext4 defaults,nofail,noatime 0 2
```

```bash
sudo mkdir -p /mnt/storage
```

```bash
sudo mount /mnt/storage
```

## 6. Pasang agen NETRA

Salin berkas `cctv-rilis.tar.gz` ke STB (flashdisk, atau `scp`). Lalu:

```bash
tar -xzf cctv-rilis.tar.gz
```

```bash
cd cctv-rilis
```

```bash
sudo deploy/pasang-stb.sh /mnt/storage/cctv
```

Skrip bertanya dua hal:

| Pertanyaan | Jawab |
|---|---|
| Alamat server | `https://netra.alakhyar.sch.id` |
| Kunci STB | tempel kunci dari pemilik (tidak tampil di layar) |

Skrip mengunduh FFmpeg, jadi STB harus tersambung internet.

## 7. Periksa

Uji satu kamera dari STB (ganti `KODE` dan IP):

```bash
/opt/cctv/cctv-agent probe 'rtsp://admin:KODE@192.168.1.20:554/h264/ch1/main/av_stream'
```

Berhasil bila muncul `codec:  h264` atau `hevc`.

Lihat catatan agen (keluar: Ctrl+C):

```bash
sudo journalctl -u cctv-agent -f
```

Di web, dalam beberapa menit:

- [ ] **Kelola:** STB **Hidup**, tiap kamera **Merekam**.
- [ ] **Pantau:** gambar live muncul.
- [ ] Cabut listrik STB, nyalakan lagi: STB hidup dan merekam sendiri.

## 8. Rekaman belum bisa diputar sampai Google Drive disambungkan

Saat ini server memakai `DRIVE_OFF=1`. Akibatnya:

- STB **tetap merekam** dan menyimpan di HDD.
- Halaman **Rekaman** masih kosong.
- **Antrean unggah** terus naik. Itu normal.

Sesudah Drive disambungkan, antrean diunggah sendiri. Buat dua berkasnya dengan [panduan-google-drive.md](panduan-google-drive.md) (perlu laptop), lalu di server netra:

1. Taruh `client_secret.json` dan `token.json` di `~/netra/`, lalu `chmod 600` keduanya.
2. Hapus baris `DRIVE_OFF=1` di `~/netra/server.env`.
3. `pkill netra-server`; server menyala lagi sendiri dalam semenit.

Jangan kirim isi kedua berkas itu lewat chat.

## Bila ada masalah

| Gejala | Yang dicek |
|---|---|
| Skrip menolak: "ada di disk sistem" | HDD belum terpasang: ulangi bagian 5 |
| "perlu FFmpeg 5 atau lebih baru" | Armbian terlalu lama |
| STB tidak muncul di web | Internet STB; `sudo journalctl -u cctv-agent` |
| Catatan agen menyebut `401` | Kunci STB salah: ubah `/etc/cctv-agent/config.json`, lalu `sudo systemctl restart cctv-agent` |
| Kamera **Tidak merekam** | Pesan di bawah nama kamera; RTSP menyala; Image Encryption mati; IP dan kode benar |
| Merekam, tetapi live tidak muncul | Sub-stream harus H.264 |
| "Jam STB belum pasti" | `timedatectl` |
