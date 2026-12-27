package api

import (
	"context"
	"encoding/json"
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
	var ids []string
	for page, pages := 0, 1; page < pages; page++ {
		var list struct {
			PageCount int                   `json:"pageCount"`
			Items     []struct{ ID string } `json:"items"`
		}
		if err := s.mediaAPI(ctx, "GET", fmt.Sprintf("/v3/webrtcsessions/list?itemsPerPage=500&page=%d", page), &list); err != nil {
			slog.Warn("penonton live tidak bisa didaftar", "err", err)
			return
		}
		pages = list.PageCount
		for _, item := range list.Items {
			ids = append(ids, item.ID)
		}
	}
	for _, id := range ids {
		if err := s.mediaAPI(ctx, "POST", "/v3/webrtcsessions/kick/"+url.PathEscape(id), nil); err != nil {
			slog.Warn("penonton live tidak bisa diputus", "err", err)
		}
	}
}

func (s *Server) mediaAPI(ctx context.Context, method, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, s.Cfg.MediaMTXAPI+path, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("MediaMTX: %s", res.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}
