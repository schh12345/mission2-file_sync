package filesync

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/schh12345/mission2-file_sync/internal/auth"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) ListServers(ctx context.Context) ([]ServerNode, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, name, mode, url, host, ssh_port, ssh_user, base_path, archive_path, region, status, last_sync_at
		FROM servers ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []ServerNode
	for rows.Next() {
		var s ServerNode
		if err := rows.Scan(&s.ID, &s.Name, &s.Mode, &s.URL, &s.Host, &s.SSHPort, &s.SSHUser, &s.BasePath, &s.ArchivePath, &s.Region, &s.Status, &s.LastSyncAt); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *Repo) CreateFolder(ctx context.Context, name, path, owner, dept string, userIDs []int) (*Folder, error) {
	var f Folder
	err := r.pool.QueryRow(ctx, `
		INSERT INTO folders (name, path, owner_name, department)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (path) DO UPDATE SET department=EXCLUDED.department
		RETURNING id, name, path, owner_name, department, created_at
	`, name, path, owner, dept).Scan(&f.ID, &f.Name, &f.Path, &f.OwnerName, &f.Department, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	if len(userIDs) > 0 {
		if err := r.SetFolderUsers(ctx, f.ID, userIDs); err != nil {
			return nil, err
		}
	}
	f.AssignedUsers, _ = r.listFolderUsernames(ctx, f.ID)
	return &f, nil
}

func (r *Repo) UpdateFolderAssignment(ctx context.Context, folderID int, dept string, userIDs []int) error {
	if _, err := r.pool.Exec(ctx, `UPDATE folders SET department=$2 WHERE id=$1`, folderID, dept); err != nil {
		return err
	}
	return r.SetFolderUsers(ctx, folderID, userIDs)
}

func (r *Repo) SetFolderUsers(ctx context.Context, folderID int, userIDs []int) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM user_folders WHERE folder_id=$1`, folderID); err != nil {
		return err
	}
	for _, uid := range userIDs {
		if _, err := r.pool.Exec(ctx, `
			INSERT INTO user_folders (user_id, folder_id) VALUES ($1, $2) ON CONFLICT DO NOTHING
		`, uid, folderID); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) listFolderUsernames(ctx context.Context, folderID int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.username FROM user_folders uf
		JOIN users u ON u.id = uf.user_id
		WHERE uf.folder_id=$1 ORDER BY u.username
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (r *Repo) GetFolder(ctx context.Context, id int) (*Folder, error) {
	var f Folder
	err := r.pool.QueryRow(ctx, `
		SELECT id, name, path, owner_name, department, created_at FROM folders WHERE id=$1
	`, id).Scan(&f.ID, &f.Name, &f.Path, &f.OwnerName, &f.Department, &f.CreatedAt)
	if err != nil {
		return nil, err
	}
	f.AssignedUsers, _ = r.listFolderUsernames(ctx, f.ID)
	return &f, nil
}

func (r *Repo) ListFoldersForUser(ctx context.Context, u *auth.Claims) ([]Folder, error) {
	query := `
		SELECT f.id, f.name, f.path, f.owner_name, f.department,
		       COALESCE(ARRAY_AGG(usr.username ORDER BY usr.username) FILTER (WHERE usr.username IS NOT NULL), '{}'),
		       f.created_at
		FROM folders f
		LEFT JOIN user_folders uf ON uf.folder_id = f.id
		LEFT JOIN users usr ON usr.id = uf.user_id
	`
	var args []any
	if u.Role != "admin" {
		query += `
		WHERE (f.department <> '' AND f.department = $1)
		   OR EXISTS (SELECT 1 FROM user_folders ufx WHERE ufx.folder_id = f.id AND ufx.user_id = $2)
		`
		args = append(args, u.Department, u.UserID)
	}
	query += ` GROUP BY f.id ORDER BY f.path`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Folder
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name, &f.Path, &f.OwnerName, &f.Department, &f.AssignedUsers, &f.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

func (r *Repo) CanAccessFolder(ctx context.Context, u *auth.Claims, f *Folder) bool {
	if u.Role == "admin" {
		return true
	}
	if f.Department != "" && f.Department == u.Department {
		return true
	}
	var linked bool
	_ = r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_folders WHERE user_id=$1 AND folder_id=$2)`, u.UserID, f.ID).Scan(&linked)
	return linked
}

func (r *Repo) SaveFile(ctx context.Context, folderID int, name, relPath string, size int64, uploader string) (*FileItem, error) {
	var f FileItem
	err := r.pool.QueryRow(ctx, `
		INSERT INTO files (folder_id, name, relative_path, size_bytes, version, is_deleted, uploaded_by)
		VALUES ($1, $2, $3, $4, 1, FALSE, $5)
		ON CONFLICT (relative_path) DO UPDATE SET
			size_bytes=EXCLUDED.size_bytes,
			version=files.version + 1,
			is_deleted=FALSE,
			uploaded_by=EXCLUDED.uploaded_by,
			updated_at=NOW()
		RETURNING id, folder_id, name, relative_path, size_bytes, version, is_deleted, uploaded_by, updated_at
	`, folderID, name, relPath, size, uploader).Scan(&f.ID, &f.FolderID, &f.Name, &f.RelativePath, &f.SizeBytes, &f.Version, &f.IsDeleted, &f.UploadedBy, &f.UpdatedAt)
	return &f, err
}

func (r *Repo) ListFiles(ctx context.Context, folderID int) ([]FileItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, folder_id, name, relative_path, size_bytes, version, is_deleted, uploaded_by, updated_at
		FROM files WHERE folder_id=$1 AND is_deleted=FALSE ORDER BY name
	`, folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []FileItem
	for rows.Next() {
		var f FileItem
		if err := rows.Scan(&f.ID, &f.FolderID, &f.Name, &f.RelativePath, &f.SizeBytes, &f.Version, &f.IsDeleted, &f.UploadedBy, &f.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, f)
	}
	return list, rows.Err()
}

func (r *Repo) GetFile(ctx context.Context, id int) (*FileItem, error) {
	var f FileItem
	err := r.pool.QueryRow(ctx, `
		SELECT id, folder_id, name, relative_path, size_bytes, version, is_deleted, uploaded_by, updated_at
		FROM files WHERE id=$1
	`, id).Scan(&f.ID, &f.FolderID, &f.Name, &f.RelativePath, &f.SizeBytes, &f.Version, &f.IsDeleted, &f.UploadedBy, &f.UpdatedAt)
	return &f, err
}

func (r *Repo) MarkFileDeleted(ctx context.Context, id int) error {
	_, err := r.pool.Exec(ctx, `UPDATE files SET is_deleted=TRUE, updated_at=NOW() WHERE id=$1`, id)
	return err
}

func (r *Repo) UpdateServerStatus(ctx context.Context, target, status string) {
	_, _ = r.pool.Exec(ctx, `UPDATE servers SET last_sync_at=NOW(), status=$2 WHERE name=$1`,
		target, map[string]string{"success": "online", "failed": "offline"}[status])
}
