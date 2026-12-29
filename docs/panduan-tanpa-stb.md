# Panduan Menjalankan NETRA Tanpa STB (Langsung di VPS)

Panduan ini adalah alternatif dari [panduan-stb.md](panduan-stb.md) bila Anda tidak memakai STB di lokasi kamera. Semua komponen (`cctv-server`, `MediaMTX`, dan `cctv-agent`) dijalankan di VPS yang sama.

## Kapan cocok dipakai?

- Jumlah kamera sedikit dan koneksi upload di lokasi kamera stabil 24/7.
- Belum ada STB / mini PC di lokasi, tetapi Anda sudah memiliki VPS dengan ruang disk dan CPU yang cukup.

## Konsekuensi yang perlu dipahami

- **Tanpa buffer offline:** jika internet lokasi putus, rekaman langsung bolong (berbeda dengan STB yang tetap merekam ke HDD lokal).
- **Upload 24/7:** semua kamera mengirim stream terus-menerus ke VPS untuk direkam (mis. 8 kamera @ 0,5 Mbps ≈ 4 Mbps upload konstan), bukan hanya saat live ditonton.
- **Disk VPS:** agen menyimpan buffer segmen di `data_dir` (`rec/` dan `outbox/`). Bila sisa disk VPS turun di bawah 10%, potongan tertua yang belum terunggah akan dibuang.

---

## 1. Pastikan VPS Bisa Mengakses RTSP Kamera

Pilih salah satu cara jaringan berikut:

### Opsi A — VPN dari Router Gedung ke VPS (Disarankan)

Hubungkan router gedung (Ruijie Reyee RG-EG / MikroTik / OpenWrt / Linux) ke VPS menggunakan **WireGuard**, lalu rute subnet LAN kamera lewat tunnel tersebut.

> **Penting untuk multi-gedung:** Pastikan subnet LAN kamera tiap gedung tidak bentrok (mis. Gedung 1 `192.168.10.0/24`, Gedung 2 `192.168.20.0/24`, dst.). Jika semua gedung sama-sama `192.168.1.0/24`, VPS tidak dapat membedakan IP kamera antar gedung tanpa penyesuaian subnet atau NAT di router.

#### 1) Di VPS (WireGuard Server)

Buat pasangan kunci di VPS (sekali saja):

```bash
sudo apt-get update && sudo apt-get install -y wireguard
umask 077
wg genkey | tee /etc/wireguard/vps.key | wg pubkey > /etc/wireguard/vps.pub
cat /etc/wireguard/vps.pub   # salin kunci publik ini untuk diisi di Ruijie
```

Contoh potongan di `/etc/wireguard/wg0.conf` pada VPS (lihat juga `deploy/wireguard/vps-wg0.conf.example`):

```ini
[Interface]
Address = 10.10.0.1/24
ListenPort = 51820
PrivateKey = KUNCI_RAHASIA_VPS

[Peer]
# Ruijie / Router Gedung 1
PublicKey = KUNCI_PUBLIK_RUIJIE_GEDUNG_1
AllowedIPs = 10.10.0.11/32, 192.168.10.0/24

[Peer]
# Ruijie / Router Gedung 2
PublicKey = KUNCI_PUBLIK_RUIJIE_GEDUNG_2
AllowedIPs = 10.10.0.12/32, 192.168.20.0/24
```

Pastikan port UDP `51820` terbuka di firewall VPS, lalu nyalakan:

```bash
sudo chmod 600 /etc/wireguard/wg0.conf
sudo systemctl enable --now wg-quick@wg0
sudo wg show
```

#### 2) Di Ruijie Reyee Gateway (ReyeeOS 2.340+)

Seri Ruijie Reyee RG-EG dengan firmware **ReyeeOS 2.340 ke atas** sudah mendukung **WireGuard VPN** langsung melalui **eWeb**.

> **Tidak harus di jaringan lokal:** Jika gateway sudah terhubung ke **Ruijie Cloud**, Anda bisa membuka **eWeb** secara jarak jauh dari **Ruijie Cloud → pilih proyek/gedung → Gateway → tombol eWeb / Web**. (Yang perlu dari LAN biasanya hanya setup awal RTSP pada aplikasi kamera EZVIZ lewat `LAN Live View`.)

Cara ini tetap jalan meski internet sekolah memakai IP dinamis atau di belakang CGNAT.

1. Buka eWeb Ruijie (lokal atau remote via Ruijie Cloud), masuk ke **VPN > WireGuard VPN > WireGuard VPN Client**.
2. Isi parameter berikut:
   - **Interface Address:** `10.10.0.11/32` (unik per gedung)
   - **Peer Public Key:** isi dengan isi file `/etc/wireguard/vps.pub` dari VPS
   - **Endpoint:** `IP_PUBLIK_VPS:51820` (atau `domain-vps:51820`)
   - **AllowedIPs / Server Subnet:** `10.10.0.1/32` *(jangan isi `0.0.0.0/0`, supaya trafik internet sekolah tidak ikut lewat VPS)*
   - **Persistent Keepalive:** `25`
