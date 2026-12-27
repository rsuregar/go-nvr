# Tahap 1: Satu Kamera sampai Playback — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Kamera RTSP palsu direkam agen, diunggah ke Google Drive, lalu bisa dicari, diputar, dan di-seek di web setelah login.

**Architecture:** Dua program Go terpisah. Agen merekam ke disk, merapikan file, lalu mengunggah ke alamat yang diberikan server. Server memegang token Drive, database, sesi login, dan meneruskan video ke browser. Agen memperlakukan alamat unggah sebagai URL biasa, jadi bila unggah tanpa token ternyata ditolak Drive, hanya server yang berubah.

**Tech Stack:** Go 1.26, MariaDB, FFmpeg, MediaMTX (hanya untuk tes), HTML + Tailwind + JS modul, Node (hanya untuk tes dan membangun CSS).

**Spec:** [PRD_Master_CCTV_Platform_v3.2.md](../../../PRD_Master_CCTV_Platform_v3.2.md)

## Global Constraints

- Go: `go 1.26.0` di kedua `go.mod`. Modul: `github.com/rsuregar/go-nvr/vps-backend` dan `github.com/rsuregar/go-nvr/edge-stb-agent`.
- Dependensi server hanya: `github.com/go-sql-driver/mysql v1.11.0`, `golang.org/x/crypto v0.62.0`, `golang.org/x/oauth2 v0.38.0`, `golang.org/x/term v0.49.0`. Agen: pustaka standar saja. Router: `net/http` bawaan.
- Agen harus bisa dibangun dengan `GOOS=linux GOARCH=arm64 CGO_ENABLED=0`.
- Semua waktu disimpan dan dikirim dalam UTC (RFC3339). Tampilan memakai zona waktu gedung, bawaan `Asia/Jakarta`.
- Video tidak pernah di-encode ulang; audio menjadi AAC 64k.
- Token Drive, URL RTSP, dan kunci STB tidak pernah masuk log atau respons API ke browser. ID file Drive tidak pernah dikirim ke browser.
- Error API berbentuk `{"error":"<kode>"}`. Data yang tidak boleh dilihat dibalas 404.
- Tahap ini hanya mengenal Super Admin. Setiap endpoint pemakai menolak user lain dengan 404 sampai Tahap 3.
- Slug gedung dan kode kamera: `^[a-z0-9-]{1,100}$`.
- `database/schema.sql` diubah langsung dan database dev dibuat ulang; migrasi baru diperlukan setelah Tahap 8.
- Kerja di cabang `tahap-1`. Repo belum punya commit, jadi commit pertama di cabang itu berisi PRD dan dokumen.
- Tes memakai port lokal dan soket. Di sandbox Claude Code itu diblokir, jadi jalankan tes di luar sandbox.

## Review Focus

1. Agen dimatikan paksa saat merekam lalu dinyalakan lagi: potongan yang tersisa muncul tepat satu kali. (Task 7)
2. Jawaban `complete` hilang di jalan: agen mengulang, dan di Drive tetap ada satu file. (Task 4, Task 8)
3. Browser meminta range di luar file atau menutup tab saat memutar: 416 diteruskan, koneksi ke Drive ditutup. (Task 5)
4. Rekaman melewati tengah malam: muncul di kedua tanggal. (Task 5, Task 9)
5. Kamera tanpa suara atau bersuara G.711: tetap terekam. (Task 6)

## Tidak termasuk Tahap 1

Lanjut unggah dari byte terakhir, cache config di disk, pemeriksaan NTP, disk penuh, heartbeat dan laporan file rusak, hapus 30 hari, perintah `probe`, coba path RTSP lain (Tahap 2). Izin dan halaman Kelola (Tahap 3). Live (Tahap 4).

## Peta file

| Lokasi | Tanggung jawab |
|---|---|
| `database/schema.sql` | Tabel Tahap 1: `users`, `sessions`, `workspaces`, `cameras`, `recordings` |
| `vps-backend/cmd/cctv-server/main.go` | Subperintah: `serve`, `create-admin`, `seed`, `drive-login`, `drive-check` |
| `vps-backend/cmd/fakedrive/main.go` | Drive palsu sebagai program, untuk tes ujung ke ujung |
| `vps-backend/internal/config` | Baca environment |
| `vps-backend/internal/store` | Semua SQL; `storetest` membuat database tes |
| `vps-backend/internal/auth` | Password, token sesi, pembatas percobaan |
| `vps-backend/internal/drive` | Klien Drive dan OAuth; `drivetest` adalah Drive palsu |
| `vps-backend/internal/api` | Router dan handler |
| `edge-stb-agent/cmd/cctv-agent/main.go` | Merangkai worker |
| `edge-stb-agent/internal/{config,server,recorder,finalize,uploader}` | Satu paket satu tugas |
| `testkit/` | `testdb.sh`, `fakecam.sh`, `e2e.sh` |
| `web-dashboard/` | `index.html`, `app.js`, `timeline.js`, `src.css`, `styles.css` |

---

### Task 1: Skema, store, dan admin pertama

**Files:**
- Create: `database/schema.sql`, `testkit/testdb.sh`, `.gitignore`
- Create: `vps-backend/go.mod`, `vps-backend/cmd/cctv-server/main.go`, `vps-backend/internal/config/config.go`
- Create: `vps-backend/internal/store/{store,users,cameras,recordings}.go`, `vps-backend/internal/store/storetest/storetest.go`
- Create: `vps-backend/internal/auth/password.go`
- Test: `vps-backend/internal/store/store_test.go`, `vps-backend/internal/auth/password_test.go`

