# Tahap 2: Tahan Banting — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (native). Steps use checkbox syntax.

**Goal:** Sistem tetap merekam, tidak diam-diam kehilangan rekaman, dan tidak memenuhi Drive saat internet, listrik, jam, disk, atau kamera bermasalah.

**Architecture:** Agen menyimpan semua keadaan yang perlu bertahan di `data_dir` (config, sesi unggah, hitungan buangan). Server menambah heartbeat dan tugas hapus tiap jam. Tidak ada layanan atau dependensi baru.

**Tech Stack:** Go 1.26 stdlib di agen; server memakai dependensi yang sudah ada; MariaDB; FFmpeg/ffprobe; MediaMTX untuk tes.

**Spec:** `PRD_Master_CCTV_Platform_v3.2.md` bab 5 (E1, E2, E4, E5, E7, E9), 6.7, 7, 9, 10, 12 (Tahap 2).

## Global Constraints

- Lolos bila ujian tahan banting bab 10 lolos: agen dibunuh saat merekam, VPS putus, unggahan putus di tengah, disk penuh, permintaan sama dikirim ulang.
- Rekaman tidak hilang diam-diam: setiap potongan yang dibuang dihitung dan dilaporkan.
- Kode RTSP tidak pernah masuk log, heartbeat, atau database sebagai pesan error.
- Token Drive hanya di VPS. Alamat unggah adalah rahasia: izin berkas 0600, tidak masuk log.
- Agen hanya memakai stdlib. Target `linux/arm64`, `CGO_ENABLED=0`.
- Retensi `RETENTION_DAYS=30`. Disk STB minimal 10% bebas. Heartbeat 60 detik. Tunggu NTP 2 menit.
- Belum ada pemasangan nyata: perubahan skema langsung di `database/schema.sql`, tanpa migrasi.
- Tes butuh socket: jalankan di luar sandbox.

## Review Focus

1. Agen dimulai ulang setelah unggahan putus di tengah: lanjut dari byte terakhir, hanya satu file di Drive.
2. Drive penuh karena file lain: rekaman 24 jam terakhir tidak pernah dihapus.
3. Jam melompat maju atau mundur: tidak ada segmen hilang atau dobel.
4. Disk dikosongkan saat segmen sedang diunggah: tidak macet dan tidak crash.
5. Server membalas error atau mati: kamera tetap merekam dari config tersimpan; balasan sukses berisi nol kamera menghentikan semua.

---

### Task 1: Config tersimpan di disk (E1)

**Files:** Create `edge-stb-agent/cmd/cctv-agent/cache.go`, `cache_test.go`. Modify `cmd/cctv-agent/main.go`, `internal/server/client.go`, `internal/recorder/recorder.go`.

**Interfaces:**
- Produces: `recorder.Camera{ID int64; Code, RTSPURL, RTSPSubURL string}` (tag JSON `id, code, rtsp_url, rtsp_sub_url`); `saveCameras(path string, cams []recorder.Camera) error`; `loadCameras(path string) ([]recorder.Camera, error)` (berkas belum ada: `nil, nil`). Berkas `data_dir/cameras.json`.

- [ ] Tes: `TestCameraCacheRoundTrip` (isi sama, izin 0600), `TestCameraCacheMissing`, `TestCameraCacheCorrupt` (error), `TestSyncKeepsCacheOnError` — `syncConfig(fetch, path, apply) error`: fetch gagal → apply tidak dipanggil dan berkas utuh; fetch sukses kosong → apply dipanggil dengan 0 kamera dan berkas diperbarui.
- [ ] Jalankan, lihat gagal. Buat. Saat mulai, agen memakai cache sebelum bertanya ke server. Jalankan, lihat lulus. Commit.

### Task 2: Unggahan dilanjutkan (bab 7 langkah 3)

**Files:** Modify `internal/uploader/uploader.go`, `uploader_test.go`; `vps-backend/internal/drive/drivetest/*.go`; Test `vps-backend/internal/drive/drivetest/resume_test.go`.

**Interfaces:**
- Produces: berkas `<uid>.session` di outbox `{"recording_id":N,"upload_url":"..."}` (0600). `drivetest.Fake.CutNextUpload(n int64)`: menerima n byte lalu memutus koneksi.
- Protokol: tanya `PUT url`, `Content-Range: bytes */SIZE`, body kosong. `200/201` → complete. `308` → lanjut dari `Range: bytes=0-N` (tanpa header: dari 0) dengan `Content-Range: bytes OFF-LAST/SIZE`. `4xx` → buang sesi, minta lagi. `5xx`/jaringan → coba lagi nanti, sesi disimpan. `4xx` dari complete → buang sesi.

