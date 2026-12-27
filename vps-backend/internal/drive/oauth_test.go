package drive

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func clientFile(t *testing.T, base string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "client.json")
	body := fmt.Sprintf(`{"installed":{"client_id":"id","client_secret":"s","auth_uri":"%s/auth","token_uri":"%s/token","redirect_uris":["http://localhost"]}}`, base, base)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func readToken(t *testing.T, p string) oauth2.Token {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("izin token %v", st.Mode())
	}
	var tok oauth2.Token
	if err := json.Unmarshal(b, &tok); err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestTokenFileSavedOnRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"access_token":"baru","token_type":"Bearer","expires_in":3600}`)
			return
		}
		io.WriteString(w, r.Header.Get("Authorization"))
	}))
	defer srv.Close()
	tokenFile := filepath.Join(t.TempDir(), "token.json")
	if err := saveToken(tokenFile, &oauth2.Token{AccessToken: "lama", RefreshToken: "segar", Expiry: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	c, err := NewClient(t.Context(), clientFile(t, srv.URL), tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.HTTP.Get(srv.URL + "/x")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "Bearer baru" {
		t.Fatalf("header %q", b)
	}
	if tok := readToken(t, tokenFile); tok.AccessToken != "baru" || tok.RefreshToken != "segar" {
		t.Fatalf("%+v", tok)
	}
}

func TestLoginFlow(t *testing.T) {
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		form = r.Form
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"a","refresh_token":"r","token_type":"Bearer","expires_in":3600}`)
	}))
	defer srv.Close()
	tokenFile := filepath.Join(t.TempDir(), "token.json")
	pr, pw := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- Login(t.Context(), clientFile(t, srv.URL), tokenFile, pw); pw.Close() }()

	buf := make([]byte, 8192)
	n, _ := pr.Read(buf)
	go io.Copy(io.Discard, pr)
	line := string(buf[:n])
	u, err := url.Parse(strings.TrimSpace(line[strings.Index(line, "http"):]))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("scope") != "https://www.googleapis.com/auth/drive.file" || q.Get("access_type") != "offline" ||
		q.Get("prompt") != "consent" || q.Get("code_challenge_method") != "S256" || !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") {
		t.Fatalf("%v", q)
	}
	back := q.Get("redirect_uri")
	res, err := http.Get(back + "?code=k&state=palsu")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 400 {
		t.Fatalf("state palsu: %d", res.StatusCode)
	}
	res, err = http.Get(back + "?code=k&state=" + url.QueryEscape(q.Get("state")))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if form.Get("code") != "k" || form.Get("code_verifier") == "" {
		t.Fatalf("%v", form)
	}
	if tok := readToken(t, tokenFile); tok.RefreshToken != "r" {
		t.Fatalf("%+v", tok)
	}
}

// expiredToken menyiapkan token kedaluwarsa, sehingga panggilan pertama harus menyegarkannya.
func expiredToken(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "token.json")
	if err := saveToken(p, &oauth2.Token{AccessToken: "lama", RefreshToken: "segar", Expiry: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUnwritableTokenStillWorks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"access_token":"baru","token_type":"Bearer","expires_in":3600}`)
			return
		}
		io.WriteString(w, r.Header.Get("Authorization"))
	}))
	defer srv.Close()
	tokenFile := expiredToken(t)
	dir := filepath.Dir(tokenFile)
	os.Chmod(dir, 0o500)
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	c, err := NewClient(t.Context(), clientFile(t, srv.URL), tokenFile)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.HTTP.Get(srv.URL + "/x")
	if err != nil {
		t.Fatalf("Drive harus tetap bisa dipakai: %v", err)
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(res.Body); string(body) != "Bearer baru" {
		t.Errorf("%q", body)
	}
}

func TestRefreshHasTimeout(t *testing.T) {
	if refreshTimeout != 30*time.Second {
		t.Errorf("batas bawaan %v", refreshTimeout)
	}
	old := refreshTimeout
	refreshTimeout = 300 * time.Millisecond
	t.Cleanup(func() { refreshTimeout = old })
	hang := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	defer srv.Close()
	defer close(hang)
	c, err := NewClient(t.Context(), clientFile(t, srv.URL), expiredToken(t))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		res, err := c.HTTP.Get(srv.URL + "/x")
		if err == nil {
			res.Body.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("harus gagal")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("penyegaran token menggantung")
	}
}
