# Keputusan Tahap 6 (server), 7 (pasang TV), dan 8 (paket pasang)

Pemeriksaan sebelum gabung dilakukan **sendiri** (tanpa pemeriksa kedua), sesuai aturan proyek: tanpa subagent.

## Keputusan

- Kode pasang TV disimpan di memori server, bukan tabel `device_codes`. Bila server dimulai ulang, TV meminta kode baru.
- Database di VPS memakai `unix_socket`: tidak ada sandi database yang disimpan.
- Skrip pasang tidak mengatur firewall, WireGuard, atau format HDD; itu langkah manual di panduan.
- Gambar kamera (snapshot) disimpan di memori, satu per kamera.

## Diperbaiki sesudah pemeriksaan

- TV yang sudah disetujui tetapi belum mengambil token dibatalkan saat sandi akun diganti, akun dinonaktifkan, atau dihapus.
- Berkas dari STB hanya dibaca FFmpeg sebagai MP4 saat membuat gambar.
- Skrip pasang memakai `umask 022`, menyalakan MariaDB sebelum memakainya, dan membuat grup akun layanan.

## Sisa risiko

- Siapa pun bisa meminta kode TV lalu membujuk orang yang sudah masuk untuk menyetujuinya. TV itu hanya bisa menonton, tampil di menu Perangkat, dan bisa dicabut.
- Orang dengan banyak alamat IP bisa mengisi 100 tempat kode sehingga TV lain menunggu sampai 10 menit.
- Skrip pasang belum pernah dijalankan di Linux asli; diuji dengan perintah sistem tiruan, dan SQL-nya dengan MariaDB sungguhan.
- Aplikasi Android belum pernah dibangun (tagihan GitHub Actions). Kodenya ada di cabang `tahap-6-android`, di luar gabungan ini.
