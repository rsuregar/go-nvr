// Package tunnel menyiarkan RTSP lewat pintu HTTPS server NETRA, sehingga STB di balik NAT tidak
// butuh WireGuard dan server tidak membuka port baru. FFmpeg bicara ke alamat lokal; tiap
// sambungan diteruskan lewat satu permintaan HTTPS yang ditingkatkan menjadi pipa byte.
package tunnel

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Host adalah nama pengganti di URL siar; diganti alamat lokal saat FFmpeg dijalankan.
const Host = "tunnel.netra"

// Tunnel: URL dan Key sama dengan yang dipakai agen untuk API.
type Tunnel struct {
	URL, Key string

	mu           sync.Mutex
	address, pin string // jalan langsung ke server (opsional), dan sidik sertifikatnya
	local        string // alamat yang didengar FFmpeg
}

// Set menyimpan jalan langsung dari server. Kosong berarti lewat URL biasa.
func (t *Tunnel) Set(address, pin string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.address, t.pin = address, strings.ToLower(pin)
}

// Listen mendengar di mesin ini saja sampai ctx selesai.
func (t *Tunnel) Listen(ctx context.Context) (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	context.AfterFunc(ctx, func() { l.Close() })
	t.mu.Lock()
	t.local = l.Addr().String()
	t.mu.Unlock()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				if err := t.carry(ctx, c); err != nil && ctx.Err() == nil {
					slog.Warn("terowongan siar gagal", "err", err)
				}
			}()
		}
	}()
	return l.Addr().String(), nil
}

// Resolve mengisi alamat lokal ke URL siar yang memakai Host. URL lain dibiarkan.
func (t *Tunnel) Resolve(url string) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.Replace(url, "@"+Host+"/", "@"+t.local+"/", 1)
}

// carry meneruskan satu sambungan RTSP sampai salah satu ujung menutupnya.
func (t *Tunnel) carry(ctx context.Context, c net.Conn) error {
	t.mu.Lock()
	address, pin := t.address, t.pin
	t.mu.Unlock()
	req, err := http.NewRequestWithContext(ctx, "GET", t.URL+"/api/edge/tunnel", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+t.Key)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	res, err := transport(req.URL.Hostname(), address, pin).RoundTrip(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	server, ok := res.Body.(io.ReadWriteCloser)
	if res.StatusCode != http.StatusSwitchingProtocols || !ok {
		return fmt.Errorf("server menolak: %s", res.Status)
	}
	go func() {
		io.Copy(server, c)
		server.Close()
	}()
	_, err = io.Copy(c, server)
	return err
}

// transport: satu per sambungan, HTTP/1.1. Dengan address, TCP menuju ke sana (tanpa CDN);
// dengan pin, sertifikat diterima bila sidiknya cocok atau memang sah untuk nama server.
func transport(name, address, pin string) *http.Transport {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 15 * time.Second,
		Proxy: http.ProxyFromEnvironment, DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second}
	if address != "" {
		tr.Proxy = nil
		tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, address)
		}
	}
	tr.TLSClientConfig = &tls.Config{ServerName: name, MinVersion: tls.VersionTLS12}
	if pin != "" {
		tr.TLSClientConfig.InsecureSkipVerify = true // diperiksa sendiri di bawah
		tr.TLSClientConfig.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("server tanpa sertifikat")
			}
			leaf := cs.PeerCertificates[0]
			if sum := sha256.Sum256(leaf.Raw); hex.EncodeToString(sum[:]) == pin {
				return nil
			}
			chain := x509.NewCertPool()
			for _, c := range cs.PeerCertificates[1:] {
				chain.AddCert(c)
			}
			if _, err := leaf.Verify(x509.VerifyOptions{DNSName: name, Intermediates: chain}); err != nil {
				return fmt.Errorf("sertifikat server tidak cocok: %w", err)
			}
			return nil
		}
	}
	return tr
}
