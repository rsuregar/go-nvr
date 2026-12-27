package drive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
)

// scope hanya memberi akses ke file yang dibuat aplikasi ini sendiri.
const scope = "https://www.googleapis.com/auth/drive.file"

// refreshTimeout membatasi penyegaran token. Tanpa batas, satu sambungan yang menggantung
// menahan semua panggilan Drive yang menunggu token.
var refreshTimeout = 30 * time.Second

func loadConfig(clientFile string) (*oauth2.Config, error) {
	b, err := os.ReadFile(clientFile)
	if err != nil {
		return nil, err
	}
	return google.ConfigFromJSON(b, scope)
}

// Login menjalankan persetujuan OAuth di browser pada mesin yang sama dan menyimpan token.
func Login(ctx context.Context, clientFile, tokenFile string, out io.Writer) error {
	cfg, err := loadConfig(clientFile)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	cfg.RedirectURL = fmt.Sprintf("http://%s/", ln.Addr())
	state, _ := auth.NewToken()
	verifier := oauth2.GenerateVerifier()

	type result struct {
		code string
		err  error
	}
	got := make(chan result, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "state tidak cocok", http.StatusBadRequest)
			return
		}
		res := result{code: q.Get("code")}
		if res.code == "" {
			res.err = fmt.Errorf("izin ditolak: %s", q.Get("error"))
		}
		select {
		case got <- res:
		default:
		}
		io.WriteString(w, "Selesai. Halaman ini boleh ditutup.")
	})}
	go srv.Serve(ln)
	defer func() {
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		srv.Shutdown(stop)
	}()

	fmt.Fprintf(out, "Buka alamat ini di browser:\n%s\n", cfg.AuthCodeURL(state,
		oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"), oauth2.S256ChallengeOption(verifier)))
	select {
	case <-ctx.Done():
		return ctx.Err()
	case res := <-got:
		if res.err != nil {
			return res.err
		}
		tok, err := cfg.Exchange(ctx, res.code, oauth2.VerifierOption(verifier))
		if err != nil {
			return err
		}
		if tok.RefreshToken == "" {
			return errors.New("Google tidak memberi refresh token")
		}
		return saveToken(tokenFile, tok)
	}
}

// NewClient memakai token tersimpan dan menulis ulang file setiap kali token diperbarui.
func NewClient(ctx context.Context, clientFile, tokenFile string) (*Client, error) {
	cfg, err := loadConfig(clientFile)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(tokenFile)
	if err != nil {
		return nil, fmt.Errorf("token Drive belum ada, jalankan drive-login: %w", err)
	}
	var tok oauth2.Token
	if err := json.Unmarshal(b, &tok); err != nil {
		return nil, err
	}
	refresh := context.WithValue(ctx, oauth2.HTTPClient, &http.Client{Timeout: refreshTimeout})
	src := &savingSource{src: cfg.TokenSource(refresh, &tok), path: tokenFile, last: tok.AccessToken}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 30 * time.Second
	return &Client{HTTP: &http.Client{Transport: &oauth2.Transport{Source: src, Base: tr}},
		APIBase: apiBase, UploadBase: uploadBase}, nil
}

type savingSource struct {
	src  oauth2.TokenSource
	path string
	mu   sync.Mutex
	last string
}

func (s *savingSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok, err := s.src.Token()
	if err != nil {
		return nil, err
	}
	if tok.AccessToken != s.last {
		// Token yang baru tetap sah walau tidak bisa disimpan; dicoba lagi pada penyegaran berikutnya.
		if err := saveToken(s.path, tok); err != nil {
			slog.Error("token Drive tidak bisa disimpan", "err", err)
		}
		s.last = tok.AccessToken
	}
	return tok, nil
}

func saveToken(path string, tok *oauth2.Token) error {
	b, err := json.Marshal(tok)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".token-*") // CreateTemp memakai izin 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
