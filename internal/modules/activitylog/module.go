package activitylog

import (
	"context"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, controlDB *gorm.DB) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "activitylog",
		Migrate: func(tenantDB *gorm.DB) error {
			return tenantDB.AutoMigrate(&domain.ActivityLog{}, &domain.DataChangeNotificationRule{})
		},
	})

	handler := http.NewHandler(func(ctx context.Context, companyID *uuid.UUID) []string {
		return ListCompanyRoles(ctx, controlDB, companyID)
	})
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("activity log module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
