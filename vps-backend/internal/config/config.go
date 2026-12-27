// Package config membaca pengaturan server dari environment.
package config

import (
	"errors"
	"net"
	"net/url"
	"os"
)

type Config struct {
	DBDSN           string
	ListenAddr      string
	WebDir          string
	CookieSecure    bool
	DriveClientFile string
	DriveTokenFile  string
	DriveRootName   string
	DriveFakeURL    string // hanya untuk tes, wajib loopback
}

// Load membaca pengaturan dan mewajibkan database.
func Load() (Config, error) {
	c := Read()
	if c.DBDSN == "" {
		return c, errors.New("DB_DSN belum diisi")
	}
	if c.DriveFakeURL != "" && !isLoopback(c.DriveFakeURL) {
		return c, errors.New("DRIVE_FAKE_URL hanya boleh ke mesin ini")
	}
	return c, nil
}

// Read membaca pengaturan tanpa memeriksanya, untuk perintah yang tidak memakai database.
func Read() Config {
	return Config{
		DBDSN:           os.Getenv("DB_DSN"),
		ListenAddr:      env("LISTEN_ADDR", "127.0.0.1:8080"),
		WebDir:          os.Getenv("WEB_DIR"),
		CookieSecure:    os.Getenv("COOKIE_SECURE") != "false",
		DriveClientFile: env("DRIVE_CLIENT_FILE", "client_secret.json"),
		DriveTokenFile:  env("DRIVE_TOKEN_FILE", "token.json"),
		DriveRootName:   env("DRIVE_ROOT_NAME", "CCTV"),
		DriveFakeURL:    os.Getenv("DRIVE_FAKE_URL"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func isLoopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
}
