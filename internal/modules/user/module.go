package user

import (
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/user/application"
	"github.com/divinecoid/one-backend/internal/modules/user/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/modules/user/infrastructure"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Module struct {
	Repo    domain.UserRepository
	UseCase application.UserUseCase
	Handler *http.Handler
}

// backfillUserRoles copies legacy users.role_id entries into user_roles idempotently
// using Go-generated UUIDs so it works across both Postgres and SQLite.
func backfillUserRoles(db *gorm.DB) {
	type pair struct {
		UserID uuid.UUID
		RoleID uuid.UUID
	}
	var users []pair
	if err := db.Table("users").
		Select("id AS user_id, role_id").
		Where("role_id IS NOT NULL AND deleted_at IS NULL").
		Scan(&users).Error; err != nil {
		slog.Warn("user_roles backfill: failed to read users", "error", err)
		return
	}
	for _, u := range users {
		if u.UserID == uuid.Nil || u.RoleID == uuid.Nil {
			continue
		}
		var count int64
		if err := db.Model(&domain.UserRoleAssignment{}).
			Unscoped().
			Where("user_id = ? AND role_id = ?", u.UserID, u.RoleID).
			Count(&count).Error; err != nil {
			continue
		}
		if count > 0 {
			continue
		}
		row := domain.UserRoleAssignment{
			UserID: u.UserID,
			RoleID: u.RoleID,
		}
		row.ID = uuid.New()
		if err := db.Create(&row).Error; err != nil {
			slog.Warn("user_roles backfill: insert failed", "user_id", u.UserID, "role_id", u.RoleID, "error", err)
		}
	}
}

// NewModule initializes the user module, auto-migrates domain entities, and registers routes
func NewModule(db *gorm.DB, router fiber.Router, jwtSecret string) *Module {
	// Auto-migrate user and multi-role join tables
	if err := db.AutoMigrate(&domain.User{}, &domain.UserRoleAssignment{}); err != nil {
		slog.Error("failed to migrate user schema", "error", err)
	}
	backfillUserRoles(db)

	repo := infrastructure.NewUserRepository(db)
	uc := application.NewUserUseCase(repo)
	handler := http.NewHandler(uc)

	handler.RegisterRoutes(router, jwtSecret)

	slog.Info("user module initialized")

	return &Module{
		Repo:    repo,
		UseCase: uc,
		Handler: handler,
	}
}

// SetEmployeeSyncer attaches the cross-module 1:1 Employee sync hook without creating
// an import cycle between modules/user and modules/hrm.
func (m *Module) SetEmployeeSyncer(s application.EmployeeSyncer) {
	if m != nil && m.Handler != nil {
		m.Handler.SetEmployeeSyncer(s)
	}
}

// SetStorage attaches the object storage backend used for per-user signatures.
func (m *Module) SetStorage(store storage.Storage) {
	if m != nil && m.Handler != nil {
		m.Handler.SetStorage(store)
	}
}
