package drive

import (
	"errors"

	"golang.org/x/oauth2"
)

// ErrAuth berarti Drive menolak token.
var ErrAuth = errors.New("drive: token ditolak")

// IsAuth melaporkan token yang tidak bisa dipakai lagi: ditolak Drive, atau tidak bisa disegarkan.
// Server token yang sedang galat (5xx) bukan termasuk.
func IsAuth(err error) bool {
	var refresh *oauth2.RetrieveError
	if errors.As(err, &refresh) {
		return refresh.Response != nil && refresh.Response.StatusCode >= 400 && refresh.Response.StatusCode < 500
	}
	return errors.Is(err, ErrAuth)
}
