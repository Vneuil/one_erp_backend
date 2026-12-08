package assets

import (
	"context"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalInfra "github.com/divinecoid/one-backend/internal/modules/approval/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/assets/application"
	"github.com/divinecoid/one-backend/internal/modules/assets/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	"github.com/divinecoid/one-backend/internal/modules/assets/infrastructure"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// Module is tenant-scoped: the assets schema lives in each company's own
// tenant database. Its migration+seed is registered once here (run at
// tenant-provision time), and each request resolves a fresh
// repository/use-case pair against the caller's tenant database.
type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "assets",
		Migrate: func(tenantDB *gorm.DB) error {
			if err := tenantDB.AutoMigrate(
				&domain.FixedAsset{},
				&domain.AssetCategory{},
				&domain.AssetDepreciationBook{},
				&domain.DepreciationPosting{},
				&domain.AssetReassessment{},
				&domain.AssetAuditLog{},
			); err != nil {
				return err
			}
			return backfillDepreciationBooks(tenantDB)
		},
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewAssetsRepository(tenantDB)
			uc := application.NewAssetsUseCase(repo)
			return uc.SeedInitialData(context.Background())
		},
	})

	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.AssetReassessmentDocumentType,
		Module:              "assets",
		Label:               "Penilaian Ulang Aktiva (Asset Reassessment)",
		ShortCode:           "RAS",
		RequiresAmountRange: true,
		BadgeTone:           "amber",
		DetailRoute:         "/assets/reassessments",
	})

	approvalApp.RegisterCallbackFactory(application.AssetReassessmentDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewAssetsRepository(tenantDB)
		ledger := financeApp.NewLedgerPoster(financeInfra.NewFinanceRepository(tenantDB))
		approvalUC := approvalApp.NewApprovalUseCase(approvalInfra.NewApprovalRepository(tenantDB))
		uc := application.NewAssetsUseCase(repo, application.WithLedger(ledger), application.WithApproval(approvalUC))
		return application.NewAssetReassessmentApprovalCallback(uc)
	})

	handler := http.NewHandler()
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("assets module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}

func backfillDepreciationBooks(tenantDB *gorm.DB) error {
	if err := tenantDB.Model(&domain.DepreciationPosting{}).
		Where("book_type IS NULL OR book_type = ''").
		Update("book_type", domain.BookTypeCommercial).Error; err != nil {
		return err
	}

	if tenantDB.Migrator().HasIndex(&domain.DepreciationPosting{}, "idx_dep_asset_period") {
		_ = tenantDB.Migrator().DropIndex(&domain.DepreciationPosting{}, "idx_dep_asset_period")
	}

	var assets []domain.FixedAsset
	if err := tenantDB.Find(&assets).Error; err != nil {
		return err
	}
	for _, a := range assets {
		var count int64
		if err := tenantDB.Model(&domain.AssetDepreciationBook{}).
			Where("asset_id = ? AND book_type = ?", a.ID, domain.BookTypeCommercial).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		months := a.UsefulLifeYears * 12
		if months <= 0 {
			months = 12
		}
		book := &domain.AssetDepreciationBook{
			TenantID:                a.TenantID,
			AssetID:                 a.ID,
			BookType:                domain.BookTypeCommercial,
			DepreciationMethod:      domain.MethodStraightLine,
			UsefulLifeMonths:        months,
			ResidualValue:           0,
			ResidualValueBasis:      domain.ResidualBasisZeroValue,
			DepreciationStartDate:   a.PurchaseDate,
			DepreciationFrequency:   domain.FrequencyMonthly,
			PostToGL:                true,
			AccumulatedDepreciation: a.AccumulatedDepreciation,
			CurrentBookValue:        a.CurrentBookValue,
		}
		if err := tenantDB.Create(book).Error; err != nil {
			return err
		}
	}
	return nil
}
