// Package api berisi semua endpoint HTTP.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"sync"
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

	loginMu    sync.Mutex
	emailLimit *auth.Limiter
	ipLimit    *auth.Limiter
}

// Handler merangkai semua endpoint. Dipanggil sekali.
func (s *Server) Handler() http.Handler {
	s.emailLimit = auth.NewLimiter(5, 15*time.Minute, s.Now)
	s.ipLimit = auth.NewLimiter(20, 15*time.Minute, s.Now)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.requireUser(s.me))
	mux.HandleFunc("GET /api/me/devices", s.requireUser(s.myDevices))
	mux.HandleFunc("DELETE /api/me/devices/{id}", s.requireUser(s.revokeMyDevice))
	mux.HandleFunc("GET /api/users", s.requireRoot(s.users))
	mux.HandleFunc("POST /api/users", s.requireRoot(s.createUser))
	mux.HandleFunc("PATCH /api/users/{id}", s.requireRoot(s.updateUser))
	mux.HandleFunc("DELETE /api/users/{id}", s.requireRoot(s.deleteUser))
	mux.HandleFunc("GET /api/users/{id}/devices", s.requireRoot(s.userDevices))
	mux.HandleFunc("DELETE /api/users/{id}/devices/{sid}", s.requireRoot(s.revokeUserDevice))
	mux.HandleFunc("GET /api/workspaces", s.requireUser(s.workspaces))
	mux.HandleFunc("POST /api/workspaces", s.requireRoot(s.createWorkspace))
	mux.HandleFunc("PATCH /api/workspaces/{id}", s.requireRoot(s.updateWorkspace))
	mux.HandleFunc("DELETE /api/workspaces/{id}", s.requireRoot(s.deleteWorkspace))
	mux.HandleFunc("POST /api/workspaces/{id}/edge-key", s.requireRoot(s.newEdgeKey))
	mux.HandleFunc("GET /api/workspaces/{id}/cameras", s.requireUser(s.cameras))
	mux.HandleFunc("POST /api/workspaces/{id}/cameras", s.requireUser(s.createCamera))
	mux.HandleFunc("PATCH /api/cameras/{id}", s.requireUser(s.updateCamera))
	mux.HandleFunc("DELETE /api/cameras/{id}", s.requireUser(s.deleteCamera))
	mux.HandleFunc("GET /api/permissions", s.requireUser(s.permissions))
	mux.HandleFunc("PUT /api/permissions", s.requireUser(s.setPermission))
	mux.HandleFunc("DELETE /api/permissions", s.requireUser(s.deletePermission))
	mux.HandleFunc("GET /api/cameras/{id}/recordings", s.requireUser(s.recordings))
	mux.HandleFunc("GET /api/recordings/{id}/stream", s.requireUser(s.stream))
	mux.HandleFunc("GET /api/recordings/{id}/download", s.requireUser(s.download))

	mux.HandleFunc("GET /api/edge/config", s.requireEdge(s.edgeConfig))
	mux.HandleFunc("POST /api/edge/uploads", s.requireEdge(s.edgeUpload))
	mux.HandleFunc("POST /api/edge/heartbeat", s.requireEdge(s.edgeHeartbeat))
	mux.HandleFunc("POST /api/edge/uploads/{id}/complete", s.requireEdge(s.edgeComplete))
	// Menolak permintaan pengubah dari situs lain. Klien tanpa peramban (STB, aplikasi) tidak terpengaruh.
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusForbidden, "cross_origin")
	}))
	return csrf.Handler(mux)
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
