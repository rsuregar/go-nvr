// Package config membaca pengaturan server dari environment.
package config

import (
	"errors"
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

func Load() (Config, error) {
	c := Config{
		DBDSN:           os.Getenv("DB_DSN"),
		ListenAddr:      env("LISTEN_ADDR", "127.0.0.1:8080"),
		WebDir:          os.Getenv("WEB_DIR"),
		CookieSecure:    os.Getenv("COOKIE_SECURE") != "false",
		DriveClientFile: env("DRIVE_CLIENT_FILE", "client_secret.json"),
		DriveTokenFile:  env("DRIVE_TOKEN_FILE", "token.json"),
		DriveRootName:   env("DRIVE_ROOT_NAME", "CCTV"),
		DriveFakeURL:    os.Getenv("DRIVE_FAKE_URL"),
	}
	if c.DBDSN == "" {
		return c, errors.New("DB_DSN belum diisi")
	}
	return c, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
