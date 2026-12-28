package api

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// liveProxy menggantikan Caddy di server bersama: periksa orangnya, lalu teruskan ke MediaMTX di
// mesin ini. /live/... untuk HLS, /webrtc/... untuk WHEP; gambar WebRTC sendiri tidak lewat sini.
func (s *Server) liveProxy(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if !s.admitLive(w, r, path) {
		return
	}
	prefix, upstream := "/live", s.Cfg.MediaMTXHLS
	if strings.HasPrefix(path, "/webrtc/") {
		prefix, upstream = "/webrtc", s.Cfg.MediaMTXWebRTC
	}
	target, err := url.Parse(upstream)
	if upstream == "" || err != nil {
		fail(w, http.StatusServiceUnavailable, "live_off")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	proxy := httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme, p.Out.URL.Host, p.Out.Host = target.Scheme, target.Host, target.Host
			p.Out.URL.Path, p.Out.URL.RawPath = strings.TrimPrefix(path, prefix), ""
			// Sesi NETRA tidak perlu diketahui MediaMTX; cookie milik pemutar HLS diteruskan.
			p.Out.Header.Del("Authorization")
			p.Out.Header.Del("Cookie")
			for _, c := range p.In.Cookies() {
				if c.Name != sessionCookie {
					p.Out.AddCookie(c)
				}
			}
			s.authorizeMedia(p.Out)
		},
		ModifyResponse: func(res *http.Response) error {
			if to := res.Header.Get("Location"); strings.HasPrefix(to, "/") {
				res.Header.Set("Location", prefix+to)
			}
			for name := range res.Header {
				if strings.HasPrefix(name, "Access-Control-") {
					res.Header.Del(name)
				}
			}
			// Tanpa ini Cloudflare menyimpan potongan .mp4 dan memberikannya tanpa pemeriksaan.
			res.Header.Set("Cache-Control", "private, no-store")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Warn("MediaMTX tidak menjawab", "err", err)
			fail(w, http.StatusBadGateway, "media_unavailable")
		},
	}
	proxy.ServeHTTP(w, r)
}
