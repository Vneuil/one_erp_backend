package http

import (
	"context"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalInfra "github.com/divinecoid/one-backend/internal/modules/approval/infrastructure"
	bankingInfra "github.com/divinecoid/one-backend/internal/modules/banking/infrastructure"
	currencyApp "github.com/divinecoid/one-backend/internal/modules/currency/application"
	currencyInfra "github.com/divinecoid/one-backend/internal/modules/currency/infrastructure"
	customerInfra "github.com/divinecoid/one-backend/internal/modules/customer/infrastructure"
	inventoryApp "github.com/divinecoid/one-backend/internal/modules/inventory/application"
	inventoryInfra "github.com/divinecoid/one-backend/internal/modules/inventory/infrastructure"
	productInfra "github.com/divinecoid/one-backend/internal/modules/product/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/sales/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type Handler struct {
	store storage.Storage
}

func NewHandler(store storage.Storage) *Handler {
	return &Handler{store: store}
}

// resolve builds a use-case bound to the caller's own tenant database. The
// schema is migrated and seeded once, at tenant-provision time (see
// module.go's registration with foundation/tenant.RegisterSchema).
func (h *Handler) resolve(c *fiber.Ctx) (application.SalesUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewSalesRepository(tenantDB)
	currencyRepo := currencyInfra.NewCurrencyRepository(tenantDB)
	currencyUC := currencyApp.NewCurrencyUseCase(currencyRepo)
	inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
	productRepo := productInfra.NewProductRepository(tenantDB)
	inventoryUC := inventoryApp.NewInventoryUseCase(inventoryRepo, productRepo)
	approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
	approvalUC := approvalApp.NewApprovalUseCase(approvalRepo)
	for docType, cb := range approvalApp.BuildCallbacks(tenantDB) {
		approvalUC.RegisterCallback(docType, cb)
	}
	finRepo := financeInfra.NewFinanceRepository(tenantDB)
	ledger := financeApp.NewLedgerPoster(finRepo)
	cashBank := financeApp.NewCashBankService(finRepo, bankingInfra.NewCashBankAccountResolver(tenantDB), currencyInfra.NewExchangeRateProvider(tenantDB))
	customerRepo := customerInfra.NewCustomerRepository(tenantDB)
	return application.NewSalesUseCase(repo, currencyUC, inventoryUC, approvalUC, application.WithLedger(ledger), application.WithCashBank(cashBank), application.WithProducts(productRepo), application.WithCustomers(customerRepo)), nil
}

// actorFromRequest builds a SalesApprovalActionDTO from the caller's JWT
// claims, so approve/reject handlers don't need the client to supply
// identity - mirrors procurement's actorFromRequest.
func actorFromRequest(c *fiber.Ctx, comments string) application.SalesApprovalActionDTO {
	claims := middleware.CurrentUser(c)
	dto := application.SalesApprovalActionDTO{Comments: comments}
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

// ctx returns the request context with the active Tenant ID (see
// modules/workspace) attached, so tenant-aware repository queries can read
// it via tenantctx.FromContext without every usecase method needing an
// extra parameter. A nil tenant ID (the common case) means "no filter".
func (h *Handler) ctx(c *fiber.Ctx) context.Context {
	return tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
}

func (h *Handler) CreateOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateSalesOrderDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}

	order, err := uc.CreateOrder(h.ctx(c), dto)
	if err != nil {
		return err
	}

	return response.Created(c, "Sales order created successfully", order)
}

func (h *Handler) GetOrderByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid order ID format")
	}

	order, err := uc.GetOrderByID(h.ctx(c), id)
	if err != nil {
		return err
	}

	return response.OK(c, "Sales order retrieved successfully", order)
}

func (h *Handler) ListOrders(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}

	orders, meta, err := uc.ListOrders(h.ctx(c), query)
	if err != nil {
		return err
	}
	if st := strings.ToLower(strings.TrimSpace(c.Query("saleType"))); st == "local" || st == "export" {
		filtered := make([]application.SalesOrderResponseDTO, 0, len(orders))
		for _, o := range orders {
			ost := strings.ToLower(strings.TrimSpace(o.SaleType))
			if ost == "" {
				if o.Currency != "" && !strings.EqualFold(o.Currency, "IDR") {
					ost = "export"
				} else {
					ost = "local"
				}
			}
			if ost == st {
				filtered = append(filtered, o)
			}
		}
		orders = filtered
		meta.TotalItems = int64(len(filtered))
	}

	return response.SuccessWithMeta(c, fiber.StatusOK, "Sales orders retrieved successfully", orders, meta)
}

func (h *Handler) UpdateOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid order ID format")
	}

	var dto application.UpdateSalesOrderDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}

	order, err := uc.UpdateOrder(h.ctx(c), id, dto)
	if err != nil {
		return err
	}

	return response.OK(c, "Sales order updated successfully", order)
}

