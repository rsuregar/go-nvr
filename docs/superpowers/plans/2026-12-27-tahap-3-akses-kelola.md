# Tahap 3: Akses dan Kelola — Rencana

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans. Langkah memakai checkbox.

**Goal:** Banyak user dengan hak per gedung dan per kamera, dikelola dari halaman web, dengan setiap endpoint dijaga.

**Architecture:** Aturan hak ada di satu paket murni (`internal/access`); setiap handler bertanya ke sana. Store memuat hak user sekali per permintaan. Web bertambah halaman Kelola dan Perangkat.

**Tech Stack:** Go 1.26 (`net/http`, `http.CrossOriginProtection`), MariaDB, HTML + Tailwind + JS biasa.

**Spec:** `PRD_Master_CCTV_Platform_v3.2.md` bab 6.1–6.4, 8.1, 9, 10.

**Lolos bila:** ujian izin lolos (tabel 6.2 menjadi tes untuk setiap endpoint, termasuk sesi TV).

## Global Constraints

- Kamera tanpa izin dibalas **404**, bukan 403. 403 hanya bila user memang boleh melihat bendanya tetapi tidak boleh melakukan aksinya.
- Izin gedung dan izin kamera digabung: yang paling longgar berlaku.
- Sesi TV hanya menonton: tidak mengubah data, tidak melihat URL RTSP, tidak mengunduh.
- `rtsp_url` hanya skema `rtsp://` dan tidak pernah masuk log. Kunci STB hanya tampil sekali.
- Slug gedung dan kode kamera: `^[a-z0-9-]{1,100}$`, tidak bisa diubah.
- Masa sesi sejak terakhir dipakai: web 7 hari, mobile dan tv 90 hari.
- Password 12–72 byte (`auth.HashPassword`).
- Di luar tahap ini: pasang TV dengan kode (Tahap 7), login mobile (Tahap 6), live (4), klip (5).
- Tidak ada migrasi: `database/schema.sql` dimuat ke database kosong.

## Review Focus

- User dicabut izinnya atau dinonaktifkan saat masih login: permintaan berikutnya harus ditolak.
- Admin gedung A mencoba menyentuh kamera, izin, atau admin gedung lain lewat ID tebakan.
- Menghapus kamera yang rekamannya masih di STB (belum terunggah): tidak boleh menghilangkan rekaman.
- Super Admin mengunci dirinya sendiri (hapus, nonaktif, turun pangkat).
- Masukan aneh di form (nama panjang, email dobel, URL bukan rtsp, zona waktu salah): pesan jelas, bukan 500.

---

### Task 1: Aturan hak dan tabel izin

**Files:** Create `vps-backend/internal/access/access.go` (+test), `vps-backend/internal/store/permissions.go`; Modify `database/schema.sql`, `vps-backend/internal/store/store.go`.

**Interfaces (produces):**
- `access.Grants{Super, ReadOnly bool; Buildings map[int64]access.Building; Cameras map[int64]access.Camera}`, `access.Building{Admin, Download bool}`, `access.Camera{Workspace int64; Download bool}`
- `(Grants).View(ws, cam int64) bool`, `.Download(ws, cam)`, `.Manage(ws)`, `.Sees(ws)`, `.Root() bool` (super dan bukan sesi TV), `.Admin() bool` (boleh membuka Kelola)
- `store.Grants(ctx, userID) (access.Grants, error)` (tanpa Super/ReadOnly)
- Tabel `workspace_permissions(user_id, workspace_id, role ENUM('admin','viewer'), can_download)`, `camera_permissions(user_id, camera_id, can_download)`, keduanya PK gabungan, `ON DELETE CASCADE`.

- [ ] Tes `access_test.go`: tabel peran × {View, Download, Manage, Sees, Root} untuk super, admin gedung, viewer tanpa/dengan download, izin kamera saja, gabungan (viewer gedung tanpa download + izin kamera dengan download → boleh unduh kamera itu), orang luar, super lewat TV (View ya; Download, Manage, Root tidak). Lihat gagal.
- [ ] Implementasi; `go test ./internal/access` lolos.
- [ ] Commit.

