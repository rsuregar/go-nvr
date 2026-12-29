// Package drive adalah klien kecil untuk Google Drive API v3.
package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	apiBase    = "https://www.googleapis.com/drive/v3"
	uploadBase = "https://www.googleapis.com/upload/drive/v3"
	folderType = "application/vnd.google-apps.folder"

	maxAttempts    = 3
	retryBaseDelay = 200 * time.Millisecond
	retryMaxDelay  = 3 * time.Second
)

var ErrNotFound = errors.New("drive: not found")

// Client memakai HTTP yang sudah membawa token. APIBase dan UploadBase hanya berbeda saat tes.
type Client struct {
	HTTP                *http.Client
	APIBase, UploadBase string

	mu      sync.Mutex
	folders map[[2]string]string // {induk, nama} -> ID
}

type FileInfo struct {
	ID      string
	Size    int64
	MD5     string
	Trashed bool
}

type UploadSpec struct {
	ID, Name, ParentID string
	Size               int64
}

type fileMeta struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name,omitempty"`
	MimeType string   `json:"mimeType,omitempty"`
	Parents  []string `json:"parents,omitempty"`
}

// NewID meminta ID file di muka, supaya unggahan yang diulang tidak membuat file ganda.
func (c *Client) NewID(ctx context.Context) (string, error) {
	var out struct{ IDs []string }
	if err := c.call(ctx, "GET", c.APIBase+"/files/generateIds?count=1&space=drive&type=files", nil, &out); err != nil {
		return "", err
	}
	if len(out.IDs) != 1 {
		return "", errors.New("drive: generateIds tidak mengembalikan ID")
	}
	return out.IDs[0], nil
}

var quoteEscaper = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

// EnsureFolder mencari atau membuat folder. parentID kosong berarti akar Drive.
func (c *Client) EnsureFolder(ctx context.Context, name, parentID string) (string, error) {
	if parentID == "" {
		parentID = "root"
	}
	// Dikunci selama panggilan Drive: dua permintaan bersamaan tidak boleh membuat folder kembar.
	c.mu.Lock()
	defer c.mu.Unlock()
	key := [2]string{parentID, name}
	if id := c.folders[key]; id != "" {
		return id, nil
	}

	q := url.Values{"fields": {"files(id)"}, "pageSize": {"1"}, "orderBy": {"createdTime"}, "q": {fmt.Sprintf(
		"name = '%s' and '%s' in parents and mimeType = '%s' and trashed = false",
		quoteEscaper.Replace(name), quoteEscaper.Replace(parentID), folderType)}}
	var list struct{ Files []fileMeta }
	if err := c.call(ctx, "GET", c.APIBase+"/files?"+q.Encode(), nil, &list); err != nil {
		return "", err
	}
	var folder fileMeta
	if len(list.Files) > 0 {
		folder = list.Files[0]
	} else if err := c.call(ctx, "POST", c.APIBase+"/files?fields=id",
		fileMeta{Name: name, MimeType: folderType, Parents: []string{parentID}}, &folder); err != nil {
		return "", err
	}
	if c.folders == nil {
		c.folders = map[[2]string]string{}
	}
	c.folders[key] = folder.ID
	return folder.ID, nil
}

// ForgetFolders mengosongkan ingatan folder, misalnya setelah folder dihapus orang di Drive.
func (c *Client) ForgetFolders() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.folders = nil
}

// StartUpload membuka sesi unggah dan mengembalikan alamatnya.
func (c *Client) StartUpload(ctx context.Context, u UploadSpec) (string, error) {
	req, err := newRequest(ctx, "POST", c.UploadBase+"/files?uploadType=resumable",
		fileMeta{ID: u.ID, Name: u.Name, Parents: []string{u.ParentID}})
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Upload-Content-Type", "video/mp4")
	req.Header.Set("X-Upload-Content-Length", strconv.FormatInt(u.Size, 10))
	res, err := c.send(req)
	if err != nil {
		return "", err
	}
	drain(res)
	loc := res.Header.Get("Location")
	if loc == "" {
		return "", errors.New("drive: sesi unggah tanpa alamat")
	}
	return loc, nil
}