func (h *Handler) DeleteOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid order ID format")
	}
	if err := uc.DeleteOrder(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Sales Order berhasil dihapus", nil)
}

func (h *Handler) SubmitOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid order ID format")
	}
	order, err := uc.SubmitOrder(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Sales order submitted successfully", order)
}

func (h *Handler) ApproveOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid order ID format")
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)

	order, err := uc.ApproveOrder(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}

	return response.OK(c, "Sales order approved successfully", order)
}

func (h *Handler) RejectOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid order ID format")
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)

	order, err := uc.RejectOrder(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}

	return response.OK(c, "Sales order rejected successfully", order)
}

func (h *Handler) CreateQuotation(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateQuotationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}

	quo, err := uc.CreateQuotation(h.ctx(c), dto)
	if err != nil {
		return err
	}

	return response.Created(c, "Quotation created successfully", quo)
}

func (h *Handler) ListQuotations(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}

	quotations, meta, err := uc.ListQuotations(h.ctx(c), query)
	if err != nil {
		return err
	}

	return response.SuccessWithMeta(c, fiber.StatusOK, "Quotations retrieved successfully", quotations, meta)
}

func (h *Handler) GetQuotationByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid quotation ID")
	}

	quo, err := uc.GetQuotationByID(h.ctx(c), id)
	if err != nil {
		return err
	}

	return response.OK(c, "Quotation retrieved successfully", quo)
}

func (h *Handler) UpdateQuotation(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid quotation ID")
	}

	var dto application.UpdateQuotationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}

	quo, err := uc.UpdateQuotation(h.ctx(c), id, dto)
	if err != nil {
		return err
	}

	return response.OK(c, "Quotation updated successfully", quo)
}

func (h *Handler) CancelQuotation(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid quotation ID format")
	}

	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.BodyParser(&req)

	quo, err := uc.CancelQuotation(h.ctx(c), id, req.Reason)
	if err != nil {
		return err
	}

	return response.OK(c, "Quotation cancelled successfully", quo)
}

func (h *Handler) ConvertQuotationToOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid quotation ID format")
	}

	order, err := uc.ConvertQuotationToOrder(h.ctx(c), id)
	if err != nil {
		return err
	}

	return response.Created(c, "Quotation converted to sales order successfully", order)
}

func (h *Handler) CreateInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateInvoiceDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}

	inv, err := uc.CreateInvoice(h.ctx(c), dto)
	if err != nil {
		return err
	}

	return response.Created(c, "Invoice created successfully", inv)
}

func (h *Handler) ListInvoices(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}

	invoices, meta, err := uc.ListInvoices(h.ctx(c), query)
	if err != nil {
		return err
	}
	if st := strings.ToLower(strings.TrimSpace(c.Query("saleType"))); st == "local" || st == "export" {
		filtered := make([]application.InvoiceResponseDTO, 0, len(invoices))
		for _, inv := range invoices {
			ist := strings.ToLower(strings.TrimSpace(inv.SaleType))
			if ist == "" {
				if inv.Currency != "" && !strings.EqualFold(inv.Currency, "IDR") {
					ist = "export"
				} else {
					ist = "local"
				}
			}
			if ist == st {
				filtered = append(filtered, inv)
			}
		}
		invoices = filtered
		meta.TotalItems = int64(len(filtered))
	}

	return response.SuccessWithMeta(c, fiber.StatusOK, "Invoices retrieved successfully", invoices, meta)
}

func (h *Handler) GetInvoicePrintPackage(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	pkg, err := uc.GetInvoicePrintPackage(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice print package retrieved successfully", pkg)
}

func (h *Handler) GetInvoiceByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	inv, err := uc.GetInvoiceByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice retrieved successfully", inv)
}

func (h *Handler) UpdateInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	var dto application.UpdateInvoiceDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	inv, err := uc.UpdateInvoice(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice updated successfully", inv)
}

func (h *Handler) SubmitInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	inv, err := uc.SubmitInvoice(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice submitted for approval", inv)
}

func (h *Handler) ApproveInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	inv, err := uc.ApproveInvoice(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice approved", inv)
}

func (h *Handler) RejectInvoice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	inv, err := uc.RejectInvoice(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice rejected", inv)
}

func (h *Handler) RecordInvoicePayment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}

	var dto application.RecordSalesPaymentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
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
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	items, err := uc.ListInvoicePayments(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Riwayat pembayaran invoice berhasil dimuat", items)
}

