package http

import (
	"context"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalInfra "github.com/divinecoid/one-backend/internal/modules/approval/infrastructure"
	bankingInfra "github.com/divinecoid/one-backend/internal/modules/banking/infrastructure"
	currencyApp "github.com/divinecoid/one-backend/internal/modules/currency/application"
	currencyInfra "github.com/divinecoid/one-backend/internal/modules/currency/infrastructure"
	inventoryApp "github.com/divinecoid/one-backend/internal/modules/inventory/application"
	inventoryInfra "github.com/divinecoid/one-backend/internal/modules/inventory/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/procurement/application"
	"github.com/divinecoid/one-backend/internal/modules/procurement/infrastructure"
	productInfra "github.com/divinecoid/one-backend/internal/modules/product/infrastructure"
	salesInfra "github.com/divinecoid/one-backend/internal/modules/sales/infrastructure"
	supplierInfra "github.com/divinecoid/one-backend/internal/modules/supplier/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type Handler struct {
	store storage.Storage
}

func NewHandler(store ...storage.Storage) *Handler {
	var s storage.Storage
	if len(store) > 0 {
		s = store[0]
	}
	return &Handler{store: s}
}

func parseID(c *fiber.Ctx, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(param))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid " + param + " format")
	}
	return id, nil
}

// resolve builds a use-case bound to the caller's own tenant database. The
// schema is migrated and seeded once, at tenant-provision time (see
// module.go's registration with foundation/tenant.RegisterSchema).
func (h *Handler) resolve(c *fiber.Ctx) (application.ProcurementUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewProcurementRepository(tenantDB)
	approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
	approvalUC := approvalApp.NewApprovalUseCase(approvalRepo)
	for docType, cb := range approvalApp.BuildCallbacks(tenantDB) {
		approvalUC.RegisterCallback(docType, cb)
	}
	inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
	productRepo := productInfra.NewProductRepository(tenantDB)
	inventoryUC := inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo)
	currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
	currencyUC := currencyApp.NewCurrencyUseCase(currencyRepo)
	finRepo := financeInfra.NewFinanceRepository(tenantDB)
	ledger := financeApp.NewLedgerPoster(finRepo)
	cashBank := financeApp.NewCashBankService(finRepo, bankingInfra.NewCashBankAccountResolver(tenantDB), currencyInfra.NewExchangeRateProvider(tenantDB))
	salesRepo := salesInfra.NewSalesRepository(tenantDB)
	supplierRepo := supplierInfra.NewSupplierRepository(tenantDB)
	certRepo := supplierInfra.NewCertificateRepository(tenantDB)
	return application.NewProcurementUseCase(
		repo,
		approvalUC,
		inventoryUC,
		currencyUC,
		application.WithLedger(ledger),
		application.WithCashBank(cashBank),
		application.WithProductRepo(productRepo),
		application.WithSalesRepo(salesRepo),
		application.WithSupplierRepo(supplierRepo),
		application.WithCertificateRepo(certRepo),
	), nil
}

// actorFromRequest builds an ApprovalActionDTO from the caller's JWT claims,
// so approve/reject handlers don't need the client to supply identity.
func actorFromRequest(c *fiber.Ctx, comments string) application.ApprovalActionDTO {
	claims := middleware.CurrentUser(c)
	dto := application.ApprovalActionDTO{Comments: comments}
	if claims != nil {
		if name := actor.DisplayNameFrom(c.UserContext()); name != "" {
			dto.ActorName = name
		} else {
			dto.ActorName = claims.Email
		}
		dto.ActorRole = claims.Role
	}
	return dto
}

func (h *Handler) ctx(c *fiber.Ctx) context.Context {
	return tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
}

// Purchase requests

func (h *Handler) CreatePurchaseRequest(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreatePurchaseRequestDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	// RequestedBy is never trusted from the client - it's always the
	// authenticated caller, matching what "Requested By" shows in the UI.
	if claims := middleware.CurrentUser(c); claims != nil {
		dto.RequestedBy = claims.Email
	}
	pr, err := uc.CreatePurchaseRequest(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Purchase request created successfully", pr)
}

func (h *Handler) GetPurchaseRequestByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	pr, err := uc.GetPurchaseRequestByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase request retrieved successfully", pr)
}

