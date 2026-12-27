package auth

import (
	"strings"
	"testing"
)

func TestPassword(t *testing.T) {
	for _, bad := range []string{"", strings.Repeat("a", 11), strings.Repeat("a", 73)} {
		if _, err := HashPassword(bad); err == nil {
			t.Errorf("panjang %d seharusnya ditolak", len(bad))
		}
	}
	h, err := HashPassword("rahasia-12ch")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "rahasia-12ch") || CheckPassword(h, "rahasia-12cH") || CheckPassword("bukan-hash", "x") {
		t.Fatal("pemeriksaan password salah")
	}
}
