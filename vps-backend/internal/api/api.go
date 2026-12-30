// Package api berisi semua endpoint HTTP.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const maxBody = 64 << 10

type Server struct {
	Store *store.Store
	Drive *drive.Client
	Cfg   config.Config
	Now   func() time.Time

	LiveWait     time.Duration                                                              // nol berarti liveWait
	ClipDir      string                                                                     // folder sementara klip; kosong berarti folder sementara sistem
	DirectScan   func(ctx context.Context, subnet string) ([]string, []scanHostInfo, error) // pindai subnet langsung dari VPS bila gedung tidak punya agen aktif
	PreviewFrame func(ctx context.Context, ip, user, pass string) ([]byte, error)           // opsional untuk tes preview snapshot
	RuijieLookup func(ctx context.Context, hosts []string, info []scanHostInfo) []scanHostInfo

	watched      watchers
	shots        snapshots
	shotSlots    chan struct{}
	previewSlots chan struct{}
	ruijie       ruijieClient
	directLive   directLiveManager
	sys          systemCache
	clips        atomic.Int32 // klip yang sedang disusun
	loginMu      sync.Mutex
	accountLimit *auth.Limiter // per akun dan alamat
	emailLimit   *auth.Limiter // per akun dari semua alamat
	ipLimit      *auth.Limiter

	pairs          pairings
	pairStartLimit *auth.Limiter // permintaan kode TV per alamat
	pairCodeLimit  *auth.Limiter // tebakan kode per akun
	tunnels        edgeTunnels
	scans          cameraScans
}

type route struct {
	pattern string
	handler http.HandlerFunc
}

// routes adalah seluruh endpoint beserta penjaganya. Setiap rute baru wajib punya
// baris di tabel tes izin (TestEveryRouteGuarded).
func (s *Server) routes() []route {
	return []route{
		{"GET /healthz", s.health},
		{"POST /api/auth/login", s.login},
		{"POST /api/auth/logout", s.logout},
		{"GET /api/me", s.requireUser(s.me)},
		{"GET /api/system/status", s.requireRoot(s.systemStatus)},
		{"GET /api/me/devices", s.requireUser(s.myDevices)},
		{"DELETE /api/me/devices/{id}", s.requireUser(s.revokeMyDevice)},
		{"POST /api/auth/password-link", s.usePasswordLink},
		{"POST /api/auth/device", s.startPairing},
		{"POST /api/auth/device/approve", s.requireUser(s.approvePairing)},
		{"POST /api/auth/device/token", s.claimPairing},
		{"GET /api/users", s.requireRoot(s.users)},
		{"POST /api/users", s.requireRoot(s.createUser)},
		{"PATCH /api/users/{id}", s.requireRoot(s.updateUser)},
		{"DELETE /api/users/{id}", s.requireRoot(s.deleteUser)},
		{"GET /api/users/{id}/devices", s.requireRoot(s.userDevices)},
		{"DELETE /api/users/{id}/devices/{sid}", s.requireRoot(s.revokeUserDevice)},
		{"GET /api/workspaces", s.requireUser(s.workspaces)},
		{"POST /api/workspaces", s.requireRoot(s.createWorkspace)},
		{"PATCH /api/workspaces/{id}", s.requireRoot(s.updateWorkspace)},
		{"DELETE /api/workspaces/{id}", s.requireRoot(s.deleteWorkspace)},
		{"POST /api/workspaces/{id}/edge-key", s.requireRoot(s.newEdgeKey)},
		{"POST /api/workspaces/{id}/scan", s.requireUser(s.startScan)},
		{"GET /api/workspaces/{id}/scan", s.requireUser(s.getScan)},
		{"POST /api/workspaces/{id}/scan/preview", s.requireUser(s.scanPreview)},
		{"GET /api/workspaces/{id}/cameras", s.requireUser(s.cameras)},
		{"POST /api/workspaces/{id}/cameras", s.requireUser(s.createCamera)},
		{"PATCH /api/cameras/{id}", s.requireUser(s.updateCamera)},
		{"DELETE /api/cameras/{id}", s.requireUser(s.deleteCamera)},
		{"GET /api/groups", s.requireUser(s.groups)},
		{"POST /api/groups", s.requireRoot(s.createGroup)},
		{"PATCH /api/groups/{id}", s.requireRoot(s.updateGroup)},
		{"DELETE /api/groups/{id}", s.requireRoot(s.deleteGroup)},
		{"GET /api/permissions", s.requireUser(s.permissions)},
		{"PUT /api/permissions", s.requireUser(s.setPermission)},
		{"DELETE /api/permissions", s.requireUser(s.deletePermission)},
		{"GET /api/cameras/{id}/recordings", s.requireUser(s.recordings)},
		{"GET /api/cameras/{id}/recording-days", s.requireUser(s.recordingDays)},
		{"GET /api/recordings/{id}/stream", s.requireUser(s.stream)},
		{"GET /api/recordings/{id}/download", s.requireUser(s.download)},
		{"GET /api/cameras/{id}/clip", s.requireUser(s.clip)},
		{"GET /api/cameras/{id}/snapshot", s.requireUser(s.snapshot)},
		{"GET /api/live/auth", s.requireUser(s.liveAuth)},
		{"POST /api/live/mediamtx-auth", s.mediaMTXAuth},
		{"GET /live/", s.requireUser(s.liveProxy)},
		{"POST /webrtc/", s.requireUser(s.liveProxy)},
		{"GET /api/edge/config", s.requireEdge(s.edgeConfig)},
		{"GET /api/edge/live", s.requireEdge(s.edgeLive)},
		{"GET /api/edge/scan", s.requireEdge(s.edgeScanTask)},
		{"POST /api/edge/scan", s.requireEdge(s.edgeScanResult)},
		{"GET /api/edge/tunnel", s.edgeTunnel},
		{"POST /api/edge/uploads", s.requireEdge(s.edgeUpload)},
		{"POST /api/edge/heartbeat", s.requireEdge(s.edgeHeartbeat)},
		{"POST /api/edge/uploads/{id}/complete", s.requireEdge(s.edgeComplete)},
	}
}

