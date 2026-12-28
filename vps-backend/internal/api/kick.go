package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"
)

// kickViewers memutus semua sesi WebRTC, karena sekali tersambung ia tidak lewat Caddy lagi.
// Yang masih berhak tersambung ulang sendiri. HLS sudah diperiksa di setiap permintaan.
// Dipanggil setelah perubahan yang bisa mengurangi hak; MediaMTX yang mati tidak menggagalkannya.
func (s *Server) kickViewers() {
	if s.Cfg.MediaMTXAPI == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	sessions, err := s.webrtcSessions(ctx)
	if err != nil {
		slog.Warn("penonton live tidak bisa didaftar", "err", err)
		return
	}
	for _, v := range sessions {
		if err := s.mediaAPI(ctx, "POST", "/v3/webrtcsessions/kick/"+url.PathEscape(v.ID), nil); err != nil {
			slog.Warn("penonton live tidak bisa diputus", "err", err)
		}
	}
}

type mediaSession struct{ ID, Path, State string }

// errNoMedia: MediaMTX menjawab, tetapi path atau sesinya tidak ada.
var errNoMedia = errors.New("MediaMTX: tidak ada")

func (s *Server) webrtcSessions(ctx context.Context) ([]mediaSession, error) {
	var out []mediaSession
	for page, pages := 0, 1; page < pages; page++ {
		var list struct {
			PageCount int            `json:"pageCount"`
			Items     []mediaSession `json:"items"`
		}
		if err := s.mediaAPI(ctx, "GET", fmt.Sprintf("/v3/webrtcsessions/list?itemsPerPage=500&page=%d", page), &list); err != nil {
			return nil, err
		}
		pages = list.PageCount
		out = append(out, list.Items...)
	}
	return out, nil
}

func (s *Server) mediaAPI(ctx context.Context, method, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, s.Cfg.MediaMTXAPI+path, nil)
	if err != nil {
		return err
	}
	s.authorizeMedia(req)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return errNoMedia
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("MediaMTX: %s", res.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// authorizeMedia memasang rahasia untuk permintaan server ke MediaMTX.
func (s *Server) authorizeMedia(r *http.Request) {
	if s.Cfg.LiveSecret != "" {
		r.SetBasicAuth("netra", s.Cfg.LiveSecret)
	}
}
