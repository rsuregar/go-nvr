// Package config membaca pengaturan server dari environment.
package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
)

// MaxRetentionDays menolak angka "jangan pernah hapus": angka raksasa meluap dan menghapus semuanya.
const MaxRetentionDays = 3650

const telegramAPI = "https://api.telegram.org"

type Config struct {
	DBDSN             string
	ListenAddr        string
	WebDir            string
	CookieSecure      bool
	AllowLoopbackRTSP bool // hanya untuk uji E2E lokal tanpa HTTPS (wajib COOKIE_SECURE=false)
	DriveClientFile   string
	DriveTokenFile    string
	DriveRootName     string
	DriveOff          bool   // dipasang sebelum Drive disambungkan: rekaman tidak disimpan
	DriveFakeURL      string // hanya untuk tes, wajib loopback
	RetentionDays     int
	LivePublishURL    string // rtsp://IP-WireGuard-VPS:8554; kosong berarti live dimatikan
	MediaMTXAPI       string // untuk memutus penonton; wajib loopback
	MediaMTXHLS       string // diisi: server sendiri yang meneruskan /live/ (tanpa Caddy); wajib loopback
	MediaMTXWebRTC    string // sama, untuk /webrtc/
	LiveTunnel        bool   // STB menyiarkan lewat HTTPS, bukan lewat WireGuard
	LiveTunnelAddr    string // host:port server untuk STB, melewati CDN; kosong berarti alamat biasa
	LiveTunnelPin     string // SHA-256 sertifikat di alamat itu, heksadesimal
	LiveSecret        string // diisi: MediaMTX tidak memercayai siapa pun tanpa ini (server bersama)
	DirectLive        bool   // VPS mendorong FFmpeg on-demand ke MediaMTX untuk gedung WireGuard tanpa STB

	TelegramToken  string // kosong berarti tanpa peringatan
	TelegramChatID string
	TelegramAPI    string

	RuijieAPIURL string // opsional: untuk memperkaya nama AP & alias saat pindai kamera
	RuijieAppID  string
	RuijieSecret string
}

// Load membaca pengaturan dan mewajibkan database.
func Load() (Config, error) {
	c := Read()
	if c.DBDSN == "" {
		return c, errors.New("DB_DSN belum diisi")
	}
	if v := os.Getenv("DRIVE_OFF"); v != "" && v != "0" && v != "1" {
		return c, errors.New("DRIVE_OFF diisi 1 atau 0")
	}
	if c.AllowLoopbackRTSP && c.CookieSecure {
		return c, errors.New("ALLOW_LOOPBACK_RTSP hanya boleh dipakai bersama COOKIE_SECURE=false")
	}
	if c.DriveFakeURL != "" && !isLoopback(c.DriveFakeURL) {
		return c, errors.New("DRIVE_FAKE_URL hanya boleh ke mesin ini")
	}
	if c.LivePublishURL != "" && !isPublishURL(c.LivePublishURL) {
		return c, errors.New("LIVE_PUBLISH_URL harus berbentuk rtsp://host:port")
	}
	if c.LivePublishURL != "" && c.MediaMTXAPI == "" {
		return c, errors.New("LIVE_PUBLISH_URL butuh MEDIAMTX_API")
	}
	if c.MediaMTXAPI != "" && !isLoopback(c.MediaMTXAPI) {
		return c, errors.New("MEDIAMTX_API hanya boleh ke mesin ini")
	}
	for name, u := range map[string]string{"MEDIAMTX_HLS": c.MediaMTXHLS, "MEDIAMTX_WEBRTC": c.MediaMTXWebRTC} {
		if u != "" && !isLoopback(u) {
			return c, errors.New(name + " hanya boleh ke mesin ini")
		}
	}
	if c.DirectLive && (c.LivePublishURL == "" || c.MediaMTXAPI == "") {
		return c, errors.New("DIRECT_LIVE butuh LIVE_PUBLISH_URL dan MEDIAMTX_API")
	}
	if c.LiveTunnel && !isLoopback(c.LivePublishURL) {
		return c, errors.New("LIVE_TUNNEL butuh LIVE_PUBLISH_URL ke mesin ini")
	}
	if c.LiveTunnel && len(c.LiveSecret) < 32 {
		return c, errors.New("LIVE_TUNNEL butuh LIVE_SECRET minimal 32 huruf")
	}
	if (c.LiveTunnelAddr == "") != (c.LiveTunnelPin == "") {
		return c, errors.New("LIVE_TUNNEL_ADDR dan LIVE_TUNNEL_PIN harus diisi keduanya")
	}
	if c.LiveTunnelAddr != "" {
		if _, _, err := net.SplitHostPort(c.LiveTunnelAddr); err != nil {
			return c, errors.New("LIVE_TUNNEL_ADDR harus berbentuk host:port")
		}
		if b, err := hex.DecodeString(c.LiveTunnelPin); err != nil || len(b) != 32 {
			return c, errors.New("LIVE_TUNNEL_PIN harus SHA-256 heksadesimal")
		}
	}
	if (c.TelegramToken == "") != (c.TelegramChatID == "") {
		return c, errors.New("TELEGRAM_TOKEN dan TELEGRAM_CHAT_ID harus diisi keduanya")
	}
	if (c.RuijieAppID == "") != (c.RuijieSecret == "") {
		return c, errors.New("RUIJIE_APP_ID dan RUIJIE_SECRET harus diisi keduanya")
	}
	if c.RuijieAppID != "" && !isLoopback(c.RuijieAPIURL) {
		if u, err := url.Parse(c.RuijieAPIURL); err != nil || u.Scheme != "https" || u.Hostname() == "" {
			return c, errors.New("RUIJIE_API_URL harus https://...")
		}
	}
	// Token ikut di alamat: selain Telegram asli hanya boleh ke mesin ini (untuk tes).
	if c.TelegramAPI != telegramAPI && !isLoopback(c.TelegramAPI) {
		return c, errors.New("TELEGRAM_API hanya boleh ke mesin ini")
	}
	// Salah ketik tidak boleh berubah menjadi penghapusan: tolak, jangan menebak.
	days, err := strconv.Atoi(env("RETENTION_DAYS", "30"))
	if err != nil || days < 1 || days > MaxRetentionDays {
		return c, fmt.Errorf("RETENTION_DAYS harus angka 1 sampai %d", MaxRetentionDays)
	}
	c.RetentionDays = days
	return c, nil
}

