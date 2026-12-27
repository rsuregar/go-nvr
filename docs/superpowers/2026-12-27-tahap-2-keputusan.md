# Tahap 2: keputusan dan sisa pekerjaan

Tanggal: 2026-12-27. Catatan keputusan yang diambil saat membangun, beserta akibatnya bila keliru.

## Status

- Sembilan bagian rencana selesai. Semua tes otomatis lulus, dan uji ujung ke ujung (H.264/AAC dan H.265/G.711) lulus 9 dari 9 langkah dengan **kamera palsu dan Drive palsu**.
- Pemeriksa terpisah membaca seluruh cabang. Temuan penting sudah diperbaiki, masing-masing dengan tes yang gagal lebih dulu.
- Belum diuji: Google Drive asli, kamera EZVIZ asli, STB asli (termasuk pembacaan status jam di Linux).

## Perlu diketahui pemilik

- **Drive penuh oleh file lain menghabiskan arsip.** Bila Drive terisi 95% atau lebih, rekaman tertua dihapus lebih awal. Bila penyebabnya file lain, semua rekaman yang lebih tua dari 24 jam tetap terbuang. Sisakan ruang, atau pakai akun khusus CCTV.
- **Belum ada peringatan Telegram.** Drive 90%, segmen terbuang, dan kamera mati baru terlihat di log server atau database.
- `RETENTION_DAYS` paling besar 3650.
- Tidak ada migrasi: muat `database/schema.sql` ke database kosong.

## Keputusan saat membangun

| Keputusan | Akibat bila keliru |
|---|---|
| Tahap 2 dikerjakan tanpa menunggu pemeriksaan rencana, sebelum Tahap 1 lolos uji Drive asli | Rencana diubah belakangan |
| Pemantau jam melapor sekali juga bila sudah tersinkron sejak awal | Tidak ada |
| Kode salah, koneksi ditolak, atau kamera diam: alamat cadangan tidak dicoba (menghindari akun kamera terkunci) | Alamat cadangan terlewat pada kamera yang membalas 401 untuk alamat salah |
| Kamera diperiksa ulang hanya setelah percobaan tanpa data | Perubahan codec baru terbaca setelah rekaman putus |
| Saat Drive penuh, pemakaian dihitung sendiri, tidak ditanya ulang | Hapus sedikit kurang, dilanjutkan jam berikutnya |
| Rekaman berumur di bawah 24 jam tidak pernah dibuang lebih awal (menyimpang dari PRD 6.7) | Drive bisa tetap penuh dan unggahan baru gagal |
| Unggahan yang tidak selesai dihapus 30 hari sejak dicatat | Baris macet bertahan sampai 30 hari |

## Temuan pemeriksaan akhir yang diperbaiki

| Masalah | Sekarang |
|---|---|
| Jam belum tersinkron dicatat per proses: rekaman sisa sebelum listrik mati ikut digeser, atau waktu salah dianggap benar | Tanda disimpan per folder rekaman di disk |
| Koreksi jam tidak sampai ke antrean yang sedang diunggah | Catatan dibaca ulang; waktu lama tidak disahkan |
| `RETENTION_DAYS` raksasa (misalnya 999999) menghapus semua rekaman | Ditolak di atas 3650 |
| Antrean dibaca tiap 5 detik walau disk lega | Disk diperiksa lebih dulu |
| Segmen bertanggal masa depan tertahan diam-diam | Langsung dirapikan |
| Satu file yang tidak bisa dihapus mematikan perlindungan Drive penuh | Dilewati, yang lain tetap dibuang |

## Hal yang dipertimbangkan pemeriksa dan dibiarkan

| Perilaku | Alasan dibiarkan |
|---|---|
| Sampai 2 menit tidak merekam setelah menyala, menunggu jam | Diminta spesifikasi |
| Arsip lama terhapus bila file lain memenuhi Drive | Sesuai PRD 6.7; lihat "Perlu diketahui pemilik" |
| Angka kuota Google yang terlambat bisa membuat hapus berlebih antar jam | Belum bisa diuji tanpa Drive asli |
| Perilaku lanjut unggah di Drive asli belum pernah dicoba | Menunggu `client_secret.json` |
| Segmen yang terunggah sebelum jam benar tetap bertanda "tidak pasti" | Spesifikasi hanya mengoreksi yang belum terunggah |
| Setelah agen saja dimulai ulang, antrean bertanda tetap "tidak pasti" | Tandanya jujur |
| Rekaman berumur lebih dari 30 hari yang baru terunggah langsung dihapus | Sesuai aturan umur |
| `token.json` disimpan tanpa `fsync` (sejak Tahap 1) | Jarang di VPS; akibatnya perlu `drive-login` ulang |

## Perbaikan kecil yang ditunda

- Saat disk penuh, potongan tertua bisa sedang diunggah: membuangnya belum memberi ruang, satu potongan lagi ikut terbuang, hitungan bisa lebih satu, dan berkas `.session` bisa tertinggal (`edge-stb-agent/internal/disk/disk.go`).
- Hitungan buangan ditulis setelah penghapusan; listrik mati di antaranya menghilangkan hitungan.
- Segmen dengan jam salah dianggap paling tua sehingga bisa dibuang lebih dulu.
- Kode kamera yang salah dicoba dua kali tiap sekitar 5 detik; kamera bisa mengunci login sementara.
- `cameras.json` ditulis ulang tiap menit walau tidak berubah (memakan umur penyimpanan STB).