- [ ] Tes uploader: `TestResumeFromOffset`, `TestResumeExpiredSessionStartsOver`, `TestResumeAlreadyComplete`, `TestSessionKeptOnServerError`, `TestSessionDroppedOnMismatch`. Fake drive: `TestResume` (putus, tanya, lanjut, md5 utuh).
- [ ] Lihat gagal, buat, lihat lulus, commit.

### Task 3: Disk hampir penuh (E7, E5)

**Files:** Create `internal/disk/disk.go`, `disk_test.go`. Modify `cmd/cctv-agent/main.go`.

**Interfaces:**
- Produces: `disk.Usage(path string) (free, total uint64, err error)`; `disk.Trimmer{Outbox, Bad, CountFile string; Low func() (bool, error)}`; `(*Trimmer).Run() (dropped int, err error)`; `disk.Dropped(countFile string) int`; `disk.Low(path string, percent uint64) func() (bool, error)`.
- Urutan buang: isi `rusak/` tertua, lalu segmen outbox tertua menurut `started_at` (mp4, json, session). Folder `rec/` tidak disentuh.

- [ ] Tes: `TestTrimOldestUntilEnough`, `TestTrimBadFilesFirst`, `TestTrimNothingLeft` (tidak loop), `TestDroppedCountSurvives`, `TestLowThreshold`.
- [ ] Lihat gagal, buat (trim jalan sebelum tiap putaran rapikan), lihat lulus, commit.

### Task 4: Jam (E4)

**Files:** Create `internal/clock/clock.go`, `sync_linux.go`, `sync_other.go`, `clock_test.go`; `internal/finalize/correct.go`, `correct_test.go`. Modify `internal/finalize/finalize.go`, `cmd/cctv-agent/main.go`, `database/schema.sql`, `vps-backend/internal/store/recordings.go`, `internal/api/edge.go`, `internal/api/recordings.go`, `web-dashboard/public/{app.js,timeline.js,src.css}`.

**Interfaces:**
- Produces: `clock.Synced() bool` (Linux: `adjtimex` != `TIME_ERROR`); `clock.Jump{Step time.Duration; NewFrom, NewTo time.Time}`; `clock.Watcher{Synced func() bool; Wall func() time.Time; Mono func() time.Duration}`, `(*Watcher).Check() (Jump, bool)` — `true` sekali, saat pertama tersinkron setelah tidak; `clock.Wait(ctx, synced func() bool, max, every time.Duration)`.
- `finalize.Meta.TimeUncertain bool` (`time_uncertain`), `Finalizer.Uncertain func() bool`, `(*Finalizer).Correct(clock.Jump) error`: ganti nama segmen di `rec/` yang namanya di luar `[NewFrom, NewTo]`, geser `started_at` dan lepas tanda pada segmen outbox buatan proses ini. Lompatan di bawah 10 detik tidak menggeser waktu.
- Server: kolom `recordings.time_uncertain`; `POST /api/edge/uploads` menerima `time_uncertain`; selama belum `ready`, `started_at` dan tanda ikut diperbarui; daftar rekaman mengembalikan `time_uncertain`.

- [ ] Tes: `TestWatcherReportsOneJump`, `TestWatcherNoJumpWhenSyncedFromStart`, `TestWaitGivesUp`, `TestCorrectForward`, `TestCorrectBackward`, `TestCorrectLeavesNewNames`, `TestUncertainMarked`; server `TestUploadTimeUncertain`; web `node --test` untuk `layout` meneruskan tanda.
- [ ] Lihat gagal, buat, lihat lulus, commit.

### Task 5: Heartbeat (E9)

**Files:** Create `internal/status/status.go`, `status_test.go` (agen); `vps-backend/internal/api/heartbeat.go`, `heartbeat_test.go`; `internal/store/nodes.go`. Modify `recorder.go`, `supervisor.go`, `main.go`, `server/client.go`, `database/schema.sql`, `api/api.go`.

**Interfaces:**
- Produces: `POST /api/edge/heartbeat` `{"local_ips":[],"wireguard_ip":"","disk_free":n,"disk_total":n,"queue":n,"dropped":n,"bad":n,"cameras":[{"id":n,"recording":bool,"main_codec":"","sub_codec":"","last_error":""}]}` → `200 {}`. Tabel `node_status(workspace_id PK, last_seen_at, data JSON)`; kolom `cameras.main_codec, sub_codec, last_recording_at, last_error`.
- `recorder.Options.OnError func(cameraID int64, message string)` (sudah disensor). `recording` = ada segmen di folder run aktif yang berubah dalam 30 detik terakhir.
- Kamera milik gedung lain di dalam heartbeat diabaikan.