**Interfaces:**
- Produces:

```go
// store
var ErrNotFound = errors.New("not found")
type User struct{ ID int64; Name, Email, PasswordHash string; IsSuperAdmin bool }
type Workspace struct{ ID int64; Slug, Name, Timezone string }
type Camera struct{ ID, WorkspaceID int64; Code, Name, RTSPURL, RTSPSubURL string; IsActive bool }
type Recording struct{ ID int64; SegmentUID string; CameraID int64; StartedAt time.Time
    DurationMS, FileSize int64; MD5, GDriveFileID, Status string } // Status: "uploading" | "ready"
func Open(dsn string) (*Store, error)
func (s *Store) CreateUser(ctx context.Context, u User) (int64, error)
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error)
func (s *Store) CreateWorkspace(ctx context.Context, w Workspace, edgeKeyHash [32]byte) (int64, error)
func (s *Store) WorkspaceByEdgeKey(ctx context.Context, hash [32]byte) (Workspace, error)
func (s *Store) Workspaces(ctx context.Context) ([]Workspace, error)
func (s *Store) CreateCamera(ctx context.Context, c Camera) (int64, error)
func (s *Store) CameraByID(ctx context.Context, id int64) (Camera, error)
func (s *Store) CamerasByWorkspace(ctx context.Context, workspaceID int64) ([]Camera, error)
func (s *Store) InsertRecording(ctx context.Context, r Recording) (Recording, error) // SegmentUID sudah ada: kembalikan baris lama
func (s *Store) SetRecordingFile(ctx context.Context, id int64, gdriveID string) error // "" menjadi NULL
func (s *Store) MarkReady(ctx context.Context, id int64) error
func (s *Store) RecordingByID(ctx context.Context, id int64) (Recording, error)
func (s *Store) ReadyRecordings(ctx context.Context, cameraID int64, from, to time.Time) ([]Recording, error)
// storetest
func New(t testing.TB) *store.Store // database baru per tes, dihapus di akhir
// auth
func HashPassword(pw string) (string, error)
func CheckPassword(hash, pw string) bool
```

- [ ] **Step 1: Cabang dan commit dokumen**

```bash
git switch -c tahap-1
git add PRD_Master_CCTV_Platform_v3.2.md docs && git commit -m "docs: PRD v3.2 dan rencana Tahap 1"
```

- [ ] **Step 2: Tulis `database/schema.sql`** tanpa `CREATE DATABASE` atau `USE`, InnoDB, `utf8mb4_unicode_ci`. Kolom mengikuti PRD bab 9 untuk lima tabel di atas, dengan ketentuan: `sessions.token_hash` dan `workspaces.edge_key_hash` `BINARY(32) UNIQUE`; `sessions.kind ENUM('web','mobile','tv')`; `recordings.segment_uid CHAR(32) UNIQUE`; `recordings.gdrive_file_id VARCHAR(191) NULL UNIQUE`; `recordings.status ENUM('uploading','ready')`; semua waktu `DATETIME(3)`; indeks `(camera_id, started_at)`; `recordings.camera_id` memakai `ON DELETE RESTRICT`; `workspaces.timezone` bawaan `'Asia/Jakarta'`.

- [ ] **Step 3: Tulis `testkit/testdb.sh <perintah...>`**: membuat MariaDB sementara di `mktemp -d` dengan `--skip-networking` dan soket, mengekspor `TEST_DB_DSN=root@unix(<soket>)/`, menjalankan perintah, lalu mematikan proses miliknya sendiri dan menghapus folder itu lewat `trap`. Kode keluar sama dengan kode perintah.

- [ ] **Step 4: Tulis tes yang gagal.** `storetest.New` memanggil `t.Fatal` bila `TEST_DB_DSN` kosong; tes tidak boleh dilewati diam-diam.

```go
func TestInsertRecordingIsIdempotent(t *testing.T) {
    s := storetest.New(t); cam := seedCamera(t, s)
    r := store.Recording{SegmentUID: strings.Repeat("a", 32), CameraID: cam, StartedAt: t0, DurationMS: 300000, FileSize: 10, MD5: strings.Repeat("b", 32)}
    a, err := s.InsertRecording(ctx, r); must(t, err)
    r.FileSize = 99
    b, err := s.InsertRecording(ctx, r); must(t, err)
    if a.ID != b.ID || b.FileSize != 10 || b.Status != "uploading" { t.Fatalf("%+v %+v", a, b) }
}
func TestReadyRecordingsOverlap(t *testing.T) {
    // rekaman 23:58–00:03; "uploading" tidak ikut
    // query [00:00, 24:00) hari berikutnya  -> 1 baris
    // query [00:00, 24:00) hari sebelumnya  -> 1 baris
    // query mulai tepat 00:03               -> 0 baris
}
func TestTimesAreUTC(t *testing.T) { /* simpan 03:04:05.678Z, baca lagi: Equal dan Location()==UTC */ }
func TestPassword(t *testing.T) {
    // 11 karakter -> error; 73 byte -> error; 12 karakter -> hash; CheckPassword benar/salah
}
```

- [ ] **Step 5: Jalankan, pastikan gagal.** Run: `cd vps-backend && ../testkit/testdb.sh go test ./...` Expected: FAIL, simbol belum ada.

- [ ] **Step 6: Implementasi store dan password.** `Open` memaksa `parseTime=true`, `loc=UTC`, `time_zone='+00:00'` lewat `mysql.ParseDSN`, apa pun isi DSN. Bcrypt cost 12.