### Task 2: Endpoint baca dijaga, unduh, sesi per jenis, CSRF

**Files:** Modify `internal/api/{api,session,recordings}.go`, `internal/store/sessions.go`; Test `internal/api/access_test.go`, `session_test.go`.

**Interfaces (produces):** `currentUser(r)`, `currentGrants(r) access.Grants`, `currentSession(r) store.Session{ID int64; Kind string}`; `requireUser` meloloskan semua user aktif; `e.world()` di tes: gedung a (kamera a1, a2) dan b (b1), user `super, adminA, viewerA, dlA, camA1, adminB`, plus sesi TV milik super.

- [ ] Tes `TestAccessRead`: matriks untuk `GET /api/workspaces` (isi tersaring), `.../cameras` (URL RTSP hanya untuk pengelola), `.../recordings`, `.../stream`, `.../download` (`Content-Disposition: attachment; filename="a1-20261227-100000.mp4"`, zona gedung). Orang luar dan anonim: 404/401; viewer tanpa izin unduh: 403; TV: 403.
- [ ] Tes: izin dicabut → permintaan berikutnya 404; user dinonaktifkan → 401; sesi tv tetap berumur 90 hari setelah dipakai; `Sec-Fetch-Site: cross-site` pada POST → 403; `/api/me` menyertakan `can_manage`.
- [ ] Implementasi; `device_name` diisi dari User-Agent (maks 120); lolos; commit.

### Task 3: Perangkat

**Files:** Create `internal/api/devices.go`; Modify `internal/store/sessions.go`; Test `internal/api/devices_test.go`.

**Interfaces:** `GET /api/me/devices` → `[{id, kind, device_name, last_used_at, current}]`; `DELETE /api/me/devices/{id}`; `GET /api/users/{id}/devices`, `DELETE /api/users/{id}/devices/{sid}` (Super Admin).

- [ ] Tes: daftar hanya milik sendiri; cabut → sesi itu 401; cabut milik orang lain lewat `/me` → 404; super mencabut milik siapa pun; TV tidak bisa mencabut (403); sesi kedaluwarsa tidak tampil. Gagal → implementasi → lolos → commit.

### Task 4: User

**Files:** Create `internal/api/users.go`; Modify `internal/store/users.go`; Test `internal/api/users_test.go`.

**Interfaces:** `GET/POST /api/users`, `PATCH/DELETE /api/users/{id}`; badan `{name, email, password, is_super_admin, disabled}` (PATCH: semua opsional). Galat: `invalid_name`, `invalid_email`, `invalid_password`, `email_taken` (409), `not_yourself` (409). `store.ErrDuplicate` untuk kunci unik MariaDB (1062).

- [ ] Tes: buat lalu login; email dobel 409 (beda huruf besar juga); password 11 huruf 400; hash tidak pernah keluar; ganti password/nonaktifkan → sesi lama 401 (ganti password sendiri: sesi ini tetap); hapus diri, nonaktifkan diri, turunkan diri → 409; bukan super → 403. Gagal → implementasi → lolos → commit.

### Task 5: Gedung dan kunci STB

**Files:** Create `internal/api/workspaces.go`; Create `internal/store/workspaces.go`; Test `internal/api/workspaces_test.go`.

**Interfaces:** `POST /api/workspaces {slug,name,timezone}` → 201 `{id, edge_key}`; `PATCH {name,timezone}`; `DELETE` (409 `has_cameras`); `POST /api/workspaces/{id}/edge-key` → `{edge_key}`. `GET /api/workspaces` menambah `can_manage` dan, untuk pengelola, `node: {online, last_seen_at, disk_free, disk_total, queue, dropped, bad, local_ips, wireguard_ip}` (`online` = terlihat ≤ 150 detik lalu).

- [ ] Tes: kunci baru membuka `/api/edge/config`, kunci lama 401; slug salah/dobel 400/409; slug tidak berubah lewat PATCH; zona `Mars/Olympus` 400; hapus gedung berkamera 409, gedung kosong (walau pernah heartbeat) 204. Gagal → implementasi → lolos → commit.

### Task 6: Kamera

