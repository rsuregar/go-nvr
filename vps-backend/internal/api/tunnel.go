package api

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type edgeTunnels struct {
	mu    sync.Mutex
	byWS  map[int64]map[net.Conn]struct{}
}

func (t *edgeTunnels) add(wsID int64, c net.Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.byWS == nil {
		t.byWS = map[int64]map[net.Conn]struct{}{}
	}
	if t.byWS[wsID] == nil {
		t.byWS[wsID] = map[net.Conn]struct{}{}
	}
	t.byWS[wsID][c] = struct{}{}
}

func (t *edgeTunnels) remove(wsID int64, c net.Conn) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if m := t.byWS[wsID]; m != nil {
		delete(m, c)
		if len(m) == 0 {
			delete(t.byWS, wsID)
		}
	}
}

func (t *edgeTunnels) closeAll(wsID int64) {
	t.mu.Lock()
	m := t.byWS[wsID]
	delete(t.byWS, wsID)
	t.mu.Unlock()
	for c := range m {
		_ = c.Close()
	}
}

// edgeTunnel menyambungkan STB ke RTSP MediaMTX di mesin ini lewat pintu HTTPS yang sama,
// sehingga tidak ada port siar yang dibuka ke internet. Namanya "websocket" supaya proxy di
// tengah mau meneruskan; isinya byte RTSP apa adanya.
func (s *Server) edgeTunnel(w http.ResponseWriter, r *http.Request) {
	// Diperiksa sebelum kunci: dari luar bisa dicek apakah proxy meneruskan Upgrade.
	if !r.ProtoAtLeast(1, 1) || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
		!strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") {
		w.Header().Set("Upgrade", "websocket")
		fail(w, http.StatusUpgradeRequired, "upgrade_required")
		return
	}
	s.requireEdge(s.pipeRTSP)(w, r)
}

func (s *Server) pipeRTSP(w http.ResponseWriter, r *http.Request) {
	target, err := url.Parse(s.Cfg.LivePublishURL)
	if !s.Cfg.LiveTunnel || err != nil {
		fail(w, http.StatusServiceUnavailable, "live_off")
		return
	}
	media, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(r.Context(), "tcp", target.Host)
	if err != nil {
		slog.Warn("MediaMTX tidak menerima sambungan", "err", err)
		fail(w, http.StatusServiceUnavailable, "media_unavailable")
		return
	}
	defer media.Close()
	conn, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		failErr(w, r, err)
		return
	}
	defer conn.Close()
	wsID := edgeWorkspace(r).ID
	s.tunnels.add(wsID, conn)
	defer s.tunnels.remove(wsID, conn)
	conn.SetDeadline(time.Time{})
	if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"); err != nil {
		return
	}
	go func() {
		io.Copy(media, buffered) // termasuk byte yang sudah terbaca bersama permintaan
		media.Close()
	}()
	io.Copy(conn, media)
}
