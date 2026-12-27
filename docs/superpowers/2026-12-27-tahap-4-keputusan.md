# Tahap 4: keputusan dan sisa pekerjaan

Tanggal: 2026-12-27.

## Status

- Halaman **Pantau**: susunan 1/2/4/6/9/12/16, halaman, pilih gedung, klik untuk membesarkan, suara, layar penuh, waktu idle yang bisa diatur.
- STB hanya menyiarkan kamera yang sedang ditonton.
- Lulus: tes server (`-race`), agen, web, dan uji ujung ke ujung live dengan kamera palsu. Dicoba di browser.
- Pemeriksa terpisah membaca seluruh cabang: tidak ada temuan kritis; 5 temuan penting sudah diperbaiki.
- Belum diuji: kamera EZVIZ asli, STB asli, VPS asli, Safari, 16 siaran sekaligus.

## Perlu diketahui pemilik

- **Basis data lama perlu satu kolom baru:** `ALTER TABLE workspaces ADD wireguard_ip VARCHAR(45) NULL, ADD UNIQUE KEY uk_wireguard_ip (wireguard_ip);`
- **Tiap gedung perlu diisi IP WireGuard** di halaman Kelola; tanpa itu STB-nya ditolak menyiarkan.
- **Live butuh beberapa detik** untuk muncul, karena STB baru mulai menyiarkan saat diminta.
- STB dengan HDD luar: layanan harus menunggu HDD terpasang (dikerjakan di Tahap 8).

## Keputusan saat membangun

| Keputusan | Akibat bila keliru |
|---|---|
| Siaran hanya saat ditonton (mengubah PRD E8) | Live terasa lambat muncul |
| Waktu idle diatur per perangkat, bawaan 5 menit | Layar pos jaga perlu diatur "nyala terus" sekali |
| Kamera tidak menyiarkan dijawab 503 | Kamera yang sangat lambat baru muncul pada percobaan berikutnya |
| Setiap perubahan hak memutus semua penonton WebRTC | Gambar berkedip sebentar di semua layar |
| Rencana tidak ditahan untuk disetujui | Rencana diubah belakangan |

## Ditunda

- Pesan "Belum ada kamera" sempat muncul sebelum daftar termuat.
- Kotak kamera belum menerima tombol Spasi.
- Mengubah `LIVE_PUBLISH_URL` memulai ulang rekaman sekali.
- WebRTC belum diuji otomatis ujung ke ujung.
