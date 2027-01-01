package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type BackupScope string

const (
	BackupScopeTenant       BackupScope = "tenant"
	BackupScopeControlPlane BackupScope = "control_plane"
)

type BackupTrigger string

const (
	BackupTriggerManual     BackupTrigger = "manual"
	BackupTriggerScheduled  BackupTrigger = "scheduled"
	BackupTriggerPreRestore BackupTrigger = "pre_restore"
)

type BackupStatus string

const (
	BackupStatusRunning BackupStatus = "running"
	BackupStatusSuccess BackupStatus = "success"
	BackupStatusFailed  BackupStatus = "failed"
	BackupStatusPruned  BackupStatus = "pruned"
)

// BackupJob tracks a single PostgreSQL backup execution and its archive in R2.
// Stored in the control-plane database so both tenant DBs and the control-plane
// DB share one durable audit history.
type BackupJob struct {
	types.BaseEntity
	CompanyID         *uuid.UUID    `gorm:"type:uuid;index" json:"companyId,omitempty"`
	Scope             BackupScope   `gorm:"type:varchar(30);not null;index" json:"scope"`
	DatabaseName      string        `gorm:"type:varchar(100);not null" json:"databaseName"`
	TriggerType       BackupTrigger `gorm:"type:varchar(20);not null;index" json:"triggerType"`
	Status            BackupStatus  `gorm:"type:varchar(20);not null;index" json:"status"`
	StorageProvider   string        `gorm:"type:varchar(20);not null" json:"storageProvider"`
	BucketName        string        `gorm:"type:varchar(150)" json:"bucketName"`
	ObjectKey         string        `gorm:"type:varchar(500)" json:"objectKey"`
	FileName          string        `gorm:"type:varchar(255)" json:"fileName"`
	SizeBytes         int64         `gorm:"default:0" json:"sizeBytes"`
	SHA256            string        `gorm:"type:varchar(64)" json:"sha256,omitempty"`
	DurationMs        int64         `gorm:"default:0" json:"durationMs"`
	ErrorMessage      string        `gorm:"type:text" json:"errorMessage,omitempty"`
	TriggeredByUserID *uuid.UUID    `gorm:"type:uuid" json:"triggeredByUserId,omitempty"`
	TriggeredByName   string        `gorm:"type:varchar(150)" json:"triggeredByName,omitempty"`
	StartedAt         time.Time     `gorm:"not null;index" json:"startedAt"`
	CompletedAt       *time.Time    `json:"completedAt,omitempty"`
}

func (BackupJob) TableName() string {
	return "backup_jobs"
}

// BackupSetting stores automated backup schedule and retention policy per company.
type BackupSetting struct {
	types.BaseEntity
	CompanyID           uuid.UUID `gorm:"type:uuid;uniqueIndex;not null" json:"companyId"`
	Enabled             bool      `gorm:"not null;default:true" json:"enabled"`
	ScheduleTime        string    `gorm:"type:varchar(5);not null;default:'02:00'" json:"scheduleTime"`
	Timezone            string    `gorm:"type:varchar(64);not null;default:'Asia/Jakarta'" json:"timezone"`
	RetentionDays       int       `gorm:"not null;default:90" json:"retentionDays"`
	IncludeControlPlane bool      `gorm:"not null;default:true" json:"includeControlPlane"`
	UpdatedBy           string    `gorm:"type:varchar(150)" json:"updatedBy,omitempty"`
}

func (BackupSetting) TableName() string {
	return "backup_settings"
}

type JobListFilter struct {
	CompanyID           uuid.UUID
	IncludeControlPlane bool
	Status              string
	Scope               string
	TriggerType         string
	Page                int
	PerPage             int
}