- [ ] **Step 7: Subperintah `create-admin --name --email`**: password diketik dua kali lewat `x/term`, tidak lewat argumen. `config.Load() (Config, error)` membaca `DB_DSN`, `LISTEN_ADDR` (bawaan `127.0.0.1:8080`), `WEB_DIR`, `COOKIE_SECURE` (bawaan `true`), `DRIVE_CLIENT_FILE`, `DRIVE_TOKEN_FILE`, `DRIVE_ROOT_NAME` (bawaan `CCTV`), `DRIVE_FAKE_URL`.

- [ ] **Step 8: Jalankan tes.** Run: `../testkit/testdb.sh go test ./... && go vet ./...` Expected: `ok` untuk `store` dan `auth`.

- [ ] **Step 9: Commit** `feat(server): skema, store, dan create-admin`. `.gitignore` memuat `.env`, `token.json`, `client_secret*.json`, `node_modules/`, `/bin/`, `.superpowers/`.

---

### Task 2: Login dan sesi web

**Files:**
- Create: `vps-backend/internal/store/sessions.go`, `vps-backend/internal/auth/{token,limiter}.go`, `vps-backend/internal/api/{api,session}.go`
- Test: `vps-backend/internal/auth/limiter_test.go`, `vps-backend/internal/api/session_test.go`

**Interfaces:**
- Consumes: `store.UserByEmail`, `auth.CheckPassword`, `storetest.New`
- Produces:

```go
// auth
func NewToken() (token string, hash [32]byte) // 32 byte acak base64url; hash = SHA-256
func HashToken(token string) [32]byte
func NewLimiter(max int, window time.Duration, now func() time.Time) *Limiter
func (l *Limiter) Blocked(key string) bool
func (l *Limiter) Fail(key string)
// store
func (s *Store) CreateSession(ctx context.Context, userID int64, hash [32]byte, kind string, expires time.Time) error
func (s *Store) SessionUser(ctx context.Context, hash [32]byte, now time.Time) (User, error) // kedaluwarsa: ErrNotFound
func (s *Store) TouchSession(ctx context.Context, hash [32]byte, now, expires time.Time) error
func (s *Store) DeleteSession(ctx context.Context, hash [32]byte) error
// api
type Server struct{ Store *store.Store; Cfg config.Config; Now func() time.Time }
func (s *Server) Handler() http.Handler
func (s *Server) requireUser(next http.HandlerFunc) http.HandlerFunc // 401 tanpa sesi, 404 bila bukan super admin
```

- [ ] **Step 1: Tulis tes yang gagal**

```go
func TestLogin(t *testing.T) {
    // benar  -> 200, cookie "nvr_session": HttpOnly, Secure, SameSite=Strict, Path=/, Max-Age=604800
    // salah  -> 401 {"error":"invalid_login"}; email tidak dikenal -> balasan yang sama persis
    // GET /api/me tanpa cookie -> 401; dengan cookie -> 200 {"name","email","is_super_admin"}
    // user biasa: /api/me -> 404
    // logout -> 204, lalu cookie lama -> 401
    // Content-Type selain application/json -> 415
}
func TestLoginRateLimit(t *testing.T) {
    // 5 gagal untuk satu email -> percobaan ke-6 429, juga dengan password benar
    // 20 gagal dari satu IP dengan email berbeda -> 429
    // jam maju 15 menit -> boleh lagi
}
func TestSessionSlides(t *testing.T) { // hari ke-6 dipakai -> hari ke-12 masih hidup; 7 hari diam -> 401
}
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Run: `../testkit/testdb.sh go test ./internal/...` Expected: FAIL.

- [ ] **Step 3: Implementasi.** Email tidak dikenal tetap menjalankan bcrypt pada hash tiruan agar waktunya sama. IP diambil dari elemen terakhir `X-Forwarded-For` hanya bila `RemoteAddr` loopback. `TouchSession` paling sering sekali per jam per sesi. Badan permintaan dibatasi 64 KB. `COOKIE_SECURE=false` hanya menghilangkan atribut `Secure`.

- [ ] **Step 4: Jalankan tes.** Expected: PASS.

- [ ] **Step 5: Commit** `feat(server): login dan sesi yang bisa dicabut`

---

### Task 3: Klien Google Drive

**Files:**
- Create: `vps-backend/internal/drive/{client,oauth,check}.go`, `vps-backend/internal/drive/drivetest/drivetest.go`, `vps-backend/cmd/fakedrive/main.go`
- Modify: `vps-backend/cmd/cctv-server/main.go`
- Test: `vps-backend/internal/drive/client_test.go`, `vps-backend/internal/drive/oauth_test.go`

**Interfaces:**
- Produces:

```go
var ErrNotFound = errors.New("drive: not found")
type Client struct{ HTTP *http.Client; APIBase, UploadBase string }
type FileInfo struct{ ID string; Size int64; MD5 string; Trashed bool }
type UploadSpec struct{ ID, Name, ParentID string; Size int64 }
func (c *Client) NewID(ctx context.Context) (string, error)
func (c *Client) EnsureFolder(ctx context.Context, name, parentID string) (string, error)
func (c *Client) StartUpload(ctx context.Context, u UploadSpec) (uploadURL string, err error)
func (c *Client) Stat(ctx context.Context, id string) (FileInfo, error)
func (c *Client) Delete(ctx context.Context, id string) error // sudah tidak ada: nil
func (c *Client) Open(ctx context.Context, id, rangeHeader string) (*http.Response, error)
func Login(ctx context.Context, clientFile, tokenFile string, out io.Writer) error
func NewClient(ctx context.Context, clientFile, tokenFile string) (*Client, error)
func Check(ctx context.Context, c *Client, plain *http.Client, out io.Writer) error
// drivetest
type Fake struct{ /* ... */ }
func New() *Fake                      // http.Handler
func (f *Fake) Files() []drive.FileInfo
func (f *Fake) CorruptNextUpload()    // file berikutnya disimpan dengan isi berubah
```

- [ ] **Step 1: Tulis tes yang gagal** terhadap `drivetest`:

```go
func TestUploadRoundTrip(t *testing.T) {
    // NewID -> StartUpload -> PUT dengan http.Client polos tanpa Authorization -> 200
    // Stat: Size dan MD5 cocok; Open "bytes=2-5" -> 206, 4 byte, Content-Range "bytes 2-5/<size>"
    // StartUpload dengan ID yang sudah terisi -> error; Delete lalu Stat -> ErrNotFound; Delete lagi -> nil
}
func TestEnsureFolderConcurrent(t *testing.T) { // 10 goroutine, nama sama -> satu folder, ID sama
}
func TestTokenFileSavedOnRefresh(t *testing.T) {
    // token kedaluwarsa + server token palsu -> token.json berisi access token baru,
    // refresh_token lama tetap ada bila balasan tidak menyertakannya, izin file 0600
}
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Run: `go test ./internal/drive/...` Expected: FAIL.

