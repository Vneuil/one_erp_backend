package rbac

import (
	"context"
	"log/slog"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/rbac/application"
	"github.com/divinecoid/one-backend/internal/modules/rbac/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	"github.com/divinecoid/one-backend/internal/modules/rbac/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Module struct {
	Repo    domain.RBACRepository
	UseCase application.RBACUseCase
	Handler *http.Handler
}

func countModuleRows(db *gorm.DB, module string) int64 {
	var count int64
	_ = db.Model(&domain.Permission{}).Where("module = ?", module).Count(&count).Error
	return count
}

func upsertRolePerm(db *gorm.DB, roleID uuid.UUID, module string, full bool, viewOnly bool) {
	p := domain.Permission{
		RoleID:        roleID,
		Module:        module,
		CanView:       full || viewOnly,
		CanCreate:     full,
		CanEdit:       full,
		CanDelete:     full,
		CanSubmit:     full,
		CanManage:     full,
		CanApprove:    full,
		CanViewPrices: full,
		CanEditPrices: full,
	}
	p.ID = uuid.New()
	if err := db.Create(&p).Error; err != nil {
		slog.Debug("rbac backfill insert skipped", "role_id", roleID, "module", module, "error", err)
	}
}

// backfillDynamicModules seeds the 5 newly introduced RBAC modules once (only
// when zero rows exist in role_permissions for that module), so existing
// deployments transition seamlessly without overwriting later admin edits.
func backfillDynamicModules(db *gorm.DB) {
	var roles []domain.Role
	if err := db.Find(&roles).Error; err != nil || len(roles) == 0 {
		return
	}

	isOwnerOrAdmin := func(name string) bool {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "admin", "owner", "superadmin", "super_admin":
			return true
		}
		return false
	}
	isFinanceRole := func(name string) bool {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "accounting", "akuntan", "accountant", "finance":
			return true
		}
		return false
	}

	// 1. trade-invoices: Admin, Owner, Accounting, Finance, and any role with sales.can_view_prices = true
	if countModuleRows(db, "trade-invoices") == 0 {
		salesPriceRoles := make(map[uuid.UUID]bool)
		var salesPerms []domain.Permission
		_ = db.Where("module = ? AND can_view_prices = ?", "sales", true).Find(&salesPerms).Error
		for _, sp := range salesPerms {
			salesPriceRoles[sp.RoleID] = true
		}
		for _, r := range roles {
			if isOwnerOrAdmin(r.Name) || isFinanceRole(r.Name) || salesPriceRoles[r.ID] {
				upsertRolePerm(db, r.ID, "trade-invoices", true, false)
			}
		}
	}

	// 2. backup: Admin and Owner
	if countModuleRows(db, "backup") == 0 {
		for _, r := range roles {
			if isOwnerOrAdmin(r.Name) {
				upsertRolePerm(db, r.ID, "backup", true, false)
			}
		}
	}

	// 3. system-logs: Admin and Owner
	if countModuleRows(db, "system-logs") == 0 {
		for _, r := range roles {
			if isOwnerOrAdmin(r.Name) {
				upsertRolePerm(db, r.ID, "system-logs", true, false)
			}
		}
	}

	// 4. ai-assistant: full for Admin & Owner; view (chat) for other non-EMPLOYEE roles
	if countModuleRows(db, "ai-assistant") == 0 {
		for _, r := range roles {
			if isOwnerOrAdmin(r.Name) {
				upsertRolePerm(db, r.ID, "ai-assistant", true, false)
			} else if !strings.EqualFold(strings.TrimSpace(r.Name), "EMPLOYEE") {
				upsertRolePerm(db, r.ID, "ai-assistant", false, true)
			}
		}
	}

	// 5. final-doc-override: Admin and Owner
	if countModuleRows(db, "final-doc-override") == 0 {
		for _, r := range roles {
			if isOwnerOrAdmin(r.Name) {
				upsertRolePerm(db, r.ID, "final-doc-override", true, false)
			}
		}
	}
}

