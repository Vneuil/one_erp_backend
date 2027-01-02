package activitylog

import (
	"context"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/rbac"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, controlDB *gorm.DB) *Module {
	if controlDB != nil {
		if err := controlDB.AutoMigrate(&domain.ControlActivityLog{}); err != nil {
			slog.Warn("activitylog: failed to automigrate control_activity_logs", "error", err)
		}
	}

	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "activitylog",
		Migrate: func(tenantDB *gorm.DB) error {
			if err := tenantDB.AutoMigrate(&domain.ActivityLog{}, &domain.DataChangeNotificationRule{}); err != nil {
				return err
			}
			infrastructure.EnsureIndexes(tenantDB)
			return nil
		},
	})

	handler := http.NewHandler(func(ctx context.Context, companyID *uuid.UUID) []string {
		return ListCompanyRoles(ctx, controlDB, companyID)
	}, controlDB)
	handler.RegisterRoutes(router, jwtSecret, manager, rbac.RequireAdminOrOwner(controlDB))

	slog.Info("activity log module initialized (tenant-scoped, admin/owner only)")

	return &Module{
		Handler: handler,
	}
}