func (h *Handler) CancelInvoicePayment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	voucherID, err := uuid.Parse(c.Params("voucherId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid voucher ID format")
	}
	var dto application.CancelInvoicePaymentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	inv, err := uc.CancelInvoicePayment(h.ctx(c), id, voucherID, dto.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Pembayaran invoice berhasil dibatalkan", inv)
}

func (h *Handler) CreateDelivery(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateDeliveryDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}

	d, err := uc.CreateDelivery(h.ctx(c), dto)
	if err != nil {
		return err
	}

	return response.Created(c, "Delivery created successfully", d)
}

func (h *Handler) ListDeliveries(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}

	deliveries, meta, err := uc.ListDeliveries(h.ctx(c), query)
	if err != nil {
		return err
	}
	if rawSO := strings.TrimSpace(c.Query("salesOrderId")); rawSO != "" {
		if soID, err := uuid.Parse(rawSO); err == nil {
			filtered := make([]application.DeliveryResponseDTO, 0, len(deliveries))
			for _, d := range deliveries {
				if d.SalesOrderID != nil && *d.SalesOrderID == soID {
					filtered = append(filtered, d)
				}
			}
			deliveries = filtered
			meta.TotalItems = int64(len(filtered))
		}
	}

	return response.SuccessWithMeta(c, fiber.StatusOK, "Deliveries retrieved successfully", deliveries, meta)
}

// Sales down payments

func (h *Handler) CreateDownPayment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateSalesDownPaymentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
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

func (h *Handler) ApplyDownPayment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid down payment ID format")
	}

	var dto application.ApplySalesDownPaymentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	dp, err := uc.ApplyDownPayment(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Down payment applied to invoice successfully", dp)
}

// Sales returns

func (h *Handler) CreateSalesReturn(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateSalesReturnDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	ret, err := uc.CreateSalesReturn(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Sales return created successfully", ret)
}

func (h *Handler) GetSalesReturnByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid return ID format")
	}
	ret, err := uc.GetSalesReturnByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Sales return retrieved successfully", ret)
}