func (h *Handler) ListPurchaseRequests(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListPurchaseRequests(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Purchase requests retrieved successfully", items, meta)
}

func (h *Handler) SubmitPurchaseRequest(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	pr, err := uc.SubmitPurchaseRequest(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase request submitted successfully", pr)
}

func (h *Handler) UpdatePurchaseRequest(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdatePurchaseRequestDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	pr, err := uc.UpdatePurchaseRequest(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase request updated successfully", pr)
}

func (h *Handler) DeletePurchaseRequest(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeletePurchaseRequest(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Purchase request deleted successfully", nil)
}

func (h *Handler) DeletePurchaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeletePurchaseOrder(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Pesanan Pembelian berhasil dihapus", nil)
}

func (h *Handler) ApprovePurchaseRequest(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	pr, err := uc.ApprovePurchaseRequest(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase request approved successfully", pr)
}

func (h *Handler) RejectPurchaseRequest(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	pr, err := uc.RejectPurchaseRequest(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase request rejected successfully", pr)
}

// Purchase orders

func (h *Handler) CreatePurchaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreatePurchaseOrderDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	po, err := uc.CreatePurchaseOrder(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Purchase order created successfully", po)
}

func (h *Handler) GetPurchaseOrderByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	po, err := uc.GetPurchaseOrderByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase order retrieved successfully", po)
}

func (h *Handler) UpdatePurchaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdatePurchaseOrderDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	po, err := uc.UpdatePurchaseOrder(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase order updated successfully", po)
}

func (h *Handler) SetPurchaseOrderSupplierRef(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto struct {
		SupplierRefNo string `json:"supplierRefNo"`
	}
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	po, err := uc.SetPurchaseOrderSupplierRef(h.ctx(c), id, dto.SupplierRefNo)
	if err != nil {
		return err
	}
	return response.OK(c, "Supplier reference updated successfully", po)
}

func (h *Handler) SubmitPurchaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	po, err := uc.SubmitPurchaseOrder(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase order submitted successfully", po)
}

func (h *Handler) GetLastPOPrice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	supplierIDStr := c.Query("supplierId")
	productIDStr := c.Query("productId")

	if supplierIDStr == "" || productIDStr == "" {
		return apperrors.NewBadRequest("supplierId and productId query parameters are required")
	}

	supplierID, err := uuid.Parse(supplierIDStr)
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplierId")
	}
	productID, err := uuid.Parse(productIDStr)
	if err != nil {
		return apperrors.NewBadRequest("Invalid productId")
	}

	price, err := uc.GetLastPOPrice(h.ctx(c), supplierID, productID)
	if err != nil {
		return err
	}

	return response.OK(c, "Last PO price retrieved successfully", fiber.Map{
		"supplierId": supplierID,
		"productId":  productID,
		"lastPrice":  price,
	})
}

// GetLastPurchasePrice returns the latest price per base unit of a product.
func (h *Handler) GetLastPurchasePrice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	productID, err := uuid.Parse(c.Query("productId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid productId")
	}
	price, err := uc.GetLastPurchasePrice(h.ctx(c), productID)
	if err != nil {
		return err
	}
	return response.OK(c, "Last purchase price retrieved successfully", fiber.Map{"productId": productID, "lastPrice": price})
}

func (h *Handler) DeletePurchaseInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeletePurchaseInvoice(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Tagihan Pembelian berhasil dihapus", nil)
}

func (h *Handler) ListPurchaseOrders(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListPurchaseOrders(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Purchase orders retrieved successfully", items, meta)
}

func (h *Handler) ApprovePurchaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	po, err := uc.ApprovePurchaseOrder(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase order approved successfully", po)
}

func (h *Handler) RejectPurchaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	po, err := uc.RejectPurchaseOrder(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase order rejected successfully", po)
}

func (h *Handler) CancelPurchaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	po, err := uc.CancelPurchaseOrder(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase order cancelled successfully", po)
}

// Goods receipts

func (h *Handler) CreateGoodsReceipt(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateGoodsReceiptDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	// ReceivedBy is never trusted from the client - it's always the
	// authenticated caller, matching what "Received By" shows in the UI.
	if claims := middleware.CurrentUser(c); claims != nil {
		dto.ReceivedBy = claims.Email
	}
	gr, err := uc.CreateGoodsReceipt(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Goods receipt created successfully", gr)
}

func (h *Handler) GetGoodsReceiptByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	gr, err := uc.GetGoodsReceiptByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Goods receipt retrieved successfully", gr)
}

func (h *Handler) UpdateGoodsReceipt(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateGoodsReceiptDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	gr, err := uc.UpdateGoodsReceipt(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Goods receipt updated successfully", gr)
}

func (h *Handler) GenerateBagEntries(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.GenerateBagEntriesDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.GenerateBagEntries(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Bag entries generated successfully", res)
}

func (h *Handler) SaveBagEntries(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.SaveBagEntriesDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.SaveBagEntries(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Bag entries saved successfully", res)
}

func (h *Handler) ConfirmGoodsReceipt(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	gr, err := uc.ConfirmGoodsReceipt(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Goods receipt confirmed successfully", gr)
}

func (h *Handler) ListGoodsReceipts(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListGoodsReceipts(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Goods receipts retrieved successfully", items, meta)
}

// Purchase invoices

func (h *Handler) CreatePurchaseInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreatePurchaseInvoiceDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	inv, err := uc.CreatePurchaseInvoice(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Purchase invoice created successfully", inv)
}

func (h *Handler) GetPurchaseInvoiceByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	inv, err := uc.GetPurchaseInvoiceByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase invoice retrieved successfully", inv)
}

func (h *Handler) UpdatePurchaseInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdatePurchaseInvoiceDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	inv, err := uc.UpdatePurchaseInvoice(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase invoice updated successfully", inv)
}

func (h *Handler) SubmitPurchaseInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	inv, err := uc.SubmitPurchaseInvoice(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase invoice submitted for approval", inv)
}

func (h *Handler) ApprovePurchaseInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	inv, err := uc.ApprovePurchaseInvoice(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase invoice approved", inv)
}

func (h *Handler) RejectPurchaseInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	inv, err := uc.RejectPurchaseInvoice(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase invoice rejected", inv)
}

func (h *Handler) ListPurchaseInvoices(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListPurchaseInvoices(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Purchase invoices retrieved successfully", items, meta)
}

func (h *Handler) RecordInvoicePayment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.RecordInvoicePaymentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	inv, err := uc.RecordInvoicePayment(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Payment recorded successfully", inv)
}

func (h *Handler) ListInvoicePayments(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	items, err := uc.ListInvoicePayments(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Riwayat pembayaran invoice pembelian berhasil dimuat", items)
}

func (h *Handler) CancelInvoicePayment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	voucherID, err := parseID(c, "voucherId")
	if err != nil {
		return err
	}
	var dto application.CancelInvoicePaymentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	inv, err := uc.CancelInvoicePayment(h.ctx(c), id, voucherID, dto.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Pembayaran invoice pembelian berhasil dibatalkan", inv)
}

// Purchase down payments

func (h *Handler) CreateDownPayment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateDownPaymentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	dp, err := uc.CreateDownPayment(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Down payment recorded successfully", dp)
}

func (h *Handler) ListDownPayments(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListDownPayments(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Down payments retrieved successfully", items, meta)
}

// Purchase returns

func (h *Handler) CreatePurchaseReturn(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreatePurchaseReturnDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ret, err := uc.CreatePurchaseReturn(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Purchase return created successfully", ret)
}

func (h *Handler) GetPurchaseReturnByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	ret, err := uc.GetPurchaseReturnByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Purchase return retrieved successfully", ret)
}

func (h *Handler) ListPurchaseReturns(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListPurchaseReturns(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Purchase returns retrieved successfully", items, meta)
}

// Invoice receipts

func (h *Handler) CreateInvoiceReceipt(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateInvoiceReceiptDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ir, err := uc.CreateInvoiceReceipt(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Invoice receipt created successfully", ir)
}

func (h *Handler) GetInvoiceReceiptByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	ir, err := uc.GetInvoiceReceiptByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice receipt retrieved successfully", ir)
}

func (h *Handler) ListInvoiceReceipts(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListInvoiceReceipts(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Invoice receipts retrieved successfully", items, meta)
}

func (h *Handler) ListSupplierUnitSizes(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	supplierID, err := uuid.Parse(c.Query("supplierId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplierId")
	}
	items, err := uc.ListSupplierUnitSizes(h.ctx(c), supplierID)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to list supplier unit sizes")
	}
	return response.OK(c, "Supplier unit sizes retrieved successfully", items)
}

func (h *Handler) SaveSupplierUnitSize(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.SupplierUnitSizeDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.SaveSupplierUnitSize(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Supplier unit size saved successfully", item)
}

func (h *Handler) DeleteSupplierUnitSize(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	supplierID, err := uuid.Parse(c.Query("supplierId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplierId")
	}
	productID, err := uuid.Parse(c.Query("productId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid productId")
	}
	if err := uc.DeleteSupplierUnitSize(h.ctx(c), supplierID, productID); err != nil {
		return err
	}
	return response.OK(c, "Supplier unit size deleted successfully", nil)
}
