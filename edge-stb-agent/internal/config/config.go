// Package config membaca berkas pengaturan agen.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	ServerURL      string `json:"server_url"`
	EdgeKey        string `json:"edge_key"`
	DataDir        string `json:"data_dir"`
	FFmpeg         string `json:"ffmpeg"`
	FFprobe        string `json:"ffprobe"`
	SegmentSeconds int    `json:"segment_seconds"`
}

func Load(path string) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return c, err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return c, fmt.Errorf("%s berisi kunci: jalankan chmod 600", path)
	}
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}

	c.ServerURL = strings.TrimRight(c.ServerURL, "/")
	if c.FFmpeg == "" {
		c.FFmpeg = "ffmpeg"
	}
	if c.FFprobe == "" {
		c.FFprobe = "ffprobe"
	}
	if c.SegmentSeconds == 0 {
		c.SegmentSeconds = 300
	}
	u, err := url.Parse(c.ServerURL)
	switch {
	case err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))):
		return c, errors.New("server_url harus https:// (http:// hanya untuk mesin sendiri)")
	case c.EdgeKey == "":
		return c, errors.New("edge_key kosong")
	case c.DataDir == "":
		return c, errors.New("data_dir kosong")
	// Server menolak segmen di atas 1 jam, dan FFmpeg baru memotong di keyframe berikutnya.
	case c.SegmentSeconds < 2 || c.SegmentSeconds > 1800:
		return c, errors.New("segment_seconds harus 2 sampai 1800")
	}
	return c, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}
