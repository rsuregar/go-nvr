package api

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	maxCodecLen = 16
	maxErrorLen = 500
)

// Agen sudah menyensor, tetapi server tidak boleh bergantung pada itu.
var rtspUserinfo = regexp.MustCompile(`(?i)(rtsps?://)[^\s'"]*@`)

func clip(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

func (s *Server) edgeHeartbeat(w http.ResponseWriter, r *http.Request) {
	var in struct {
		store.NodeData
		Cameras []struct {
			ID        int64  `json:"id"`
			Recording bool   `json:"recording"`
			MainCodec string `json:"main_codec"`
			SubCodec  string `json:"sub_codec"`
			LastError string `json:"last_error"`
		} `json:"cameras"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, ws, now := r.Context(), edgeWorkspace(r), s.Now()
	if err := s.Store.SaveNode(ctx, ws.ID, now, in.NodeData); err != nil {
		failErr(w, r, err)
		return
	}
	for _, c := range in.Cameras {
		st := store.CameraStatus{MainCodec: clip(c.MainCodec, maxCodecLen), SubCodec: clip(c.SubCodec, maxCodecLen),
			LastError: clip(rtspUserinfo.ReplaceAllString(c.LastError, "${1}***@"), maxErrorLen)}
		if c.Recording {
			st.LastRecordingAt = now
		}
		if err := s.Store.SaveCameraStatus(ctx, ws.ID, c.ID, st); err != nil {
			failErr(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}
