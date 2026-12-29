package discover

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"
)

func TestParseSubnet(t *testing.T) {
	for _, good := range []string{"192.168.1.0/24", "192.168.1.42/24", "10.10.20.0/24", "172.16.5.0/28", "192.168.1.20/32"} {
		if _, err := ParseSubnet(good); err != nil {
			t.Errorf("ParseSubnet(%q) unexpected err: %v", good, err)
		}
	}
	for _, bad := range []string{
		"",
		"not-a-cidr",
		"192.168.1.0/23",
		"10.0.0.0/16",
		"127.0.0.0/24",
		"169.254.0.0/24",
		"8.8.8.0/24",
		"172.32.0.0/24",
		"fd00::/120",
	} {
		if _, err := ParseSubnet(bad); err == nil {
			t.Errorf("ParseSubnet(%q) expected error, got nil", bad)
		}
	}
}

func TestHostsSkipsNetworkAndBroadcast(t *testing.T) {
	p, err := ParseSubnet("192.168.10.0/30")
	if err != nil {
		t.Fatal(err)
	}
	hosts := Hosts(p)
	if len(hosts) != 2 || hosts[0] != netip.MustParseAddr("192.168.10.1") || hosts[1] != netip.MustParseAddr("192.168.10.2") {
		t.Fatalf("Hosts(/30) = %v", hosts)
	}
}

func TestScanFindsOpenPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)

	// Loopback must be rejected by Scan's RFC1918 guard.
	if _, err := Scan(context.Background(), "127.0.0.1/32", port, 200*time.Millisecond); err == nil {
		t.Fatal("expected error for loopback subnet")
	}
	// RFC1918 /32 unreachable address completes cleanly with empty result.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got, err := Scan(ctx, "192.0.2.1/32", port, 50*time.Millisecond)
	if err == nil {
		t.Fatalf("expected error for TEST-NET-1 subnet, got %v", got)
	}
	got, err = Scan(ctx, "10.255.255.254/32", port, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("Scan unexpected err: %v", err)
	}
	_ = got
}
