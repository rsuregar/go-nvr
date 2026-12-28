package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
)

// publishToken adalah sandi siar satu gedung. Diturunkan dari LIVE_SECRET, jadi kunci STB tidak
// ikut terlihat di perintah FFmpeg atau di log MediaMTX.
func (s *Server) publishToken(workspaceID int64) string {
	mac := hmac.New(sha256.New, []byte(s.Cfg.LiveSecret))
	fmt.Fprintf(mac, "publish:%d", workspaceID)
	return hex.EncodeToString(mac.Sum(nil))
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
