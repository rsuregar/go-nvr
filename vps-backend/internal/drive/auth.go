package drive

import (
	"errors"
	"net/http"

	"golang.org/x/oauth2"
)

// ErrAuth berarti Drive menolak token.
var ErrAuth = errors.New("drive: token ditolak")

// IsAuth melaporkan token yang tidak bisa dipakai lagi: ditolak Drive, atau tidak bisa disegarkan.
// Server token yang sedang galat atau sibuk (5xx, 408, 429) bukan termasuk.
func IsAuth(err error) bool {
	var refresh *oauth2.RetrieveError
	if errors.As(err, &refresh) {
		if refresh.Response == nil {
			return false
		}
		code := refresh.Response.StatusCode
		return code >= 400 && code < 500 && code != http.StatusRequestTimeout && code != http.StatusTooManyRequests
	}
	return errors.Is(err, ErrAuth)
}
