package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	database, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	database.SetMaxOpenConns(1)
	return &Store{db: database}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Migrate(ctx context.Context) error {
	statements := []string{
		`PRAGMA journal_mode=WAL`,
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			role TEXT NOT NULL,
			password_hash TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			disabled_at DATETIME
		)`,
		`CREATE TABLE IF NOT EXISTS invites (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			code TEXT NOT NULL UNIQUE,
			created_by INTEGER NOT NULL,
			used_by INTEGER,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			used_at DATETIME,
			FOREIGN KEY(created_by) REFERENCES users(id),
			FOREIGN KEY(used_by) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS parse_batches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			owner_id INTEGER NOT NULL,
			raw_input TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY(owner_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS resources (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			owner_id INTEGER NOT NULL,
			batch_id INTEGER NOT NULL,
			platform TEXT NOT NULL,
			type TEXT NOT NULL,
			url TEXT NOT NULL,
			title TEXT NOT NULL,
			suffix TEXT NOT NULL,
			content_type TEXT NOT NULL,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			headers_json TEXT NOT NULL DEFAULT '{}',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY(owner_id) REFERENCES users(id),
			FOREIGN KEY(batch_id) REFERENCES parse_batches(id)
		)`,
		`CREATE TABLE IF NOT EXISTS download_tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			owner_id INTEGER NOT NULL,
			resource_id INTEGER NOT NULL,
			status TEXT NOT NULL,
			progress INTEGER NOT NULL DEFAULT 0,
			error TEXT NOT NULL DEFAULT '',
			file_asset_id INTEGER,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			started_at DATETIME,
			finished_at DATETIME,
			cleared_at DATETIME,
			FOREIGN KEY(owner_id) REFERENCES users(id),
			FOREIGN KEY(resource_id) REFERENCES resources(id)
		)`,
		`CREATE TABLE IF NOT EXISTS file_assets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			owner_id INTEGER NOT NULL,
			task_id INTEGER NOT NULL,
			resource_id INTEGER NOT NULL,
			file_name TEXT NOT NULL,
			file_path TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			content_type TEXT NOT NULL,
			expires_at DATETIME NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY(owner_id) REFERENCES users(id),
			FOREIGN KEY(task_id) REFERENCES download_tasks(id),
			FOREIGN KEY(resource_id) REFERENCES resources(id)
		)`,
		`CREATE TABLE IF NOT EXISTS parser_rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			version TEXT NOT NULL,
			content TEXT NOT NULL,
			active INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
	}
	for _, statement := range statements {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if err := s.ensureColumn(ctx, "resources", "headers_json", `ALTER TABLE resources ADD COLUMN headers_json TEXT NOT NULL DEFAULT '{}'`); err != nil {
		return err
	}
	return s.ensureColumn(ctx, "download_tasks", "cleared_at", `ALTER TABLE download_tasks ADD COLUMN cleared_at DATETIME`)
}

func (s *Store) EnsureAdmin(ctx context.Context, password string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO users (username, role, password_hash) VALUES (?, ?, ?)`, "admin", RoleAdmin, hash)
	return err
}

func (s *Store) Authenticate(ctx context.Context, username, password string) (User, error) {
	var user User
	err := s.db.QueryRowContext(ctx, `SELECT id, username, role, password_hash, created_at, disabled_at FROM users WHERE username = ?`, username).
		Scan(&user.ID, &user.Username, &user.Role, &user.PasswordHash, &user.CreatedAt, &user.DisabledAt)
	if err != nil {
		return User{}, errors.New("invalid username or password")
	}
	if user.DisabledAt != nil {
		return User{}, errors.New("user is disabled")
	}
	if !verifyPassword(user.PasswordHash, password) {
		return User{}, errors.New("invalid username or password")
	}
	return user, nil
}

func (s *Store) CreateInvite(ctx context.Context, adminID int64) (Invite, error) {
	code, err := randomCode(18)
	if err != nil {
		return Invite{}, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO invites (code, created_by) VALUES (?, ?)`, code, adminID)
	if err != nil {
		return Invite{}, err
	}
	id, _ := res.LastInsertId()
	return Invite{ID: id, Code: code, CreatedBy: adminID, CreatedAt: time.Now()}, nil
}

