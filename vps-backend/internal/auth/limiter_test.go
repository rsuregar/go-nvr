package auth

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(2, time.Minute, func() time.Time { return now })
	l.Fail("a")
	if l.Blocked("a") {
		t.Fatal("satu gagal belum boleh memblokir")
	}
	l.Fail("a")
	if !l.Blocked("a") || l.Blocked("b") {
		t.Fatal("hanya a yang terblokir")
	}
	now = now.Add(time.Minute)
	if l.Blocked("a") {
		t.Fatal("jendela waktu sudah lewat")
	}
	l.Fail("c")
	if len(l.hits) != 1 {
		t.Fatalf("catatan lama harus dibuang, tersisa %d", len(l.hits))
	}
}

func TestTokenRoundTrip(t *testing.T) {
	a, ha := NewToken()
	b, _ := NewToken()
	if a == b || len(a) != 43 || HashToken(a) != ha {
		t.Fatalf("token tidak acak atau hash salah: %q %q", a, b)
	}
}
