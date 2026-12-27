package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store/storetest"
)

func TestInviteLink(t *testing.T) {
	ctx, s, now := context.Background(), storetest.New(t), time.Now()
	use := func(link string) error {
		token, ok := strings.CutPrefix(link, "https://netra.contoh.id/#sandi=")
		if !ok {
			t.Fatalf("link: %q", link)
		}
		return s.UsePasswordLink(ctx, auth.HashToken(token), now.Add(23*time.Hour), "hash-baru")
	}

	link, err := inviteLink(ctx, s, "Pemilik", " Pemilik@Contoh.id ", "https://netra.contoh.id/", now)
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.UserByEmail(ctx, "pemilik@contoh.id")
	if err != nil || !u.IsSuperAdmin || u.Name != "Pemilik" {
		t.Fatalf("akun: %+v %v", u, err)
	}
	if err := use(link); err != nil {
		t.Fatalf("link tidak bisa dipakai: %v", err)
	}

	// Akun yang sudah ada: hanya link baru, nama dan haknya tidak diubah.
	if link, err = inviteLink(ctx, s, "", "pemilik@contoh.id", "https://netra.contoh.id", now); err != nil {
		t.Fatal(err)
	}
	if err := use(link); err != nil {
		t.Fatalf("link kedua: %v", err)
	}
	if again, _ := s.UserByEmail(ctx, "pemilik@contoh.id"); again.Name != "Pemilik" {
		t.Errorf("nama berubah: %q", again.Name)
	}

	for _, bad := range [][3]string{
		{"", "baru@contoh.id", "https://netra.contoh.id"}, // akun baru wajib bernama
		{"X", "bukan-email", "https://netra.contoh.id"},
		{"X", "baru@contoh.id", ""},
	} {
		if _, err := inviteLink(ctx, s, bad[0], bad[1], bad[2], now); err == nil {
			t.Errorf("diterima: %q", bad)
		}
	}
}
