// Package drivetest meniru bagian Google Drive API yang dipakai aplikasi ini.
package drivetest

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
)

const token = "token-palsu"

type file struct {
	id, name, parent string
	folder, trashed  bool
	data             []byte
	size             int64 // dari X-Upload-Content-Length; 0 berarti tidak diberitahu
}

type Fake struct {
	mu            sync.Mutex
	seq           int
	files         map[string]*file
	uploads       map[string]*file
	corrupt       bool
	cut           int64
	resumed       int
	stuck         map[string]bool
	tokenOnUpload bool
	fail          int
	limit, usage  int64
}

func New() *Fake { return &Fake{files: map[string]*file{}, uploads: map[string]*file{}} }

// Client membuat klien yang membawa token palsu.
func Client(baseURL string) *drive.Client {
	return &drive.Client{HTTP: &http.Client{Transport: withToken{}},
		APIBase: baseURL + "/drive/v3", UploadBase: baseURL + "/upload/drive/v3"}
}

type withToken struct{}

func (withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+token)
	return http.DefaultTransport.RoundTrip(r)
}

func (f *Fake) Files() []drive.FileInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []drive.FileInfo{}
	for _, v := range f.files {
		if !v.folder {
			out = append(out, f.info(v))
		}
	}
	return out
}

func (f *Fake) Folders() (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range f.files {
		if v.folder {
			n++
		}
	}
	return n
}

// Path mengembalikan lokasi file, misalnya "CCTV/gedung-1/a.mp4".
func (f *Fake) Path(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var parts []string
	for v := f.files[id]; v != nil; v = f.files[v.parent] {
		parts = append(parts, v.name)
	}
	slices.Reverse(parts)
	return strings.Join(parts, "/")
}

// CutNextUpload memutus koneksi setelah n byte unggahan berikutnya diterima.
func (f *Fake) CutNextUpload(n int64) { f.set(func() { f.cut = n }) }

// CorruptNextUpload membuat unggahan berikutnya tersimpan dengan isi berubah.
func (f *Fake) CorruptNextUpload() { f.set(func() { f.corrupt = true }) }

// RequireTokenOnUpload meniru Drive yang menolak PUT tanpa Authorization.
func (f *Fake) RequireTokenOnUpload() { f.set(func() { f.tokenOnUpload = true }) }

// Fail membuat semua panggilan API dibalas status ini; 0 kembali normal.
func (f *Fake) Fail(code int) { f.set(func() { f.fail = code }) }

// Resumed menghitung unggahan yang disambung dari tengah.
func (f *Fake) Resumed() (n int) {
	f.set(func() { n = f.resumed })
	return n
}

// FailDelete membuat penghapusan satu file selalu ditolak.
func (f *Fake) FailDelete(id string) {
	f.set(func() {
		if f.stuck == nil {
			f.stuck = map[string]bool{}
		}
		f.stuck[id] = true
	})
}

// SetQuota mengatur angka yang dilaporkan about.get; limit 0 berarti tanpa batas.
func (f *Fake) SetQuota(limit, usage int64) { f.set(func() { f.limit, f.usage = limit, usage }) }

// Remove menghapus file atau folder seolah dilakukan orang di Drive.
func (f *Fake) Remove(id string) { f.set(func() { delete(f.files, id) }) }

// Trash memindahkan file ke sampah.
func (f *Fake) Trash(id string) { f.set(func() { f.files[id].trashed = true }) }

