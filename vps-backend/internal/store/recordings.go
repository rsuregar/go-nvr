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

// LatestReadyRecording mengembalikan rekaman siap paling baru dari satu kamera.
func (s *Store) LatestReadyRecording(ctx context.Context, cameraID int64) (Recording, error) {
	return scanRecording(s.db.QueryRowContext(ctx, recordingCols+
		`WHERE camera_id = ? AND status = 'ready' ORDER BY started_at DESC, id DESC LIMIT 1`, cameraID))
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

// RecordingDays mengembalikan tanggal (menurut zona itu) yang punya rekaman siap, urut.
func (s *Store) RecordingDays(ctx context.Context, cameraID int64, zone *time.Location) ([]string, error) {
	// Dikelompokkan per seperempat jam, langkah terkecil selisih zona waktu: retensi panjang tidak memuat jutaan baris.
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT TIMESTAMPDIFF(MINUTE, '2000-01-01', started_at) DIV 15 AS q FROM recordings
		 WHERE camera_id = ? AND status = 'ready' ORDER BY q`, cameraID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	epoch := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	days := []string{}
	for rows.Next() {
		var q int64
		if err := rows.Scan(&q); err != nil {
			return nil, err
		}
		day := epoch.Add(time.Duration(q) * 15 * time.Minute).In(zone).Format("2006-01-02")
		if len(days) == 0 || days[len(days)-1] != day {
			days = append(days, day)
		}
	}
	return days, rows.Err()
}

// effectiveTime adalah waktu yang menentukan umur rekaman. Jam STB yang belum tersinkron tidak
// dipercaya, supaya rekaman baru tidak langsung dianggap lama.
const effectiveTime = `IF(time_uncertain, COALESCE(uploaded_at, created_at), started_at)`

// ExpiredRecordings mengembalikan rekaman yang lebih tua dari before. Unggahan yang belum selesai
// dihitung sejak dicatat, karena STB mungkin masih mengirim rekaman lama.
func (s *Store) ExpiredRecordings(ctx context.Context, before time.Time, limit int) ([]Recording, error) {
	rows, err := s.db.QueryContext(ctx, recordingCols+
		`WHERE (status = 'ready' AND `+effectiveTime+` < ?) OR (status <> 'ready' AND created_at < ? AND started_at < ?)
		 ORDER BY started_at, id LIMIT ?`, before.UTC(), before.UTC(), before.UTC(), limit)
	return collect(rows, err, scanRecording)
}

// OldestRecordings mengembalikan rekaman siap yang lebih tua dari before, tertua lebih dulu.
func (s *Store) OldestRecordings(ctx context.Context, before time.Time, limit int) ([]Recording, error) {
	rows, err := s.db.QueryContext(ctx, recordingCols+
		`WHERE status = 'ready' AND `+effectiveTime+` < ? ORDER BY `+effectiveTime+`, id LIMIT ?`, before.UTC(), limit)
	return collect(rows, err, scanRecording)
}

func (s *Store) DeleteRecording(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM recordings WHERE id = ?`, id)
	return err
}
