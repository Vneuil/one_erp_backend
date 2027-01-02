package domain

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

const (
	RuleModuleGlobal = "*"
	DefaultRolesJSON = `["admin","superadmin","owner"]`
)

// ActivityLog records every mutating data change across all ERP modules,
// including optional row-level before/after snapshots and field diffs.
type ActivityLog struct {
	types.BaseEntity
	CompanyID         *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	RequestID         *uuid.UUID `gorm:"type:uuid;index" json:"requestId,omitempty"`
	UserID            uuid.UUID  `gorm:"type:uuid;index" json:"userId"`
	UserEmail         string     `gorm:"type:varchar(255);index" json:"userEmail"`
	UserName          string     `gorm:"type:varchar(255)" json:"userName,omitempty"`
	ActorType         string     `gorm:"type:varchar(20);not null;default:'user';index" json:"actorType"`
	Method            string     `gorm:"type:varchar(10);not null" json:"method"`
	Path              string     `gorm:"type:varchar(255);not null;index" json:"path"`
	QueryParams       string     `gorm:"type:text" json:"queryParams,omitempty"`
	Module            string     `gorm:"type:varchar(100);index" json:"module"`
	StatusCode        int        `gorm:"not null" json:"statusCode"`
	DurationMs        int64      `gorm:"not null;default:0" json:"durationMs"`
	IPAddress         string     `gorm:"type:varchar(64)" json:"ipAddress"`
	UserAgent         string     `gorm:"type:varchar(255)" json:"userAgent,omitempty"`
	Action            string     `gorm:"type:varchar(20);index" json:"action"`
	SubAction         string     `gorm:"type:varchar(32);index" json:"subAction,omitempty"`
	EntityTable       string     `gorm:"type:varchar(120);index" json:"entityTable"`
	EntityID          string     `gorm:"type:varchar(100);index" json:"entityId"`
	EntityLabel       string     `gorm:"type:varchar(255)" json:"entityLabel"`
	ParentEntityTable string     `gorm:"type:varchar(120);index" json:"parentEntityTable,omitempty"`
	ParentEntityID    string     `gorm:"type:varchar(100);index" json:"parentEntityId,omitempty"`
	Summary           string     `gorm:"type:text" json:"summary"`
	BeforeData        string     `gorm:"type:text" json:"beforeData,omitempty"`
	AfterData         string     `gorm:"type:text" json:"afterData,omitempty"`
	ChangesJSON       string     `gorm:"type:text" json:"changesJson,omitempty"`
	ChangedCount      int        `gorm:"not null;default:0" json:"changedCount"`
	NotifiedCount     int        `gorm:"not null;default:0" json:"notifiedCount"`
	// ViaAI is true when the change was made by the AI assistant on behalf of
	// UserID after that user confirmed it. AIActionID links to ai_pending_actions.
	ViaAI      bool   `gorm:"not null;default:false;index" json:"viaAi"`
	AIActionID string `gorm:"type:varchar(40)" json:"aiActionId,omitempty"`
	AIChannel  string `gorm:"type:varchar(20)" json:"aiChannel,omitempty"`
}

func (ActivityLog) TableName() string {
	return "activity_logs"
}

// ControlActivityLog stores platform/pre-tenant/failed-auth audit events in the
// control-plane database when no tenant database is active for the request.
type ControlActivityLog struct {
	ActivityLog
}

func (ControlActivityLog) TableName() string {
	return "control_activity_logs"
}

// DataChangeNotificationRule controls which data changes generate in-app
// notifications and which roles/emails receive them.
type DataChangeNotificationRule struct {
	types.BaseEntity
	TenantID         *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Module           string     `gorm:"type:varchar(100);not null;uniqueIndex:idx_dc_rule_module" json:"module"`
	IsEnabled        bool       `gorm:"not null;default:true" json:"isEnabled"`
	NotifyCreate     bool       `gorm:"not null;default:true" json:"notifyCreate"`
	NotifyUpdate     bool       `gorm:"not null;default:true" json:"notifyUpdate"`
	NotifyDelete     bool       `gorm:"not null;default:true" json:"notifyDelete"`
	TargetRolesJSON  string     `gorm:"type:text;not null;default:'[\"admin\",\"superadmin\",\"owner\"]'" json:"targetRolesJson"`
	TargetEmailsJSON string     `gorm:"type:text;not null;default:'[]'" json:"targetEmailsJson"`
	ExcludeSelf      bool       `gorm:"not null;default:false" json:"excludeSelf"`
	UpdatedByEmail   string     `gorm:"type:varchar(255)" json:"updatedByEmail,omitempty"`
}

