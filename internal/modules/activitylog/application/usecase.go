package application

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

var jakartaLoc = time.FixedZone("WIB", 7*3600)

// AvailableRuleModules lists canonical ERP module keys shown in notification rules UI.
var AvailableRuleModules = []string{
	"sales", "procurement", "inventory", "warehouse", "manufacturing", "bom",
	"maintenance", "qc", "qa", "product", "customers", "suppliers",
	"salesman", "shipping", "pricing", "approval",
	"finance", "banking", "assets", "commission", "contracts",
	"hrm", "payroll", "recruitment", "lms",
	"crm", "omnichannel", "marketplace", "pos", "loyalty",
	"users", "rbac", "company", "tenant", "backup",
	"platform", "checkout", "ai-assistant", "auth",
	"project", "goals", "support", "device",
	"collaboration", "docflow", "guestbook", "guesthygiene",
	"integration", "report",
}

type ActivityLogUseCase interface {
	List(ctx context.Context, filter domain.ActivityLogFilter) ([]ActivityLogResponseDTO, types.PaginationMeta, error)
	GetByID(ctx context.Context, id uuid.UUID) (*ActivityLogDetailDTO, error)
	ReportSummary(ctx context.Context, filter domain.ActivityLogFilter) (*domain.DataChangeReportSummary, error)
	ExportCSV(ctx context.Context, filter domain.ActivityLogFilter) ([]byte, error)

	ListRules(ctx context.Context, availableRoles []string) (*NotificationRulesResponseDTO, error)
	UpsertRule(ctx context.Context, dto UpsertNotificationRuleDTO, updatedByEmail string) (*NotificationRuleDTO, error)
	DeleteRule(ctx context.Context, module string) error
}

type activityLogUseCase struct {
	repo domain.ActivityLogRepository
}

func NewActivityLogUseCase(repo domain.ActivityLogRepository) ActivityLogUseCase {
	return &activityLogUseCase{repo: repo}
}

func (uc *activityLogUseCase) List(ctx context.Context, filter domain.ActivityLogFilter) ([]ActivityLogResponseDTO, types.PaginationMeta, error) {
	filter.PaginationQuery.SetDefaults()
	items, total, err := uc.repo.ListFiltered(ctx, filter)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list activity logs")
	}
	meta := types.NewPaginationMeta(total, filter.Page, filter.PerPage)
	return ToActivityLogResponseList(items), meta, nil
}

func (uc *activityLogUseCase) GetByID(ctx context.Context, id uuid.UUID) (*ActivityLogDetailDTO, error) {
	item, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load activity log detail")
	}
	if item == nil {
		return nil, apperrors.NewNotFound("Log aktivitas tidak ditemukan")
	}
	dto := ToActivityLogDetail(item)
	if item.RequestID != nil && *item.RequestID != uuid.Nil {
		if related, relErr := uc.repo.ListByRequestID(ctx, *item.RequestID, item.ID); relErr == nil && len(related) > 0 {
			dto.RelatedLogs = ToActivityLogResponseList(related)
		}
	}
	return &dto, nil
}

func (uc *activityLogUseCase) ReportSummary(ctx context.Context, filter domain.ActivityLogFilter) (*domain.DataChangeReportSummary, error) {
	summary, err := uc.repo.ReportSummary(ctx, filter)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute data change report summary")
	}
	return summary, nil
}

