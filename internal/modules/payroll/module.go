package payroll

import (
	"context"
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"

	coopinfra "github.com/divinecoid/one-backend/internal/modules/cooperative/infrastructure"
	hrminfra "github.com/divinecoid/one-backend/internal/modules/hrm/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/payroll/application"
	"github.com/divinecoid/one-backend/internal/modules/payroll/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/payroll/domain"
	"github.com/divinecoid/one-backend/internal/modules/payroll/infrastructure"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, opts ...any) *Module {
	var store storage.Storage
	for _, o := range opts {
		if s, ok := o.(storage.Storage); ok {
			store = s
		}
	}

	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "payroll",
		Migrate: func(tenantDB *gorm.DB) error {
			return tenantDB.AutoMigrate(
				&domain.PayrollEntry{},
				&domain.PayrollPolicy{},
				&domain.PayrollConfig{},
				&domain.EmployeeAllowance{},
				&domain.ShipmentBonus{},
				&domain.TeladanReward{},
				&domain.CompanyRegulation{},
			)
		},
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewPayrollRepository(tenantDB)
			s3Repo := infrastructure.NewSprint3PayrollRepository(tenantDB)
			hrmRepo := hrminfra.NewHRMRepository(tenantDB)
			hrisRepo := hrminfra.NewHRISRepository(tenantDB)
			coopRepo := coopinfra.NewCooperativeRepository(tenantDB)
			uc := application.NewPayrollUseCase(repo, hrmRepo, coopRepo)
			if err := uc.SeedInitialData(context.Background()); err != nil {
				return err
			}
			svc := application.NewSprint3PayrollService(repo, s3Repo, hrmRepo, hrisRepo, nil, coopRepo, nil, nil, nil, store)
			return svc.SeedDefaultConfig(context.Background())
		},
	})

	handler := http.NewHandlerWithStore(store)
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("Payroll module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
