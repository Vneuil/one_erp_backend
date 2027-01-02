package activitylog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/infrastructure"
	hropsdomain "github.com/divinecoid/one-backend/internal/modules/hrops/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ChangeNotifier resolves recipients from the control-plane DB and delivers
// consolidated in-app notifications into the tenant's hrops_notifications table.
type ChangeNotifier struct {
	controlDB *gorm.DB
}

func NewChangeNotifier(controlDB *gorm.DB) *ChangeNotifier {
	return &ChangeNotifier{controlDB: controlDB}
}

func normalizeRoleKey(role string) string {
	r := strings.ToLower(strings.TrimSpace(role))
	switch r {
	case "super_admin":
		return "superadmin"
	default:
		return r
	}
}

func parseStringSliceJSON(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func shouldNotifyAction(rule *domain.DataChangeNotificationRule, action string) bool {
	if rule == nil || !rule.IsEnabled {
		return false
	}
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case audit.ActionCreate:
		return rule.NotifyCreate
	case audit.ActionUpdate:
		return rule.NotifyUpdate
	case audit.ActionDelete:
		return rule.NotifyDelete
	case audit.ActionRead, audit.ActionAuth:
		return false
	default:
		return rule.NotifyUpdate
	}
}

type companyUserRoleRow struct {
	Email          string
	UserRole       string
	MembershipRole string
	CustomRoleName string
}