func (s *Store) RegisterWithInvite(ctx context.Context, username, password, code string) (User, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return User{}, errors.New("username is required")
	}
	hash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	var inviteID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM invites WHERE code = ? AND used_at IS NULL`, code).Scan(&inviteID)
	if err != nil {
		return User{}, errors.New("invite is invalid or already used")
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO users (username, role, password_hash) VALUES (?, ?, ?)`, username, RoleMember, hash)
	if err != nil {
		return User{}, err
	}
	userID, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE invites SET used_by = ?, used_at = CURRENT_TIMESTAMP WHERE id = ?`, userID, inviteID); err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return User{ID: userID, Username: username, Role: RoleMember, CreatedAt: time.Now()}, nil
}

func (s *Store) CreateBatch(ctx context.Context, ownerID int64, rawInput string, resources []Resource) (ParseBatch, []Resource, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ParseBatch{}, nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO parse_batches (owner_id, raw_input) VALUES (?, ?)`, ownerID, rawInput)
	if err != nil {
		return ParseBatch{}, nil, err
	}
	batchID, _ := res.LastInsertId()
	created := make([]Resource, 0, len(resources))
	for _, item := range resources {
		headers, err := encodeHeaders(item.Headers)
		if err != nil {
			return ParseBatch{}, nil, err
		}
		row, err := tx.ExecContext(ctx, `INSERT INTO resources (owner_id, batch_id, platform, type, url, title, suffix, content_type, size_bytes, headers_json) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ownerID, batchID, item.Platform, item.Type, item.URL, item.Title, item.Suffix, item.ContentType, item.SizeBytes, headers)
		if err != nil {
			return ParseBatch{}, nil, err
		}
		item.ID, _ = row.LastInsertId()
		item.OwnerID = ownerID
		item.BatchID = batchID
		created = append(created, item)
	}
	if err := tx.Commit(); err != nil {
		return ParseBatch{}, nil, err
	}
	return ParseBatch{ID: batchID, OwnerID: ownerID, RawInput: rawInput, CreatedAt: time.Now()}, created, nil
}

func (s *Store) CreateTasks(ctx context.Context, ownerID int64, resourceIDs []int64) ([]DownloadTask, error) {
	tasks := make([]DownloadTask, 0, len(resourceIDs))
	for _, resourceID := range resourceIDs {
		res, err := s.db.ExecContext(ctx, `INSERT INTO download_tasks (owner_id, resource_id, status) VALUES (?, ?, ?)`, ownerID, resourceID, TaskQueued)
		if err != nil {
			return nil, err
		}
		id, _ := res.LastInsertId()
		tasks = append(tasks, DownloadTask{ID: id, OwnerID: ownerID, ResourceID: resourceID, Status: TaskQueued, CreatedAt: time.Now()})
	}
	return tasks, nil
}

func (s *Store) NextQueuedTask(ctx context.Context) (DownloadTask, Resource, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DownloadTask{}, Resource{}, err
	}
	defer tx.Rollback()
	var task DownloadTask
	err = tx.QueryRowContext(ctx, `SELECT id, owner_id, resource_id, status, progress, error, file_asset_id, created_at, started_at, finished_at FROM download_tasks WHERE status = ? AND cleared_at IS NULL ORDER BY id LIMIT 1`, TaskQueued).
		Scan(&task.ID, &task.OwnerID, &task.ResourceID, &task.Status, &task.Progress, &task.Error, &task.FileAssetID, &task.CreatedAt, &task.StartedAt, &task.FinishedAt)
	if err != nil {
		return DownloadTask{}, Resource{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE download_tasks SET status = ?, started_at = CURRENT_TIMESTAMP WHERE id = ?`, TaskRunning, task.ID); err != nil {
		return DownloadTask{}, Resource{}, err
	}
	var resource Resource
	var headersJSON string
	err = tx.QueryRowContext(ctx, `SELECT id, owner_id, batch_id, platform, type, url, title, suffix, content_type, size_bytes, headers_json, created_at FROM resources WHERE id = ?`, task.ResourceID).
		Scan(&resource.ID, &resource.OwnerID, &resource.BatchID, &resource.Platform, &resource.Type, &resource.URL, &resource.Title, &resource.Suffix, &resource.ContentType, &resource.SizeBytes, &headersJSON, &resource.CreatedAt)
	if err != nil {
		return DownloadTask{}, Resource{}, err
	}
	if resource.Headers, err = decodeHeaders(headersJSON); err != nil {
		return DownloadTask{}, Resource{}, err
	}
	if err := tx.Commit(); err != nil {
		return DownloadTask{}, Resource{}, err
	}
	task.Status = TaskRunning
	return task, resource, nil
}

