package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var jakartaLoc = time.FixedZone("WIB", 7*3600)

type activityLogRepository struct {
	db *gorm.DB
}

func NewActivityLogRepository(db *gorm.DB) domain.ActivityLogRepository {
	return &activityLogRepository{db: db}
}

func (r *activityLogRepository) dbCtx(ctx context.Context) *gorm.DB {
	return r.db.WithContext(audit.WithSkip(ctx))
}

// logScope limits activity rows to the viewer's branch, keeping the rows that
// belong to no branch (logins, company-wide requests). The database itself is
// already per company.
func logScope(ctx context.Context, db *gorm.DB) *gorm.DB {
	tid := tenantctx.FromContext(ctx)
	if tid == nil {
		return db
	}
	return db.Where("(activity_logs.tenant_id = ? OR activity_logs.tenant_id IS NULL)", *tid)
}

func (r *activityLogRepository) Create(ctx context.Context, log *domain.ActivityLog) error {
	tenantctx.SetTenantID(ctx, &log.TenantID)
	return r.dbCtx(ctx).Create(log).Error
}

func (r *activityLogRepository) CreateBatch(ctx context.Context, logs []domain.ActivityLog) error {
	if len(logs) == 0 {
		return nil
	}
	for i := range logs {
		tenantctx.SetTenantID(ctx, &logs[i].TenantID)
	}
	return r.dbCtx(ctx).CreateInBatches(logs, 50).Error
}

func EnsureIndexes(db *gorm.DB) {
	if db == nil {
		return
	}
	stmts := []string{
		`CREATE INDEX IF NOT EXISTS idx_actlog_tenant_created ON activity_logs (tenant_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_actlog_mod_act_created ON activity_logs (tenant_id, module, action, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_actlog_entity_created ON activity_logs (tenant_id, entity_table, entity_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_actlog_parent_created ON activity_logs (tenant_id, parent_entity_table, parent_entity_id, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_actlog_req_id ON activity_logs (tenant_id, request_id)`,
		`CREATE INDEX IF NOT EXISTS idx_actlog_sub_action ON activity_logs (tenant_id, sub_action, created_at DESC)`,
	}
	for _, stmt := range stmts {
		_ = db.Exec(stmt).Error
	}
}