- [ ] **Step 3: Implementasi klien.** Basis: `https://www.googleapis.com/drive/v3` dan `https://www.googleapis.com/upload/drive/v3`.
  - `NewID`: `GET /files/generateIds?count=1&space=drive&type=files`.
  - `StartUpload`: `POST /files?uploadType=resumable` dengan `X-Upload-Content-Type: video/mp4` dan `X-Upload-Content-Length`; hasil dari header `Location`.
  - `Stat`: `fields=id,size,md5Checksum,trashed`; `size` datang sebagai string.
  - `EnsureFolder`: cari dengan `files.list` (nama, induk, tipe folder, `trashed=false`), buat bila tidak ada; hasil disimpan di memori, dilindungi mutex. `parentID` kosong berarti `root`. Tanda kutip dan garis miring terbalik di nama di-escape.
  - Klien HTTP: `ResponseHeaderTimeout` 30 detik, tanpa batas waktu total.

- [ ] **Step 4: Implementasi OAuth.** Scope hanya `https://www.googleapis.com/auth/drive.file`. `Login` membuka port acak di `127.0.0.1`, mencetak URL, memeriksa `state`, memakai PKCE, `access_type=offline`, `prompt=consent`. Token ditulis ke file sementara lalu di-rename.

- [ ] **Step 5: `Check` dan subperintah `drive-check`**: folder `CCTV-CHECK`, unggah 1 MB acak lewat klien **polos**, `Stat`, baca `bytes=0-99` (harus 206), hapus file. Mencetak satu baris per langkah dan `LULUS`, atau `GAGAL: unggah tanpa token ditolak (<status>)`. Tes: `Check` terhadap Drive palsu mencetak `LULUS`.

- [ ] **Step 6: Jalankan tes.** Expected: PASS.

- [ ] **Step 7: Commit** `feat(server): klien Google Drive, login, dan drive-check`

- [ ] **Step 8: Uji Drive asli (butuh pemilik).** Bila `client_secret.json` sudah ada: pemilik menjalankan `cctv-server drive-login` dan menyetujui di browser, lalu `cctv-server drive-check`. Expected: `LULUS`. Bila belum ada, catat **belum diuji** dan lanjut. Bila `GAGAL` karena token, catat keputusan: `upload_url` pada Task 4 diganti endpoint server yang meneruskan isi ke Drive tanpa menyimpan (PRD bab 3). Agen tidak berubah.

---

### Task 4: API untuk STB

**Files:**
- Create: `vps-backend/internal/api/edge.go`
- Modify: `vps-backend/internal/api/api.go`, `vps-backend/cmd/cctv-server/main.go`
- Test: `vps-backend/internal/api/edge_test.go`

**Interfaces:**
- Consumes: `store.InsertRecording/SetRecordingFile/MarkReady/WorkspaceByEdgeKey/CamerasByWorkspace`, `drive.Client`, `drivetest.Fake`, `auth.HashToken`
- Produces: field baru `Drive *drive.Client` pada `api.Server`.
- Produces (kontrak HTTP, `Authorization: Bearer <kunci STB>`):

```text
GET  /api/edge/config -> 200 {"workspace":"gedung-1","cameras":[{"id":1,"code":"gerbang","name":"Gerbang","rtsp_url":"rtsp://..."}]}
POST /api/edge/uploads {"segment_uid","camera_id","started_at","duration_ms","size","md5"}
     -> 200 {"recording_id":7,"status":"uploading","upload_url":"https://..."}
     -> 200 {"recording_id":7,"status":"ready"}
POST /api/edge/uploads/{id}/complete -> 200 {"status":"ready"} | 409 {"error":"not_uploaded"} | 409 {"error":"mismatch"}
```
- Produces: subperintah `seed --workspace <slug> --camera <kode> --rtsp <url>` yang mencetak kunci STB satu kali (hanya untuk pengembangan sampai Tahap 3).

- [ ] **Step 1: Tulis tes yang gagal**

