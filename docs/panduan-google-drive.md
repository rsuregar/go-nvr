# Panduan: menghubungkan Google Drive

Hasil akhirnya dua berkas: `client_secret.json` (kunci aplikasi) dan `token.json` (izin akunmu). Waktu kira-kira 15 menit. Kerjakan di laptop yang punya browser, dengan akun Google pemilik ruang Drive (Workspace Edu 10-15 TB). Pakai satu akun khusus CCTV bila bisa: batas unggah 750 GB per hari berlaku per akun.

**Jangan kirim isi kedua berkas itu lewat chat atau email.** Keduanya sudah dikecualikan dari git.

Nama menu di bawah mengikuti halaman bantuan Google per 27 Desember 2026. Google sering mengubah tampilan, jadi tombolnya bisa sedikit berbeda.

## 1. Buat proyek

1. Buka <https://console.cloud.google.com/>.
2. Buat proyek baru, misalnya `cctv`, lalu pilih proyek itu.
3. Buka **APIs & Services > Library**, cari **Google Drive API**, tekan **Enable**.

## 2. Atur layar persetujuan

1. Buka **Google Auth Platform**, tekan **Get started**.
2. **Branding:** isi nama aplikasi (misalnya `NETRA`) dan email bantuan.
3. **Audience:** akun Workspace pilih **Internal**; akun Gmail pribadi pilih **External**. (Internal hanya tersedia bila proyek dibuat di bawah organisasi sekolah.)
4. Isi email kontak, setujui, simpan.
5. Buka **Data Access**, tambahkan scope `https://www.googleapis.com/auth/drive.file`. Scope ini hanya memberi akses ke berkas yang dibuat aplikasi ini sendiri, dan Google menggolongkannya tidak sensitif.

## 3. Publikasikan (hanya bila memilih External)

Dengan **Internal**, lewati langkah ini. Bila admin Workspace membatasi aplikasi pihak ketiga, minta admin mengizinkan client ID aplikasi ini di **Admin console > Security > API controls**.

Buka **Audience**, tekan **Publish app**, sampai statusnya **In production**.

Langkah ini wajib. Bila status masih **Testing**, izin mati setelah 7 hari dan unggahan berhenti.

Bila tombolnya mati: lengkapi dulu isian di **Branding**. Bila Google meminta verifikasi, berhenti dan kirim tangkapan layarnya (tanpa rahasia) ke Claude.

## 4. Buat kunci aplikasi

1. Buka **Clients**, tekan **Create client**.
2. Jenis: **Desktop app**. Tekan **Create**.
3. **Langsung unduh JSON-nya.** Rahasia hanya ditampilkan sekali, saat dibuat. Bila terlewat, buka client itu dan buat rahasia baru (**Add secret**).

Pindahkan hasil unduhan ke folder server dan ganti namanya:

```bash
mv ~/Downloads/client_secret_*.json ~/Projects/Hobby/go-nvr/vps-backend/client_secret.json
```

```bash
chmod 600 ~/Projects/Hobby/go-nvr/vps-backend/client_secret.json
```

## 5. Beri izin

```bash
cd ~/Projects/Hobby/go-nvr/vps-backend && go run ./cmd/cctv-server drive-login
```

Perintah itu mencetak sebuah alamat. Buka **di browser laptop yang sama**, pilih akun Google, lalu setujui. Bila muncul peringatan bahwa aplikasi belum diverifikasi, buka **Advanced** lalu lanjutkan; itu aplikasimu sendiri.

Berhasil bila halaman menulis "Selesai" dan terminal menulis `Token tersimpan di token.json`.

## 6. Periksa

```bash
cd ~/Projects/Hobby/go-nvr/vps-backend && go run ./cmd/cctv-server drive-check
```

Yang benar: lima baris `ok:` lalu `LULUS`. Perintah ini membuat folder `CCTV-CHECK` di Drive, mengunggah 1 MB, membacanya kembali, lalu menghapus berkasnya.

## 7. Uji penuh dengan kamera palsu

Perlu MariaDB, MediaMTX, FFmpeg, `jq`, `curl`, dan `htpasswd` di laptop.

```bash
cd ~/Projects/Hobby/go-nvr && DRIVE_CLIENT_FILE=$PWD/vps-backend/client_secret.json DRIVE_TOKEN_FILE=$PWD/vps-backend/token.json testkit/e2e.sh --real-drive
```

Yang benar: baris terakhir `E2E LULUS`. Uji ini hanya menghapus folder `CCTV-e2e-*` buatannya sendiri.

Bila langkah 6 dan 7 lulus, Tahap 1 lolos penuh.

## 8. Pasang di VPS

Salin `client_secret.json` dan `token.json` ke `/var/lib/cctv/` di VPS: lihat [panduan-pasang.md](panduan-pasang.md) langkah 3.4. STB tidak pernah menerima kedua berkas ini.

## Bila ada yang gagal

| Gejala | Penyebab yang umum |
|---|---|
| `drive-login` menunggu terus | Alamat dibuka di komputer lain; harus di laptop yang sama |
| `gagal: open client_secret.json` | Berkas belum ada di `vps-backend/` |
| `Google tidak memberi refresh token` | Ulangi `drive-login` |
| `drive-check` gagal 403 | Drive API belum di-**Enable** |
| Unggahan mati setelah 7 hari | Status masih **Testing** |

Sumber: [Google Auth Platform](https://support.google.com/cloud/answer/15544987), [OAuth client](https://support.google.com/cloud/answer/15549257), [scope Drive](https://developers.google.com/workspace/drive/api/guides/api-specific-auth), [masa berlaku token](https://developers.google.com/identity/protocols/oauth2).