// Handler merangkai semua endpoint. Dipanggil sekali.
func (s *Server) Handler() http.Handler {
	s.shotSlots = make(chan struct{}, maxSnapshots)
	// Batas ketat dihitung per alamat, supaya orang lain yang salah menebak tidak mengunci pemilik
	// akun di luar. Batas per akun menahan tebakan yang disebar ke banyak alamat.
	s.accountLimit = auth.NewLimiter(5, 15*time.Minute, s.Now)
	s.emailLimit = auth.NewLimiter(50, 15*time.Minute, s.Now)
	s.ipLimit = auth.NewLimiter(20, 15*time.Minute, s.Now)
	s.pairStartLimit = auth.NewLimiter(10, pairLife, s.Now)
	s.pairCodeLimit = auth.NewLimiter(10, pairLife, s.Now)

	mux := http.NewServeMux()
	for _, r := range s.routes() {
		mux.HandleFunc(r.pattern, r.handler)
	}

	// Menolak permintaan pengubah dari situs lain. Klien tanpa peramban (STB, aplikasi) tidak terpengaruh.
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusForbidden, "cross_origin")
	}))
	return csrf.Handler(mux)
}

// health dipakai pemantau luar: jawaban berarti server hidup dan database bisa dihubungi.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.Store.Ping(ctx); err != nil {
		slog.Error("database tidak menjawab", "err", err)
		fail(w, http.StatusServiceUnavailable, "database_unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, kind string) {
	writeJSON(w, code, map[string]string{"error": kind})
}

// failErr memetakan kesalahan dalam; rinciannya hanya masuk log.
func failErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	slog.Error("permintaan gagal", "method", r.Method, "path", r.URL.Path, "err", err)
	fail(w, http.StatusInternalServerError, "internal")
}

// readJSON mewajibkan application/json; bersama SameSite=Strict ini menutup CSRF lewat form.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "json_required")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}
