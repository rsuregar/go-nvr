package store

import (
	"context"
	"time"
)

const (
	StatusUploading = "uploading"
	StatusReady     = "ready"
)

type Recording struct {
	ID                        int64
	SegmentUID                string
	CameraID                  int64
	StartedAt                 time.Time
	DurationMS, FileSize      int64
	MD5, GDriveFileID, Status string
	TimeUncertain             bool
}

const recordingCols = `SELECT id, segment_uid, camera_id, started_at, duration_ms, file_size, md5,
	COALESCE(gdrive_file_id, ''), status, time_uncertain FROM recordings `

func scanRecording(r scanner) (v Recording, err error) {
	err = r.Scan(&v.ID, &v.SegmentUID, &v.CameraID, &v.StartedAt, &v.DurationMS, &v.FileSize, &v.MD5,
		&v.GDriveFileID, &v.Status, &v.TimeUncertain)
	return v, notFound(err)
}

// InsertRecording mencatat segmen baru. Bila SegmentUID sudah ada, baris lama dikembalikan tanpa diubah.
func (s *Store) InsertRecording(ctx context.Context, r Recording) (Recording, error) {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO recordings (segment_uid, camera_id, started_at, duration_ms, file_size, md5, time_uncertain)
		 VALUES (?, ?, ?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE id = id`,
		r.SegmentUID, r.CameraID, r.StartedAt.UTC(), r.DurationMS, r.FileSize, r.MD5, r.TimeUncertain)
	if err != nil {
		return Recording{}, err
	}
	return scanRecording(s.db.QueryRowContext(ctx, recordingCols+`WHERE segment_uid = ?`, r.SegmentUID))
}

// SetRecordingFile menyimpan ID file Drive; "" mengosongkannya.
func (s *Store) SetRecordingFile(ctx context.Context, id int64, gdriveID string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE recordings SET gdrive_file_id = ? WHERE id = ?`, nullable(gdriveID), id)
	return err
}

// UpdateRecordingFacts mengganti isi dan waktu rekaman selama belum lengkap.
func (s *Store) UpdateRecordingFacts(ctx context.Context, r Recording) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE recordings SET file_size = ?, md5 = ?, duration_ms = ?, started_at = ?, time_uncertain = ?
		 WHERE id = ? AND status <> 'ready'`,
		r.FileSize, r.MD5, r.DurationMS, r.StartedAt.UTC(), r.TimeUncertain, r.ID)
	return err
}

func (s *Store) MarkReady(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE recordings SET status = 'ready', uploaded_at = UTC_TIMESTAMP(3) WHERE id = ? AND status <> 'ready'`, id)
	return err
}

func (s *Store) RecordingByID(ctx context.Context, id int64) (Recording, error) {
	return scanRecording(s.db.QueryRowContext(ctx, recordingCols+`WHERE id = ?`, id))
}

// maxSegment membatasi pencarian mundur, supaya indeks (camera_id, started_at) tetap terpakai.
const maxSegment = time.Hour

// ReadyRecordings mengembalikan rekaman yang beririsan dengan [from, to), urut waktu.
func (s *Store) ReadyRecordings(ctx context.Context, cameraID int64, from, to time.Time) ([]Recording, error) {
	rows, err := s.db.QueryContext(ctx, recordingCols+
		`WHERE camera_id = ? AND status = 'ready' AND started_at >= ? AND started_at < ?
		   AND started_at + INTERVAL duration_ms * 1000 MICROSECOND > ?
		 ORDER BY started_at, id`,
		cameraID, from.UTC().Add(-maxSegment), to.UTC(), from.UTC())
	return collect(rows, err, scanRecording)
}
