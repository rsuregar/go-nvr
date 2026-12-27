package drive

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"golang.org/x/oauth2"
)

func TestIsAuth(t *testing.T) {
	refresh := func(status int, code string) error {
		return &url.Error{Op: "Get", URL: "https://x", Err: &oauth2.RetrieveError{Response: &http.Response{StatusCode: status}, ErrorCode: code}}
	}
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"token dicabut":       {refresh(400, "invalid_grant"), true},
		"klien dihapus":       {refresh(401, "invalid_client"), true},
		"server token galat":  {refresh(500, ""), false},
		"server token sibuk":  {refresh(429, ""), false},
		"server token lambat": {refresh(408, ""), false},
		"401 dari Drive":      {fmt.Errorf("x: %w", ErrAuth), true},
		"jaringan":            {errors.New("connection refused"), false},
		"tidak ada galat":     {nil, false},
	} {
		if got := IsAuth(c.err); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
