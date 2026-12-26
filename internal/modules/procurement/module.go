package procurement

import (
	"context"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/foundation/storage"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalInfra "github.com/divinecoid/one-backend/internal/modules/approval/infrastructure"
	currencyApp "github.com/divinecoid/one-backend/internal/modules/currency/application"
	currencyInfra "github.com/divinecoid/one-backend/internal/modules/currency/infrastructure"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	inventoryApp "github.com/divinecoid/one-backend/internal/modules/inventory/application"
	inventoryInfra "github.com/divinecoid/one-backend/internal/modules/inventory/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/procurement/application"
	"github.com/divinecoid/one-backend/internal/modules/procurement/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/divinecoid/one-backend/internal/modules/procurement/infrastructure"
	productInfra "github.com/divinecoid/one-backend/internal/modules/product/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, store ...storage.Storage) *Module {
	var objectStore storage.Storage
	if len(store) > 0 {
		objectStore = store[0]
	}
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "procurement",
		Migrate: func(tenantDB *gorm.DB) error {
			return tenantDB.AutoMigrate(
				&domain.PurchaseRequest{},
				&domain.PurchaseRequestLine{},
				&domain.SupplierUnitSize{},
				&domain.PurchaseOrder{},
				&domain.PurchaseOrderLine{},
				&domain.GoodsReceipt{},
				&domain.GoodsReceiptLine{},
				&domain.GoodsReceiptBagEntry{},
				&domain.PurchaseInvoice{},
				&domain.PurchaseDownPayment{},
				&domain.PurchaseReturn{},
				&domain.PurchaseReturnLine{},
				&domain.InvoiceReceipt{},
				&domain.InvoiceReceiptLine{},
				&domain.ProcurementDocument{},
			)
		},
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewProcurementRepository(tenantDB)
			approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
			inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
			productRepo := productInfra.NewProductRepository(tenantDB)
			currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
			uc := application.NewProcurementUseCase(repo, approvalApp.NewApprovalUseCase(approvalRepo), inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo), currencyApp.NewCurrencyUseCase(currencyRepo))
			return uc.SeedInitialData(docseq.WithDB(context.Background(), tenantDB))
		},
	})

	// Register a callback so that approving/rejecting a Purchase Order from
	// the generic Approval Center ("/approval/requests/:id/approve") updates
	// the PO's status exactly the way this module's own
	// "/procurement/purchase-orders/:id/approve" endpoint would - see
	// application/callback.go. The factory is registered once at startup;
	// it is invoked per-request with that request's tenant DB.
	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.PurchaseOrderDocumentType,
		Module:              "procurement",
		Label:               "Pesanan Pembelian (Purchase Order / PO)",
		ShortCode:           "PO",
		RequiresAmountRange: true,
		BadgeTone:           "purple",
		DetailRoute:         "/procurement/purchase-orders?id={id}",
	})
	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.PurchaseRequestDocumentType,
		Module:              "procurement",
		Label:               "Permintaan Pembelian (Purchase Request / PR)",
		ShortCode:           "PR",
		RequiresAmountRange: true,
		BadgeTone:           "blue",
		DetailRoute:         "/procurement/purchase-requests?id={id}",
	})
	approvalApp.RegisterDocumentType(approvalApp.DocumentTypeDescriptor{
		Code:                application.PurchaseInvoiceDocumentType,
		Module:              "procurement",
		Label:               "Faktur Pembelian (Purchase Invoice)",
		ShortCode:           "PINV",
		RequiresAmountRange: true,
		BadgeTone:           "teal",
		DetailRoute:         "/procurement/purchase-invoices?id={id}",
	})

	approvalApp.RegisterCallbackFactory(application.PurchaseOrderDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewProcurementRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
		productRepo := productInfra.NewProductRepository(tenantDB)
		currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
		uc := application.NewProcurementUseCase(repo, approvalApp.NewApprovalUseCase(approvalRepo), inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo), currencyApp.NewCurrencyUseCase(currencyRepo), application.WithProductRepo(productRepo))
		return application.NewPurchaseOrderApprovalCallback(uc)
	})

	approvalApp.RegisterCallbackFactory(application.PurchaseRequestDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewProcurementRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
		productRepo := productInfra.NewProductRepository(tenantDB)
		currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
		uc := application.NewProcurementUseCase(repo, approvalApp.NewApprovalUseCase(approvalRepo), inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo), currencyApp.NewCurrencyUseCase(currencyRepo), application.WithProductRepo(productRepo))
		return application.NewPurchaseRequestApprovalCallback(uc)
	})

	approvalApp.RegisterCallbackFactory(application.PurchaseInvoiceDocumentType, func(tenantDB *gorm.DB) approvalApp.DocumentStatusCallback {
		repo := infrastructure.NewProcurementRepository(tenantDB)
		approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
		inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
		productRepo := productInfra.NewProductRepository(tenantDB)
		currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
		ledger := financeApp.NewLedgerPoster(financeInfra.NewFinanceRepository(tenantDB))
		uc := application.NewProcurementUseCase(repo, approvalApp.NewApprovalUseCase(approvalRepo), inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo), currencyApp.NewCurrencyUseCase(currencyRepo), application.WithLedger(ledger))
		return application.NewPurchaseInvoiceApprovalCallback(uc)
	})

	handler := http.NewHandler(objectStore)
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("procurement module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
