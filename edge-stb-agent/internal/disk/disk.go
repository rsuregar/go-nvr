// Package disk menjaga disk STB tidak penuh saat rekaman menumpuk karena tidak bisa diunggah.
package disk

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Usage mengembalikan byte yang masih bisa dipakai dan ukuran disk tempat path berada.
func Usage(path string) (free, total uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	size := uint64(st.Bsize)
	return st.Bavail * size, st.Blocks * size, nil
}

// Low memberi tahu apakah sisa disk di bawah percent persen.
func Low(path string, percent uint64) func() (bool, error) {
	return func() (bool, error) {
		free, total, err := Usage(path)
		return err == nil && free*100 < total*percent, err
	}
}

type Trimmer struct {
	Outbox, Bad, CountFile string
	Low                    func() (bool, error)
}

// Run membuang potongan sampai disk cukup lega: file rusak tertua lebih dulu, lalu segmen
// belum terunggah yang paling lama. Folder rekaman yang sedang ditulis tidak disentuh.
func (t *Trimmer) Run() (dropped int, err error) {
	// Diperiksa sebelum antrean dibaca: fungsi ini jalan tiap beberapa detik.
	low, err := t.Low()
	if err != nil || !low {
		return 0, err
	}
	for i, files := range t.candidates() {
		if i > 0 {
			if low, err = t.Low(); err != nil || !low {
				break
			}
		}
		for _, f := range files {
			if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
				return dropped, errors.Join(err, t.record(dropped))
			}
		}
		dropped++
	}
	return dropped, errors.Join(err, t.record(dropped))
}

type candidate struct {
	at    time.Time
	files []string
}

// candidates mengurutkan yang boleh dibuang; tiap entri adalah berkas-berkas satu potongan.
func (t *Trimmer) candidates() (out [][]string) {
	var bad, waiting []candidate
	entries, _ := os.ReadDir(t.Bad)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			bad = append(bad, candidate{info.ModTime(), []string{filepath.Join(t.Bad, e.Name())}})
		}
	}
	notes, _ := filepath.Glob(filepath.Join(t.Outbox, "*.json"))
	for _, note := range notes {
		base := strings.TrimSuffix(note, ".json")
		var meta struct {
			StartedAt time.Time `json:"started_at"`
		}
		if b, err := os.ReadFile(note); err == nil {
			json.Unmarshal(b, &meta) // catatan rusak dianggap paling tua
		}
		waiting = append(waiting, candidate{meta.StartedAt, []string{base + ".mp4", base + ".session", note}})
	}
	for _, group := range [][]candidate{bad, waiting} {
		slices.SortStableFunc(group, func(a, b candidate) int { return a.at.Compare(b.at) })
		for _, c := range group {
			out = append(out, c.files)
		}
	}
	return out
}

// Dropped mengembalikan jumlah potongan yang pernah dibuang.
func Dropped(countFile string) int {
	b, _ := os.ReadFile(countFile)
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return n
}

func (t *Trimmer) record(dropped int) error {
	if dropped == 0 {
		return nil
	}
	tmp := t.CountFile + ".tmp"
	// Disk bisa benar-benar penuh; hapus dulu sudah memberi ruang untuk berkas sekecil ini.
	if err := os.WriteFile(tmp, []byte(strconv.Itoa(Dropped(t.CountFile)+dropped)), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, t.CountFile)
}