func (r *activityLogRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.ActivityLog, error) {
	var item domain.ActivityLog
	err := logScope(ctx, r.dbCtx(ctx).Model(&domain.ActivityLog{})).Where("id = ?", id).First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (r *activityLogRepository) ListByRequestID(ctx context.Context, requestID uuid.UUID, excludeID uuid.UUID) ([]domain.ActivityLog, error) {
	var items []domain.ActivityLog
	q := logScope(ctx, r.dbCtx(ctx).Model(&domain.ActivityLog{})).Where("request_id = ?", requestID)
	if excludeID != uuid.Nil {
		q = q.Where("id <> ?", excludeID)
	}
	err := q.Select(
		"id", "company_id", "tenant_id", "request_id", "user_id", "user_email", "user_name", "actor_type",
		"method", "path", "query_params", "module", "status_code", "duration_ms", "ip_address", "user_agent",
		"action", "sub_action", "entity_table", "entity_id", "entity_label", "parent_entity_table", "parent_entity_id",
		"summary", "changes_json", "changed_count", "notified_count", "via_ai", "ai_action_id", "ai_channel", "created_at", "updated_at",
	).Order("created_at asc").Limit(100).Find(&items).Error
	return items, err
}

func (r *activityLogRepository) List(ctx context.Context, query types.PaginationQuery) ([]domain.ActivityLog, int64, error) {
	return r.ListFiltered(ctx, domain.ActivityLogFilter{PaginationQuery: query})
}

func (r *activityLogRepository) applyFilter(ctx context.Context, filter domain.ActivityLogFilter) *gorm.DB {
	db := logScope(ctx, r.dbCtx(ctx).Model(&domain.ActivityLog{}))

	if s := strings.TrimSpace(filter.Search); s != "" {
		pattern := fmt.Sprintf("%%%s%%", s)
		db = db.Where(
			"user_email ILIKE ? OR user_name ILIKE ? OR path ILIKE ? OR query_params ILIKE ? OR module ILIKE ? OR sub_action ILIKE ? OR entity_table ILIKE ? OR entity_label ILIKE ? OR summary ILIKE ? OR changes_json ILIKE ?",
			pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern, pattern,
		)
	}

	if m := strings.TrimSpace(filter.Module); m != "" {
		db = db.Where("LOWER(module) = LOWER(?)", m)
	}

	if a := strings.ToUpper(strings.TrimSpace(filter.Action)); a != "" {
		switch a {
		case audit.ActionCreate:
			db = db.Where("(UPPER(action) = ? OR (COALESCE(action, '') = '' AND UPPER(method) = 'POST'))", a)
		case audit.ActionRead:
			db = db.Where("(UPPER(action) = ? OR (COALESCE(action, '') = '' AND UPPER(method) IN ('GET', 'HEAD', 'CLIENT')))", a)
		case audit.ActionUpdate:
			db = db.Where("(UPPER(action) = ? OR (COALESCE(action, '') = '' AND UPPER(method) IN ('PUT', 'PATCH')))", a)
		case audit.ActionDelete:
			db = db.Where("(UPPER(action) = ? OR (COALESCE(action, '') = '' AND UPPER(method) = 'DELETE'))", a)
		case audit.ActionAuth:
			db = db.Where("UPPER(action) = ?", a)
		default:
			db = db.Where("UPPER(action) = ?", a)
		}
	}

	if sa := strings.ToUpper(strings.TrimSpace(filter.SubAction)); sa != "" {
		db = db.Where("UPPER(sub_action) = ?", sa)
	}

	if at := strings.ToLower(strings.TrimSpace(filter.ActorType)); at != "" {
		if at == "ai" {
			db = db.Where("(LOWER(actor_type) = 'ai' OR via_ai = true)")
		} else {
			db = db.Where("LOWER(actor_type) = ?", at)
		}
	}

	if reqID := strings.TrimSpace(filter.RequestID); reqID != "" {
		if parsed, err := uuid.Parse(reqID); err == nil {
			db = db.Where("request_id = ?", parsed)
		}
	}

	if filter.OnlyMutations {
		db = db.Where("UPPER(COALESCE(action, '')) NOT IN ('READ', 'AUTH') AND UPPER(method) NOT IN ('GET', 'HEAD', 'CLIENT')")
	}

	if email := strings.TrimSpace(filter.UserEmail); email != "" {
		db = db.Where("LOWER(user_email) = LOWER(?)", email)
	}

	if tbl := strings.TrimSpace(filter.EntityTable); tbl != "" {
		if filter.IncludeChildren {
			db = db.Where("(LOWER(entity_table) = LOWER(?) OR LOWER(parent_entity_table) = LOWER(?))", tbl, tbl)
		} else {
			db = db.Where("LOWER(entity_table) = LOWER(?)", tbl)
		}
	}

	if eid := strings.TrimSpace(filter.EntityID); eid != "" {
		if filter.IncludeChildren {
			db = db.Where("(entity_id = ? OR parent_entity_id = ?)", eid, eid)
		} else {
			db = db.Where("entity_id = ?", eid)
		}
	}

	if from := strings.TrimSpace(filter.FromDate); from != "" {
		if t, err := time.ParseInLocation("2006-01-02", from, jakartaLoc); err == nil {
			db = db.Where("created_at >= ?", t.UTC())
		}
	}

	if to := strings.TrimSpace(filter.ToDate); to != "" {
		if t, err := time.ParseInLocation("2006-01-02", to, jakartaLoc); err == nil {
			end := t.Add(24*time.Hour - time.Millisecond)
			db = db.Where("created_at <= ?", end.UTC())
		}
	}

	return db
}

func (r *activityLogRepository) ListFiltered(ctx context.Context, filter domain.ActivityLogFilter) ([]domain.ActivityLog, int64, error) {
	var items []domain.ActivityLog
	var total int64

	db := r.applyFilter(ctx, filter)
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (filter.Page - 1) * filter.PerPage
	err := db.Select(
		"id", "company_id", "tenant_id", "request_id", "user_id", "user_email", "user_name", "actor_type",
		"method", "path", "query_params", "module", "status_code", "duration_ms", "ip_address", "user_agent",
		"action", "sub_action", "entity_table", "entity_id", "entity_label", "parent_entity_table", "parent_entity_id",
		"summary", "changes_json", "changed_count", "notified_count", "via_ai", "ai_action_id", "ai_channel", "created_at", "updated_at",
	).Order("created_at desc").Offset(offset).Limit(filter.PerPage).Find(&items).Error
	return items, total, err
}

func (r *activityLogRepository) ListForExport(ctx context.Context, filter domain.ActivityLogFilter, limit int) ([]domain.ActivityLog, error) {
	if limit <= 0 || limit > 5000 {
		limit = 5000
	}
	var items []domain.ActivityLog
	err := r.applyFilter(ctx, filter).Order("created_at desc").Limit(limit).Find(&items).Error
	return items, err
}

const actionExpr = `CASE
	WHEN COALESCE(action, '') <> '' THEN UPPER(action)
	WHEN UPPER(method) IN ('GET', 'HEAD', 'CLIENT') THEN 'READ'
	WHEN UPPER(method) = 'POST' THEN 'CREATE'
	WHEN UPPER(method) IN ('PUT', 'PATCH') THEN 'UPDATE'
	WHEN UPPER(method) = 'DELETE' THEN 'DELETE'
	ELSE 'OTHER'
END`

func (r *activityLogRepository) ReportSummary(ctx context.Context, filter domain.ActivityLogFilter) (*domain.DataChangeReportSummary, error) {
	summary := &domain.DataChangeReportSummary{
		ByModule:            []domain.ModuleChangeStat{},
		ByUser:              []domain.UserChangeStat{},
		ByDay:               []domain.DailyChangeStat{},
		AvailableModules:    []string{},
		AvailableUsers:      []string{},
		AvailableSubActions: []string{},
	}

	var totals struct {
		TotalChanges  int64
		TotalCreate   int64
		TotalRead     int64
		TotalUpdate   int64
		TotalDelete   int64
		TotalAuth     int64
		UniqueUsers   int64
		UniqueModules int64
	}

	err := r.applyFilter(ctx, filter).Select(fmt.Sprintf(`
		COUNT(*) AS total_changes,
		COALESCE(SUM(CASE WHEN (%s) = 'CREATE' THEN 1 ELSE 0 END), 0) AS total_create,
		COALESCE(SUM(CASE WHEN (%s) = 'READ' THEN 1 ELSE 0 END), 0) AS total_read,
		COALESCE(SUM(CASE WHEN (%s) = 'UPDATE' THEN 1 ELSE 0 END), 0) AS total_update,
		COALESCE(SUM(CASE WHEN (%s) = 'DELETE' THEN 1 ELSE 0 END), 0) AS total_delete,
		COALESCE(SUM(CASE WHEN (%s) = 'AUTH' THEN 1 ELSE 0 END), 0) AS total_auth,
		COUNT(DISTINCT NULLIF(LOWER(user_email), '')) AS unique_users,
		COUNT(DISTINCT NULLIF(LOWER(module), '')) AS unique_modules
	`, actionExpr, actionExpr, actionExpr, actionExpr, actionExpr)).Scan(&totals).Error
	if err != nil {
		return nil, err
	}

	summary.TotalChanges = totals.TotalChanges
	summary.TotalCreate = totals.TotalCreate
	summary.TotalRead = totals.TotalRead
	summary.TotalUpdate = totals.TotalUpdate
	summary.TotalDelete = totals.TotalDelete
	summary.TotalAuth = totals.TotalAuth
	summary.UniqueUsers = totals.UniqueUsers
	summary.UniqueModules = totals.UniqueModules

	if err := r.applyFilter(ctx, filter).Select(fmt.Sprintf(`
		COALESCE(NULLIF(module, ''), '-') AS module,
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN (%s) = 'CREATE' THEN 1 ELSE 0 END), 0) AS create,
		COALESCE(SUM(CASE WHEN (%s) = 'READ' THEN 1 ELSE 0 END), 0) AS read,
		COALESCE(SUM(CASE WHEN (%s) = 'UPDATE' THEN 1 ELSE 0 END), 0) AS update,
		COALESCE(SUM(CASE WHEN (%s) = 'DELETE' THEN 1 ELSE 0 END), 0) AS delete,
		COALESCE(SUM(CASE WHEN (%s) = 'AUTH' THEN 1 ELSE 0 END), 0) AS auth
	`, actionExpr, actionExpr, actionExpr, actionExpr, actionExpr)).Group("COALESCE(NULLIF(module, ''), '-')").Order("total desc").Limit(25).Scan(&summary.ByModule).Error; err != nil {
		return nil, err
	}

	if err := r.applyFilter(ctx, filter).Select(fmt.Sprintf(`
		COALESCE(NULLIF(user_email, ''), '-') AS user_email,
		MAX(COALESCE(user_name, '')) AS user_name,
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN (%s) = 'CREATE' THEN 1 ELSE 0 END), 0) AS create,
		COALESCE(SUM(CASE WHEN (%s) = 'READ' THEN 1 ELSE 0 END), 0) AS read,
		COALESCE(SUM(CASE WHEN (%s) = 'UPDATE' THEN 1 ELSE 0 END), 0) AS update,
		COALESCE(SUM(CASE WHEN (%s) = 'DELETE' THEN 1 ELSE 0 END), 0) AS delete,
		COALESCE(SUM(CASE WHEN (%s) = 'AUTH' THEN 1 ELSE 0 END), 0) AS auth
	`, actionExpr, actionExpr, actionExpr, actionExpr, actionExpr)).Group("COALESCE(NULLIF(user_email, ''), '-')").Order("total desc").Limit(25).Scan(&summary.ByUser).Error; err != nil {
		return nil, err
	}

	if err := r.applyFilter(ctx, filter).Select(fmt.Sprintf(`
		TO_CHAR(created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD') AS date,
		COUNT(*) AS total,
		COALESCE(SUM(CASE WHEN (%s) = 'CREATE' THEN 1 ELSE 0 END), 0) AS create,
		COALESCE(SUM(CASE WHEN (%s) = 'READ' THEN 1 ELSE 0 END), 0) AS read,
		COALESCE(SUM(CASE WHEN (%s) = 'UPDATE' THEN 1 ELSE 0 END), 0) AS update,
		COALESCE(SUM(CASE WHEN (%s) = 'DELETE' THEN 1 ELSE 0 END), 0) AS delete,
		COALESCE(SUM(CASE WHEN (%s) = 'AUTH' THEN 1 ELSE 0 END), 0) AS auth
	`, actionExpr, actionExpr, actionExpr, actionExpr, actionExpr)).Group("TO_CHAR(created_at AT TIME ZONE 'Asia/Jakarta', 'YYYY-MM-DD')").Order("date asc").Limit(90).Scan(&summary.ByDay).Error; err != nil {
		return nil, err
	}

	// Distinct filter options scoped to the tenant (unfiltered by current module/user).
	baseScope := logScope(ctx, r.dbCtx(ctx).Model(&domain.ActivityLog{}))
	_ = baseScope.Where("COALESCE(module, '') <> ''").Distinct("module").Order("module asc").Pluck("module", &summary.AvailableModules).Error

	baseScopeUsers := logScope(ctx, r.dbCtx(ctx).Model(&domain.ActivityLog{}))
	_ = baseScopeUsers.Where("COALESCE(user_email, '') <> ''").Distinct("user_email").Order("user_email asc").Pluck("user_email", &summary.AvailableUsers).Error

	baseScopeSub := logScope(ctx, r.dbCtx(ctx).Model(&domain.ActivityLog{}))
	_ = baseScopeSub.Where("COALESCE(sub_action, '') <> ''").Distinct("sub_action").Order("sub_action asc").Pluck("sub_action", &summary.AvailableSubActions).Error

	return summary, nil
}

func (r *activityLogRepository) ListRules(ctx context.Context) ([]domain.DataChangeNotificationRule, error) {
	var rules []domain.DataChangeNotificationRule
	err := tenantctx.Scope(ctx, r.dbCtx(ctx).Model(&domain.DataChangeNotificationRule{})).
		Order("CASE WHEN module = '*' THEN 0 ELSE 1 END, module asc").
		Find(&rules).Error
	return rules, err
}

func (r *activityLogRepository) GetEffectiveRule(ctx context.Context, module string) (*domain.DataChangeNotificationRule, error) {
	mod := strings.ToLower(strings.TrimSpace(module))
	var rule domain.DataChangeNotificationRule

	if mod != "" && mod != domain.RuleModuleGlobal {
		err := tenantctx.Scope(ctx, r.dbCtx(ctx).Model(&domain.DataChangeNotificationRule{})).
			Where("LOWER(module) = ?", mod).
			First(&rule).Error
		if err == nil {
			return &rule, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	err := tenantctx.Scope(ctx, r.dbCtx(ctx).Model(&domain.DataChangeNotificationRule{})).
		Where("module = ?", domain.RuleModuleGlobal).
		First(&rule).Error
	if err == nil {
		return &rule, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		def := domain.DefaultGlobalNotificationRule()
		return &def, nil
	}
	return nil, err
}

func (r *activityLogRepository) UpsertRule(ctx context.Context, rule *domain.DataChangeNotificationRule) error {
	mod := strings.ToLower(strings.TrimSpace(rule.Module))
	if mod == "" {
		mod = domain.RuleModuleGlobal
	}
	rule.Module = mod
	tenantctx.SetTenantID(ctx, &rule.TenantID)

	var existing domain.DataChangeNotificationRule
	err := tenantctx.Scope(ctx, r.dbCtx(ctx).Model(&domain.DataChangeNotificationRule{})).
		Where("LOWER(module) = ?", mod).
		First(&existing).Error
	if err == nil {
		existing.IsEnabled = rule.IsEnabled
		existing.NotifyCreate = rule.NotifyCreate
		existing.NotifyUpdate = rule.NotifyUpdate
		existing.NotifyDelete = rule.NotifyDelete
		existing.TargetRolesJSON = rule.TargetRolesJSON
		existing.TargetEmailsJSON = rule.TargetEmailsJSON
		existing.ExcludeSelf = rule.ExcludeSelf
		existing.UpdatedByEmail = rule.UpdatedByEmail
		if saveErr := r.dbCtx(ctx).Save(&existing).Error; saveErr != nil {
			return saveErr
		}
		*rule = existing
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return r.dbCtx(ctx).Create(rule).Error
}

func (r *activityLogRepository) DeleteRuleByModule(ctx context.Context, module string) error {
	mod := strings.ToLower(strings.TrimSpace(module))
	if mod == "" || mod == domain.RuleModuleGlobal {
		return fmt.Errorf("cannot delete global default notification rule")
	}
	return tenantctx.Scope(ctx, r.dbCtx(ctx).Model(&domain.DataChangeNotificationRule{})).
		Where("LOWER(module) = ?", mod).
		Delete(&domain.DataChangeNotificationRule{}).Error
}