**Files:** Create `internal/api/cameras.go`; Modify `internal/store/cameras.go`; Test `internal/api/cameras_test.go`.

**Interfaces:** `POST /api/workspaces/{id}/cameras {code,name,rtsp_url,rtsp_sub_url}` → 201 `{id}`; `PATCH /api/cameras/{id} {name,rtsp_url,rtsp_sub_url,is_active}`; `DELETE` → 204 bila dihapus, 200 `{"deactivated":true}` bila masih punya rekaman **atau** STB melaporkan merekam dalam masa simpan. Daftar kamera menambah `can_download`, `recording` (≤ 3 menit), `last_recording_at`, `main_codec`, `sub_codec`; pengelola juga `rtsp_url`, `rtsp_sub_url`, `last_error`.

- [ ] Tes: validasi (`http://…`, tanpa host, berspasi, 513 byte, kode `A_1`) 400; kode dobel 409; kode diabaikan PATCH; aturan hapus/nonaktif tiga kasus; admin gedung lain 404; viewer 403. Gagal → implementasi → lolos → commit.

### Task 7: Izin

**Files:** Create `internal/api/permissions.go`; Modify `internal/store/permissions.go`; Test `internal/api/permissions_test.go`.

**Interfaces:** `GET /api/permissions` → baris yang boleh diurus pemanggil `[{user_id,name,email,workspace_id,camera_id?,role,can_download}]`; `PUT {email, workspace_id | camera_id, role, can_download}` (kamera: `role` diabaikan = viewer); `DELETE /api/permissions?user_id=&workspace_id=` atau `&camera_id=`. Galat: `user_not_found` (404).

- [ ] Tes: admin A memberi viewer di A (gedung dan kamera); memberi `admin` → 403; mengubah/mencabut baris admin → 403; gedung B → 404; viewer → 403; `workspace_id` dan `camera_id` sekaligus/tanpa keduanya → 400; hapus yang tidak ada → 404. Gagal → implementasi → lolos → commit.

### Task 8: Ujian izin lengkap dan pengganti `seed`

**Files:** Modify `internal/api/api.go` (daftar rute sebagai tabel), `access_test.go`, `cmd/cctv-server/main.go`, `testkit/e2e.sh`.

- [ ] Tes `TestEveryRouteGuarded`: untuk setiap rute di tabel (selain login/logout dan `/api/edge/*`): anonim → 401; orang luar tidak pernah 2xx pada benda gedung A; sesi TV tidak pernah 2xx pada metode selain GET. Rute baru tanpa baris harapan → tes gagal.
- [ ] Hapus perintah `seed`; `e2e.sh` membuat gedung dan kamera lewat API, lalu jalankan kedua varian.
- [ ] Commit.

### Task 9: Halaman Kelola, Perangkat, unduh

**Files:** Create `web-dashboard/public/{api.js,manage.js,devices.js,ezviz.js}`, `web-dashboard/ezviz.test.js`; Modify `public/{index.html,app.js}`, `src.css`, `README.md`.

**Interfaces:** `ezvizURLs(ip, code) → {main, sub}` = `rtsp://admin:KODE@IP:554/h264/ch1/{main|sub}/av_stream`; kode tidak di-encode (agen dan FFmpeg membaca `@` terakhir). `cameraStatus(camera, node) → 'Merekam' | 'Tidak merekam' | 'STB mati' | 'Nonaktif'`.

- [ ] Tes `node --test` untuk kedua fungsi (gagal dulu).
- [ ] Halaman: navigasi `#rekaman`, `#kelola` (hanya bila `can_manage`), `#perangkat`. Kelola: gedung (+kunci tampil sekali, status STB), kamera (form IP + kode verifikasi, URL bisa diubah, codec, status dengan titik **dan** teks), user (super), izin. Rekaman: tombol unduh bila `can_download`. Latar `#0E1113`, sorot `#F2A93B`, IBM Plex Sans bila ada di perangkat.
- [ ] `npm run build`; coba di browser: super membuat gedung, kamera, user, izin; viewer masuk dan hanya melihat yang diizinkan; lebar HP.
- [ ] README; commit.