func (s *Store) UpdateTaskProgress(ctx context.Context, taskID int64, progress int) error {
	_, err := s.db.ExecContext(ctx, `UPDATE download_tasks SET progress = ? WHERE id = ?`, progress, taskID)
	return err
}

func (s *Store) CompleteTask(ctx context.Context, taskID int64, asset FileAsset) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	row, err := tx.ExecContext(ctx, `INSERT INTO file_assets (owner_id, task_id, resource_id, file_name, file_path, size_bytes, content_type, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		asset.OwnerID, taskID, asset.ResourceID, asset.FileName, asset.FilePath, asset.SizeBytes, asset.ContentType, asset.ExpiresAt)
	if err != nil {
		return err
	}
	assetID, _ := row.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE download_tasks SET status = ?, progress = 100, file_asset_id = ?, finished_at = CURRENT_TIMESTAMP WHERE id = ?`, TaskDone, assetID, taskID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) FailTask(ctx context.Context, taskID int64, status, message string) error {
	if status == "" {
		status = TaskError
	}
	_, err := s.db.ExecContext(ctx, `UPDATE download_tasks SET status = ?, error = ?, finished_at = CURRENT_TIMESTAMP WHERE id = ?`, status, message, taskID)
	return err
}

func (s *Store) ListTasks(ctx context.Context, user User) ([]DownloadTask, error) {
	query := `SELECT t.id, t.owner_id, t.resource_id, r.platform, r.title, t.status, t.progress, t.error, t.file_asset_id, t.created_at, t.started_at, t.finished_at
		FROM download_tasks t JOIN resources r ON r.id = t.resource_id WHERE t.cleared_at IS NULL`
	args := []any{}
	if user.Role != RoleAdmin {
		query += ` AND t.owner_id = ?`
		args = append(args, user.ID)
	}
	query += ` ORDER BY t.id DESC LIMIT 200`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []DownloadTask{}
	for rows.Next() {
		var task DownloadTask
		if err := rows.Scan(&task.ID, &task.OwnerID, &task.ResourceID, &task.Platform, &task.Title, &task.Status, &task.Progress, &task.Error, &task.FileAssetID, &task.CreatedAt, &task.StartedAt, &task.FinishedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (s *Store) ClearFinishedTasks(ctx context.Context, user User, platform string) (int64, error) {
	query := `UPDATE download_tasks SET cleared_at = CURRENT_TIMESTAMP
		WHERE cleared_at IS NULL AND status IN (?, ?, ?)`
	args := []any{TaskDone, TaskError, TaskCanceled}
	if user.Role != RoleAdmin {
		query += ` AND owner_id = ?`
		args = append(args, user.ID)
	}
	platform = strings.TrimSpace(platform)
	if platform != "" {
		query += ` AND resource_id IN (SELECT id FROM resources WHERE platform = ?)`
		args = append(args, platform)
	}
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) ListFiles(ctx context.Context, user User) ([]FileAsset, error) {
	query := `SELECT id, owner_id, task_id, resource_id, file_name, file_path, size_bytes, content_type, expires_at, created_at FROM file_assets`
	args := []any{}
	if user.Role != RoleAdmin {
		query += ` WHERE owner_id = ?`
		args = append(args, user.ID)
	}
	query += ` ORDER BY id DESC LIMIT 200`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := []FileAsset{}
	for rows.Next() {
		var file FileAsset
		if err := rows.Scan(&file.ID, &file.OwnerID, &file.TaskID, &file.ResourceID, &file.FileName, &file.FilePath, &file.SizeBytes, &file.ContentType, &file.ExpiresAt, &file.CreatedAt); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func (s *Store) GetFile(ctx context.Context, user User, id int64) (FileAsset, error) {
	var file FileAsset
	err := s.db.QueryRowContext(ctx, `SELECT id, owner_id, task_id, resource_id, file_name, file_path, size_bytes, content_type, expires_at, created_at FROM file_assets WHERE id = ?`, id).
		Scan(&file.ID, &file.OwnerID, &file.TaskID, &file.ResourceID, &file.FileName, &file.FilePath, &file.SizeBytes, &file.ContentType, &file.ExpiresAt, &file.CreatedAt)
	if err != nil {
		return FileAsset{}, err
	}
	if user.Role != RoleAdmin && file.OwnerID != user.ID {
		return FileAsset{}, errors.New("file not found")
	}
	return file, nil
}

func (s *Store) DeleteFile(ctx context.Context, user User, id int64) error {
	query := `DELETE FROM file_assets WHERE id = ?`
	args := []any{id}
	if user.Role != RoleAdmin {
		query += ` AND owner_id = ?`
		args = append(args, user.ID)
	}
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	changed, _ := res.RowsAffected()
	if changed == 0 {
		return errors.New("file not found")
	}
	return nil
}

func (s *Store) SaveRule(ctx context.Context, version, content string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE parser_rules SET active = 0`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO parser_rules (version, content, active) VALUES (?, ?, 1)`, version, content); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ActiveRule(ctx context.Context) (RuleRecord, error) {
	var rule RuleRecord
	var active int
	err := s.db.QueryRowContext(ctx, `SELECT id, version, content, active, created_at FROM parser_rules WHERE active = 1 ORDER BY id DESC LIMIT 1`).
		Scan(&rule.ID, &rule.Version, &rule.Content, &active, &rule.CreatedAt)
	if err != nil {
		return RuleRecord{}, err
	}
	rule.Active = active == 1
	return rule, nil
}

func (s *Store) UserStorageBytes(ctx context.Context, ownerID int64) (int64, error) {
	var total sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT SUM(size_bytes) FROM file_assets WHERE owner_id = ?`, ownerID).Scan(&total)
	if err != nil {
		return 0, err
	}
	if !total.Valid {
		return 0, nil
	}
	return total.Int64, nil
}

func (s *Store) CancelTask(ctx context.Context, user User, id int64) error {
	query := `UPDATE download_tasks SET status = ?, finished_at = CURRENT_TIMESTAMP WHERE id = ? AND status IN (?, ?)`
	args := []any{TaskCanceled, id, TaskQueued, TaskRunning}
	if user.Role != RoleAdmin {
		query += ` AND owner_id = ?`
		args = append(args, user.ID)
	}
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	changed, _ := res.RowsAffected()
	if changed == 0 {
		return fmt.Errorf("task not found or cannot be canceled")
	}
	return nil
}

func (s *Store) ensureColumn(ctx context.Context, table, column, alter string) error {
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notNull int
		var defaultValue any
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		if name == column {
			return rows.Err()
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, alter)
	return err
}

func encodeHeaders(headers map[string]string) (string, error) {
	if len(headers) == 0 {
		return "{}", nil
	}
	data, err := json.Marshal(headers)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func decodeHeaders(value string) (map[string]string, error) {
	if value == "" {
		return nil, nil
	}
	headers := map[string]string{}
	if err := json.Unmarshal([]byte(value), &headers); err != nil {
		return nil, err
	}
	if len(headers) == 0 {
		return nil, nil
	}
	return headers, nil
}
