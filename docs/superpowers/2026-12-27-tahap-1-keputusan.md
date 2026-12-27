# Tahap 1: keputusan dan sisa pekerjaan

Tanggal: 2026-12-27. Ini catatan keputusan yang diambil saat membangun, beserta akibatnya bila keliru.

## Status

- Semua tes otomatis dan uji ujung ke ujung (H.264/AAC dan H.265/G.711) lulus dengan kamera palsu dan Drive palsu.
- **Tahap 1 belum lolos penuh.** Uji ke Google Drive asli belum dijalankan karena `client_secret.json` belum ada. Urutannya: `drive-check`, lalu `testkit/e2e.sh --real-drive`.
- `create-admin` belum pernah diuji dari ujung ke ujung (butuh terminal). Coba sekali dengan tangan.
- Belum diuji dengan kamera EZVIZ asli maupun STB asli.

## Perlu diketahui pemilik

Dua butir penghapusan 30 hari dan config tersimpan di bawah sudah selesai di Tahap 2.

- STB butuh **FFmpeg 5 atau lebih baru**. Image berbasis Ubuntu 22.04 atau Debian 11 membawa FFmpeg 4.x, dan agen menolak jalan di sana.
- **Belum ada penghapusan 30 hari.** Sampai Tahap 2, rekaman di Drive terus bertambah.
- **Setelah listrik mati tanpa internet, STB belum merekam** sampai server bisa dihubungi (simpanan config ada di Tahap 2).

## Keputusan saat membangun

| Keputusan | Akibat bila keliru |
|---|---|
| Perekam menandai folder aktif sebelum mulai dan sesudah berhenti; perapih membaca daftar itu | Segmen menunggu masa tenggang |
| `CreateSession` menerima waktu; `SessionUser` mengembalikan `lastUsed` | Tidak ada di luar paket `api` |
| Login diproses satu per satu | Kira-kira 4 login per detik |
| Bila unggahan dibalas 404, server melupakan folder tersimpan lalu mencoba sekali lagi | Satu panggilan Drive tambahan |
| File web ada di `web-dashboard/public/` | Konfigurasi Caddy menunjuk folder salah |
| Tes `TestStreamClientGone` diubah (64 KB, batas 5 detik); kode produk tetap | Tidak ada |
| STB wajib FFmpeg 5+ (`-timeout` di 4.x berarti mode server) | Image lama harus dinaikkan |
| `.mp4` dibuang dulu sebelum membaca waktu dari nama file | Tidak ada |
| FFmpeg memakai `flush_packets=1` (tidak ada di rencana) | Tulisan ke disk lebih sering dan kecil |
| Uji ujung ke ujung sekitar 135 detik, bukan di bawah 2 menit | Uji lebih lambat |
| Uji ujung ke ujung membuat admin lewat `htpasswd` + SQL; alat `cmd/e2ecleanup` hanya menghapus nama `CCTV-e2e-` | `create-admin` tidak teruji otomatis |

## Keputusan saat memperbaiki temuan pemeriksaan akhir

| Keputusan | Akibat bila keliru |
|---|---|
| Segmen yang menghentikan putaran unggah pindah ke antrean belakang | Setelah server mati, satu segmen sampai paling akhir |
| FFmpeg sisa dimatikan saat agen mulai, dicari lewat `ps` | Bila STB tanpa `ps`, hanya muncul peringatan dan bisa rekam dobel |
| Di folder aktif, file baru dianggap selesai setelah diam satu putaran | Unggahan tertunda sekitar 5 detik |
| `segment_seconds` paling besar 1800 (sebelumnya 3600, yang selalu ditolak server) | Segmen 1 jam tidak bisa dipakai |

## Hal yang sengaja belum dikerjakan

| Perilaku sekarang | Kapan |
|---|---|
| STB yang menyala saat server mati tidak merekam | Sudah dikerjakan di Tahap 2 |
| Jam STB basi membuat waktu rekaman salah, tanpa tanda `time_uncertain` | Sudah dikerjakan di Tahap 2 |
| Unggahan putus diulang dari nol; file yang butuh lebih dari 30 menit tidak pernah selesai | Sudah dikerjakan di Tahap 2 |
| Disk penuh saat gangguan lama | Sudah dikerjakan di Tahap 2 |
| File rusak dan unggahan macet hanya terlihat di log STB | Sudah dikerjakan di Tahap 2 |
| Tidak ada retensi dan penanganan Drive penuh | Sudah dikerjakan di Tahap 2 |
| Alamat RTSP salah dicoba terus | Sudah dikerjakan di Tahap 2 |
| `seed` tidak bisa menambah kamera kedua di satu gedung | Tahap 3 |
| Lima sandi salah mengunci email 15 menit, juga untuk sandi benar | Sesuai rencana |
| Pesan "H.265" juga muncul untuk gagal putar lain | Sesuai rencana |
| Belum ada unit systemd dan konfigurasi Caddy | Tahap berikutnya |
| Halaman web belum mengikuti desain yang disetujui | Tahap 4 |

## Perbaikan kecil yang ditunda

- (Sudah di Tahap 2) `token.json` yang tidak bisa ditulis ulang membuat semua panggilan Drive gagal setelah sekitar satu jam (`vps-backend/internal/drive/oauth.go`).
- (Sudah di Tahap 2) Penyegaran token tidak punya batas waktu; bila menggantung, unggahan dan playback ikut tertahan.
- `seed` tidak atomik: gagal di kamera meninggalkan gedung tanpa kunci.
- Daftar rekaman hari ini hanya dimuat sekali; rekaman baru muncul setelah kamera dipilih ulang.
- Garis waktu 24 jam belum bisa diperbesar (1 piksel sekitar 2 menit).
