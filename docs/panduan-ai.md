# Rencana & Panduan Arsitektur AI NETRA

Dokumen ini merangkum arah pengembangan fitur AI pada NETRA (`go-nvr`): **ringkasan kejadian otomatis** dan **opsi face recognition**, termasuk prasyarat keandalan, pilihan bahasa (Go vs Python), rekomendasi library, serta pertimbangan privasi untuk lingkungan sekolah.

> Status: **Rencana / arsitektur awal** (di luar cakupan inti `PRD_Master_CCTV_Platform_v3.2.md`). Jangan mengganggu stabilitas perekaman 24/7 dan live view saat mengimplementasikannya.

---

## 1. Prinsip Arsitektur

Semua pemrosesan AI harus berjalan sebagai **worker/layanan terpisah** dari `cctv-server` dan `cctv-agent`:

```mermaid
flowchart LR
    Cam["Kamera RTSP"] --> Agent["cctv-agent (Go + FFmpeg)"]
    Agent --> Drive["Google Drive"]
    Agent --> Server["cctv-server (Go + MariaDB)"]
    Server --> Queue["Tabel ai_jobs & events"]
    Queue --> Worker["AI Worker (terpisah)"]
    Worker -->|"3-5 frame JPEG"| VLM["Vision API / VLM Lokal"]
    Worker -->|"Simpan ringkasan"| Queue
    Server --> Web["Web Dashboard & Telegram"]
```

- Perekaman dan live view tetap prioritas utama. Jika worker AI mati, lambat, atau kehabisan kuota API, rekaman tetap jalan normal.
- Antrean tugas AI disimpan di **MariaDB** (persisten), bukan hanya di memori, agar tidak hilang saat server dimulai ulang.
- Isolasi resource: jangan memakai slot konkurensi yang sama dengan pembuatan klip/snapshot pengguna.

---

## 2. Alur AI Perangkum Kejadian (Hemat CPU & Biaya)

Jangan mengirim video 24/7 ke AI. Gunakan **filter bertingkat**:

1. **Tahap 1 — Pre-filter murah (lokal):** deteksi gerak (*motion*) atau objek (`person`, `vehicle`) di `1–2 fps`.
2. **Tahap 2 — Ekstrak frame kunci:** saat ada aktivitas yang berarti, ambil **3–5 frame JPEG** atau klip pendek dari segmen MP4 (lebih efisien bila dipicu sebelum diunggah atau dari file lokal/unduhan Drive terjadwal).
3. **Tahap 3 — Ringkasan terstruktur (Vision/LLM):** kirim frame ke model Vision/LLM dengan output JSON terstruktur (judul singkat, deskripsi, kategori, tingkat urgensi).
4. **Tahap 4 — Simpan & tampilkan:** simpan ke tabel `events` yang tertaut ke `camera_id` dan `recording_id`, tampilkan penanda di timeline web dashboard, dan kirim peringatan Telegram hanya untuk kejadian penting.
5. **Pengaman biaya & stabilitas:** pasang batas konkurensi, retry dengan backoff, dan **batas kuota/biaya harian** agar *false motion* (hujan, bayangan, lampu, serangga) tidak menguras tagihan API.

---

## 3. Kelayakan & Syarat Face Recognition

Secara teknis NETRA **bisa** dikembangkan untuk face recognition, namun tidak cocok dipasang di sembarang kamera CCTV eksisting.

### Syarat Teknis
- **Posisi & sudut kamera:** kamera sudut lebar/tinggi (parkir, koridor panjang, lapangan) sering membuat wajah terlalu kecil atau buram. Face recognition yang akurat membutuhkan kamera khusus di **titik cekik** (gerbang/pintu masuk), sejajar atau sedikit miring ke wajah.
- **Kualitas video:** gunakan **main stream minimal 1080p** (bukan sub-stream), pencahayaan stabil, dan minim *backlight*.
- **Hardware terpisah:** jauh lebih berat daripada deteksi gerak. Jangan dijalankan di STB RAM 2 GB; gunakan **mini PC** terpisah (Intel dengan OpenVINO / GPU NVIDIA ringan) atau server AI khusus.

### Privasi & Kepatuhan (Lingkungan Sekolah)
- Data wajah termasuk **data pribadi biometrik sensitif** (di Indonesia diatur **UU PDP No. 27/2022**), terlebih bila melibatkan siswa di bawah umur.
- Wajib menyiapkan:
  - Persetujuan tertulis / dasar hukum yang jelas dari yayasan dan orang tua/wali.
  - Pembatasan akses sangat ketat (hanya peran tertentu, terpisah dari penonton biasa).
  - Enkripsi penyimpanan embedding wajah & audit log akses.
  - Kebijakan retensi dan penghapusan data yang tegas.

---

## 4. Golang atau Python?

Keduanya bisa dipakai; **arsitektur hybrid** paling ideal untuk `go-nvr`:

| Kebutuhan | Bahasa yang disarankan | Alasan |
|---|---|---|
| **Inti NVR (`cctv-server`, `cctv-agent`, API, auth, Drive, Telegram)** | **Go** | Ringan, stabil, sudah teruji di repo ini. |
| **Ringkasan kejadian via Cloud Vision API** | **Go langsung** | Cukup HTTP request + ekstrak frame FFmpeg; tidak perlu menambah Python. |
| **Deteksi objek lokal / Face Recognition** | **Microservice Python terpisah** | Ekosistem model CV, preprocessing wajah, dan akselerasi ONNX/GPU paling matang. |
| **Produksi CV ringan tanpa Python (opsional)** | **Go + ONNX Runtime** | Memakai model `.onnx` yang sama dengan runtime ringan, namun kode alignment/preprocessing lebih banyak ditulis sendiri. |