type BackupRepository interface {
	CreateJob(ctx context.Context, job *BackupJob) error
	UpdateJob(ctx context.Context, job *BackupJob) error
	GetJobByID(ctx context.Context, id uuid.UUID) (*BackupJob, error)
	ListJobs(ctx context.Context, filter JobListFilter) ([]BackupJob, int64, error)
	GetLastSuccessJob(ctx context.Context, companyID *uuid.UUID, scope BackupScope) (*BackupJob, error)
	GetAggregateStats(ctx context.Context, companyID uuid.UUID) (count int64, totalBytes int64, err error)
	HasScheduledRunSince(ctx context.Context, companyID *uuid.UUID, scope BackupScope, sinceUTC time.Time) (bool, error)
	ListSuccessJobsDesc(ctx context.Context, companyID *uuid.UUID, scope BackupScope) ([]BackupJob, error)
	GetSetting(ctx context.Context, companyID uuid.UUID) (*BackupSetting, error)
	SaveSetting(ctx context.Context, setting *BackupSetting) error

	CreateRestoreJob(ctx context.Context, job *RestoreJob) error
	UpdateRestoreJob(ctx context.Context, job *RestoreJob) error
	GetRestoreJobByID(ctx context.Context, id uuid.UUID) (*RestoreJob, error)
	ListRestoreJobs(ctx context.Context, companyID uuid.UUID, page, perPage int) ([]RestoreJob, int64, error)
}

type RestoreSource string

const (
	RestoreSourceR2Archive  RestoreSource = "r2_archive"
	RestoreSourceFileUpload RestoreSource = "file_upload"
)

// RestoreJob records each database restore / import operation, linked to its
// automatic pre-restore safety snapshot so every restore remains auditable.
type RestoreJob struct {
	types.BaseEntity
	CompanyID             uuid.UUID     `gorm:"type:uuid;not null;index" json:"companyId"`
	DatabaseName          string        `gorm:"type:varchar(100);not null" json:"databaseName"`
	Source                RestoreSource `gorm:"type:varchar(20);not null" json:"source"`
	SourceJobID           *uuid.UUID    `gorm:"type:uuid" json:"sourceJobId,omitempty"`
	SourceFileName        string        `gorm:"type:varchar(255)" json:"sourceFileName"`
	SourceSizeBytes       int64         `gorm:"default:0" json:"sourceSizeBytes"`
	SourceSHA256          string        `gorm:"type:varchar(64)" json:"sourceSha256,omitempty"`
	PreRestoreBackupJobID *uuid.UUID    `gorm:"type:uuid" json:"preRestoreBackupJobId,omitempty"`
	Status                BackupStatus  `gorm:"type:varchar(20);not null;index" json:"status"`
	DurationMs            int64         `gorm:"default:0" json:"durationMs"`
	ErrorMessage          string        `gorm:"type:text" json:"errorMessage,omitempty"`
	TriggeredByUserID     *uuid.UUID    `gorm:"type:uuid" json:"triggeredByUserId,omitempty"`
	TriggeredByName       string        `gorm:"type:varchar(150)" json:"triggeredByName,omitempty"`
	StartedAt             time.Time     `gorm:"not null;index" json:"startedAt"`
	CompletedAt           *time.Time    `json:"completedAt,omitempty"`
}

func (RestoreJob) TableName() string {
	return "restore_jobs"
}

// Dumper executes a PostgreSQL dump and writes the compressed .sql.gz archive to a temp file.
type Dumper interface {
	CheckAvailable() (version string, err error)
	DumpGzipToFile(ctx context.Context, dbCfg config.DatabaseConfig, dbName string) (tmpPath string, sizeBytes int64, sha256Hex string, err error)
}

// Restorer streams a .sql or .sql.gz file into PostgreSQL inside a single transaction.
type Restorer interface {
	CheckAvailable() (version string, err error)
	RestoreFromFile(ctx context.Context, dbCfg config.DatabaseConfig, dbName string, filePath string, isGzip bool) error
}

// TenantLifecycleController coordinates maintenance locking, pool eviction, and
// lingering backend termination around a tenant database restore.
type TenantLifecycleController interface {
	SetRestoring(companyID uuid.UUID, active bool)
	IsRestoring(companyID uuid.UUID) bool
	Evict(companyID uuid.UUID)
	TerminateConnections(ctx context.Context, dbName string) error
}

// ScheduledRetryDelay adalah jeda sebelum backup terjadwal yang gagal dicoba lagi. Tanpa jeda ini
// scheduler (berdetak tiap menit) mengulang terus dan memenuhi riwayat backup.
const ScheduledRetryDelay = time.Hour
