// Package server adalah klien API cctv-server untuk STB.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/discover"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/finalize"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/recorder"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/status"
	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/tunnel"
)

type Client struct {
	base, key string
	http      *http.Client
	// Tunnel dipakai bila server menerima siaran lewat HTTPS; Listen dipanggil pemiliknya.
	Tunnel *tunnel.Tunnel
}

func New(base, key string) *Client {
	return &Client{base: base, key: key, Tunnel: &tunnel.Tunnel{URL: base, Key: key}, http: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// StatusError adalah balasan server selain 2xx.
type StatusError struct {
	Code int
	Kind string
}

func (e *StatusError) Error() string { return fmt.Sprintf("server: %d %s", e.Code, e.Kind) }

type UploadReply struct {
	RecordingID int64  `json:"recording_id"`
	Status      string `json:"status"`
	UploadURL   string `json:"upload_url"`
}

func (c *Client) Config(ctx context.Context) ([]recorder.Camera, error) {
	var out struct {
		LiveURL string `json:"live_url"`
		Tunnel  *struct {
			User     string `json:"user"`
			Password string `json:"password"`
			Path     string `json:"path"`
			Address  string `json:"address"`
			Pin      string `json:"cert_sha256"`
		} `json:"live_tunnel"`
		Cameras []recorder.Camera `json:"cameras"`
	}
	if err := c.call(ctx, "GET", "/api/edge/config", nil, &out); err != nil {
		return nil, err
	}
	if t := out.Tunnel; t != nil {
		c.Tunnel.Set(t.Address, t.Pin)
		out.LiveURL = "rtsp://" + url.UserPassword(t.User, t.Password).String() + "@" + tunnel.Host + "/" + t.Path
	}
	for i := range out.Cameras {
		if out.LiveURL != "" {
			out.Cameras[i].LiveURL = out.LiveURL + "/" + out.Cameras[i].Code
		}
	}
	return out.Cameras, nil
}

// Live mengembalikan ID kamera yang sedang ditonton.
func (c *Client) Live(ctx context.Context) ([]int64, error) {
	var out struct {
		Cameras []int64 `json:"cameras"`
	}
	err := c.call(ctx, "GET", "/api/edge/live", nil, &out)
	return out.Cameras, err
}

// ScanJob adalah tugas pindai jaringan dari server (mode "subnet" atau "isapi").
type ScanJob struct {
	Mode     string `json:"mode"`
	Subnet   string `json:"subnet"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// ScanTask menanyakan apakah ada permintaan pindai kamera untuk gedung ini.
func (c *Client) ScanTask(ctx context.Context) (ScanJob, error) {
	var out ScanJob
	err := c.call(ctx, "GET", "/api/edge/scan", nil, &out)
	if err == nil && out.Mode == "" && out.Subnet != "" {
		out.Mode = "subnet"
	}
	return out, err
}

// ReportScan mengirim daftar IP kamera yang membuka port RTSP beserta metadata opsional, atau pesan galat bila gagal.
func (c *Client) ReportScan(ctx context.Context, subnet string, hosts []string, info []discover.HostInfo, scanErr string) error {
	if hosts == nil {
		hosts = []string{}
	}
	body := map[string]any{"mode": "subnet", "subnet": subnet, "hosts": hosts}
	if len(info) > 0 {
		body["host_info"] = info
	}
	if scanErr != "" {
		body["error"] = scanErr
	}
	return c.call(ctx, "POST", "/api/edge/scan", body, nil)
}

// ReportISAPI mengirim hasil penemuan channel Hikvision ISAPI (tanpa kredensial).
func (c *Client) ReportISAPI(ctx context.Context, host string, res discover.ISAPIResult, scanErr string) error {
	if res.Channels == nil {
		res.Channels = []discover.Channel{}
	}
	body := map[string]any{
		"mode":        "isapi",
		"host":        host,
		"device_name": res.DeviceName,
		"channels":    res.Channels,
	}
	if scanErr != "" {
		body["error"] = scanErr
	}
	return c.call(ctx, "POST", "/api/edge/scan", body, nil)
}

func (c *Client) Heartbeat(ctx context.Context, r status.Report) error {
	return c.call(ctx, "POST", "/api/edge/heartbeat", r, nil)
}

func (c *Client) StartUpload(ctx context.Context, m finalize.Meta) (out UploadReply, err error) {
	err = c.call(ctx, "POST", "/api/edge/uploads", m, &out)
	return out, err
}

func (c *Client) Complete(ctx context.Context, recordingID int64) error {
	return c.call(ctx, "POST", fmt.Sprintf("/api/edge/uploads/%d/complete", recordingID), nil, nil)
}

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	limited := io.LimitReader(res.Body, 1<<20)
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e struct{ Error string }
		json.NewDecoder(limited).Decode(&e)
		return &StatusError{Code: res.StatusCode, Kind: e.Error}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(limited).Decode(out)
}