func (f *Fake) set(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// inTrash meniru Drive: isi folder yang dibuang ikut berstatus trashed.
func (f *Fake) inTrash(v *file) bool {
	for ; v != nil; v = f.files[v.parent] {
		if v.trashed {
			return true
		}
	}
	return false
}

func (f *Fake) info(v *file) drive.FileInfo {
	sum := md5.Sum(v.data)
	return drive.FileInfo{ID: v.id, Size: int64(len(v.data)), MD5: hex.EncodeToString(sum[:]), Trashed: f.inTrash(v)}
}

func (f *Fake) nextID(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s-%d", prefix, f.seq)
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/session/") {
		f.put(w, r)
		return
	}
	f.mu.Lock()
	fail := f.fail
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if fail != 0 {
		http.Error(w, "backendError", fail)
		return
	}
	id, isFile := strings.CutPrefix(r.URL.Path, "/drive/v3/files/")
	switch {
	case r.URL.Path == "/drive/v3/about":
		f.mu.Lock()
		defer f.mu.Unlock()
		quota := map[string]string{"usage": strconv.FormatInt(f.usage, 10)}
		if f.limit > 0 {
			quota["limit"] = strconv.FormatInt(f.limit, 10)
		}
		reply(w, map[string]any{"storageQuota": quota})
	case r.URL.Path == "/drive/v3/files/generateIds":
		f.mu.Lock()
		defer f.mu.Unlock()
		reply(w, map[string]any{"ids": []string{f.nextID("file")}})
	case r.URL.Path == "/upload/drive/v3/files" && r.Method == "POST":
		f.start(w, r)
	case r.URL.Path == "/drive/v3/files" && r.Method == "GET":
		f.list(w, r)
	case r.URL.Path == "/drive/v3/files" && r.Method == "POST":
		f.createFolder(w, r)
	case isFile:
		f.file(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

type meta struct {
	ID, Name, MimeType string
	Parents            []string
}

func (f *Fake) start(w http.ResponseWriter, r *http.Request) {
	var m meta
	json.NewDecoder(r.Body).Decode(&m)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(m.Parents) != 1 || (m.Parents[0] != "root" && f.files[m.Parents[0]] == nil) {
		http.Error(w, "parent not found", http.StatusNotFound)
		return
	}
	if f.files[m.ID] != nil {
		http.Error(w, "exists", http.StatusConflict)
		return
	}
	s := f.nextID("s")
	size, _ := strconv.ParseInt(r.Header.Get("X-Upload-Content-Length"), 10, 64)
	f.uploads[s] = &file{id: m.ID, name: m.Name, parent: m.Parents[0], size: size}
	w.Header().Set("Location", "http://"+r.Host+"/session/"+s)
}

// put meniru sesi unggah lanjutan: bisa ditanya posisinya dan disambung dari byte terakhir.
func (f *Fake) put(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body) // bila putus, byte yang sudah diterima tetap dipakai
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.uploads[strings.TrimPrefix(r.URL.Path, "/session/")]
	contentRange := r.Header.Get("Content-Range")
	switch {
	case f.tokenOnUpload && r.Header.Get("Authorization") == "":
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	case u == nil:
		http.NotFound(w, r)
		return
	case strings.HasPrefix(contentRange, "bytes */"):
		if f.files[u.id] != nil {
			reply(w, map[string]any{"id": u.id})
			return
		}
		incomplete(w, len(u.data))
		return
	case f.files[u.id] != nil:
		http.Error(w, "exists", http.StatusConflict)
		return
	}
	start := 0
	if contentRange != "" {
		fmt.Sscanf(contentRange, "bytes %d-", &start)
	} else {
		u.data = nil // tanpa Content-Range berarti mengulang dari awal
	}
	if start != len(u.data) {
		http.Error(w, "offset salah", http.StatusBadRequest)
		return
	}
	cut := f.cut > 0 && int64(len(data)) > f.cut
	if cut {
		data, f.cut = data[:f.cut], 0
	}
	if start > 0 {
		f.resumed++
	}
	u.data = append(u.data, data...)
	if cut {
		panic(http.ErrAbortHandler) // koneksi ditutup tanpa balasan
	}
	if err != nil {
		return
	}
	if int64(len(u.data)) < u.size {
		incomplete(w, len(u.data))
		return
	}
	if f.corrupt && len(u.data) > 0 {
		u.data[0] ^= 0xff
		f.corrupt = false
	}
	f.files[u.id] = u
	reply(w, map[string]any{"id": u.id})
}

func incomplete(w http.ResponseWriter, have int) {
	if have > 0 {
		w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", have-1))
	}
	w.WriteHeader(http.StatusPermanentRedirect)
}

var query = regexp.MustCompile(`^name = '((?:[^'\\]|\\.)*)' and '([^']*)' in parents and mimeType = '[^']*' and trashed = false$`)

func (f *Fake) list(w http.ResponseWriter, r *http.Request) {
	m := query.FindStringSubmatch(r.URL.Query().Get("q"))
	if m == nil {
		http.Error(w, "invalid query", http.StatusBadRequest)
		return
	}
	name := strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(m[1])
	f.mu.Lock()
	defer f.mu.Unlock()
	found := []map[string]string{}
	for _, v := range f.files {
		if v.folder && !f.inTrash(v) && v.name == name && v.parent == m[2] {
			found = append(found, map[string]string{"id": v.id})
		}
	}
	reply(w, map[string]any{"files": found})
}

func (f *Fake) createFolder(w http.ResponseWriter, r *http.Request) {
	var m meta
	json.NewDecoder(r.Body).Decode(&m)
	f.mu.Lock()
	defer f.mu.Unlock()
	v := &file{id: f.nextID("folder"), name: m.Name, parent: m.Parents[0], folder: true}
	f.files[v.id] = v
	reply(w, map[string]any{"id": v.id})
}

func (f *Fake) file(w http.ResponseWriter, r *http.Request, id string) {
	f.mu.Lock()
	v := f.files[id]
	if v == nil {
		f.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if r.Method == "DELETE" {
		if f.stuck[id] {
			f.mu.Unlock()
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		delete(f.files, id)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	info, data := f.info(v), v.data
	f.mu.Unlock()
	if r.URL.Query().Get("alt") == "media" {
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("X-Goog-Rahasia", "jangan-bocor")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
		return
	}
	reply(w, map[string]any{"id": info.ID, "size": strconv.FormatInt(info.Size, 10), "md5Checksum": info.MD5, "trashed": info.Trashed})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
