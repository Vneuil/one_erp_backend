package inventory

import (
	"context"
	"fmt"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/inventory/application"
	"github.com/divinecoid/one-backend/internal/modules/inventory/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/inventory/domain"
	"github.com/divinecoid/one-backend/internal/modules/inventory/infrastructure"
	productInfra "github.com/divinecoid/one-backend/internal/modules/product/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// Module is tenant-scoped: the inventory schema lives in each company's own
// tenant database. Its migration+seed is registered once here (run at
// tenant-provision time), and each request resolves a fresh
// repository/use-case pair against the caller's tenant database (see
// delivery/http.Handler.resolve for how the Product dependency is handled).
type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "inventory",
		Migrate: func(tenantDB *gorm.DB) error {
			if err := renameLegacyWarehouseCodes(tenantDB); err != nil {
				return err
			}
			return tenantDB.AutoMigrate(
				&domain.Warehouse{},
				&domain.StockLevel{},
				&domain.StockMovement{},
				&domain.StockBatch{},
				&domain.StockTransfer{},
				&domain.StockOpname{},
				&domain.StockOpnameLine{},
				&domain.StockDocument{},
				&domain.StockDocumentLine{},
				&domain.RawMaterialStockEntry{},
				&domain.RawMaterialStockLog{},
			)
		},
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewInventoryRepository(tenantDB)
			productRepo := productInfra.NewProductRepository(tenantDB)
			uc := application.NewInventoryUseCase(repo, productRepo)
			return uc.SeedInitialData(docseq.WithDB(context.Background(), tenantDB))
		},
	})

	handler := http.NewHandler()
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("inventory module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}

// renameLegacyWarehouseCodes moves older warehouse codes (the demo WH-CKR /
// WH-SBY and the later "GDG NN" scheme) onto the WH-NN scheme. It only renames
// when the target code is free and the table already exists, so it is safe to
// run on every migrate.
func renameLegacyWarehouseCodes(db *gorm.DB) error {
	if !db.Migrator().HasTable(&domain.Warehouse{}) {
		return nil
	}
	renames := [][2]string{{"WH-CKR", "WH-01"}, {"WH-SBY", "WH-02"}}
	for i := 1; i <= 99; i++ {
		renames = append(renames, [2]string{fmt.Sprintf("GDG %02d", i), fmt.Sprintf("WH-%02d", i)})
	}
	for _, r := range renames {
		if err := db.Exec(
			"UPDATE inventory_warehouses SET code = ? WHERE code = ? AND NOT EXISTS (SELECT 1 FROM inventory_warehouses WHERE code = ?)",
			r[1], r[0], r[1],
		).Error; err != nil {
			return err
		}
	}
	return nil
}