func (uc *activityLogUseCase) ExportCSV(ctx context.Context, filter domain.ActivityLogFilter) ([]byte, error) {
	items, err := uc.repo.ListForExport(ctx, filter, 5000)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to export data change report")
	}

	var buf bytes.Buffer
	// UTF-8 BOM so Microsoft Excel opens Indonesian characters cleanly.
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)

	headers := []string{
		"Waktu (WIB)", "Pengguna", "Email", "Tipe Pelaku", "Aksi", "Sub-Aksi", "Modul",
		"Tabel Entitas", "ID Entitas", "Label Dokumen", "Tabel Induk", "ID Induk", "Ringkasan",
		"Jumlah Field Berubah", "Detail Perubahan (Sebelum → Sesudah)",
		"Notifikasi Terkirim", "Method", "Endpoint", "Status HTTP", "Durasi (ms)", "IP Address", "Request ID",
	}
	if err := w.Write(headers); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to write CSV header")
	}

	for i := range items {
		item := &items[i]
		ts := item.CreatedAt.In(jakartaLoc).Format("2006-01-02 15:04:05")
		changes := parseFieldChanges(item.ChangesJSON)
		changeParts := make([]string, 0, len(changes))
		for _, ch := range changes {
			changeParts = append(changeParts, fmt.Sprintf("%s: %s → %s", ch.Label, audit.FormatValueShort(ch.OldValue), audit.FormatValueShort(ch.NewValue)))
		}
		reqID := ""
		if item.RequestID != nil {
			reqID = item.RequestID.String()
		}
		actorType := item.ActorType
		if actorType == "" {
			if item.ViaAI {
				actorType = "ai"
			} else {
				actorType = "user"
			}
		}
		record := []string{
			ts,
			item.UserName,
			item.UserEmail,
			actorType,
			inferAction(item),
			item.SubAction,
			item.Module,
			item.EntityTable,
			item.EntityID,
			item.EntityLabel,
			item.ParentEntityTable,
			item.ParentEntityID,
			item.Summary,
			fmt.Sprintf("%d", item.ChangedCount),
			strings.Join(changeParts, " | "),
			fmt.Sprintf("%d", item.NotifiedCount),
			item.Method,
			item.Path,
			fmt.Sprintf("%d", item.StatusCode),
			fmt.Sprintf("%d", item.DurationMs),
			item.IPAddress,
			reqID,
		}
		if err := w.Write(record); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to write CSV row")
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to finalize CSV export")
	}
	return buf.Bytes(), nil
}

func (uc *activityLogUseCase) ListRules(ctx context.Context, availableRoles []string) (*NotificationRulesResponseDTO, error) {
	rules, err := uc.repo.ListRules(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list notification rules")
	}

	hasGlobal := false
	dtos := make([]NotificationRuleDTO, 0, len(rules)+1)
	for i := range rules {
		if rules[i].Module == domain.RuleModuleGlobal {
			hasGlobal = true
		}
		dtos = append(dtos, ToNotificationRuleDTO(&rules[i]))
	}
	if !hasGlobal {
		def := domain.DefaultGlobalNotificationRule()
		dtos = append([]NotificationRuleDTO{ToNotificationRuleDTO(&def)}, dtos...)
	}

	return &NotificationRulesResponseDTO{
		Rules:            dtos,
		AvailableRoles:   availableRoles,
		AvailableModules: AvailableRuleModules,
	}, nil
}

func cleanStringList(items []string, lower bool) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, s := range items {
		val := strings.TrimSpace(s)
		if val == "" {
			continue
		}
		if lower {
			val = strings.ToLower(val)
		}
		key := strings.ToLower(val)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, val)
	}
	return out
}

func (uc *activityLogUseCase) UpsertRule(ctx context.Context, dto UpsertNotificationRuleDTO, updatedByEmail string) (*NotificationRuleDTO, error) {
	mod := strings.ToLower(strings.TrimSpace(dto.Module))
	if mod == "" {
		return nil, apperrors.NewBadRequest("Module is required")
	}

	roles := cleanStringList(dto.TargetRoles, true)
	emails := cleanStringList(dto.TargetEmails, true)

	rolesJSON, _ := json.Marshal(roles)
	emailsJSON, _ := json.Marshal(emails)

	rule := &domain.DataChangeNotificationRule{
		Module:           mod,
		IsEnabled:        dto.IsEnabled,
		NotifyCreate:     dto.NotifyCreate,
		NotifyUpdate:     dto.NotifyUpdate,
		NotifyDelete:     dto.NotifyDelete,
		TargetRolesJSON:  string(rolesJSON),
		TargetEmailsJSON: string(emailsJSON),
		ExcludeSelf:      dto.ExcludeSelf,
		UpdatedByEmail:   updatedByEmail,
	}

	if err := uc.repo.UpsertRule(ctx, rule); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save notification rule")
	}

	out := ToNotificationRuleDTO(rule)
	return &out, nil
}

func (uc *activityLogUseCase) DeleteRule(ctx context.Context, module string) error {
	mod := strings.ToLower(strings.TrimSpace(module))
	if mod == "" || mod == domain.RuleModuleGlobal {
		return apperrors.NewBadRequest("Aturan global default tidak dapat dihapus")
	}
	if err := uc.repo.DeleteRuleByModule(ctx, mod); err != nil {
		return apperrors.NewInternal(err, "Failed to delete notification rule")
	}
	return nil
}
