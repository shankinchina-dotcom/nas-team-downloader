package db

import "time"

const (
	RoleAdmin  = "admin"
	RoleMember = "member"

	TaskQueued   = "queued"
	TaskRunning  = "running"
	TaskDone     = "done"
	TaskError    = "error"
	TaskCanceled = "canceled"
)

type User struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	Role         string     `json:"role"`
	PasswordHash string     `json:"-"`
	CreatedAt    time.Time  `json:"createdAt"`
	DisabledAt   *time.Time `json:"disabledAt,omitempty"`
}

type Invite struct {
	ID        int64      `json:"id"`
	Code      string     `json:"code"`
	CreatedBy int64      `json:"createdBy"`
	UsedBy    *int64     `json:"usedBy,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	UsedAt    *time.Time `json:"usedAt,omitempty"`
}

type Resource struct {
	ID          int64             `json:"id"`
	OwnerID     int64             `json:"ownerId"`
	BatchID     int64             `json:"batchId"`
	Platform    string            `json:"platform"`
	Type        string            `json:"type"`
	URL         string            `json:"url"`
	Title       string            `json:"title"`
	Suffix      string            `json:"suffix"`
	ContentType string            `json:"contentType"`
	SizeBytes   int64             `json:"sizeBytes"`
	Headers     map[string]string `json:"headers,omitempty"`
	CreatedAt   time.Time         `json:"createdAt"`
}

type ParseBatch struct {
	ID        int64     `json:"id"`
	OwnerID   int64     `json:"ownerId"`
	RawInput  string    `json:"rawInput"`
	CreatedAt time.Time `json:"createdAt"`
}

type DownloadTask struct {
	ID          int64      `json:"id"`
	OwnerID     int64      `json:"ownerId"`
	ResourceID  int64      `json:"resourceId"`
	Platform    string     `json:"platform"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
	Progress    int        `json:"progress"`
	Error       string     `json:"error,omitempty"`
	FileAssetID *int64     `json:"fileAssetId,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	FinishedAt  *time.Time `json:"finishedAt,omitempty"`
}

type FileAsset struct {
	ID          int64     `json:"id"`
	OwnerID     int64     `json:"ownerId"`
	TaskID      int64     `json:"taskId"`
	ResourceID  int64     `json:"resourceId"`
	FileName    string    `json:"fileName"`
	FilePath    string    `json:"-"`
	SizeBytes   int64     `json:"sizeBytes"`
	ContentType string    `json:"contentType"`
	ExpiresAt   time.Time `json:"expiresAt"`
	CreatedAt   time.Time `json:"createdAt"`
}

type RuleRecord struct {
	ID        int64     `json:"id"`
	Version   string    `json:"version"`
	Content   string    `json:"content"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
}
