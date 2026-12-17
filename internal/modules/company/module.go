package company

import (
	"context"
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/company/application"
	"github.com/divinecoid/one-backend/internal/modules/company/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/company/domain"
	"github.com/divinecoid/one-backend/internal/modules/company/infrastructure"
	"github.com/gofiber/fiber/v2"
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

	handler.RegisterRoutes(router, jwtSecret)

	slog.Info("company module initialized")

	return &Module{
		Repo:    repo,
		UseCase: uc,
		Handler: handler,
	}
}
