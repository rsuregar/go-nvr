# Tahap 3: keputusan dan sisa pekerjaan

Tanggal: 2026-12-27. Catatan keputusan yang diambil saat membangun, beserta akibatnya bila keliru.

## Status

- User, gedung, kamera, izin, perangkat, unduh, dan halaman web **Kelola** serta **Perangkat** selesai.
- Tes server (dengan `-race`), agen, dan web lulus. Izin PRD 6.2 diuji untuk setiap rute, termasuk sesi TV.
- Halaman web dicoba di browser (lebar desktop dan HP): gedung, kamera, user, izin, lalu masuk sebagai penonton dan mengunduh.
- Pemeriksa terpisah membaca seluruh cabang: tidak ada temuan kritis; tidak ditemukan cara admin satu gedung melihat atau mengubah data gedung lain.
- Belum diuji: Google Drive asli, kamera EZVIZ asli, STB asli.

## Perlu diketahui pemilik

- **Basis data lama perlu dua tabel baru** (`workspace_permissions`, `camera_permissions`; ada di akhir `database/schema.sql`). Tidak ada migrasi.
- **Perintah `seed` dihapus.** Gedung dan kamera dibuat lewat halaman Kelola.
- **Kunci STB hanya tampil sekali.** Bila hilang, buat kunci baru lalu isikan ke STB.
- **Hapus kamera sering berarti nonaktif.** Kamera baru benar-benar terhapus bila tidak punya rekaman, dan STB-nya hidup dengan antrean kosong (atau belum pernah terhubung).

## Keputusan saat membangun

| Keputusan | Akibat bila keliru |
|---|---|
| Rencana dijalankan tanpa menunggu pemeriksaan rencana | Rencana diubah belakangan |
| Kode kamera dan slug gedung tidak bisa diubah | Salah ketik harus hapus lalu buat lagi |
| Gedung hanya bisa dihapus bila tidak punya kamera (termasuk yang nonaktif) | Gedung lama tertahan sampai rekamannya habis |
| Izin diberikan lewat email | Admin gedung bisa tahu apakah sebuah email terdaftar, dan namanya |
| Pengelola boleh melihat URL RTSP (PRD 6.2); penonton tidak | Tidak ada |
| Super Admin bisa melihat dan mencabut perangkat user lain (rute di luar daftar PRD) | Satu rute tambahan untuk dijaga |
| Login baru membuat sesi web saja; login HP (Tahap 6) dan pemasangan TV (Tahap 7) belum ada | Tidak ada untuk web |
| Zona waktu hanya `UTC` atau `Benua/Kota` | Nama lama tanpa garis miring ditolak |
| Penghapusan kamera melihat antrean seluruh gedung, bukan per kamera | Sering hanya dinonaktifkan; coba lagi nanti |

## Temuan pemeriksaan akhir yang diperbaiki

| Masalah | Sekarang |
|---|---|
| STB mati: kamera bisa terhapus, rekaman di STB tidak akan pernah bisa diunggah | Dinonaktifkan; unggahannya tetap diterima |
| Zona waktu seperti `Factory` diterima server tetapi merusak halaman Kelola | Ditolak dengan pesan |

Tiap perbaikan punya tes yang gagal lebih dulu. Satu tes lama yang mengharapkan cara lama disesuaikan.

## Hal yang dipertimbangkan pemeriksa dan dibiarkan

| Perilaku | Alasan dibiarkan |
|---|---|
| User biasa tidak bisa mengganti kata sandinya sendiri | PRD tidak memintanya. Akibatnya harus minta Super Admin |
| Super Admin mengganti kata sandinya tanpa mengisi yang lama | Sesi Super Admin yang dicuri sudah bisa berbuat apa saja |
| Admin gedung bisa menebak email terdaftar | Akibat memberi izin lewat email |
| Batas salah login per email bisa dihindari dengan variasi huruf beraksen | Batas per IP tetap berlaku; sudah ada sebelum tahap ini |
| Video yang sedang diputar tetap berjalan setelah izin dicabut | Permintaan berikutnya ditolak |
| Tabel baru ditambah dengan tangan | Sengaja tanpa migrasi |
| Caddy, live, klip, login HP dan TV | Tahap berikutnya |

## Perbaikan kecil yang ditunda

- Penonton satu kamera bisa tahu nomor kamera lain di gedung yang sama ada (dibalas 403, bukan 404) lewat rute izin (`vps-backend/internal/api/permissions.go`).
- Ubah user atau kamera menulis seluruh baris: dua perubahan bersamaan bisa saling menimpa; dua Super Admin yang saling menurunkan bersamaan bisa menyisakan nol (`create-admin` memulihkan).
- Bila penghapusan sesi gagal saat menonaktifkan user, sesi lama hidup lagi saat user diaktifkan.
- Sesi kedaluwarsa tidak pernah dihapus dari tabel.
- Tombol "Nonaktifkan" tidak meminta konfirmasi.
- Pesan gagal muncul di atas halaman dan bisa tidak terlihat.
- Setelah sesi habis lalu orang lain masuk tanpa muat ulang, judul dan daftar lama masih tampak sampai diganti.
- Beberapa kode galat (`invalid_request`, `invalid_role`, `cross_origin`) tampil sebagai "Server tidak bisa dihubungi".
- Kamera yang dihapus dalam hitungan menit setelah STB putus, atau sebelum laporan pertamanya, masih bisa meninggalkan potongan yang tidak bisa diunggah. Potongan itu tetap ada di STB.