func (h *Handler) ListSalesReturns(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListSalesReturns(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Sales returns retrieved successfully", items, meta)
}

// ---- billing schedule (termin)

func (h *Handler) SetBillingSchedule(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var in struct {
		Terms []application.BillingTermInput `json:"terms"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	terms, err := uc.SetBillingSchedule(h.ctx(c), id, in.Terms)
	if err != nil {
		return err
	}
	return response.OK(c, "Billing schedule saved", terms)
}

func (h *Handler) ListBillingSchedule(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	terms, err := uc.ListBillingSchedule(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Billing schedule retrieved", terms)
}

func (h *Handler) InvoiceBillingTerm(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	inv, err := uc.InvoiceBillingTerm(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.Created(c, "Sub-invoice issued", inv)
}

func parseID(c *fiber.Ctx, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(param))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid " + param + " format")
	}
	return id, nil
}

func (h *Handler) RecordShippingCost(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var in application.ShippingCostDTO
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	d, err := uc.RecordShippingCost(h.ctx(c), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, "Shipping details saved", d)
}

func (h *Handler) ListOrderRevisions(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid order ID format")
	}
	revs, err := uc.ListOrderRevisions(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Order revisions retrieved successfully", revs)
}

// --- PI / CI (superadmin only; the route group enforces the role) ---

func (h *Handler) tradeUC(c *fiber.Ctx) (application.TradeInvoiceUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return application.NewTradeInvoiceUseCase(
		infrastructure.NewTradeInvoiceRepository(tenantDB),
		infrastructure.NewSalesRepository(tenantDB),
		productInfra.NewProductRepository(tenantDB),
	), nil
}

func (h *Handler) CreateTradeInvoice(c *fiber.Ctx) error {
	uc, err := h.tradeUC(c)
	if err != nil {
		return err
	}
	var dto application.CreateTradeInvoiceDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	inv, err := uc.Create(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Invoice created successfully", inv)
}

func (h *Handler) ListTradeInvoices(c *fiber.Ctx) error {
	uc, err := h.tradeUC(c)
	if err != nil {
		return err
	}
	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.List(h.ctx(c), c.Query("kind"), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Invoices retrieved successfully", items, meta)
}

func (h *Handler) tradeAction(c *fiber.Ctx, fn func(application.TradeInvoiceUseCase, context.Context, uuid.UUID) (any, error), msg string) error {
	uc, err := h.tradeUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	out, err := fn(uc, h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, msg, out)
}

func (h *Handler) GetTradeInvoice(c *fiber.Ctx) error {
	return h.tradeAction(c, func(uc application.TradeInvoiceUseCase, ctx context.Context, id uuid.UUID) (any, error) {
		return uc.Get(ctx, id)
	}, "Invoice retrieved successfully")
}

func (h *Handler) UpdateTradeInvoice(c *fiber.Ctx) error {
	uc, err := h.tradeUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	var dto application.UpdateTradeInvoiceDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	inv, err := uc.Update(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Invoice updated successfully", inv)
}

func (h *Handler) IssueTradeInvoice(c *fiber.Ctx) error {
	return h.tradeAction(c, func(uc application.TradeInvoiceUseCase, ctx context.Context, id uuid.UUID) (any, error) {
		return uc.Issue(ctx, id)
	}, "Invoice issued successfully")
}

func (h *Handler) CancelTradeInvoice(c *fiber.Ctx) error {
	return h.tradeAction(c, func(uc application.TradeInvoiceUseCase, ctx context.Context, id uuid.UUID) (any, error) {
		return uc.Cancel(ctx, id)
	}, "Invoice cancelled successfully")
}

func (h *Handler) DeleteTradeInvoice(c *fiber.Ctx) error {
	return h.tradeAction(c, func(uc application.TradeInvoiceUseCase, ctx context.Context, id uuid.UUID) (any, error) {
		return nil, uc.Delete(ctx, id)
	}, "Dokumen berhasil dihapus")
}

// CreateOrderFromTradeInvoice turns an issued PI into a Sales Order (PO Masuk -> PI ->
// Sales Order). With dpPaid=false the order is created while the DP is still awaited
// ("DP menyusul"), so PR/PO and production can start; the DP is ticked on the order later.
func (h *Handler) CreateOrderFromTradeInvoice(c *fiber.Ctx) error {
	tuc, err := h.tradeUC(c)
	if err != nil {
		return err
	}
	suc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid invoice ID format")
	}
	var dto application.OrderFromPIDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	pi, err := tuc.Get(h.ctx(c), id)
	if err != nil {
		return err
	}
	orderDTO, err := application.OrderFromPI(pi, dto)
	if err != nil {
		return err
	}
	order, err := suc.CreateOrder(h.ctx(c), orderDTO)
	if err != nil {
		return err
	}
	if _, err := tuc.LinkOrder(h.ctx(c), id, order.ID); err != nil {
		return err
	}
	return response.Created(c, "Sales order created from proforma invoice", order)
}

// GetLastSalePrice returns the price a customer last paid for a product, so a new SO/PI
// can start from it. The price stays editable; staff always receive 0.
func (h *Handler) GetLastSalePrice(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	pid, err := uuid.Parse(c.Query("productId"))
	if err != nil || strings.TrimSpace(c.Query("customerName")) == "" {
		return apperrors.NewBadRequest("customerName and a valid productId are required")
	}
	price, err := uc.LastSalePrice(h.ctx(c), c.Query("customerName"), pid)
	if err != nil {
		return err
	}
	return response.OK(c, "Last sale price retrieved successfully", fiber.Map{"unitPrice": price})
}

func (h *Handler) CreateCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateCustomerPODTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Format request tidak valid")
	}
	po, err := uc.CreateCustomerPO(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "PO Masuk berhasil dicatat", po)
}

func (h *Handler) GetCustomerPOByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	po, err := uc.GetCustomerPOByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk berhasil diambil", po)
}

func (h *Handler) UpdateCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	var dto application.UpdateCustomerPODTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Format request tidak valid")
	}
	po, err := uc.UpdateCustomerPO(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk berhasil diperbarui", po)
}

func (h *Handler) ListCustomerPOs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Query pagination tidak valid")
	}
	pos, meta, err := uc.ListCustomerPOs(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Daftar PO Masuk berhasil diambil", pos, meta)
}

func (h *Handler) DeleteCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	if err := uc.DeleteCustomerPO(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "PO Masuk berhasil dihapus", nil)
}

func (h *Handler) SubmitCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	po, err := uc.SubmitCustomerPO(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk dikirim untuk approval", po)
}

func (h *Handler) ApproveCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	po, err := uc.ApproveCustomerPO(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk berhasil disetujui", po)
}

func (h *Handler) RejectCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	var body struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&body)
	po, err := uc.RejectCustomerPO(h.ctx(c), id, actorFromRequest(c, body.Comments))
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk berhasil ditolak", po)
}

func (h *Handler) AgreeCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	po, err := uc.MarkCustomerPOStatus(h.ctx(c), id, "Agreed")
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk disetujui (Agreed)", po)
}

func (h *Handler) NegotiateCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	po, err := uc.MarkCustomerPOStatus(h.ctx(c), id, "Negotiating")
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk dalam tahap negosiasi (Quotation)", po)
}

func (h *Handler) CancelCustomerPO(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("ID PO Masuk tidak valid")
	}
	po, err := uc.MarkCustomerPOStatus(h.ctx(c), id, "Cancelled")
	if err != nil {
		return err
	}
	return response.OK(c, "PO Masuk dibatalkan", po)
}
