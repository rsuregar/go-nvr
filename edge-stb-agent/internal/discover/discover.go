// Package discover memindai subnet privat untuk mencari perangkat yang membuka port RTSP.
package discover

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultPort = 554
	concurrency = 32
)

var (
	rfc1918 = []netip.Prefix{
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
	}
	errInvalidSubnet = errors.New("subnet harus IPv4 privat (RFC1918) dengan prefix /24 sampai /32")
)

// ParseSubnet memeriksa subnet IPv4 privat (maks. 256 alamat) dan mengembalikan bentuk bakunya.
func ParseSubnet(raw string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(strings.TrimSpace(raw))
	if err != nil || !p.Addr().Is4() || p.Bits() < 24 || p.Bits() > 32 {
		return netip.Prefix{}, errInvalidSubnet
	}
	p = p.Masked()
	private := false
	for _, allowed := range rfc1918 {
		if allowed.Overlaps(p) && allowed.Bits() <= p.Bits() && allowed.Contains(p.Addr()) {
			private = true
			break
		}
	}
	if !private {
		return netip.Prefix{}, errInvalidSubnet
	}
	return p, nil
}

// Hosts mengembalikan daftar IP yang bisa dipakai di dalam prefix.
// Untuk prefix lebih lebar dari /31, alamat network dan broadcast dilewati.
func Hosts(p netip.Prefix) []netip.Addr {
	p = p.Masked()
	var all []netip.Addr
	for addr := p.Addr(); p.Contains(addr); addr = addr.Next() {
		all = append(all, addr)
		if !addr.Next().IsValid() {
			break
		}
	}
	if p.Bits() < 31 && len(all) > 2 {
		return all[1 : len(all)-1]
	}
	return all
}

// Scan memeriksa port TCP pada semua host di subnet dan mengembalikan IP yang terbuka (terurut).
func Scan(ctx context.Context, subnet string, port int, timeout time.Duration) ([]string, error) {
	p, err := ParseSubnet(subnet)
	if err != nil {
		return nil, err
	}
	if port < 1 || port > 65535 {
		return nil, errors.New("port tidak sah")
	}
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	hosts := Hosts(p)
	jobs := make(chan netip.Addr)
	var (
		mu    sync.Mutex
		found []string
		wg    sync.WaitGroup
	)
	workers := min(concurrency, len(hosts))
	portStr := strconv.Itoa(port)
	dialer := net.Dialer{Timeout: timeout}
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for addr := range jobs {
				if ctx.Err() != nil {
					return
				}
				conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), portStr))
				if err == nil {
					_ = conn.Close()
					mu.Lock()
					found = append(found, addr.String())
					mu.Unlock()
				}
			}
		}()
	}
feed:
	for _, addr := range hosts {
		select {
		case <-ctx.Done():
			break feed
		case jobs <- addr:
		}
	}
	close(jobs)
	wg.Wait()
	slices.SortFunc(found, func(a, b string) int {
		return netip.MustParseAddr(a).Compare(netip.MustParseAddr(b))
	})
	return found, nil
}