// MatchRecipients filters user rows + explicit emails against rule targets.
// Extracted as a pure helper so it can be unit tested without a database.
func MatchRecipients(rows []companyUserRoleRow, rule *domain.DataChangeNotificationRule, actorEmail string) []string {
	if rule == nil {
		return nil
	}

	targetRoles := make(map[string]bool)
	for _, r := range parseStringSliceJSON(rule.TargetRolesJSON) {
		key := normalizeRoleKey(r)
		if key != "" {
			targetRoles[key] = true
		}
	}

	emailSet := make(map[string]bool)
	addEmail := func(e string) {
		clean := strings.ToLower(strings.TrimSpace(e))
		if clean == "" {
			return
		}
		emailSet[clean] = true
	}

	for _, row := range rows {
		if row.Email == "" {
			continue
		}
		if targetRoles[normalizeRoleKey(row.UserRole)] ||
			targetRoles[normalizeRoleKey(row.MembershipRole)] ||
			targetRoles[normalizeRoleKey(row.CustomRoleName)] {
			addEmail(row.Email)
		}
	}

	for _, e := range parseStringSliceJSON(rule.TargetEmailsJSON) {
		addEmail(e)
	}

	if rule.ExcludeSelf && actorEmail != "" {
		delete(emailSet, strings.ToLower(strings.TrimSpace(actorEmail)))
	}

	out := make([]string, 0, len(emailSet))
	for e := range emailSet {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

func (n *ChangeNotifier) ResolveRecipients(ctx context.Context, companyID *uuid.UUID, rule *domain.DataChangeNotificationRule, actorEmail string) []string {
	if rule == nil {
		return nil
	}

	var rows []companyUserRoleRow
	if n.controlDB != nil && companyID != nil {
		err := n.controlDB.WithContext(audit.WithSkip(ctx)).
			Table("users").
			Select("users.email AS email, users.role AS user_role, COALESCE(company_users.role, '') AS membership_role, COALESCE(roles.name, '') AS custom_role_name").
			Joins("LEFT JOIN company_users ON company_users.user_id = users.id AND company_users.company_id = ? AND company_users.status = 'active'", *companyID).
			Joins("LEFT JOIN user_roles ON user_roles.user_id = users.id AND user_roles.deleted_at IS NULL").
			Joins("LEFT JOIN roles ON roles.id = COALESCE(user_roles.role_id, users.role_id) AND roles.deleted_at IS NULL").
			Where("users.is_active = ? AND (users.company_id = ? OR company_users.company_id = ?)", true, *companyID, *companyID).
			Scan(&rows).Error
		if err != nil {
			slog.Debug("activitylog: failed to resolve notification recipients", "error", err)
		}
	}

	return MatchRecipients(rows, rule, actorEmail)
}

func FormatNotificationContent(primary *domain.ActivityLog, extraEventCount int) (title, body, link string) {
	actionLabel := audit.ActionLabelID(primary.Action)
	modLabel := moduleDisplayName(primary.Module)

	if primary.EntityLabel != "" {
		title = fmt.Sprintf("[%s Data] %s — %s", actionLabel, modLabel, primary.EntityLabel)
	} else {
		title = fmt.Sprintf("[%s Data] %s", actionLabel, modLabel)
	}

	actorLabel := strings.TrimSpace(primary.UserEmail)
	if strings.TrimSpace(primary.UserName) != "" && !strings.EqualFold(primary.UserName, primary.UserEmail) {
		actorLabel = fmt.Sprintf("%s (%s)", primary.UserName, primary.UserEmail)
	}
	if actorLabel == "" {
		actorLabel = "Sistem"
	}

	summary := strings.TrimSpace(primary.Summary)
	if summary == "" {
		summary = fmt.Sprintf("%s %s", primary.Method, primary.Path)
	}
	if extraEventCount > 0 {
		body = fmt.Sprintf("Oleh %s: %s (+%d perubahan lain)", actorLabel, summary, extraEventCount)
	} else {
		body = fmt.Sprintf("Oleh %s: %s", actorLabel, summary)
	}

	link = fmt.Sprintf("/settings/system-logs?logId=%s", primary.ID.String())
	return title, body, link
}

// Notify dispatches one consolidated in-app notification per request to all
// resolved recipients. Best-effort: failures are logged at debug level only.
func (n *ChangeNotifier) Notify(
	ctx context.Context,
	tenantDB *gorm.DB,
	companyID *uuid.UUID,
	tenantID *uuid.UUID,
	primary *domain.ActivityLog,
	extraEventCount int,
) int {
	if tenantDB == nil || primary == nil {
		return 0
	}

	skipCtx := audit.WithSkip(ctx)
	repo := infrastructure.NewActivityLogRepository(tenantDB)
	rule, err := repo.GetEffectiveRule(skipCtx, primary.Module)
	if err != nil {
		slog.Debug("activitylog: failed to load notification rule", "module", primary.Module, "error", err)
		return 0
	}

	if !shouldNotifyAction(rule, primary.Action) {
		return 0
	}

	recipients := n.ResolveRecipients(skipCtx, companyID, rule, primary.UserEmail)
	if len(recipients) == 0 {
		return 0
	}

	title, body, link := FormatNotificationContent(primary, extraEventCount)
	notes := make([]hropsdomain.Notification, 0, len(recipients))
	for _, email := range recipients {
		notes = append(notes, hropsdomain.Notification{
			TenantID:       tenantID,
			RecipientEmail: email,
			Title:          title,
			Body:           body,
			Link:           link,
		})
	}

	if err := tenantDB.WithContext(skipCtx).CreateInBatches(notes, 50).Error; err != nil {
		slog.Debug("activitylog: failed to insert change notifications", "error", err)
		return 0
	}
	return len(recipients)
}

// ListCompanyRoles returns standard roles merged with the company's custom RBAC role names.
func ListCompanyRoles(ctx context.Context, controlDB *gorm.DB, companyID *uuid.UUID) []string {
	seen := map[string]bool{}
	var out []string
	add := func(r string) {
		clean := strings.TrimSpace(r)
		if clean == "" {
			return
		}
		key := normalizeRoleKey(clean)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, clean)
	}

	for _, std := range []string{"admin", "superadmin", "owner", "manager", "staff"} {
		add(std)
	}

	if controlDB != nil && companyID != nil {
		var customNames []string
		if err := controlDB.WithContext(audit.WithSkip(ctx)).
			Table("roles").
			Where("company_id = ?", *companyID).
			Order("name asc").
			Pluck("name", &customNames).Error; err == nil {
			for _, name := range customNames {
				add(name)
			}
		}
	}

	return out
}

func moduleDisplayName(module string) string {
	switch strings.ToLower(strings.TrimSpace(module)) {
	case "product", "products":
		return "Produk"
	case "sales":
		return "Penjualan"
	case "procurement":
		return "Pembelian"
	case "inventory":
		return "Stok & Inventory"
	case "warehouse":
		return "Gudang"
	case "manufacturing":
		return "Produksi"
	case "bom":
		return "Bill of Material"
	case "maintenance":
		return "Maintenance"
	case "qc":
		return "QC"
	case "qa":
		return "QA"
	case "finance":
		return "Keuangan"
	case "banking":
		return "Kas & Bank"
	case "assets":
		return "Aktiva Tetap"
	case "commission":
		return "Komisi"
	case "contracts":
		return "Kontrak"
	case "hrm":
		return "SDM / HRIS"
	case "payroll":
		return "Payroll"
	case "recruitment":
		return "Rekrutmen"
	case "lms":
		return "LMS / Training"
	case "customers":
		return "Pelanggan"
	case "suppliers":
		return "Vendor"
	case "salesman":
		return "Salesman"
	case "shipping":
		return "Pengiriman"
	case "pricing":
		return "TOP & Pajak"
	case "approval":
		return "Persetujuan"
	case "crm":
		return "CRM"
	case "omnichannel":
		return "Omnichannel"
	case "marketplace":
		return "Marketplace"
	case "pos":
		return "POS"
	case "loyalty":
		return "Loyalty"
	case "users":
		return "Pengguna"
	case "rbac":
		return "Role & Hak Akses"
	case "company":
		return "Perusahaan"
	case "tenant":
		return "Tenant / Cabang"
	case "backup":
		return "Backup & Restore"
	case "platform":
		return "Platform"
	case "checkout":
		return "Checkout"
	case "ai-assistant":
		return "AI Assistant"
	case "auth":
		return "Autentikasi"
	case "project":
		return "Proyek"
	case "goals":
		return "Goals / OKR"
	case "support":
		return "Support"
	case "device":
		return "Perangkat"
	case "collaboration":
		return "Kolaborasi"
	case "docflow":
		return "Docflow"
	case "guestbook":
		return "Buku Tamu"
	case "guesthygiene":
		return "Higiene Tamu"
	case "integration":
		return "Integrasi"
	case "report":
		return "Laporan"
	case "system-logs":
		return "System Logs"
	default:
		if module == "" {
			return "Sistem"
		}
		return strings.ToUpper(module[:1]) + module[1:]
	}
}
