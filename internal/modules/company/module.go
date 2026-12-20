package company

import (
	"context"
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/company/application"
	"github.com/divinecoid/one-backend/internal/modules/company/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/company/domain"
	"github.com/divinecoid/one-backend/internal/modules/company/infrastructure"
	rbacDomain "github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	rbacInfra "github.com/divinecoid/one-backend/internal/modules/rbac/infrastructure"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Module encapsulates company dependencies
type Module struct {
	Repo    domain.CompanyRepository
	UseCase application.CompanyUseCase
	Handler *http.Handler
}

// SetProfileSyncer attaches a post-update callback (e.g. syncing TaxID into the tenant's tax_settings).
func (m *Module) SetProfileSyncer(fn func(ctx context.Context, c *domain.Company)) {
	m.UseCase.SetProfileSyncer(fn)
}

// NewModule initializes the company module, auto-migrates domain entities, and registers routes
func NewModule(db *gorm.DB, router fiber.Router, jwtSecret string, store storage.Storage) *Module {
	// Auto-migrate company table
	if err := db.AutoMigrate(&domain.Company{}); err != nil {
		slog.Error("failed to migrate company schema", "error", err)
	}

	repo := infrastructure.NewCompanyRepository(db)
	uc := application.NewCompanyUseCase(repo)
	handler := http.NewHandler(uc, store)
	rbacRepo := rbacInfra.NewRBACRepository(db)
	handler.SetCompanyPermissionChecker(func(ctx context.Context, userID uuid.UUID) bool {
		roleIDs, err := rbacRepo.ListUserRoleIDs(ctx, userID)
		if err != nil || len(roleIDs) == 0 {
			return false
		}
		perms, err := rbacRepo.ListPermissionsByRoleIDs(ctx, roleIDs)
		if err != nil {
			return false
		}
		merged := rbacDomain.MergeRolePermissions(rbacDomain.GroupPermissionsByRole(perms))
		p := merged["company"]
		return p.CanEdit || p.CanManage
	})

	handler.RegisterRoutes(router, jwtSecret)

	slog.Info("company module initialized")

	return &Module{
		Repo:    repo,
		UseCase: uc,
		Handler: handler,
	}
}