```go
func TestEdgeAuth(t *testing.T)   // tanpa/salah kunci -> 401; config hanya kamera aktif milik gedungnya
func TestUploadFlow(t *testing.T) // uploads -> PUT -> complete -> ready; satu file di folder CCTV/gedung-1/gerbang/2026-12-28
                                  // untuk started_at 2026-12-27T17:30:00Z (tanggal memakai zona gedung)
func TestCompleteLostThenRetry(t *testing.T) {
    // PUT sukses, complete TIDAK dipanggil; uploads diulang -> status "ready"; len(fake.Files()) == 1
}
func TestCompleteBeforeUpload(t *testing.T) // 409 not_uploaded
func TestCorruptUpload(t *testing.T) {
    // CorruptNextUpload -> complete 409 mismatch; file dihapus; uploads lagi + PUT + complete -> ready; 1 file
}
func TestUploadRejects(t *testing.T) {
    // kamera gedung lain -> 404, juga complete untuk rekaman gedung lain -> 404
    // segment_uid bukan ^[0-9a-f]{32}$, md5 sama, size 0 atau > 5 GiB, duration 0 atau > 3600000 -> 400
}
func TestDriveDown(t *testing.T) // Drive 500 -> 502 {"error":"drive_unavailable"}, baris tetap "uploading"
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Run: `../testkit/testdb.sh go test ./internal/api/` Expected: FAIL.

- [ ] **Step 3: Implementasi `uploads`.** Urutan setelah `InsertRecording`:
  1. Status `ready`: balas `ready`.
  2. Belum ada ID file: `NewID` lalu `SetRecordingFile`.
  3. Sudah ada ID: `Stat`. Cocok, `MarkReady` dan balas `ready`. Tidak cocok atau di sampah, `Delete`, ID baru. `ErrNotFound`, pakai ID lama.
  4. `EnsureFolder` berantai, lalu `StartUpload`. Nama file: `<kode>_<YYYYMMDD-HHMMSS lokal>_<8 huruf awal uid>.mp4`.

  Ukuran dan md5 yang dibandingkan selalu yang tersimpan di database. Bila permintaan ulang membawa ukuran atau md5 berbeda untuk rekaman yang belum `ready`, baris diperbarui dengan nilai baru sebelum langkah 3 (tambahkan `store.UpdateRecordingFacts(ctx, id, size int64, md5 string, durationMS int64) error`).

- [ ] **Step 4: Implementasi `complete`, `config`, dan `seed`.**

- [ ] **Step 5: Jalankan tes.** Expected: PASS.

- [ ] **Step 6: Commit** `feat(server): API unggah STB yang aman diulang`

---

### Task 5: Daftar dan putar rekaman

**Files:**
- Create: `vps-backend/internal/api/recordings.go`
- Modify: `vps-backend/internal/api/api.go`, `vps-backend/cmd/cctv-server/main.go` (`serve`)
- Test: `vps-backend/internal/api/recordings_test.go`

**Interfaces:**
- Consumes: `requireUser`, `store.ReadyRecordings`, `drive.Client.Open`
- Produces:

```text
GET /api/workspaces                        -> [{"id","slug","name","timezone"}]
GET /api/workspaces/{id}/cameras           -> [{"id","code","name","is_active"}]        (tanpa URL RTSP)
GET /api/cameras/{id}/recordings?from&to   -> [{"id","started_at","duration_ms","file_size"}] urut waktu
GET /api/recordings/{id}/stream            -> 200 | 206 | 416
```

- [ ] **Step 1: Tulis tes yang gagal**

```go
func TestStream(t *testing.T) {
    // tanpa sesi 401; tanpa Range 200 + Accept-Ranges: bytes; "bytes=10-19" 206, 10 byte, Content-Range benar
    // "bytes=999999999-" 416; "bytes=0-1,5-6" atau "abc" -> diabaikan, 200
    // Cache-Control: no-store; Content-Type: video/mp4; tidak ada header Drive lain yang bocor
    // rekaman "uploading" 404; file hilang di Drive 404; Drive 500 -> 502
    // HEAD -> 200 dengan Content-Length dari database, tanpa memanggil Drive
}
func TestStreamClientGone(t *testing.T) // klien memutus -> konteks permintaan ke Drive batal dalam 2 detik
func TestListRecordings(t *testing.T)   // rentang > 31 hari, terbalik, atau format salah -> 400; lewat tengah malam muncul di dua hari
func TestNoSecretsInJSON(t *testing.T)  // semua respons pemakai tidak memuat "rtsp://" dan "gdrive"
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Expected: FAIL.

- [ ] **Step 3: Implementasi.** Header yang disalin dari Drive hanya `Content-Length` dan `Content-Range`; sisanya ditentukan server. Range diteruskan hanya bila cocok `^bytes=(\d+-\d*|-\d+)$`.

- [ ] **Step 4: `serve`**: `ReadHeaderTimeout` 10 detik, tanpa `WriteTimeout`, berhenti rapi saat SIGTERM. Bila `WEB_DIR` diisi, menyajikan file web dengan `Content-Security-Policy: default-src 'self'; media-src 'self'`, `X-Content-Type-Options: nosniff`, dan `Referrer-Policy: same-origin`. `DRIVE_FAKE_URL` hanya diterima bila host-nya loopback; selain itu `serve` menolak menyala.

- [ ] **Step 5: Jalankan tes.** Expected: PASS.

- [ ] **Step 6: Commit** `feat(server): daftar dan putar rekaman dengan seek`