func (DataChangeNotificationRule) TableName() string {
	return "data_change_notification_rules"
}

// DefaultGlobalNotificationRule returns the fallback rule used when no row
// exists in data_change_notification_rules.
func DefaultGlobalNotificationRule() DataChangeNotificationRule {
	return DataChangeNotificationRule{
		Module:           RuleModuleGlobal,
		IsEnabled:        true,
		NotifyCreate:     true,
		NotifyUpdate:     true,
		NotifyDelete:     true,
		TargetRolesJSON:  DefaultRolesJSON,
		TargetEmailsJSON: "[]",
		ExcludeSelf:      false,
	}
}

// ActivityLogFilter carries filter & pagination parameters for list, summary, and export.
type ActivityLogFilter struct {
	types.PaginationQuery
	Module          string
	Action          string
	SubAction       string
	ActorType       string
	UserEmail       string
	EntityTable     string
	EntityID        string
	RequestID       string
	IncludeChildren bool
	OnlyMutations   bool
	FromDate        string // YYYY-MM-DD (Asia/Jakarta)
	ToDate          string // YYYY-MM-DD (Asia/Jakarta)
}

type ModuleChangeStat struct {
	Module string `json:"module"`
	Total  int64  `json:"total"`
	Create int64  `json:"create"`
	Read   int64  `json:"read"`
	Update int64  `json:"update"`
	Delete int64  `json:"delete"`
	Auth   int64  `json:"auth"`
}

type UserChangeStat struct {
	UserEmail string `json:"userEmail"`
	UserName  string `json:"userName"`
	Total     int64  `json:"total"`
	Create    int64  `json:"create"`
	Read      int64  `json:"read"`
	Update    int64  `json:"update"`
	Delete    int64  `json:"delete"`
	Auth      int64  `json:"auth"`
}

type DailyChangeStat struct {
	Date   string `json:"date"`
	Total  int64  `json:"total"`
	Create int64  `json:"create"`
	Read   int64  `json:"read"`
	Update int64  `json:"update"`
	Delete int64  `json:"delete"`
	Auth   int64  `json:"auth"`
}

type DataChangeReportSummary struct {
	TotalChanges        int64              `json:"totalChanges"`
	TotalCreate         int64              `json:"totalCreate"`
	TotalRead           int64              `json:"totalRead"`
	TotalUpdate         int64              `json:"totalUpdate"`
	TotalDelete         int64              `json:"totalDelete"`
	TotalAuth           int64              `json:"totalAuth"`
	UniqueUsers         int64              `json:"uniqueUsers"`
	UniqueModules       int64              `json:"uniqueModules"`
	ByModule            []ModuleChangeStat `json:"byModule"`
	ByUser              []UserChangeStat   `json:"byUser"`
	ByDay               []DailyChangeStat  `json:"byDay"`
	AvailableModules    []string           `json:"availableModules"`
	AvailableUsers      []string           `json:"availableUsers"`
	AvailableSubActions []string           `json:"availableSubActions"`
}

type ActivityLogRepository interface {
	Create(ctx context.Context, log *ActivityLog) error
	CreateBatch(ctx context.Context, logs []ActivityLog) error
	GetByID(ctx context.Context, id uuid.UUID) (*ActivityLog, error)
	ListByRequestID(ctx context.Context, requestID uuid.UUID, excludeID uuid.UUID) ([]ActivityLog, error)
	List(ctx context.Context, query types.PaginationQuery) ([]ActivityLog, int64, error)
	ListFiltered(ctx context.Context, filter ActivityLogFilter) ([]ActivityLog, int64, error)
	ListForExport(ctx context.Context, filter ActivityLogFilter, limit int) ([]ActivityLog, error)
	ReportSummary(ctx context.Context, filter ActivityLogFilter) (*DataChangeReportSummary, error)

	ListRules(ctx context.Context) ([]DataChangeNotificationRule, error)
	GetEffectiveRule(ctx context.Context, module string) (*DataChangeNotificationRule, error)
	UpsertRule(ctx context.Context, rule *DataChangeNotificationRule) error
	DeleteRuleByModule(ctx context.Context, module string) error
}
