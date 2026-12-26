// Package maintenance covers machine repair requests and weekly room checklists.
package maintenance

import (
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/maintenance/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/maintenance/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// NewModule registers the tenant schema and routes.
func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "maintenance",
		Migrate: func(tenantDB *gorm.DB) error {
			if err := tenantDB.AutoMigrate(&domain.Request{}, &domain.Checklist{}); err != nil {
				return err
			}
			for _, table := range []string{"maintenance_requests", "maintenance_checklists"} {
				if err := docseq.SyncTable(tenantDB, table, "document_no"); err != nil {
					return err
				}
			}
			return nil
		},
	})
	http.RegisterRoutes(router, jwtSecret, manager)
	slog.Info("maintenance module initialized (tenant-scoped)")
}