---

### Task 6: Kamera palsu dan perekam

**Files:**
- Create: `testkit/fakecam.sh`, `edge-stb-agent/go.mod`, `edge-stb-agent/internal/recorder/{recorder,redact}.go`
- Test: `edge-stb-agent/internal/recorder/recorder_test.go`

**Interfaces:**
- Produces:

```go
type Camera struct{ ID int64; Code, RTSPURL string }
type Options struct{ FFmpeg, RecDir string; SegmentSeconds int; StallAfter, RestartDelay time.Duration; Log *slog.Logger }
func Args(rtspURL, runDir string, segmentSeconds int) []string
func Run(ctx context.Context, cam Camera, o Options, onRun func(runDir string, active bool)) // berjalan sampai ctx batal
func Redact(s string) string // rtsp://admin:KODE@1.2.3.4/x -> rtsp://***@1.2.3.4/x
```
- Produces: tata letak `rec/<camera_id>/<run_uid 16 hex>/<20060102T150405Z>.mp4`. Setiap kali FFmpeg dimulai, folder run baru, sehingga jam yang mundur tidak bisa menimpa file lama.
- Produces: `testkit/fakecam.sh <h264|h265> <aac|g711|none> [port]`: MediaMTX di `127.0.0.1` dan FFmpeg yang menyiarkan `rtsp://127.0.0.1:<port>/ch1/main` (640x360, 15 fps, keyframe tiap 2 detik, tanpa B-frame, jam terlihat di gambar). Mencetak `READY` saat stream bisa dibaca dan membersihkan prosesnya sendiri saat keluar.

- [ ] **Step 1: Tulis tes yang gagal**

```go
func TestArgs(t *testing.T) // sama persis dengan daftar di Step 3
func TestRedact(t *testing.T) // termasuk password berisi '@' dan dua URL dalam satu baris
func TestRecordVariants(t *testing.T) {
    // paralel: h264+aac, h264+none, h265+g711; segmen 4 detik, rekam 10 detik
    // tiap varian: >= 2 file; ffprobe: codec video sesuai, audio "aac" atau tidak ada
}
func TestRestartsAfterDrop(t *testing.T) // kamera dimatikan 3 detik lalu hidup -> folder run kedua berisi file
func TestStallKillsFFmpeg(t *testing.T)  // "ffmpeg" palsu yang diam; StallAfter 1 detik -> diulang; onRun(dir,false) dipanggil
func TestLogsNeverContainPassword(t *testing.T)
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Run: `cd edge-stb-agent && go test ./internal/recorder/` Expected: FAIL.

- [ ] **Step 3: Implementasi.** Argumen tetap:

```text
-nostdin -hide_banner -loglevel error -rtsp_transport tcp -timeout 10000000 -i <url>
-map 0:v:0 -map 0:a:0? -c:v copy -c:a aac -b:a 64k
-f segment -segment_time <n> -segment_format mp4
-segment_format_options movflags=+frag_keyframe+empty_moov+default_base_moof
-reset_timestamps 1 -strftime 1 <runDir>/%Y%m%dT%H%M%SZ.mp4
```
  Proses diberi `TZ=UTC`. Bawaan: `StallAfter` 30 detik (total ukuran folder run tidak bertambah), `RestartDelay` 5 detik. Saat `ctx` batal: SIGINT, tunggu 5 detik, lalu SIGKILL.

- [ ] **Step 4: Jalankan tes.** Expected: PASS, seluruh paket di bawah 60 detik.

- [ ] **Step 5: Commit** `feat(agent): perekam RTSP tahan putus dan kamera palsu`

---

### Task 7: Rapikan segmen

**Files:**
- Create: `edge-stb-agent/internal/finalize/finalize.go`
- Test: `edge-stb-agent/internal/finalize/finalize_test.go`

**Interfaces:**
- Consumes: tata letak `rec/` dari Task 6
- Produces:

```go
type Meta struct {
    SegmentUID string    `json:"segment_uid"`
    CameraID   int64     `json:"camera_id"`
    StartedAt  time.Time `json:"started_at"`
    DurationMS int64     `json:"duration_ms"`
    Size       int64     `json:"size"`
    MD5        string    `json:"md5"`
}
type Finalizer struct {
    FFmpeg, FFprobe, RecDir, OutboxDir, BadDir string
    Grace    time.Duration              // bawaan 60 detik
    IsActive func(runDir string) bool
}
func SegmentUID(runUID, fileName string) string // 32 hex pertama SHA-256("<runUID>/<fileName>")
func (f *Finalizer) ScanOnce(ctx context.Context) (done, bad int, err error)
```
- Produces: `outbox/<uid>.mp4` dan `outbox/<uid>.json`. JSON selalu ditulis terakhir; file tanpa JSON belum siap.

- [ ] **Step 1: Tulis tes yang gagal**

```go
func TestSkipsFileBeingWritten(t *testing.T)  // run aktif: file terbaru dilewati, yang lebih lama diproses
func TestOldRunWaitsForGrace(t *testing.T)    // run tidak aktif, file baru diubah < Grace -> dilewati
func TestFinalizedFile(t *testing.T) {
    // atom moov sebelum mdat; h265 bertag "hvc1", h264 "avc1"; MD5, Size, DurationMS cocok dengan file; sumber terhapus
}
func TestCrashRecovery(t *testing.T) {
    // kill -9 ffmpeg saat merekam -> ScanOnce: 1 file, bisa diputar, durasi > 0
    // sumber dikembalikan (seolah mati sebelum menghapus) -> ScanOnce: UID sama, outbox tetap 1 pasang
}
func TestBadFile(t *testing.T)                // file 0 byte atau acak -> rusak/, tidak menghentikan file lain
func TestCanceledIsNotBad(t *testing.T)       // ctx batal saat ffmpeg berjalan -> sumber tetap di rec/
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Expected: FAIL.