// Read membaca pengaturan tanpa memeriksanya, untuk perintah yang tidak memakai database.
func Read() Config {
	return Config{
		DBDSN:             os.Getenv("DB_DSN"),
		ListenAddr:        env("LISTEN_ADDR", "127.0.0.1:8080"),
		WebDir:            os.Getenv("WEB_DIR"),
		CookieSecure:      os.Getenv("COOKIE_SECURE") != "false",
		AllowLoopbackRTSP: os.Getenv("ALLOW_LOOPBACK_RTSP") == "1",
		DriveClientFile:   env("DRIVE_CLIENT_FILE", "client_secret.json"),
		DriveTokenFile:    env("DRIVE_TOKEN_FILE", "token.json"),
		DriveRootName:     env("DRIVE_ROOT_NAME", "NETRA"),
		DriveFakeURL:      os.Getenv("DRIVE_FAKE_URL"),
		DriveOff:          os.Getenv("DRIVE_OFF") == "1",
		LivePublishURL:    os.Getenv("LIVE_PUBLISH_URL"),
		MediaMTXAPI:       os.Getenv("MEDIAMTX_API"),
		MediaMTXHLS:       os.Getenv("MEDIAMTX_HLS"),
		MediaMTXWebRTC:    os.Getenv("MEDIAMTX_WEBRTC"),
		LiveTunnel:        os.Getenv("LIVE_TUNNEL") == "1",
		LiveTunnelAddr:    os.Getenv("LIVE_TUNNEL_ADDR"),
		LiveTunnelPin:     os.Getenv("LIVE_TUNNEL_PIN"),
		LiveSecret:        os.Getenv("LIVE_SECRET"),
		DirectLive:        os.Getenv("DIRECT_LIVE") == "1",
		TelegramToken:     os.Getenv("TELEGRAM_TOKEN"),
		TelegramChatID:    os.Getenv("TELEGRAM_CHAT_ID"),
		TelegramAPI:       env("TELEGRAM_API", telegramAPI),
		RuijieAPIURL:      env("RUIJIE_API_URL", "https://cloud-as.ruijienetworks.com"),
		RuijieAppID:       os.Getenv("RUIJIE_APP_ID"),
		RuijieSecret:      os.Getenv("RUIJIE_SECRET"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func isPublishURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "rtsp" && u.Hostname() != "" && u.Port() != "" && u.User == nil &&
		u.Path == "" && u.RawQuery == ""
}

func isLoopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
}
