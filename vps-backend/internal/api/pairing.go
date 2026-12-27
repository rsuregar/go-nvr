package api

import (
	"crypto/rand"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/auth"
)

// Memasang TV tanpa mengetik sandi di TV: TV menampilkan kode, orang yang sudah masuk
// menyetujuinya, lalu TV mengambil token miliknya sendiri.
const (
	pairLife     = 10 * time.Minute
	pairInterval = 5 // detik antar pertanyaan TV
	maxPairings  = 100
	// Tanpa huruf hidup (tidak membentuk kata) dan tanpa huruf yang mirip angka.
	pairAlphabet = "BCDFGHJKLMNPQRSTVWXZ"
)

type pairing struct {
	userCode string // tanpa tanda hubung
	device   string
	userID   int64 // 0: belum disetujui
	expires  time.Time
}

// pairings disimpan di memori: umurnya 10 menit dan server hanya satu. Bila server dimulai
// ulang, TV cukup meminta kode baru.
type pairings struct {
	mu       sync.Mutex
	byDevice map[[32]byte]*pairing // kunci: hash kode rahasia milik TV
}

// prune membuang yang kedaluwarsa. Pemanggil memegang kunci.
func (p *pairings) prune(now time.Time) {
	for k, v := range p.byDevice {
		if !now.Before(v.expires) {
			delete(p.byDevice, k)
		}
	}
}

// forget membatalkan pemasangan yang sudah disetujui akun ini tetapi belum diambil TV.
// Dipanggil saat semua perangkat akun itu diputus.
func (p *pairings) forget(userID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, v := range p.byDevice {
		if v.userID == userID {
			delete(p.byDevice, k)
		}
	}
}

func newUserCode() string {
	b := make([]byte, 8)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(pairAlphabet))))
		if err != nil {
			panic(err) // crypto/rand tidak pernah gagal sejak Go 1.24
		}
		b[i] = pairAlphabet[n.Int64()]
	}
	return string(b)
}

func (s *Server) startPairing(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DeviceName string `json:"device_name"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ip := limitKey(clientIP(r))
	if s.pairStartLimit.Blocked(ip) {
		fail(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	s.pairStartLimit.Fail(ip) // di sini dipakai sebagai penghitung permintaan

	deviceCode, hash := auth.NewToken()
	now, userCode := s.Now(), newUserCode()
	s.pairs.mu.Lock()
	defer s.pairs.mu.Unlock()
	s.pairs.prune(now)
	if len(s.pairs.byDevice) >= maxPairings {
		fail(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	if s.pairs.byDevice == nil {
		s.pairs.byDevice = map[[32]byte]*pairing{}
	}
	s.pairs.byDevice[hash] = &pairing{userCode: userCode, device: clip(strings.TrimSpace(in.DeviceName), maxDeviceName), expires: now.Add(pairLife)}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_code": deviceCode, "user_code": userCode[:4] + "-" + userCode[4:],
		"expires_in": int(pairLife / time.Second), "interval": pairInterval,
	})
}

// approvePairing mengikat kode yang tampil di TV ke akun yang sedang masuk.
func (s *Server) approvePairing(w http.ResponseWriter, r *http.Request) {
	c := current(r)
	if c.grants.ReadOnly { // TV tidak boleh memasang TV lain
		fail(w, http.StatusForbidden, "forbidden")
		return
	}
	var in struct {
		UserCode string `json:"user_code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	code := strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(in.UserCode))
	account := c.user.Email

	s.pairs.mu.Lock()
	defer s.pairs.mu.Unlock()
	if s.pairCodeLimit.Blocked(account) {
		fail(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	s.pairs.prune(s.Now())
	for _, p := range s.pairs.byDevice {
		if p.userID == 0 && p.userCode == code {
			p.userID = c.user.ID
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	s.pairCodeLimit.Fail(account)
	fail(w, http.StatusNotFound, "invalid_pair_code")
}

// claimPairing ditanyakan TV berulang sampai kodenya disetujui. Token diberikan sekali.
func (s *Server) claimPairing(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DeviceCode string `json:"device_code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	now := s.Now()
	s.pairs.mu.Lock()
	defer s.pairs.mu.Unlock()
	s.pairs.prune(now)
	key := auth.HashToken(in.DeviceCode)
	p, ok := s.pairs.byDevice[key]
	switch {
	case !ok:
		fail(w, http.StatusNotFound, "not_found")
		return
	case p.userID == 0:
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
		return
	}
	token, hash := auth.NewToken()
	if err := s.Store.CreateSession(r.Context(), p.userID, hash, "tv", p.device, now, now.Add(sessionLife["tv"])); err != nil {
		failErr(w, r, err)
		return
	}
	delete(s.pairs.byDevice, key)
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}
