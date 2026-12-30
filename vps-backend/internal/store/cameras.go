package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type Workspace struct {
	ID                   int64
	Slug, Name, Timezone string
	WireGuardIP          string // kosong berarti belum boleh menyiarkan live
	EdgeKeyHash          [32]byte
}

type Camera struct {
	ID, WorkspaceID                 int64
	Code, Name, RTSPURL, RTSPSubURL string
	IsActive                        bool
	CameraStatus                    // diisi heartbeat
}

func (s *Store) CreateWorkspace(ctx context.Context, w Workspace, edgeKeyHash [32]byte) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO workspaces (slug, name, timezone, edge_key_hash, wireguard_ip) VALUES (?, ?, ?, ?, ?)`,
		w.Slug, w.Name, w.Timezone, edgeKeyHash[:], nullable(w.WireGuardIP))
	if err != nil {
		return 0, duplicateWorkspace(err)
	}
	return res.LastInsertId()
}

// duplicateWorkspace membedakan IP yang dipakai gedung lain dari slug ganda.
func duplicateWorkspace(err error) error {
	if errors.Is(duplicate(err), ErrDuplicate) && strings.Contains(err.Error(), "uk_wireguard_ip") {
		return ErrIPTaken
	}
	return duplicate(err)
}

const workspaceCols = `SELECT id, slug, name, timezone, COALESCE(wireguard_ip, ''), edge_key_hash FROM workspaces `

func scanWorkspace(r scanner) (w Workspace, err error) {
	var keyHash []byte
	err = r.Scan(&w.ID, &w.Slug, &w.Name, &w.Timezone, &w.WireGuardIP, &keyHash)
	if len(keyHash) == len(w.EdgeKeyHash) {
		copy(w.EdgeKeyHash[:], keyHash)
	}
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

// CameraByPath mencari kamera lewat alamat live-nya, "slug/kode".
func (s *Store) CameraByPath(ctx context.Context, slug, code string) (Camera, error) {
	return scanCamera(s.db.QueryRowContext(ctx,
		cameraCols+`WHERE workspace_id = (SELECT id FROM workspaces WHERE slug = ?) AND camera_code = ?`, slug, code))
}

func (s *Store) CamerasByWorkspace(ctx context.Context, workspaceID int64) ([]Camera, error) {
	rows, err := s.db.QueryContext(ctx, cameraCols+`WHERE workspace_id = ? ORDER BY name, id`, workspaceID)
	return collect(rows, err, scanCamera)
}

func nullable(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// UpdateWorkspace menyimpan yang bisa diubah; slug tidak pernah berubah.
func (s *Store) UpdateWorkspace(ctx context.Context, w Workspace) error {
	_, err := s.db.ExecContext(ctx, `UPDATE workspaces SET name = ?, timezone = ?, wireguard_ip = ? WHERE id = ?`,
		w.Name, w.Timezone, nullable(w.WireGuardIP), w.ID)
	return duplicateWorkspace(err)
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

// CameraWorkspaces mengembalikan peta id kamera ke id gedung untuk daftar yang diminta.
func (s *Store) CameraWorkspaces(ctx context.Context, ids []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(ids) == 0 {
		return out, nil
	}
	query, args := inIDs(`SELECT id, workspace_id FROM cameras WHERE id IN (`, `)`, ids)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var camID, wsID int64
		if err := rows.Scan(&camID, &wsID); err != nil {
			return nil, err
		}
		out[camID] = wsID
	}
	return out, rows.Err()
}

// SetCamerasActive mengubah is_active untuk daftar kamera dan mengembalikan jumlah yang berubah.
func (s *Store) SetCamerasActive(ctx context.Context, ids []int64, active bool) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	query, idArgs := inIDs(`UPDATE cameras SET is_active = ? WHERE is_active <> ? AND id IN (`, `)`, ids)
	args := append([]any{active, active}, idArgs...)
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetWorkspaceCamerasActive mengubah is_active semua kamera di satu gedung.
func (s *Store) SetWorkspaceCamerasActive(ctx context.Context, workspaceID int64, active bool) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE cameras SET is_active = ? WHERE workspace_id = ? AND is_active <> ?`,
		active, workspaceID, active)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetAllCamerasActive mengubah is_active semua kamera di seluruh gedung.
func (s *Store) SetAllCamerasActive(ctx context.Context, active bool) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE cameras SET is_active = ? WHERE is_active <> ?`, active, active)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func inIDs(prefix, suffix string, ids []int64) (string, []any) {
	args := make([]any, len(ids))
	placeholders := make([]byte, 0, len(ids)*2)
	for i, id := range ids {
		if i > 0 {
			placeholders = append(placeholders, ',')
		}
		placeholders = append(placeholders, '?')
		args[i] = id
	}
	return prefix + string(placeholders) + suffix, args
}
