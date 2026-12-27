package finalize

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/clock"
)

// Tanda disimpan di samping folder run, bukan di dalamnya, agar tidak terhitung sebagai rekaman.
// Isinya identitas proses pembuat: hanya proses itu yang tahu berapa jamnya melompat.
const markerExt = ".unsynced"

func (f *Finalizer) identity() string {
	f.once.Do(func() { f.id = rand.Text() })
	return f.id
}

// MarkUnsynced mencatat bahwa rekaman di runDir dimulai saat jam belum tersinkron. Catatan ini
// bertahan walau listrik mati, sehingga sisanya tetap ditandai pada boot berikutnya.
func (f *Finalizer) MarkUnsynced(runDir string) error {
	if err := writeSynced(runDir+markerExt, []byte(f.identity())); err != nil {
		return err
	}
	return syncDir(filepath.Dir(runDir))
}

// marker memberi tahu apakah folder run bertanda, dan apakah tandanya buatan proses ini.
func (f *Finalizer) marker(runDir string) (unsynced, mine bool) {
	b, err := os.ReadFile(runDir + markerExt)
	if err != nil {
		return !errors.Is(err, os.ErrNotExist), false
	}
	return true, string(b) == f.identity()
}

// Correct memperbaiki waktu rekaman yang dibuat proses ini sebelum jam tersinkron: nama segmen
// yang belum dirapikan, dan catatan segmen yang belum terunggah.
func (f *Finalizer) Correct(j clock.Jump) error {
	if j.Step.Abs() < 10*time.Second { // selisih sekecil itu tidak layak digeser
		j.Step = 0
	}
	markers, err := filepath.Glob(filepath.Join(f.RecDir, "*", "*"+markerExt))
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range markers {
		run := strings.TrimSuffix(m, markerExt)
		if _, mine := f.marker(run); !mine {
			continue
		}
		if j.Step != 0 {
			if err := shiftNames(run, j); err != nil {
				errs = append(errs, err)
				continue // tanda dipertahankan: waktunya masih salah
			}
		}
		errs = append(errs, os.Remove(m))
	}
	for _, uid := range f.marked {
		errs = append(errs, f.shiftMeta(uid, j))
	}
	f.marked = nil
	return errors.Join(errs...)
}

// alreadyNew berarti waktu itu sudah berasal dari jam yang benar.
func alreadyNew(at time.Time, j clock.Jump) bool {
	return !at.Before(j.NewFrom.Truncate(time.Second)) && !at.After(j.NewTo)
}

func shiftNames(run string, j clock.Jump) error {
	files, err := filepath.Glob(filepath.Join(run, "*.mp4"))
	if err != nil {
		return err
	}
	// Nama sama panjang, jadi urutan teks = urutan waktu. Bergeser maju: yang terbaru lebih dulu.
	slices.Sort(files)
	if j.Step > 0 {
		slices.Reverse(files)
	}
	var errs []error
	for _, path := range files {
		at, err := time.Parse(nameLayout, strings.TrimSuffix(filepath.Base(path), ".mp4"))
		if err != nil || alreadyNew(at, j) {
			continue
		}
		at = at.Add(j.Step)
		to := filepath.Join(run, at.UTC().Format(nameLayout)+".mp4")
		for exists(to) { // jangan pernah menimpa rekaman
			at = at.Add(time.Second)
			to = filepath.Join(run, at.UTC().Format(nameLayout)+".mp4")
		}
		errs = append(errs, os.Rename(path, to)) // FFmpeg tetap menulis ke file yang sama
	}
	return errors.Join(errs...)
}

func (f *Finalizer) shiftMeta(uid string, j clock.Jump) error {
	path := filepath.Join(f.OutboxDir, uid+".json")
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) { // sudah terunggah
		return nil
	}
	if err != nil {
		return err
	}
	var meta Meta
	if err := json.Unmarshal(b, &meta); err != nil {
		return err
	}
	if !alreadyNew(meta.StartedAt, j) {
		meta.StartedAt = meta.StartedAt.Add(j.Step)
	}
	meta.TimeUncertain = false
	if b, err = json.Marshal(meta); err != nil {
		return err
	}
	// Sesi unggah lama sudah mendaftarkan waktu yang salah: daftar ulang.
	if err := os.Remove(filepath.Join(f.OutboxDir, uid+".session")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeSynced(path, b)
}
