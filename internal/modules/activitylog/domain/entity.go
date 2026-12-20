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
	CompanyID     *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID      *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	UserID        uuid.UUID  `gorm:"type:uuid;index" json:"userId"`
	UserEmail     string     `gorm:"type:varchar(255);index" json:"userEmail"`
	UserName      string     `gorm:"type:varchar(255)" json:"userName,omitempty"`
	Method        string     `gorm:"type:varchar(10);not null" json:"method"`
	Path          string     `gorm:"type:varchar(255);not null;index" json:"path"`
	Module        string     `gorm:"type:varchar(100);index" json:"module"`
	StatusCode    int        `gorm:"not null" json:"statusCode"`
	IPAddress     string     `gorm:"type:varchar(64)" json:"ipAddress"`
	Action        string     `gorm:"type:varchar(20);index" json:"action"`
	EntityTable   string     `gorm:"type:varchar(120);index" json:"entityTable"`
	EntityID      string     `gorm:"type:varchar(100);index" json:"entityId"`
	EntityLabel   string     `gorm:"type:varchar(255)" json:"entityLabel"`
	Summary       string     `gorm:"type:text" json:"summary"`
	BeforeData    string     `gorm:"type:text" json:"beforeData,omitempty"`
	AfterData     string     `gorm:"type:text" json:"afterData,omitempty"`
	ChangesJSON   string     `gorm:"type:text" json:"changesJson,omitempty"`
	ChangedCount  int        `gorm:"not null;default:0" json:"changedCount"`
	NotifiedCount int        `gorm:"not null;default:0" json:"notifiedCount"`
	// ViaAI is true when the change was made by the AI assistant on behalf of
	// UserID after that user confirmed it. AIActionID links to ai_pending_actions.
	ViaAI      bool   `gorm:"not null;default:false;index" json:"viaAi"`
	AIActionID string `gorm:"type:varchar(40)" json:"aiActionId,omitempty"`
	AIChannel  string `gorm:"type:varchar(20)" json:"aiChannel,omitempty"`
}

func (ActivityLog) TableName() string {
	return "activity_logs"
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
	Module      string
	Action      string
	UserEmail   string
	EntityTable string
	EntityID    string
	FromDate    string // YYYY-MM-DD (Asia/Jakarta)
	ToDate      string // YYYY-MM-DD (Asia/Jakarta)
}

type ModuleChangeStat struct {
	Module string `json:"module"`
	Total  int64  `json:"total"`
	Create int64  `json:"create"`
	Update int64  `json:"update"`
	Delete int64  `json:"delete"`
}

type UserChangeStat struct {
	UserEmail string `json:"userEmail"`
	UserName  string `json:"userName"`
	Total     int64  `json:"total"`
	Create    int64  `json:"create"`
	Update    int64  `json:"update"`
	Delete    int64  `json:"delete"`
}

type DailyChangeStat struct {
	Date   string `json:"date"`
	Total  int64  `json:"total"`
	Create int64  `json:"create"`
	Update int64  `json:"update"`
	Delete int64  `json:"delete"`
}

type DataChangeReportSummary struct {
	TotalChanges     int64              `json:"totalChanges"`
	TotalCreate      int64              `json:"totalCreate"`
	TotalUpdate      int64              `json:"totalUpdate"`
	TotalDelete      int64              `json:"totalDelete"`
	UniqueUsers      int64              `json:"uniqueUsers"`
	UniqueModules    int64              `json:"uniqueModules"`
	ByModule         []ModuleChangeStat `json:"byModule"`
	ByUser           []UserChangeStat   `json:"byUser"`
	ByDay            []DailyChangeStat  `json:"byDay"`
	AvailableModules []string           `json:"availableModules"`
	AvailableUsers   []string           `json:"availableUsers"`
}

type ActivityLogRepository interface {
	Create(ctx context.Context, log *ActivityLog) error
	CreateBatch(ctx context.Context, logs []ActivityLog) error
	GetByID(ctx context.Context, id uuid.UUID) (*ActivityLog, error)
	List(ctx context.Context, query types.PaginationQuery) ([]ActivityLog, int64, error)
	ListFiltered(ctx context.Context, filter ActivityLogFilter) ([]ActivityLog, int64, error)
	ListForExport(ctx context.Context, filter ActivityLogFilter, limit int) ([]ActivityLog, error)
	ReportSummary(ctx context.Context, filter ActivityLogFilter) (*DataChangeReportSummary, error)

	ListRules(ctx context.Context) ([]DataChangeNotificationRule, error)
	GetEffectiveRule(ctx context.Context, module string) (*DataChangeNotificationRule, error)
	UpsertRule(ctx context.Context, rule *DataChangeNotificationRule) error
	DeleteRuleByModule(ctx context.Context, module string) error
}
