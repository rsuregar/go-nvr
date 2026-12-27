# Tahap 5: keputusan dan sisa pekerjaan

Tanggal: 2026-12-27.

## Status

- **Unduh klip kejadian** (sampai 5 menit) dari halaman Rekaman, tanpa encode ulang.
- **Peringatan Telegram:** STB diam, kamera tidak merekam, antrean menumpuk, potongan terbuang, token Drive ditolak, Drive 90% dan 95%.
- **`/healthz`** untuk dipantau dari luar.
- Lulus: tes server (`-race`), web, uji ujung ke ujung live, dan unduh klip dicoba di browser.
- Pemeriksa terpisah membaca seluruh cabang: tidak ada temuan kritis; 6 temuan penting dan 5 temuan kecil sudah diperbaiki, masing-masing dengan tes (kecuali teks dan pengecekan tabel saat mulai).
- Belum diuji: Telegram asli, Drive asli, kamera asli (gambar-B), Safari dan HP, ruang folder sementara di VPS, FFmpeg 5.

## Perlu diketahui pemilik

- **Basis data lama perlu tabel `alerts`** (ada di akhir `database/schema.sql`). Bila Telegram diisi tetapi tabelnya belum ada, server menolak mulai.
- **Sesudah `drive-login` ulang, server perlu dimulai ulang.**
- Klip bisa mulai beberapa detik lebih awal dari jam yang dipilih (mengikuti keyframe kamera).

## Keputusan saat membangun

| Keputusan | Akibat bila keliru |
|---|---|
| Sambungan potongan yang selisihnya di bawah 1,5 detik dianggap bersambung | Jeda nyata yang sangat pendek tidak disebut |
| Peringatan 95% baru dianggap pulih di bawah 92%, peringatan 90% di bawah 87% | Naik-turun kecil tidak diberitahukan ulang |
| Gangguan besar dikirim dalam beberapa pesan | Telepon berbunyi beberapa kali |
| Kamera yang baru diaktifkan diberi 10 menit sebelum dilaporkan | Kamera rusak terlambat 10 menit dilaporkan |

## Ditunda

- Gangguan saat Telegram atau VPS sendiri mati tidak dikirim belakangan (pantau `/healthz` dari luar).
- Klip yang melewati pergantian codec kamera bisa punya bagian yang tidak bisa diputar.
- `alert-test` tidak memeriksa batasan `TELEGRAM_API` (hanya berpengaruh pada pengaturan uji).