- [ ] Tes: `TestReport` (antrean, rusak, merekam, error disensor), `TestHeartbeatStores`, `TestHeartbeatOtherWorkspaceIgnored`, `TestHeartbeatAuth`, `TestOnErrorRedacted`.
- [ ] Lihat gagal, buat, lihat lulus, commit.

### Task 6: Periksa kamera (E2)

**Files:** Create `internal/recorder/probe.go`, `probe_test.go`. Modify `recorder.go`, `cmd/cctv-agent/main.go`.

**Interfaces:**
- Produces: `Candidates(rawURL string, sub bool) []string` (asli, lalu `/ch1/main`, `/h264/ch1/main/av_stream`, atau padanan `sub`; tanpa dobel); `Probe(ctx, ffprobe, url string) (codec string, err error)` (batas 10 detik, error disensor); `Resolve(ctx, ffprobe, rawURL string, sub bool) (url, codec string, err error)`; `recorder.Options.FFprobe string`, `OnCodec func(cameraID int64, main, sub string)`. Perintah `cctv-agent probe <url>`.
- Perekam memeriksa sebelum percobaan pertama dan setelah percobaan yang tidak menghasilkan data. Gagal periksa: tetap merekam dengan alamat asli.

- [ ] Tes: `TestCandidates`, `TestResolveFallbackPath` (kamera palsu di `/ch1/main`, config salah path), `TestProbeErrorRedacted`, `TestRunUsesResolvedURL`.
- [ ] Lihat gagal, buat, lihat lulus, commit.

### Task 7: Hapus otomatis dan Drive penuh (6.7)

**Files:** Create `vps-backend/internal/retention/retention.go`, `retention_test.go`. Modify `internal/store/recordings.go`, `internal/drive/client.go`, `drivetest`, `internal/config/config.go`, `cmd/cctv-server/main.go`.

**Interfaces:**
- Produces: `store.ExpiredRecordings(ctx, before time.Time, limit int)` (`time_uncertain` memakai waktu unggah), `store.OldestRecordings(ctx, before time.Time, limit int)`, `store.DeleteRecording(ctx, id)`; `drive.Client.Quota(ctx) (limit, usage int64, err error)`; `retention.Job{Store; Drive; Days int; Now func() time.Time}.Run(ctx) (Result{Expired, Early int}, error)`. `config.RetentionDays` dari `RETENTION_DAYS` (bawaan 30; bukan angka atau < 1: server menolak jalan).
- Hapus Drive dulu, baru baris. Drive error: baris dipertahankan. ≥90% catat peringatan; ≥95% hapus tertua sampai di bawah 95%, tidak pernah yang berumur < 24 jam.

- [ ] Tes: `TestExpiredRemoved`, `TestUncertainUsesUploadTime`, `TestDriveErrorKeepsRow`, `TestFullDeletesOldest`, `TestFullKeepsLastDay`, `TestRetentionDaysInvalid`.
- [ ] Lihat gagal, buat (jalan saat mulai dan tiap jam), lihat lulus, commit.

### Task 8: Token Drive tahan gangguan

**Files:** Modify `vps-backend/internal/drive/oauth.go`; Test `oauth_test.go`.

- [ ] Tes: `TestUnwritableTokenStillWorks` (folder token hanya-baca: `Token()` tetap sukses), `TestRefreshHasTimeout` (klien penyegar punya batas 30 detik).
- [ ] Lihat gagal, buat, lihat lulus, commit.

### Task 9: Ujian tahan banting ujung ke ujung dan dokumen

**Files:** Modify `testkit/e2e.sh`, `vps-backend/cmd/fakedrive/main.go` (`POST /_cut?bytes=N`), `README.md`, `docs/superpowers/2026-12-27-tahap-1-keputusan.md` (tandai yang sudah dikerjakan).

- [ ] Langkah e2e baru: unggahan diputus di tengah → tetap satu file per baris `ready`; agen dimulai ulang saat server mati → tetap merekam; baris `node_status` terisi dan `cameras.main_codec` sesuai codec uji.
- [ ] Jalankan `testkit/e2e.sh` dan `testkit/e2e.sh h265 g711`, keduanya `E2E LULUS`. Commit.
