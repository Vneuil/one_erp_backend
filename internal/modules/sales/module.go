package sales

import (
	"context"
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalInfra "github.com/divinecoid/one-backend/internal/modules/approval/infrastructure"
	currencyApp "github.com/divinecoid/one-backend/internal/modules/currency/application"
	currencyInfra "github.com/divinecoid/one-backend/internal/modules/currency/infrastructure"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	inventoryApp "github.com/divinecoid/one-backend/internal/modules/inventory/application"
	inventoryInfra "github.com/divinecoid/one-backend/internal/modules/inventory/infrastructure"
	productInfra "github.com/divinecoid/one-backend/internal/modules/product/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/sales/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/modules/sales/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, store storage.Storage) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "sales",
		Migrate: func(tenantDB *gorm.DB) error {
			return tenantDB.AutoMigrate(
				&domain.SalesOrder{}, &domain.SalesOrderLine{}, &domain.Quotation{}, &domain.QuotationLine{}, &domain.Invoice{}, &domain.Delivery{}, &domain.DeliveryLine{},
				&domain.SalesDownPayment{}, &domain.BillingTerm{}, &domain.SalesReturn{}, &domain.SalesReturnLine{},
				&domain.SalesOrderRevision{}, &domain.TradeInvoice{}, &domain.TradeInvoiceLine{},
				&domain.CustomerPO{}, &domain.CustomerPOLine{},
				&domain.PackingList{}, &domain.PackingListLine{},
			)
		},
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewSalesRepository(tenantDB)
			currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
			inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
			productRepo := productInfra.NewProductRepository(tenantDB)
			approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
			uc := application.NewSalesUseCase(repo, currencyApp.NewCurrencyUseCase(currencyRepo), inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo), approvalApp.NewApprovalUseCase(approvalRepo))
			return uc.SeedInitialData(docseq.WithDB(context.Background(), tenantDB))
		},
	})

	// Register a callback so that approving/rejecting a Sales Order from the
	// generic Approval Center ("/approval/requests/:id/approve") updates the
	// order's status and deducts stock exactly the way this module's own
	// "/sales/orders/:id/approve" endpoint would - see
	// application/callback.go. The factory is registered once at startup;
	// it is invoked per-request with that request's tenant DB.
	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.SalesOrderDocumentType,
		Module:              "sales",
		Label:               "Pesanan Penjualan (Sales Order / SO)",
		ShortCode:           "SO",
		RequiresAmountRange: true,
		BadgeTone:           "amber",
		DetailRoute:         "/sales/sales-orders?id={id}",
	})

	approvalApp.RegisterCallbackFactory(application.SalesOrderDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewSalesRepository(tenantDB)
		currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
		inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
		productRepo := productInfra.NewProductRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		ledger := financeApp.NewLedgerPoster(financeInfra.NewFinanceRepository(tenantDB))
		uc := application.NewSalesUseCase(
			repo,
			currencyApp.NewCurrencyUseCase(currencyRepo),
			inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo),
			approvalApp.NewApprovalUseCase(approvalRepo),
			application.WithLedger(ledger),
			application.WithProducts(productRepo),
		)
		return application.NewSalesOrderApprovalCallback(uc)
	})

	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.CustomerPODocumentType,
		Module:              "sales",
		Label:               "PO Masuk dari Pelanggan",
		ShortCode:           "POM",
		RequiresAmountRange: true,
		BadgeTone:           "amber",
		DetailRoute:         "/sales/customer-pos?id={id}",
	})

	approvalApp.RegisterCallbackFactory(application.CustomerPODocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewSalesRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		uc := application.NewSalesUseCase(
			repo,
			currencyApp.NewCurrencyUseCase(currencyInfra.NewCurrencyRepository(tenantDB)),
			inventoryApp.NewInventoryUseCase(inventoryInfra.NewInventoryRepository(tenantDB), productInfra.NewProductRepository(tenantDB)),
			approvalApp.NewApprovalUseCase(approvalRepo),
		)
		return application.NewCustomerPOApprovalCallback(uc)
	})

	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.SalesInvoiceDocumentType,
		Module:              "sales",
		Label:               "Faktur Penjualan (Sales Invoice)",
		ShortCode:           "INV",
		RequiresAmountRange: true,
		BadgeTone:           "emerald",
		DetailRoute:         "/sales/invoices?id={id}",
	})

	approvalApp.RegisterCallbackFactory(application.SalesInvoiceDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewSalesRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		ledger := financeApp.NewLedgerPoster(financeInfra.NewFinanceRepository(tenantDB))
		uc := application.NewSalesUseCase(
			repo,
			currencyApp.NewCurrencyUseCase(currencyInfra.NewCurrencyRepository(tenantDB)),
			inventoryApp.NewInventoryUseCase(inventoryInfra.NewInventoryRepository(tenantDB), productInfra.NewProductRepository(tenantDB)),
			approvalApp.NewApprovalUseCase(approvalRepo),
			application.WithLedger(ledger),
		)
		return application.NewSalesInvoiceApprovalCallback(uc)
	})

	handler := http.NewHandler(store)
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("sales module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
