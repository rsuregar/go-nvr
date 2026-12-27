package store

import (
	"context"

	"github.com/rsuregar/go-nvr/vps-backend/internal/access"
)

// Grants memuat izin seorang user. Super dan ReadOnly berasal dari user dan sesinya.
func (s *Store) Grants(ctx context.Context, userID int64) (access.Grants, error) {
	g := access.Grants{Buildings: map[int64]access.Building{}, Cameras: map[int64]access.Camera{}}
	rows, err := s.db.QueryContext(ctx,
		`SELECT workspace_id, role, can_download FROM workspace_permissions WHERE user_id = ?`, userID)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var role string
		var b access.Building
		if err := rows.Scan(&id, &role, &b.Download); err != nil {
			return g, err
		}
		b.Admin = role == "admin"
		g.Buildings[id] = b
	}
	if err := rows.Err(); err != nil {
		return g, err
	}
	// Izin lewat kelompok sama dengan izin per kamera; yang paling longgar berlaku.
	rows, err = s.db.QueryContext(ctx,
		`SELECT p.camera_id, c.workspace_id, p.can_download FROM (
			SELECT camera_id, can_download FROM camera_permissions WHERE user_id = ?
			UNION ALL
			SELECT m.camera_id, gp.can_download FROM group_permissions gp
			JOIN camera_group_members m ON m.group_id = gp.group_id WHERE gp.user_id = ?
		 ) p JOIN cameras c ON c.id = p.camera_id`, userID, userID)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c access.Camera
		if err := rows.Scan(&id, &c.Workspace, &c.Download); err != nil {
			return g, err
		}
		c.Download = c.Download || g.Cameras[id].Download
		g.Cameras[id] = c
	}
	return g, rows.Err()
}

func (s *Store) SetWorkspacePermission(ctx context.Context, userID, workspaceID int64, role string, download bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO workspace_permissions (user_id, workspace_id, role, can_download) VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE role = VALUES(role), can_download = VALUES(can_download)`,
		userID, workspaceID, role, download)
	return err
}

func (s *Store) SetCameraPermission(ctx context.Context, userID, cameraID int64, download bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO camera_permissions (user_id, camera_id, can_download) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE can_download = VALUES(can_download)`,
		userID, cameraID, download)
	return err
}

func (s *Store) SetGroupPermission(ctx context.Context, userID, groupID int64, download bool) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO group_permissions (user_id, group_id, can_download) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE can_download = VALUES(can_download)`,
		userID, groupID, download)
	return err
}

// DeleteWorkspacePermission mengembalikan ErrNotFound bila izinnya memang tidak ada.
func (s *Store) DeleteWorkspacePermission(ctx context.Context, userID, workspaceID int64) error {
	return s.deleteOne(ctx, `DELETE FROM workspace_permissions WHERE user_id = ? AND workspace_id = ?`, userID, workspaceID)
}

func (s *Store) DeleteCameraPermission(ctx context.Context, userID, cameraID int64) error {
	return s.deleteOne(ctx, `DELETE FROM camera_permissions WHERE user_id = ? AND camera_id = ?`, userID, cameraID)
}

func (s *Store) DeleteGroupPermission(ctx context.Context, userID, groupID int64) error {
	return s.deleteOne(ctx, `DELETE FROM group_permissions WHERE user_id = ? AND group_id = ?`, userID, groupID)
}

// Permission adalah satu baris izin beserta pemiliknya. CameraID nol berarti izin seluruh gedung.
// Izin kelompok hanya berisi GroupID; WorkspaceID dan CameraID-nya nol.
type Permission struct {
	UserID      int64  `json:"user_id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	WorkspaceID int64  `json:"workspace_id"`
	CameraID    int64  `json:"camera_id,omitempty"`
	GroupID     int64  `json:"group_id,omitempty"`
	Role        string `json:"role"`
	CanDownload bool   `json:"can_download"`
}

func (s *Store) Permissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT u.id, u.name, u.email, p.workspace_id, p.camera_id, p.group_id, p.role, p.can_download FROM (
			SELECT user_id, workspace_id, 0 AS camera_id, 0 AS group_id, CAST(role AS CHAR) AS role, can_download
			FROM workspace_permissions
			UNION ALL
			SELECT cp.user_id, c.workspace_id, cp.camera_id, 0, 'viewer', cp.can_download
			FROM camera_permissions cp JOIN cameras c ON c.id = cp.camera_id
			UNION ALL
			SELECT user_id, 0, 0, group_id, 'viewer', can_download FROM group_permissions
		 ) p JOIN users u ON u.id = p.user_id ORDER BY u.email, p.workspace_id, p.camera_id, p.group_id`)
	return collect(rows, err, func(r scanner) (v Permission, err error) {
		return v, r.Scan(&v.UserID, &v.Name, &v.Email, &v.WorkspaceID, &v.CameraID, &v.GroupID, &v.Role, &v.CanDownload)
	})
}
