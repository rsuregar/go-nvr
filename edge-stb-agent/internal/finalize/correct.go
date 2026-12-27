package finalize

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rsuregar/go-nvr/edge-stb-agent/internal/clock"
)

// Correct memperbaiki waktu rekaman yang dibuat sebelum jam tersinkron: nama segmen yang belum
// dirapikan, dan catatan segmen yang dibuat proses ini tetapi belum terunggah.
func (f *Finalizer) Correct(j clock.Jump) error {
	if j.Step.Abs() < 10*time.Second { // selisih sekecil itu tidak layak digeser
		j.Step = 0
	}
	var errs []error
	if j.Step != 0 {
		errs = append(errs, f.shiftNames(j))
	}
	for _, uid := range f.marked {
		errs = append(errs, f.shiftMeta(uid, j.Step))
	}
	f.marked = nil
	return errors.Join(errs...)
}

func (f *Finalizer) shiftNames(j clock.Jump) error {
	files, err := filepath.Glob(filepath.Join(f.RecDir, "*", "*", "*.mp4"))
	if err != nil {
		return err
	}
	// Nama sama panjang, jadi urutan teks = urutan waktu. Bergeser maju: yang terbaru lebih dulu.
	slices.SortFunc(files, func(a, b string) int { return strings.Compare(filepath.Base(a), filepath.Base(b)) })
	if j.Step > 0 {
		slices.Reverse(files)
	}
	var errs []error
	for _, path := range files {
		at, err := time.Parse(nameLayout, strings.TrimSuffix(filepath.Base(path), ".mp4"))
		if err != nil || (!at.Before(j.NewFrom.Truncate(time.Second)) && !at.After(j.NewTo)) {
			continue
		}
		at = at.Add(j.Step)
		to := filepath.Join(filepath.Dir(path), at.UTC().Format(nameLayout)+".mp4")
		for exists(to) { // jangan pernah menimpa rekaman
			at = at.Add(time.Second)
			to = filepath.Join(filepath.Dir(path), at.UTC().Format(nameLayout)+".mp4")
		}
		errs = append(errs, os.Rename(path, to)) // FFmpeg tetap menulis ke file yang sama
	}
	return errors.Join(errs...)
}

func (f *Finalizer) shiftMeta(uid string, step time.Duration) error {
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
	meta.StartedAt, meta.TimeUncertain = meta.StartedAt.Add(step), false
	if b, err = json.Marshal(meta); err != nil {
		return err
	}
	// Sesi unggah lama sudah mendaftarkan waktu yang salah: daftar ulang.
	if err := os.Remove(filepath.Join(f.OutboxDir, uid+".session")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeSynced(path, b)
}
