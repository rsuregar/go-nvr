package drive

import (
	"errors"
	"net/http"
)

// ErrOff: server dijalankan dengan DRIVE_OFF=1.
var ErrOff = errors.New("google drive belum disambungkan")

type off struct{}

func (off) RoundTrip(*http.Request) (*http.Response, error) { return nil, ErrOff }

// Off mengembalikan klien yang menolak semua panggilan tanpa menyentuh jaringan. Unggahan gagal
// seperti saat Drive terganggu, jadi STB menahan rekamannya dan mencoba lagi.
func Off() *Client {
	return &Client{HTTP: &http.Client{Transport: off{}}, APIBase: apiBase, UploadBase: uploadBase}
}
