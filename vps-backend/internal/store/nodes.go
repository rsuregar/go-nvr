package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// NodeData adalah keadaan STB dari heartbeat terakhir.
type NodeData struct {
	LocalIPs    []string `json:"local_ips"`
	WireGuardIP string   `json:"wireguard_ip"`
	DiskFree    uint64   `json:"disk_free"`
	DiskTotal   uint64   `json:"disk_total"`
	Queue       int      `json:"queue"`
	Dropped     int      `json:"dropped"`
	Bad         int      `json:"bad"`
}

type Node struct {
	LastSeenAt time.Time
	Data       NodeData
}

type CameraStatus struct {
	MainCodec, SubCodec, LastError string
	LastRecordingAt                time.Time // nol berarti belum pernah
}

func (s *Store) SaveNode(ctx context.Context, workspaceID int64, at time.Time, data NodeData) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO node_status (workspace_id, last_seen_at, data) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE last_seen_at = VALUES(last_seen_at), data = VALUES(data)`,
		workspaceID, at.UTC(), b)
	return err
}

func (s *Store) Node(ctx context.Context, workspaceID int64) (n Node, err error) {
	var data []byte
	err = s.db.QueryRowContext(ctx, `SELECT last_seen_at, data FROM node_status WHERE workspace_id = ?`, workspaceID).
		Scan(&n.LastSeenAt, &data)
	if err != nil {
		return n, notFound(err)
	}
	return n, json.Unmarshal(data, &n.Data)
}

// SaveCameraStatus hanya mengubah kamera milik gedung pengirim. Codec kosong berarti belum diketahui,
// jadi nilai lama dipertahankan; recordedAt nol berarti sedang tidak merekam.
func (s *Store) SaveCameraStatus(ctx context.Context, workspaceID, cameraID int64, st CameraStatus) error {
	recorded := sql.NullTime{Time: st.LastRecordingAt.UTC(), Valid: !st.LastRecordingAt.IsZero()}
	_, err := s.db.ExecContext(ctx,
		`UPDATE cameras SET main_codec = COALESCE(?, main_codec), sub_codec = COALESCE(?, sub_codec),
		 last_recording_at = COALESCE(?, last_recording_at), last_error = ? WHERE id = ? AND workspace_id = ?`,
		nullable(st.MainCodec), nullable(st.SubCodec), recorded, nullable(st.LastError), cameraID, workspaceID)
	return err
}

func (s *Store) CameraStatus(ctx context.Context, cameraID int64) (st CameraStatus, err error) {
	var recorded sql.NullTime
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(main_codec, ''), COALESCE(sub_codec, ''), COALESCE(last_error, ''), last_recording_at
		 FROM cameras WHERE id = ?`, cameraID).Scan(&st.MainCodec, &st.SubCodec, &st.LastError, &recorded)
	st.LastRecordingAt = recorded.Time
	return st, notFound(err)
}
