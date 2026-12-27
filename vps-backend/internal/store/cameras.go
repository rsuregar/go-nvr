package store

import (
	"context"
	"database/sql"
)

type Workspace struct {
	ID                   int64
	Slug, Name, Timezone string
}

type Camera struct {
	ID, WorkspaceID                 int64
	Code, Name, RTSPURL, RTSPSubURL string
	IsActive                        bool
	CameraStatus                    // diisi heartbeat
}

func (s *Store) CreateWorkspace(ctx context.Context, w Workspace, edgeKeyHash [32]byte) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO workspaces (slug, name, timezone, edge_key_hash) VALUES (?, ?, ?, ?)`,
		w.Slug, w.Name, w.Timezone, edgeKeyHash[:])
	if err != nil {
		return 0, duplicate(err)
	}
	return res.LastInsertId()
}

const workspaceCols = `SELECT id, slug, name, timezone FROM workspaces `

func scanWorkspace(r scanner) (w Workspace, err error) {
	err = r.Scan(&w.ID, &w.Slug, &w.Name, &w.Timezone)
	return w, notFound(err)
}

func (s *Store) WorkspaceByEdgeKey(ctx context.Context, hash [32]byte) (Workspace, error) {
	return scanWorkspace(s.db.QueryRowContext(ctx, workspaceCols+`WHERE edge_key_hash = ?`, hash[:]))
}

func (s *Store) WorkspaceByID(ctx context.Context, id int64) (Workspace, error) {
	return scanWorkspace(s.db.QueryRowContext(ctx, workspaceCols+`WHERE id = ?`, id))
}

func (s *Store) Workspaces(ctx context.Context) ([]Workspace, error) {
	rows, err := s.db.QueryContext(ctx, workspaceCols+`ORDER BY name, id`)
	return collect(rows, err, scanWorkspace)
}

func (s *Store) CreateCamera(ctx context.Context, c Camera) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO cameras (workspace_id, camera_code, name, rtsp_url, rtsp_sub_url, is_active) VALUES (?, ?, ?, ?, ?, ?)`,
		c.WorkspaceID, c.Code, c.Name, c.RTSPURL, nullable(c.RTSPSubURL), c.IsActive)
	if err != nil {
		return 0, duplicate(err)
	}
	return res.LastInsertId()
}

const cameraCols = `SELECT id, workspace_id, camera_code, name, rtsp_url, COALESCE(rtsp_sub_url, ''), is_active,
	COALESCE(main_codec, ''), COALESCE(sub_codec, ''), COALESCE(last_error, ''), last_recording_at FROM cameras `

func scanCamera(r scanner) (c Camera, err error) {
	var recorded sql.NullTime
	err = r.Scan(&c.ID, &c.WorkspaceID, &c.Code, &c.Name, &c.RTSPURL, &c.RTSPSubURL, &c.IsActive,
		&c.MainCodec, &c.SubCodec, &c.LastError, &recorded)
	c.LastRecordingAt = recorded.Time
	return c, notFound(err)
}

func (s *Store) CameraByID(ctx context.Context, id int64) (Camera, error) {
	return scanCamera(s.db.QueryRowContext(ctx, cameraCols+`WHERE id = ?`, id))
}

func (s *Store) CamerasByWorkspace(ctx context.Context, workspaceID int64) ([]Camera, error) {
	rows, err := s.db.QueryContext(ctx, cameraCols+`WHERE workspace_id = ? ORDER BY name, id`, workspaceID)
	return collect(rows, err, scanCamera)
}

func nullable(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// UpdateWorkspace menyimpan nama dan zona waktu; slug tidak pernah berubah.
func (s *Store) UpdateWorkspace(ctx context.Context, w Workspace) error {
	_, err := s.db.ExecContext(ctx, `UPDATE workspaces SET name = ?, timezone = ? WHERE id = ?`, w.Name, w.Timezone, w.ID)
	return err
}

func (s *Store) SetEdgeKey(ctx context.Context, id int64, hash [32]byte) error {
	_, err := s.db.ExecContext(ctx, `UPDATE workspaces SET edge_key_hash = ? WHERE id = ?`, hash[:], id)
	return err
}

// DeleteWorkspace menolak gedung yang masih punya kamera (ErrInUse).
func (s *Store) DeleteWorkspace(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM node_status WHERE workspace_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, id); err != nil {
		return inUse(err)
	}
	return tx.Commit()
}

// UpdateCamera menyimpan yang bisa diubah; kode dan gedung tetap.
func (s *Store) UpdateCamera(ctx context.Context, c Camera) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE cameras SET name = ?, rtsp_url = ?, rtsp_sub_url = ?, is_active = ? WHERE id = ?`,
		c.Name, c.RTSPURL, nullable(c.RTSPSubURL), c.IsActive, c.ID)
	return err
}

// DeleteCamera menolak kamera yang masih punya rekaman (ErrInUse).
func (s *Store) DeleteCamera(ctx context.Context, id int64) error {
	return inUse(s.deleteOne(ctx, `DELETE FROM cameras WHERE id = ?`, id))
}
