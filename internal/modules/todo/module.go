// Package todo is the per-employee Todo List.
package todo

import (
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/todo/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/todo/domain"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// NewModule registers the tenant schema and routes. control is the database
// holding accounts and roles.
func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, control *gorm.DB, store storage.Storage) {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "todo",
		Migrate: func(tenantDB *gorm.DB) error {
			return tenantDB.AutoMigrate(&domain.Todo{}, &domain.Comment{}, &domain.Attachment{}, &domain.Revision{})
		},
	})
	http.NewHandler(control, store).RegisterRoutes(router, jwtSecret, manager)
	slog.Info("todo module initialized (tenant-scoped)")
}
