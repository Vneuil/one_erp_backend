package customer

import (
	"context"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"

	"github.com/divinecoid/one-backend/internal/modules/customer/application"
	"github.com/divinecoid/one-backend/internal/modules/customer/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	"github.com/divinecoid/one-backend/internal/modules/customer/infrastructure"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "customer",
		Migrate: func(tenantDB *gorm.DB) error {
			return tenantDB.AutoMigrate(&domain.Customer{}, &domain.CustomerAddress{}, &domain.Country{}, &domain.City{})
		},
		Seed: func(tenantDB *gorm.DB) error {
			ctx := context.Background()
			countryRepo := infrastructure.NewCountryRepository(tenantDB)
			if err := application.NewCountryUseCase(countryRepo).SeedInitialData(ctx); err != nil {
				return err
			}
			if err := application.SeedCities(ctx, infrastructure.NewCityRepository(tenantDB), countryRepo); err != nil {
				return err
			}
			repo := infrastructure.NewCustomerRepository(tenantDB)
			uc := application.NewCustomerUseCase(repo, application.WithCountryRepo(countryRepo))
			return uc.SeedInitialData(ctx)
		},
	})

	handler := http.NewHandler()
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("customer module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
