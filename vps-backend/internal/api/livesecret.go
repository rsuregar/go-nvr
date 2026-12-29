package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

// publishToken adalah sandi siar satu gedung. Diturunkan dari LIVE_SECRET dan edge_key_hash,
// jadi kunci STB tidak terlihat di perintah FFmpeg atau log MediaMTX, dan rotasi edge_key
// langsung mencabut token siar lama.
func (s *Server) publishToken(ws store.Workspace) string {
	mac := hmac.New(sha256.New, []byte(s.Cfg.LiveSecret))
	fmt.Fprintf(mac, "publish:%d:", ws.ID)
	mac.Write(ws.EdgeKeyHash[:])
	return hex.EncodeToString(mac.Sum(nil))
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
