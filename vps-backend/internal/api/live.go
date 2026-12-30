package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	liveAuthPath = "/api/live/auth"
	// Sub-stream H.265 diubah ke H.264 di VPS pada path tambahan berakhiran ini.
	h264Suffix = "_h264"
)

// Hanya bentuk ini yang diteruskan Caddy ke MediaMTX. Kode kamera tidak mengandung garis bawah,
// jadi akhiran _h264 tidak bisa tertukar.
var (
	liveFile = regexp.MustCompile(`^/live/([a-z0-9-]+)/([a-z0-9-]+)(?:_h264)?/[A-Za-z0-9_.-]+\.(?:m3u8|mp4|m4s|ts)$`)
	liveWHEP = regexp.MustCompile(`^/webrtc/([a-z0-9-]+)/([a-z0-9-]+)(?:_h264)?/whep(?:/[A-Za-z0-9-]+)?$`)
)

// liveAuth dipanggil Caddy (forward_auth) untuk setiap permintaan live.
func (s *Server) liveAuth(w http.ResponseWriter, r *http.Request) {
	path, _, _ := strings.Cut(r.Header.Get("X-Forwarded-Uri"), "?")
	if s.admitLive(w, r, path) {
		w.WriteHeader(http.StatusOK)
	}
}

// admitLive memutuskan apakah pemanggil boleh mengambil path live ini, sambil menunggu STB mulai
// menyiarkan. Bila tidak boleh, balasannya sudah ditulis.
func (s *Server) admitLive(w http.ResponseWriter, r *http.Request, path string) (ok bool) {
	m := liveFile.FindStringSubmatch(path)
	if m == nil {
		m = liveWHEP.FindStringSubmatch(path)
	}
	if m == nil {
		fail(w, http.StatusNotFound, "not_found")
		return false
	}
	cam, err := s.liveCamera(r, m[1], m[2])
	if err != nil {
		failErr(w, r, err)
		return false
	}
	s.watched.mark(cam.ID, s.Now())
	if s.Cfg.DirectLive {
		s.directLive.wake()
	}
	switch ready, waited := s.awaitPublisher(r.Context(), m[1]+"/"+m[2]); {
	case !ready:
		fail(w, http.StatusServiceUnavailable, "not_publishing")
		return false
	case waited:
		// Hak bisa dicabut selagi menunggu, padahal sesi yang harus diputus belum ada.
		s.requireUser(func(w http.ResponseWriter, r *http.Request) {
			if _, err := s.liveCamera(r, m[1], m[2]); err != nil {
				failErr(w, r, err)
				return
			}
			ok = true
		})(w, r)
		return ok
	}
	return true
}

// liveCamera: kamera aktif di path itu yang boleh ditonton pemanggil.
func (s *Server) liveCamera(r *http.Request, slug, code string) (store.Camera, error) {
	cam, err := s.Store.CameraByPath(r.Context(), slug, code)
	if err == nil && (!cam.IsActive || !current(r).grants.View(cam.WorkspaceID, cam.ID)) {
		err = store.ErrNotFound
	}
	return cam, err
}

type mediaRequest struct {
	IP       string `json:"ip"`
	Action   string `json:"action"`
	Path     string `json:"path"`
	Protocol string `json:"protocol"`
	Password string `json:"password"`
}

// mediaMTXAuth menjawab "bolehkah?" dari MediaMTX. Permintaan lewat Caddy (dari internet) ditolak.
func (s *Server) mediaMTXAuth(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() || r.Header.Get("X-Forwarded-For") != "" {
		fail(w, http.StatusUnauthorized, "unauthenticated")
		return
	}
	var in mediaRequest
	if !readJSON(w, r, &in) {
		return
	}
	switch ok, err := s.mediaAllowed(r.Context(), in); {
	case err != nil:
		failErr(w, r, err)
	case !ok:
		fail(w, http.StatusUnauthorized, "unauthenticated")
	default:
		w.WriteHeader(http.StatusOK)
	}
}

// mediaAllowed: menonton hanya dari VPS sendiri (Caddy atau server sudah memeriksa orangnya), dan
// menyiarkan hanya STB gedung itu ke kamera gedungnya (PRD 6.6). Tanpa LIVE_SECRET "VPS sendiri"
// dikenali dari alamatnya; dengan LIVE_SECRET alamat tidak dipercaya sama sekali.
func (s *Server) mediaAllowed(ctx context.Context, in mediaRequest) (bool, error) {
	ip, err := netip.ParseAddr(in.IP)
	if err != nil {
		return false, nil
	}
	ip = ip.Unmap()
	self := ip.IsLoopback()
	if u, err := url.Parse(s.Cfg.LivePublishURL); err == nil && u.Hostname() == ip.String() {
		self = true
	}
	trusted := self
	if s.Cfg.LiveSecret != "" {
		trusted = same(in.Password, s.Cfg.LiveSecret)
	}
	switch in.Action {
	case "read", "playback":
		return trusted, nil
	case "api": // tanpa LIVE_SECRET API tidak pernah diizinkan lewat sini
		return s.Cfg.LiveSecret != "" && trusted, nil
	case "publish":
	default:
		return false, nil
	}
	if in.Protocol != "rtsp" {
		return false, nil
	}
	if strings.HasSuffix(in.Path, h264Suffix) {
		return trusted, nil
	}
	slug, code, _ := strings.Cut(in.Path, "/")
	cam, err := s.Store.CameraByPath(ctx, slug, code)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !cam.IsActive) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ws, err := s.Store.WorkspaceByID(ctx, cam.WorkspaceID)
	if err != nil {
		return false, err
	}
	if s.Cfg.LiveSecret != "" && same(in.Password, s.publishToken(ws)) {
		return true, nil
	}
	// Lewat WireGuard: alamat STB sendiri sudah membuktikan gedungnya.
	return ws.WireGuardIP == ip.String() && (s.Cfg.LiveSecret == "" || !self), nil
}
