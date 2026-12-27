// Package retention menghapus rekaman lama dan menjaga Drive tidak penuh.
package retention

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rsuregar/go-nvr/vps-backend/internal/config"
	"github.com/rsuregar/go-nvr/vps-backend/internal/drive"
	"github.com/rsuregar/go-nvr/vps-backend/internal/store"
)

const (
	batch       = 500
	warnPercent = 90
	fullPercent = 95
	// Rekaman semuda ini tidak pernah dibuang lebih awal: paling mungkin dibutuhkan.
	keepAlways = 24 * time.Hour
)

type Job struct {
	Store *store.Store
	Drive *drive.Client
	Days  int
	Now   func() time.Time
}

type Result struct{ Expired, Early int }

// Run membuang rekaman kedaluwarsa, lalu yang tertua bila Drive masih hampir penuh.
func (j *Job) Run(ctx context.Context) (r Result, err error) {
	if j.Days < 1 || j.Days > config.MaxRetentionDays {
		return r, fmt.Errorf("masa simpan %d hari tidak masuk akal, tidak ada yang dihapus", j.Days)
	}
	before := j.Now().Add(-time.Duration(j.Days) * 24 * time.Hour)
	var stuck error
	for stuck == nil {
		list, err := j.Store.ExpiredRecordings(ctx, before, batch)
		if err != nil {
			return r, err
		}
		var failed []error
		for _, rec := range list {
			if err := j.remove(ctx, rec); err != nil {
				failed = append(failed, err)
				continue
			}
			r.Expired++
		}
		if len(failed) > 0 {
			stuck = fmt.Errorf("%d rekaman belum bisa dihapus: %w", len(failed), failed[0])
		}
		if len(list) < batch {
			break
		}
	}
	// Tetap dijalankan: satu file yang macet tidak boleh membiarkan Drive penuh.
	r.Early, err = j.freeSpace(ctx)
	return r, errors.Join(stuck, err)
}

// remove menghapus file lebih dulu. Bila Drive gagal, catatannya disimpan untuk dicoba lagi.
func (j *Job) remove(ctx context.Context, rec store.Recording) error {
	if rec.GDriveFileID != "" {
		if err := j.Drive.Delete(ctx, rec.GDriveFileID); err != nil {
			return err
		}
	}
	return j.Store.DeleteRecording(ctx, rec.ID)
}

func (j *Job) freeSpace(ctx context.Context) (deleted int, err error) {
	limit, usage, err := j.Drive.Quota(ctx)
	if err != nil || limit <= 0 { // nol berarti tanpa batas
		return 0, err
	}
	if usage < limit/100*warnPercent {
		return 0, nil
	}
	slog.Warn("Drive hampir penuh", "terpakai_persen", usage*100/limit)
	// Pemakaian dihitung sendiri: angka dari Drive bisa terlambat turun sesudah file dihapus.
	target := limit / 100 * fullPercent
	var stuck error
	for usage >= target {
		list, err := j.Store.OldestRecordings(ctx, j.Now().Add(-keepAlways), batch)
		if err != nil {
			return deleted, err
		}
		if len(list) == 0 {
			return deleted, errors.New("Drive tetap penuh: tidak ada rekaman lama yang boleh dibuang")
		}
		before := deleted
		for _, rec := range list {
			if usage < target {
				break
			}
			if err := j.remove(ctx, rec); err != nil {
				stuck = err // lewati, coba yang berikutnya
				continue
			}
			usage -= rec.FileSize
			deleted++
		}
		if deleted == before { // tidak ada kemajuan: coba lagi jam depan
			break
		}
	}
	return deleted, stuck
}