- [ ] **Step 3: Implementasi.** Per file: `ffmpeg -i src -c copy [-tag:v hvc1] -movflags +faststart -f mp4 outbox/<uid>.tmp`, baca durasi dan codec dengan `ffprobe`, hitung MD5, `fsync` file, rename ke `.mp4`, tulis JSON lewat file sementara, `fsync` folder, baru hapus sumber. Durasi 0 dianggap rusak. Disk penuh (`ENOSPC`) adalah error, bukan file rusak: sumber tetap di tempat. Folder run kosong yang tidak aktif dihapus.

- [ ] **Step 4: Jalankan tes.** Expected: PASS.

- [ ] **Step 5: Commit** `feat(agent): rapikan segmen tanpa hilang dan tanpa dobel`

---

### Task 8: Pengunggah dan program agen

**Files:**
- Create: `edge-stb-agent/internal/{config/config.go,server/client.go,uploader/uploader.go}`, `edge-stb-agent/cmd/cctv-agent/main.go`, `edge-stb-agent/{config.example.json,Makefile}`
- Test: `edge-stb-agent/internal/config/config_test.go`, `edge-stb-agent/internal/uploader/uploader_test.go`

**Interfaces:**
- Consumes: kontrak HTTP Task 4, `finalize.Meta`, `recorder.Run`, `finalize.Finalizer`
- Produces:

```go
type Config struct{ ServerURL, EdgeKey, DataDir, FFmpeg, FFprobe string; SegmentSeconds int } // JSON snake_case
func Load(path string) (Config, error)
type UploadReply struct{ RecordingID int64; Status, UploadURL string }
func (c *Client) Config(ctx context.Context) ([]recorder.Camera, error)
func (c *Client) StartUpload(ctx context.Context, m finalize.Meta) (UploadReply, error)
func (c *Client) Complete(ctx context.Context, recordingID int64) error
type Uploader struct{ API *server.Client; HTTP *http.Client; OutboxDir string }
func (u *Uploader) ScanOnce(ctx context.Context) (uploaded int, err error)
```

- [ ] **Step 1: Tulis tes yang gagal** dengan server HTTP palsu:

```go
func TestDeletesOnlyAfterReady(t *testing.T) // complete 409 atau 500 -> file dan JSON tetap ada; 200 -> keduanya hilang
func TestAlreadyReady(t *testing.T)          // uploads membalas "ready" -> tidak ada PUT, file dihapus
func TestPutHasNoAuthorization(t *testing.T) // PUT: tanpa Authorization, Content-Length benar
func TestPutConflictGoesToComplete(t *testing.T) // PUT 409 -> complete tetap dipanggil
func TestOldestFirstAndContinue(t *testing.T)    // satu file 400 tidak menahan file berikutnya; server mati menghentikan putaran
func TestConfigRejects(t *testing.T) {
    // http:// ke host selain loopback -> error; edge_key kosong -> error; segment_seconds kosong -> 300
    // file config bisa dibaca user lain (izin selain 0600/0400) -> error
}
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Expected: FAIL.

- [ ] **Step 3: Implementasi pengunggah.** Dua klien terpisah: klien API membawa kunci STB, klien unggah polos dan tidak mengikuti redirect. Batas waktu API 30 detik; unggah 30 menit per file.

- [ ] **Step 4: Rangkai `main.go`.** Config server diambil saat mulai dan tiap 60 detik; kamera baru, berubah, atau hilang membuat perekamnya dinyalakan, diulang, atau dihentikan. Bila server tidak terjangkau, perekam yang ada tetap jalan. Perapih tiap 5 detik, pengunggah tiap 15 detik dengan jeda naik sampai 5 menit saat gagal. Kunci file di `data_dir` mencegah dua agen berjalan bersamaan.

- [ ] **Step 5: Jalankan tes dan build STB.** Run: `go test ./... && go vet ./... && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o ../bin/cctv-agent-arm64 ./cmd/cctv-agent && file ../bin/cctv-agent-arm64` Expected: PASS, `ELF 64-bit ... ARM aarch64 ... statically linked`.

- [ ] **Step 6: Commit** `feat(agent): unggah aman dan program agen`

---

### Task 9: Halaman web Rekaman

**Files:**
- Create: `web-dashboard/{index.html,app.js,timeline.js,src.css,styles.css,package.json}`
- Test: `web-dashboard/timeline.test.js`

**Interfaces:**
- Consumes: endpoint Task 2 dan Task 5
- Produces:

```js
export function dayRange(dateStr, timeZone)            // "2026-12-27","Asia/Jakarta" -> {from:Date, to:Date}
export function layout(segments, fromMs, toMs)         // -> [{index,leftPct,widthPct}] dipotong ke batas hari
export function segmentAt(segments, tMs)               // -> {index, offsetSec} | null bila bagian kosong
export function nextSegment(segments, tMs)             // -> index segmen pertama sesudah tMs | null
```

Tampilan (PRD bab 8: gelap, seperti aplikasi CCTV pada umumnya):

```text
+--------------------------------------------------------------+
| CCTV    Rekaman                                   Nama  Keluar|
+-------------+------------------------------------------------+
| v Gedung 1  | Gedung 1 - Gerbang        27 Des 2026  09:14:22 |
|   Gerbang < | +--------------------------------------------+  |
|   Lobi      | |                  VIDEO                     |  |
| > Gedung 2  | +--------------------------------------------+  |
|             | [<] [putar] [>]   1x 1,5x 2x 4x   [ tanggal ]   |
|             | 00 |####|  |##########|#####|_________|      24 |
+-------------+------------------------------------------------+
```

- [ ] **Step 1: Tulis tes yang gagal** (`node --test`)

```js
// dayRange("2026-12-27","Asia/Jakarta").from.toISOString() === "2026-12-26T17:00:00.000Z"; to = +24 jam
// dayRange("2026-03-29","Europe/Berlin"): to - from === 23 jam
// layout: segmen 23:58–00:03 -> hari kedua leftPct 0, widthPct = 3/1440*100
// segmentAt: tepat di awal -> offset 0; tepat di akhir -> null; bagian kosong -> null
// nextSegment: dari bagian kosong -> segmen sesudahnya; setelah yang terakhir -> null
```

- [ ] **Step 2: Jalankan, pastikan gagal.** Run: `cd web-dashboard && node --test` Expected: FAIL.

- [ ] **Step 3: Implementasi `timeline.js`,** lalu tes PASS.

- [ ] **Step 4: Implementasi halaman.** Perilaku yang ditetapkan:
  - Belum login atau balasan 401: tampil form login. Pesan: `Email atau kata sandi salah.` dan `Terlalu banyak percobaan. Coba lagi 15 menit lagi.`
  - Klik garis waktu: putar dari jam itu. Klik bagian kosong: loncat ke segmen berikutnya. Segmen habis: lanjut otomatis dengan kecepatan yang sama.
  - Tanpa rekaman: `Tidak ada rekaman pada tanggal ini.` Sedang memuat dan gagal memuat punya tampilan sendiri, dengan tombol `Coba lagi`.
  - Video gagal karena codec (`MediaError` kode 3 atau 4): `Browser ini tidak bisa memutar video kamera ini (H.265). Coba Chrome atau Safari versi baru.`
  - Teks dari server dipasang lewat `textContent`, bukan `innerHTML`.
  - Garis waktu bisa dipakai dengan keyboard: panah kiri/kanan 10 detik, dengan `Shift` 1 menit. Fokus terlihat.
  - Di bawah 768 px, daftar kamera menjadi menu yang dibuka tombol.
  - Tanpa skrip atau font dari luar. `@tailwindcss/cli` dikunci versinya di `package.json`; `styles.css` hasil `npx @tailwindcss/cli -i src.css -o styles.css --minify` ikut di-commit.

- [ ] **Step 5: Commit** `feat(web): login dan putar rekaman dengan garis waktu`

---

### Task 10: Uji ujung ke ujung

**Files:**
- Create: `testkit/e2e.sh`, `README.md`

**Interfaces:**
- Consumes: semua task sebelumnya

- [ ] **Step 1: Tulis `testkit/e2e.sh`** yang menyalakan database sementara, `fakedrive`, server, `fakecam.sh h264 aac`, dan agen (segmen 10 detik), lalu memeriksa:
  1. Dalam 60 detik ada minimal 2 rekaman lewat `GET /api/cameras/1/recordings`.
  2. `Range: bytes=0-99` membalas 206 dengan 100 byte.
  3. File yang diunduh utuh lolos `ffmpeg -v error -i <file> -f null -` tanpa pesan.
  4. Server dimatikan 15 detik lalu dinyalakan: rekaman selama server mati muncul, tanpa waktu mulai ganda.
  5. Agen di-`kill -9` lalu dinyalakan: perekaman lanjut, jumlah file di Drive palsu sama dengan jumlah baris `ready`.

  Mencetak satu baris `ok` per pemeriksaan dan `E2E LULUS`. Mode `--keep` membiarkan semuanya menyala dan mencetak alamat web untuk pemeriksaan manual. Mode `--real-drive` memakai `DRIVE_CLIENT_FILE` dan `DRIVE_TOKEN_FILE` menggantikan `fakedrive`, lalu menghapus hanya file yang dibuat tes itu.

- [ ] **Step 2: Jalankan.** Run: `testkit/e2e.sh` Expected: lima `ok`, `E2E LULUS`, selesai di bawah 2 menit.

- [ ] **Step 3: Ulangi dengan `h265 g711`.** Expected: `E2E LULUS`.

- [ ] **Step 4: Periksa di browser** dengan `testkit/e2e.sh --keep`: login, pilih kamera, putar, klik garis waktu di dua tempat, ganti ke 4x, biarkan pindah segmen otomatis, buka di lebar 375 px. Expected: semua jalan dan console tanpa error.

- [ ] **Step 5: Drive asli (butuh pemilik).** Syarat lolos Tahap 1 di PRD: ulangi `e2e.sh` dengan `--real-drive` memakai token pemilik, dan rekaman bisa di-seek di browser. Bila token belum ada, laporkan Tahap 1 sebagai **belum lolos penuh** dan sebutkan yang tersisa.

- [ ] **Step 6: Tulis `README.md`**: cara menjalankan tes, membuat OAuth Client **Desktop App** berstatus **In production** dengan scope `drive.file`, `drive-login`, `drive-check`, dan `create-admin`.

- [ ] **Step 7: Commit** `test: uji ujung ke ujung satu kamera`