// NewModule initializes the RBAC module against the control-plane database.
func NewModule(db *gorm.DB, router fiber.Router, jwtSecret string) *Module {
	needsApproveBackfill := db.Migrator().HasTable(&domain.Permission{}) && !db.Migrator().HasColumn(&domain.Permission{}, "can_approve")
	needsPricesBackfill := db.Migrator().HasTable(&domain.Permission{}) && !db.Migrator().HasColumn(&domain.Permission{}, "can_view_prices")
	needsGranularBackfill := db.Migrator().HasTable(&domain.Permission{}) && !db.Migrator().HasColumn(&domain.Permission{}, "can_create")
	needsJobDescBackfill := db.Migrator().HasTable(&domain.Role{}) && !db.Migrator().HasColumn(&domain.Role{}, "job_description")

	if err := db.AutoMigrate(&domain.Role{}, &domain.Permission{}); err != nil {
		slog.Error("failed to migrate rbac schema", "error", err)
	}
	if needsJobDescBackfill {
		defaults := map[string]string{
			"Admin":   "Mengelola seluruh operasional sistem, pengaturan perusahaan, manajemen akun pengguna, peran (RBAC), serta pengawasan dan persetujuan penuh atas seluruh modul bisnis.",
			"Manager": "Mengelola operasional harian pada modul bisnis terkait, memantau transaksi dan laporan tim, serta melakukan peninjauan dan persetujuan dokumen operasional sesuai kewenangan.",
			"Staff":   "Menjalankan tugas operasional harian, mencatat dan memantau data sesuai modul yang ditugaskan, serta memastikan kepatuhan terhadap prosedur dan standar kerja perusahaan.",
		}
		for roleName, jobDesc := range defaults {
			if err := db.Exec(
				`UPDATE roles SET job_description = ? WHERE is_system = true AND name = ? AND COALESCE(job_description, '') = ''`,
				jobDesc, roleName,
			).Error; err != nil {
				slog.Error("failed to backfill role job description", "role", roleName, "error", err)
			}
		}
	}
	if needsApproveBackfill {
		if err := db.Exec(`UPDATE role_permissions SET can_approve = can_manage
			WHERE role_id IN (SELECT id FROM roles WHERE is_system = true AND name IN ('Admin', 'Manager'))`).Error; err != nil {
			slog.Error("failed to backfill rbac approve permissions", "error", err)
		}
	}
	if needsPricesBackfill {
		if err := db.Exec(`UPDATE role_permissions SET can_view_prices = true
			WHERE role_id IN (SELECT id FROM roles WHERE is_system = true AND name IN ('Admin', 'Manager'))`).Error; err != nil {
			slog.Error("failed to backfill rbac view prices permissions", "error", err)
		}
	}
	if needsGranularBackfill {
		if err := db.Exec(`UPDATE role_permissions SET 
			can_create = can_manage, 
			can_edit = can_manage, 
			can_submit = can_manage 
			WHERE can_manage = true`).Error; err != nil {
			slog.Error("failed to backfill granular permissions from can_manage", "error", err)
		}
		if err := db.Exec(`UPDATE role_permissions SET 
			can_delete = true,
			can_edit_prices = true
			WHERE role_id IN (SELECT id FROM roles WHERE is_system = true AND name = 'Admin')`).Error; err != nil {
			slog.Error("failed to backfill admin delete and price permissions", "error", err)
		}
		if err := db.Exec(`UPDATE role_permissions SET 
			can_delete = can_manage,
			can_edit_prices = can_manage
			WHERE role_id IN (SELECT id FROM roles WHERE is_system = true AND name = 'Manager')`).Error; err != nil {
			slog.Error("failed to backfill manager delete and price permissions", "error", err)
		}
	}

	backfillDynamicModules(db)

	repo := infrastructure.NewRBACRepository(db)
	uc := application.NewRBACUseCase(repo)
	handler := http.NewHandler(uc)

	resolveRBACAccess := func(userID uuid.UUID) (bool, []string, actor.ModulePermission) {
		roleIDs, err := repo.ListUserRoleIDs(context.Background(), userID)
		if err != nil || len(roleIDs) == 0 {
			return false, nil, actor.ModulePermission{}
		}
		names, merged, err := loadMergedPermissions(db, roleIDs)
		if err != nil {
			return true, names, actor.ModulePermission{}
		}
		return true, names, merged["rbac"]
	}

	handler.RegisterRoutes(router, jwtSecret, resolveRBACAccess)

	slog.Info("rbac module initialized")

	return &Module{
		Repo:    repo,
		UseCase: uc,
		Handler: handler,
	}
}
