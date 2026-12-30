package api

import (
	"context"
	"errors"
	"fmt"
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
	dead map[string]time.Time // path yang baru saja ditunggu sia-sia
}

// gaveUp mencatat (at tidak nol) atau menghapus path yang siarannya tidak kunjung ada.
func (w *watchers) gaveUp(path string, at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dead == nil {
		w.dead = map[string]time.Time{}
	}
	if at.IsZero() {
		delete(w.dead, path)
		return
	}
	w.dead[path] = at
}

// stillDead: tidak perlu ditunggu lagi, supaya pemutar cepat menampilkan bahwa kameranya mati.
func (w *watchers) stillDead(path string, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return now.Sub(w.dead[path]) <= watchFresh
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

// awaitPublisher menahan sampai siaran path siap, atau waktunya habis. Path yang baru saja
// ditunggu sia-sia hanya diperiksa sekali. ready false hanya bila MediaMTX bilang tidak ada
// siaran; waited berarti permintaan ini sempat ditahan.
func (s *Server) awaitPublisher(ctx context.Context, path string) (ready, waited bool) {
	if s.Cfg.MediaMTXAPI == "" {
		return true, false
	}
	limit := s.LiveWait
	if limit == 0 {
		limit = liveWait
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	dead := s.watched.stillDead(path, s.Now())
	answered := false
	for {
		var p struct{ Ready bool }
		switch err := s.mediaAPI(ctx, "GET", "/v3/paths/get/"+path, &p); {
		case err == nil && p.Ready:
			s.watched.gaveUp(path, time.Time{})
			return true, waited
		case err == nil || errors.Is(err, errNoMedia):
			answered = true
		case ctx.Err() == nil:
			return true, waited // MediaMTX tidak bisa ditanya: biar ia sendiri yang menjawab
		}
		if dead {
			return false, waited
		}
		select {
		case <-ctx.Done():
			// Penonton yang pergi sebelum waktunya bukan bukti kameranya mati.
			if ctx.Err() == context.DeadlineExceeded {
				s.watched.gaveUp(path, s.Now())
			}
			return !answered, true
		case <-time.After(250 * time.Millisecond):
			waited = true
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
			fail(w, http.StatusServiceUnavailable, "media_unavailable")
			return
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

// readyPaths membaca daftar path siaran yang sedang siap dari MediaMTX.
// Bila MediaMTX tidak diatur atau tidak terjangkau, kembalikan peta kosong agar daftar kamera tetap bisa dimuat.
func (s *Server) readyPaths(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	if s.Cfg.MediaMTXAPI == "" {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for page, pages := 0, 1; page < pages; page++ {
		var list struct {
			PageCount int `json:"pageCount"`
			Items     []struct {
				Name  string `json:"name"`
				Ready bool   `json:"ready"`
			} `json:"items"`
		}
		if err := s.mediaAPI(ctx, "GET", fmt.Sprintf("/v3/paths/list?itemsPerPage=500&page=%d", page), &list); err != nil {
			return out
		}
		pages = list.PageCount
		for _, it := range list.Items {
			if it.Ready {
				out[strings.TrimSuffix(it.Name, h264Suffix)] = true
			}
		}
	}
	return out
}
