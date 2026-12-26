package product

import (
	"context"
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"

	"github.com/divinecoid/one-backend/internal/modules/product/application"
	"github.com/divinecoid/one-backend/internal/modules/product/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/modules/product/infrastructure"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, store ...storage.Storage) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "product",
		Migrate: func(tenantDB *gorm.DB) error {
			if err := tenantDB.AutoMigrate(&domain.Product{}, &domain.ProductCategory{}, &domain.UnitOfMeasure{}, &domain.Certification{}); err != nil {
				return err
			}
			// "Jasa" was briefly a Kategori 2 value; it is now the product type.
			return tenantDB.Model(&domain.Product{}).Where("item_type = ?", "JS").
				Updates(map[string]any{"product_type": "jasa", "item_type": ""}).Error
		},
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewProductRepository(tenantDB)
			uc := application.NewProductUseCase(repo)
			return uc.SeedInitialData(context.Background())
		},
	})

	var s storage.Storage
	if len(store) > 0 {
		s = store[0]
	}
	handler := http.NewHandler(s)
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("product module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
