package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Live hanya berjalan selagi ada yang menonton: 80-100 kamera yang menyiarkan terus
// menghabiskan upload gedung. STB menanyakan daftarnya lewat GET /api/edge/live.
const (
	watchFresh = 30 * time.Second // HLS bertanya tiap detik; sela sependek ini bukan berhenti menonton
	liveWait   = 10 * time.Second // selama apa permintaan pertama menunggu STB mulai menyiarkan
)

// watchers mencatat kapan terakhir tiap kamera diminta. Cukup di memori:
// sesudah server dimulai ulang, permintaan berikutnya mencatatnya lagi.
type watchers struct {
	mu   sync.Mutex
	seen map[int64]time.Time
}

func (w *watchers) mark(camera int64, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.seen == nil {
		w.seen = map[int64]time.Time{}
	}
	w.seen[camera] = now
}

func (w *watchers) fresh(camera int64, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return now.Sub(w.seen[camera]) <= watchFresh
}

// awaitPublisher menahan sampai siaran path siap, atau waktunya habis.
func (s *Server) awaitPublisher(ctx context.Context, path string) {
	if s.Cfg.MediaMTXAPI == "" {
		return
	}
	limit := s.LiveWait
	if limit == 0 {
		limit = liveWait
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for {
		var p struct{ Ready bool }
		if s.mediaAPI(ctx, "GET", "/v3/paths/get/"+path, &p) == nil && p.Ready {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// edgeLive menjawab kamera mana di gedung ini yang sedang ditonton.
func (s *Server) edgeLive(w http.ResponseWriter, r *http.Request) {
	ws := edgeWorkspace(r)
	cams, err := s.Store.CamerasByWorkspace(r.Context(), ws.ID)
	if err != nil {
		failErr(w, r, err)
		return
	}
	// WebRTC hanya lewat pemeriksaan izin saat tersambung, jadi sesinya yang ditanyakan.
	watching := map[string]bool{}
	if s.Cfg.MediaMTXAPI != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		sessions, err := s.webrtcSessions(ctx)
		if err != nil {
			slog.Warn("penonton live tidak bisa didaftar", "err", err)
		}
		for _, v := range sessions {
			if v.State == "read" {
				watching[strings.TrimSuffix(v.Path, h264Suffix)] = true
			}
		}
	}
	now, ids := s.Now(), []int64{}
	for _, c := range cams {
		if c.IsActive && (s.watched.fresh(c.ID, now) || watching[ws.Slug+"/"+c.Code]) {
			ids = append(ids, c.ID)
		}
	}
	slices.Sort(ids)
	writeJSON(w, http.StatusOK, map[string]any{"cameras": ids})
}