func (c *Client) Stat(ctx context.Context, id string) (FileInfo, error) {
	var out struct {
		ID          string
		Size        int64 `json:",string"`
		MD5Checksum string
		Trashed     bool
	}
	err := c.call(ctx, "GET", c.file(id)+"?fields=id,size,md5Checksum,trashed", nil, &out)
	return FileInfo{ID: out.ID, Size: out.Size, MD5: out.MD5Checksum, Trashed: out.Trashed}, err
}

// Quota mengembalikan batas dan pemakaian penyimpanan akun. limit nol berarti tanpa batas.
func (c *Client) Quota(ctx context.Context) (limit, usage int64, err error) {
	var out struct {
		StorageQuota struct {
			Limit int64 `json:",string"`
			Usage int64 `json:",string"`
		}
	}
	err = c.call(ctx, "GET", c.APIBase+"/about?fields=storageQuota", nil, &out)
	return out.StorageQuota.Limit, out.StorageQuota.Usage, err
}

// Delete menghapus permanen. File yang sudah tidak ada dianggap berhasil.
func (c *Client) Delete(ctx context.Context, id string) error {
	err := c.call(ctx, "DELETE", c.file(id), nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// Open mengambil isi file. Status 200, 206, dan 416 dikembalikan apa adanya; Body wajib ditutup.
func (c *Client) Open(ctx context.Context, id, rangeHeader string) (*http.Response, error) {
	req, err := newRequest(ctx, "GET", c.file(id)+"?alt=media", nil)
	if err != nil {
		return nil, err
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	return c.send(req)
}

func (c *Client) file(id string) string { return c.APIBase + "/files/" + url.PathEscape(id) }

func newRequest(ctx context.Context, method, url string, body any) (*http.Request, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err == nil && body != nil {
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	}
	return req, err
}

func (c *Client) call(ctx context.Context, method, url string, body, out any) error {
	req, err := newRequest(ctx, method, url, body)
	if err != nil {
		return err
	}
	res, err := c.send(req)
	if err != nil {
		return err
	}
	defer drain(res)
	if out == nil {
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// send mengubah status gagal menjadi error yang memuat potongan balasan Drive.
// Status sementara (429 dan 5xx) dicoba ulang dengan backoff dan menghormati Retry-After.
func (c *Client) send(req *http.Request) (*http.Response, error) {
	for attempt := range maxAttempts {
		out := req
		if attempt > 0 {
			out = req.Clone(req.Context())
			if req.GetBody != nil {
				body, err := req.GetBody()
				if err != nil {
					return nil, err
				}
				out.Body = body
			}
		}
		res, err := c.HTTP.Do(out)
		if err != nil {
			return nil, err
		}
		if res.StatusCode < 300 || res.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			return res, nil
		}
		if attempt+1 < maxAttempts && retryable(req.Method, res.StatusCode) {
			wait := retryDelay(attempt, res.Header.Get("Retry-After"))
			drain(res)
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case <-time.After(wait):
				continue
			}
		}
		defer drain(res)
		if res.StatusCode == http.StatusNotFound {
			return nil, ErrNotFound
		}
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		err = fmt.Errorf("drive: %s %s: %d %s", req.Method, req.URL.Path, res.StatusCode, bytes.TrimSpace(msg))
		if res.StatusCode == http.StatusUnauthorized {
			err = fmt.Errorf("%w: %w", ErrAuth, err)
		}
		return nil, err
	}
	return nil, errors.New("drive: percobaan habis")
}

func retryable(method string, code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	case http.StatusInternalServerError:
		return method == http.MethodGet || method == http.MethodHead || method == http.MethodDelete
	default:
		return false
	}
}

func retryDelay(attempt int, header string) time.Duration {
	if secs, err := strconv.Atoi(strings.TrimSpace(header)); err == nil && secs > 0 {
		return min(time.Duration(secs)*time.Second, retryMaxDelay)
	}
	return min(retryBaseDelay<<attempt, retryMaxDelay)
}

func drain(res *http.Response) {
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	res.Body.Close()
}