---

## 5. Rekomendasi Library & Model

### A. Merangkum Kejadian (VLM / LLM)
- **Cloud (paling cepat mulai, tanpa GPU):** Gemini API atau OpenAI Vision API — cukup kirim 3–5 frame JPEG lewat HTTP dari Go.
- **Self-hosted (hemat biaya per-request, butuh GPU):** `vLLM` atau `Ollama` dengan model vision (mis. seri Qwen2.5-VL).

### B. Pre-filter Gerak & Deteksi Objek
- **Python:** `OpenCV` + `Ultralytics` (YOLO), idealnya diekspor ke `ONNX Runtime`.
- **Alternatif pendamping:** `Frigate NVR` (open-source, fokus deteksi objek RTSP real-time).

### C. Face Recognition (Tahap Lanjutan)
- **Python (disarankan):**
  - **`InsightFace`** (deteksi **SCRFD** + embedding **ArcFace**) di atas **`onnxruntime`** — jauh lebih akurat untuk wajah miring/pencahayaan kurang dibanding library lama `face_recognition` (`dlib`).
  - **Pencarian kemiripan embedding:** untuk ratusan–ribuan data wajah (guru/staf/siswa), **NumPy + cosine similarity** sudah cukup cepat. Jika skala membesar, gunakan `pgvector` atau `Qdrant`.
- **Go (bila wajib tanpa Python):**
  - **`yalue/onnxruntime_go`** (menjalankan model `.onnx` SCRFD & ArcFace yang sama).
  - **`hybridgroup/gocv`** (wrapper OpenCV; butuh CGo dan instalasi OpenCV C++).
  - *Hindari `Kagami/go-face` (dlib):* sudah jarang dirawat dan kompilasinya cukup berat.

---

## 6. Rancangan Awal Data, Izin & Retensi

Sebelum menulis kode worker AI, siapkan konsep dua tabel baru di `database/schema.sql`:

| Tabel | Tujuan | Kolom inti (usulan) |
|---|---|---|
| `ai_jobs` | Antrean persisten proses AI | `id`, `recording_id`, `camera_id`, `status` (`pending`/`running`/`done`/`failed`), `attempts`, `next_run_at`, `last_error`, `created_at` |
| `events` | Hasil ringkasan kejadian | `id`, `camera_id`, `recording_id`, `started_at`, `ended_at`, `category`, `severity`, `summary`, `model`, `created_at` |

Aturan wajib:
- **Izin akses:** setiap endpoint `events` / ringkasan AI wajib memakai `access.Grants` gedung/kamera yang sama (viewer hanya melihat kamera yang diizinkan; URL RTSP & ID Drive tidak pernah bocor).
- **Retensi:** saat `retention` menghapus sebuah rekaman karena melewati `RETENTION_DAYS` atau kuota Drive ≥ 95%, baris `events` dan snapshot terkait harus ikut dihapus.
- **Anti-duplikasi:** batasi 1 job aktif per segmen/rentang kejadian agar retry tidak mengirim request ganda ke API berbayar.

---

## 7. Prasyarat Keandalan yang Sudah & Belum Dikerjakan

### Sudah ada di `main`
- Timeout per perintah FFmpeg/ffprobe di `edge-stb-agent/internal/finalize` (`Finalizer.CmdTimeout`, bawaan 2 menit).
- Retry & backoff otomatis pada `vps-backend/internal/drive/client.go` untuk status `429` / `502` / `503` / `504` (dan `500` untuk `GET`/`HEAD`/`DELETE`) dengan `Retry-After`.
- Peringatan Telegram saat gangguan Google Drive non-auth berlangsung ≥ 15 menit (`drive-down`).
- Hardening keamanan SSRF pada `rtsp_url`, rotasi `publishToken` saat `edge_key` diganti, serta `-protocol_whitelist file` & timeout FFmpeg di `clip.go`.
- Fitur **Pindai kamera** RTSP (port `554`) di menu **Kelola** dengan validasi subnet IPv4 privat RFC1918 (`/24`–`/32`).

### Sebaiknya dilengkapi sebelum/saat mulai fase AI
- [ ] **Uji lapangan perangkat asli** minimal 1 minggu (1 gedung, 4–8 kamera EZVIZ + Ruijie Reyee): cek putus internet, restart kamera/router, akurasi jam (`time_uncertain`), dan codec H.264/H.265.
- [ ] **Backup database otomatis** untuk mode VPS mandiri (`deploy/pasang-vps.sh`), seperti yang sudah ada di `deploy/jalan-netra.sh`.
- [ ] **Alert kegagalan `runRetention` berulang** dan pemantauan **sisa disk VPS** (penting pada mode tanpa STB) serta **umur antrean tertua** di agen.
- [ ] **Batas ukuran map `failedAt`** di `edge-stb-agent/internal/uploader/uploader.go` agar memori tidak terus tumbuh bila banyak segmen ditolak.

---

## 8. Urutan Fase yang Disarankan

1. **Fase 1 — Stabilisasi lapangan (sekarang):** aktifkan WireGuard + Ruijie + kamera EZVIZ asli di 1 gedung dulu dan pantau 1 minggu.
2. **Fase 2 — AI perangkum kejadian ringan (Go):** tambah tabel `ai_jobs` & `events`, pre-filter gerak FFmpeg, ekstrak 3–5 frame JPEG → Vision API → tampilkan ringkasan di web & Telegram (lengkapi kuota harian).
3. **Fase 3 — Face Recognition (opsional, Python):** buat microservice **Python + InsightFace (SCRFD + ArcFace)** di mini PC/server terpisah khusus 1–2 kamera gerbang/pintu setelah persetujuan privasi & kebijakan retensi siap.