3. Salin **Public Key** dari Ruijie, lalu masukkan ke `[Peer]` di `/etc/wireguard/wg0.conf` pada VPS (jalankan `sudo systemctl restart wg-quick@wg0`).
4. Pastikan routing/akses dari tunnel ke VLAN kamera diizinkan, dan IP tiap kamera dikunci dengan **DHCP Reservation** di Ruijie.
5. Jika firmware masih di bawah **ReyeeOS 2.340**, perbarui firmware terlebih dahulu agar menu WireGuard tersedia.

Dengan cara ini kamera tetap privat di LAN dan VPS bisa mengakses `rtsp://admin:KODE@192.168.10.20:554/ch1/main`.

### Opsi B — Port Forwarding + Whitelist IP

Jika router tidak mendukung VPN, forward port berbeda di router gedung ke port `554` tiap kamera (mis. `5541 -> 192.168.1.20:554`). **Wajib** batasi firewall router agar port tersebut hanya menerima koneksi dari IP publik VPS.

---

## 2. Siapkan Gedung dan Kamera di Web

1. Pastikan server VPS (`cctv-server`, MariaDB, MediaMTX) sudah berjalan.
2. Buka web dashboard > menu **Kelola**.
3. Tambah **Gedung** (mis. `gedung-utama`), lalu salin **Kunci STB** (`edge_key`).
4. Tambah **Kamera**:
   - Jika memakai VPN (Opsi A): isi IP lokal kamera dan kode verifikasi.
   - Jika memakai Port Forwarding (Opsi B): isi URL RTSP lengkap dengan IP/DDNS dan port yang di-forward.

---

## 3. Build dan Pasang `cctv-agent` di VPS

### Cara 1: Pakai paket rilis + skrip pasang

Di komputer build:

```bash
deploy/bangun.sh
```

Salin dan ekstrak `dist/cctv-rilis.tar.gz` ke VPS, lalu jalankan:

```bash
sudo deploy/pasang-agen-vps.sh /var/lib/cctv-agent
```

Skrip akan:
1. Memastikan FFmpeg 5+ terpasang.
2. Menanyakan `server_url` (boleh `https://cctv.domain-anda.com` atau lokal `http://127.0.0.1:8080`) dan `edge_key`.
3. Membuat `/etc/cctv-agent/config.json` dengan izin `600`.
4. Memasang binary `/opt/cctv/cctv-agent` dan unit [`deploy/systemd/cctv-agent-vps.service`](../deploy/systemd/cctv-agent-vps.service) (tanpa `RequiresMountsFor=` HDD eksternal).
5. Mengaktifkan dan menjalankan service `cctv-agent`.

### Cara 2: Build binary langsung untuk `amd64`

Jika hanya ingin menyalin binary agen saja:

```bash
cd edge-stb-agent
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/cctv-agent-amd64 ./cmd/cctv-agent
```

---

## 4. Uji Koneksi Kamera dan Pantau Log

Uji salah satu kamera dari VPS sebelum mengandalkan rekaman:

```bash
/opt/cctv/cctv-agent probe 'rtsp://admin:KODE@192.168.1.20:554/ch1/main'
```

Pantau log agen:

```bash
sudo journalctl -u cctv-agent -f
```

Pastikan status gedung dan kamera muncul normal di menu **Kelola** / halaman utama web dashboard.

---

## 5. Checklist Lanjut di Laptop

- [ ] Buka **Ruijie Cloud** → pilih proyek/gedung → klik **Gateway** → buka **eWeb** secara remote.
- [ ] Cek versi **ReyeeOS** (harus **2.340+**; update jika masih di bawah).
- [ ] Catat subnet LAN/VLAN kamera tiap gedung (pastikan tidak bentrok antar gedung).
- [ ] Siapkan WireGuard Server di VPS (`/etc/wireguard/wg0.conf`, UDP `51820`).
- [ ] Isi **WireGuard VPN Client** di Ruijie eWeb (`AllowedIPs = 10.10.0.1/32`, `Persistent Keepalive = 25`), lalu salin *Public Key* Ruijie ke VPS.
- [ ] Pastikan RTSP aktif di kamera, *Image Encryption* mati, sub-stream H.264, dan IP kamera dikunci (*DHCP Reservation*).
- [ ] Uji salah satu kamera dari VPS dengan `cctv-agent probe`.
- [ ] Pasang agen di VPS dengan `sudo deploy/pasang-agen-vps.sh /var/lib/cctv-agent` dan pantau `sudo journalctl -u cctv-agent -f`.

> **Catatan keamanan:** Jika berbagi screenshot eWeb atau output konfigurasi saat troubleshooting, sembunyikan **password admin**, **Private Key WireGuard**, dan **kode verifikasi kamera**.

