package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	productDomain "github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/sod"
	"log/slog"
	"math"
	"strings"
	"time"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	currencyApp "github.com/divinecoid/one-backend/internal/modules/currency/application"
	customerDomain "github.com/divinecoid/one-backend/internal/modules/customer/domain"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	inventoryApp "github.com/divinecoid/one-backend/internal/modules/inventory/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// salesOrderDocumentType is the document type string this module submits to
// modules/approval when a Sales Order is created. Any workflow an admin
// configures for this type (see /approval/workflows) automatically gates SO
// approval - no code change needed to adjust thresholds/levels. A tenant
// with no workflow configured for this type sees no behavior change at all:
// SubmitDocument returns RequiresApproval=false and CreateOrder proceeds
// exactly as it did before this feature existed.
const salesOrderDocumentType = "sales_order"
const salesInvoiceDocumentType = "sales_invoice"

func isUnapprovedOrderStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "draft", "revised", "pending_approval", "rejected", "cancelled":
		return true
	default:
		return false
	}
}

// customerPODocumentType is the document type submitted to modules/approval
// when a Draft PO Masuk (customer purchase order) is sent for approval.
const customerPODocumentType = "customer_po"

// PO Masuk statuses. "Pending" is the legacy label for "Menunggu Review"
// (the business Agree/Disagree decision); Draft -> PendingApproval precede it.
const (
	customerPOStatusDraft           = "Draft"
	customerPOStatusRevised         = "Revised"
	customerPOStatusPendingApproval = "PendingApproval"
	customerPOStatusPending         = "Pending"
	customerPOStatusRejected        = "Rejected"
)

type SalesUseCase interface {
	CreateOrder(ctx context.Context, dto CreateSalesOrderDTO) (*SalesOrderResponseDTO, error)
	GetOrderByID(ctx context.Context, id uuid.UUID) (*SalesOrderResponseDTO, error)
	ListOrders(ctx context.Context, query types.PaginationQuery) ([]SalesOrderResponseDTO, types.PaginationMeta, error)
	SubmitOrder(ctx context.Context, id uuid.UUID) (*SalesOrderResponseDTO, error)
	ApproveOrder(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*SalesOrderResponseDTO, error)
	RejectOrder(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*SalesOrderResponseDTO, error)
	UpdateOrder(ctx context.Context, id uuid.UUID, dto UpdateSalesOrderDTO) (*SalesOrderResponseDTO, error)
	DeleteOrder(ctx context.Context, id uuid.UUID) error
	AttachInvoiceDocument(ctx context.Context, id uuid.UUID, dto AttachInvoiceDocDTO) (*SalesOrderResponseDTO, error)
	// ListOrderRevisions returns every earlier version of the order (oldest first).
	ListOrderRevisions(ctx context.Context, id uuid.UUID) ([]domain.SalesOrderRevision, error)
	// LastSalePrice returns the price the customer last paid for the product (0 = none, or caller may not see prices).
	LastSalePrice(ctx context.Context, customerName string, productID uuid.UUID) (float64, error)

	// FinalizeOrderApproved/Rejected are the single place that applies the
	// effect of a Sales Order's approval workflow reaching a final state:
	// setting the order's status and, on approval, performing the deferred
	// stock deduction. Both ApproveOrder/RejectOrder (the module-specific
	// endpoints) and the approval module's DocumentStatusCallback (fired
	// when an SO is approved/rejected from the generic Approval Center)
	// call through here - never duplicated between the two paths, so stock
	// is never deducted twice.
	FinalizeOrderApproved(ctx context.Context, id uuid.UUID) error
	FinalizeOrderRejected(ctx context.Context, id uuid.UUID) error
	FinalizeOrderRejectedWithReason(ctx context.Context, id uuid.UUID, reason, actorName string) error

	CreateQuotation(ctx context.Context, dto CreateQuotationDTO) (*QuotationResponseDTO, error)
	GetQuotationByID(ctx context.Context, id uuid.UUID) (*QuotationResponseDTO, error)
	UpdateQuotation(ctx context.Context, id uuid.UUID, dto UpdateQuotationDTO) (*QuotationResponseDTO, error)
	CancelQuotation(ctx context.Context, id uuid.UUID, reason string) (*QuotationResponseDTO, error)
	ListQuotations(ctx context.Context, query types.PaginationQuery) ([]QuotationResponseDTO, types.PaginationMeta, error)
	ConvertQuotationToOrder(ctx context.Context, id uuid.UUID) (*SalesOrderResponseDTO, error)

	CreateInvoice(ctx context.Context, dto CreateInvoiceDTO) (*InvoiceResponseDTO, error)
	UpdateInvoice(ctx context.Context, id uuid.UUID, dto UpdateInvoiceDTO) (*InvoiceResponseDTO, error)
	SubmitInvoice(ctx context.Context, id uuid.UUID) (*InvoiceResponseDTO, error)
	ApproveInvoice(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*InvoiceResponseDTO, error)
	RejectInvoice(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*InvoiceResponseDTO, error)
	FinalizeInvoiceApproved(ctx context.Context, id uuid.UUID) error
	FinalizeInvoiceRejected(ctx context.Context, id uuid.UUID, reason string) error
	GetInvoiceByID(ctx context.Context, id uuid.UUID) (*InvoiceResponseDTO, error)
	GetInvoicePrintPackage(ctx context.Context, id uuid.UUID) (*InvoicePrintPackageDTO, error)
	SetBillingSchedule(ctx context.Context, orderID uuid.UUID, terms []BillingTermInput) ([]domain.BillingTerm, error)
	ListBillingSchedule(ctx context.Context, orderID uuid.UUID) ([]domain.BillingTerm, error)
	InvoiceBillingTerm(ctx context.Context, termID uuid.UUID) (*InvoiceResponseDTO, error)
	ListInvoices(ctx context.Context, query types.PaginationQuery) ([]InvoiceResponseDTO, types.PaginationMeta, error)
	RecordInvoicePayment(ctx context.Context, id uuid.UUID, dto RecordSalesPaymentDTO) (*InvoiceResponseDTO, error)
	ListInvoicePayments(ctx context.Context, id uuid.UUID) ([]InvoicePaymentItemDTO, error)
	CancelInvoicePayment(ctx context.Context, id, voucherID uuid.UUID, reason string) (*InvoiceResponseDTO, error)

	CreateDelivery(ctx context.Context, dto CreateDeliveryDTO) (*DeliveryResponseDTO, error)
	RecordShippingCost(ctx context.Context, id uuid.UUID, dto ShippingCostDTO) (*DeliveryResponseDTO, error)
	ListDeliveries(ctx context.Context, query types.PaginationQuery) ([]DeliveryResponseDTO, types.PaginationMeta, error)

	// Sales down payments
	CreateDownPayment(ctx context.Context, dto CreateSalesDownPaymentDTO) (*SalesDownPaymentResponseDTO, error)
	ListDownPayments(ctx context.Context, query types.PaginationQuery) ([]SalesDownPaymentResponseDTO, types.PaginationMeta, error)
	ApplyDownPayment(ctx context.Context, id uuid.UUID, dto ApplySalesDownPaymentDTO) (*SalesDownPaymentResponseDTO, error)

	// Sales returns
	CreateSalesReturn(ctx context.Context, dto CreateSalesReturnDTO) (*SalesReturnResponseDTO, error)
	GetSalesReturnByID(ctx context.Context, id uuid.UUID) (*SalesReturnResponseDTO, error)
	ListSalesReturns(ctx context.Context, query types.PaginationQuery) ([]SalesReturnResponseDTO, types.PaginationMeta, error)

	// Customer POs (PO Masuk)
	CreateCustomerPO(ctx context.Context, dto CreateCustomerPODTO) (*CustomerPOResponseDTO, error)
	GetCustomerPOByID(ctx context.Context, id uuid.UUID) (*CustomerPOResponseDTO, error)
	UpdateCustomerPO(ctx context.Context, id uuid.UUID, dto UpdateCustomerPODTO) (*CustomerPOResponseDTO, error)
	ListCustomerPOs(ctx context.Context, query types.PaginationQuery) ([]CustomerPOResponseDTO, types.PaginationMeta, error)
	DeleteCustomerPO(ctx context.Context, id uuid.UUID) error
	MarkCustomerPOStatus(ctx context.Context, id uuid.UUID, status string) (*CustomerPOResponseDTO, error)
	// SubmitCustomerPO sends a Draft PO Masuk to the approval workflow. With
	// no matching workflow it goes straight to "Pending" (Menunggu Review).
	SubmitCustomerPO(ctx context.Context, id uuid.UUID) (*CustomerPOResponseDTO, error)
	ApproveCustomerPO(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*CustomerPOResponseDTO, error)
	RejectCustomerPO(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*CustomerPOResponseDTO, error)
	// FinalizeCustomerPOApproved / Rejected apply a final approval decision
	// (called by the approval module's callback).
	FinalizeCustomerPOApproved(ctx context.Context, id uuid.UUID) error
	FinalizeCustomerPORejected(ctx context.Context, id uuid.UUID) error

	SeedInitialData(ctx context.Context) error
}

type salesUseCase struct {
	repo        domain.SalesRepository
	currencyUC  currencyApp.CurrencyUseCase
	inventoryUC inventoryApp.InventoryUseCase
	products    productDomain.ProductRepository   // optional: unit costs for cost of goods sold
	customers   customerDomain.CustomerRepository // optional: block inactive customers on new orders
	approvalUC  approvalApp.ApprovalUseCase
	ledger      financeApp.LedgerPoster    // optional; nil disables auto-posting to the general ledger
	cashBank    financeApp.CashBankService // optional; records payments via BKM/BBM vouchers
}

// Option customises optional collaborators of the sales use case.
type Option func(*salesUseCase)

// WithCashBank wires CashBankService so invoice/DP payments record BKM/BBM vouchers.
func WithCashBank(cb financeApp.CashBankService) Option {
	return func(uc *salesUseCase) { uc.cashBank = cb }
}

// WithProducts supplies product unit costs so stock leaving for a sale books cost of goods sold.
func WithProducts(p productDomain.ProductRepository) Option {
	return func(uc *salesUseCase) { uc.products = p }
}

// WithCustomers supplies customer master data to reject inactive customers on new orders.
func WithCustomers(c customerDomain.CustomerRepository) Option {
	return func(uc *salesUseCase) { uc.customers = c }
}

// WithLedger enables automatic journal posting for invoices and payments.
func WithLedger(l financeApp.LedgerPoster) Option {
	return func(uc *salesUseCase) { uc.ledger = l }
}

func NewSalesUseCase(repo domain.SalesRepository, currencyUC currencyApp.CurrencyUseCase, inventoryUC inventoryApp.InventoryUseCase, approvalUC approvalApp.ApprovalUseCase, opts ...Option) SalesUseCase {
	uc := &salesUseCase{repo: repo, currencyUC: currencyUC, inventoryUC: inventoryUC, approvalUC: approvalUC}
	for _, o := range opts {
		o(uc)
	}
	return uc
}

// isImmediateTerm reports payment terms due on the invoice date: COD, cash, and the
// export terms CAD (Cash Against Documents), LC at Sight and TT in Advance.
func isImmediateTerm(term string) bool {
	clean := strings.ToLower(strings.TrimSpace(term))
	if clean == "cod" || clean == "cash" || clean == "cash on delivery" || clean == "tunai" {
		return true
	}
	for _, p := range []string{"cad", "cash against", "lc at sight", "l/c at sight", "tt in advance", "t/t in advance", "advance payment"} {
		if strings.HasPrefix(clean, p) {
			return true
		}
	}
	return false
}

func parseDaysFromTerm(term string) int {
	clean := strings.ToLower(strings.TrimSpace(term))
	if isImmediateTerm(clean) {
		return 0
	}
	if strings.HasPrefix(clean, "net ") || strings.HasPrefix(clean, "net-") {
		var d int
		if _, err := fmt.Sscanf(clean[4:], "%d", &d); err == nil && d >= 0 {
			return d
		}
	}
	var d int
	if _, err := fmt.Sscanf(clean, "%d", &d); err == nil && d >= 0 {
		return d
	}
	return 30
}

func (uc *salesUseCase) resolveCustomerCurrency(ctx context.Context, customerID *uuid.UUID, customerName string) string {
	if uc.customers == nil {
		return ""
	}
	if customerID != nil && *customerID != uuid.Nil {
		if cust, err := uc.customers.GetByID(ctx, *customerID); err == nil && cust != nil {
			if code := strings.ToUpper(strings.TrimSpace(cust.CurrencyCode)); code != "" {
				return code
			}
		}
	}
	if name := strings.TrimSpace(customerName); name != "" {
		if cust, err := uc.customers.GetByName(ctx, name); err == nil && cust != nil {
			return strings.ToUpper(strings.TrimSpace(cust.CurrencyCode))
		}
	}
	return ""
}

func (uc *salesUseCase) CreateOrder(ctx context.Context, dto CreateSalesOrderDTO) (*SalesOrderResponseDTO, error) {
	if dto.CustomerName == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}
	if uc.customers != nil {
		cust, err := uc.customers.GetByName(ctx, dto.CustomerName)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to verify customer status")
		}
		if cust != nil {
			if strings.EqualFold(cust.Status, "Inactive") {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Pelanggan %s berstatus Nonaktif dan tidak dapat dipilih untuk transaksi baru", cust.Name))
			}
			if dto.CustomerID == nil {
				cid := cust.ID
				dto.CustomerID = &cid
			}
			if dto.PaymentTerm == "" && cust.PaymentTermName != "" {
				dto.PaymentTerm = cust.PaymentTermName
				dto.PaymentTermID = cust.PaymentTermID
			}
			if strings.TrimSpace(dto.Currency) == "" && strings.TrimSpace(cust.CurrencyCode) != "" {
				dto.Currency = strings.ToUpper(strings.TrimSpace(cust.CurrencyCode))
			}
		}
	}

	orderDate := time.Now().Format("2006-01-02")
	orderNum := dto.OrderNumber
	if orderNum == "" {
		var err error
		orderNum, err = docseq.Next(ctx, uc.repo, "SO", orderDate)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate sales order number")
		}
	}

	channel := dto.Channel
	if channel == "" {
		channel = "Direct B2B"
	}
	isExternalAuto := dto.MarketplacePlatform != "" || strings.EqualFold(channel, "POS")
	status := "draft"
	if isExternalAuto {
		status = dto.Status
		if status == "" {
			status = "Confirmed"
		}
	}
	paymentStatus := dto.PaymentStatus
	if paymentStatus == "" {
		paymentStatus = "Unpaid"
	}

	dueDate := dto.DueDate
	if dueDate == "" && dto.PaymentTerm != "" {
		days := parseDaysFromTerm(dto.PaymentTerm)
		if parsedDate, err := time.Parse("2006-01-02", orderDate); err == nil {
			dueDate = parsedDate.AddDate(0, 0, days).Format("2006-01-02")
		}
	}

	packaging, err := normalizeState("packagingAvailability", dto.PackagingAvailability, "pending", packagingStates)
	if err != nil {
		return nil, err
	}
	coa, err := normalizeState("coaStatus", dto.COAStatus, "pending", coaStates)
	if err != nil {
		return nil, err
	}
	production, err := normalizeState("productionStatus", dto.ProductionStatus, "not_started", productionStates)
	if err != nil {
		return nil, err
	}

	currency := dto.Currency
	exchRate := dto.ExchangeRate
	baseAmount := dto.TotalAmount
	if uc.currencyUC != nil {
		result, err := uc.currencyUC.Convert(ctx, dto.TotalAmount, dto.Currency, orderDate)
		if err != nil {
			return nil, err
		}
		currency = result.OriginalCurrency
		baseAmount = result.BaseAmount
		if result.RateToBase > 0 {
			exchRate = result.RateToBase
		}
	}
	if strings.EqualFold(currency, "IDR") || exchRate <= 0 {
		exchRate = 1
	}
	saleType := normalizeSaleType(dto.SaleType, currency)
	if dto.SaleType != "" && saleType == "export" {
		dto.VATExempt = true
	}

	// Sales Orders capture customer demand, which triggers PR/PO procurement
	// when stock is insufficient. We do not block order creation on low/zero stock.
	var lines []domain.SalesOrderLine
	for _, l := range dto.Lines {
		if l.ProductID == uuid.Nil || l.Quantity <= 0 {
			return nil, apperrors.NewBadRequest("Each line requires a productId and a positive quantity")
		}
		lines = append(lines, domain.SalesOrderLine{
			ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Subtotal: l.Quantity * l.UnitPrice,
		})
	}
	// Staff take the order down without prices; superadmin/admin fill them in later.
	if !actor.MaySetPrices(ctx) {
		for i := range lines {
			lines[i].UnitPrice, lines[i].Subtotal = 0, 0
		}
		dto.TotalAmount, dto.DPAmount = 0, 0
	}

	if dto.WarehouseID != nil && uc.inventoryUC != nil {
		if checker, ok := uc.inventoryUC.(interface{ EnsureActiveWarehouse(context.Context, uuid.UUID) error }); ok {
			if err := checker.EnsureActiveWarehouse(ctx, *dto.WarehouseID); err != nil {
				return nil, err
			}
		}
	}

	order := &domain.SalesOrder{
		OrderNumber:          orderNum,
		CustomerID:           dto.CustomerID,
		CustomerName:         dto.CustomerName,
		PaymentTermID:        dto.PaymentTermID,
		PaymentTerm:          dto.PaymentTerm,
		DueDate:              dueDate,
		TaxRateID:            dto.TaxRateID,
		VATRate:              dto.VATRate,
		VATAmount:            dto.VATAmount,
		TotalAmount:          dto.TotalAmount,
		Currency:             currency,
		ExchangeRate:         exchRate,
		BaseAmount:           baseAmount,
		SaleType:             saleType,
		EMKLCost:             round2(dto.EMKLCost),
		FreightCost:          round2(dto.FreightCost),
		TransportCost:        round2(dto.TransportCost),
		Status:               status,
		CreatedByEmail:       actor.EmailFrom(ctx),
		PaymentStatus:        paymentStatus,
		Channel:              channel,
		OrderDate:            orderDate,
		WarehouseID:          dto.WarehouseID,
		Lines:                lines,
		MarketplacePlatform:  dto.MarketplacePlatform,
		MarketplaceOrderID:   dto.MarketplaceOrderID,
		CustomerPONumber:     dto.CustomerPONumber,
		CustomerPOAttachment: dto.CustomerPOAttachment,
		DPPaid:               dto.DPPaid,
		DPPercent:            dto.DPPercent,
		DPAmount:             dto.DPAmount,
		InvoiceDocType:       dto.InvoiceDocType,
		InvoiceDocAttachment: dto.InvoiceDocAttachment,
		InvoiceDocNumber:     dto.InvoiceDocNumber,
		ShippingAddress:      dto.ShippingAddress,
		ShippingCourier:      dto.ShippingCourier,
		DeliveryDate:         dto.DeliveryDate,

		PackagingAvailability: packaging,
		COAStatus:             coa,
		ProductionStatus:      production,
		VATExempt:             dto.VATExempt,
	}

	if err := uc.repo.CreateOrder(ctx, order); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create sales order")
	}

	// Standard B2B / manual / converted Sales Orders always stay in draft
	// until SubmitOrder sends them to the Approval Engine. Only automated
	// external channels (Marketplace sync, POS) proceed directly.
	if !isExternalAuto {
		return presentOrder(ctx, order), nil
	}

	if dto.WarehouseID != nil && uc.inventoryUC != nil {
		for _, l := range lines {
			available, err := uc.inventoryUC.GetAvailability(ctx, l.ProductID, *dto.WarehouseID)
			if err == nil && float64(available) >= l.Quantity {
				_, _ = uc.inventoryUC.AdjustStock(ctx, inventoryApp.AdjustStockDTO{
					ProductID: l.ProductID, WarehouseID: *dto.WarehouseID, Quantity: -int(l.Quantity),
					Reason: "Sales Order", Reference: order.OrderNumber,
				})
			}
		}
		uc.postCOGS(ctx, order.ID, order.OrderNumber, lines)
	}

	return presentOrder(ctx, order), nil
}

func (uc *salesUseCase) SubmitOrder(ctx context.Context, id uuid.UUID) (*SalesOrderResponseDTO, error) {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}
	if !strings.EqualFold(order.Status, "draft") && !strings.EqualFold(order.Status, "revised") {
		return nil, apperrors.NewConflict(fmt.Sprintf("Sales order in status %s cannot be submitted", order.Status))
	}
	requiresApproval := false
	if uc.approvalUC != nil {
		result, err := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   salesOrderDocumentType,
			DocumentID:     order.ID,
			DocumentNumber: order.OrderNumber,
			Amount:         order.TotalAmount,
			RequesterName:  order.CustomerName,
			RequesterEmail: order.CreatedByEmail,
		})
		if err != nil {
			return nil, err
		}
		if result != nil && result.RequiresApproval {
			requiresApproval = true
		}
	}
	if requiresApproval || !order.DPPaid {
		order.Status = "pending_approval"
	} else {
		order.Status = "approved"
		if order.WarehouseID != nil && uc.inventoryUC != nil {
			for _, l := range order.Lines {
				available, err := uc.inventoryUC.GetAvailability(ctx, l.ProductID, *order.WarehouseID)
				if err == nil && float64(available) >= l.Quantity {
					_, _ = uc.inventoryUC.AdjustStock(ctx, inventoryApp.AdjustStockDTO{
						ProductID: l.ProductID, WarehouseID: *order.WarehouseID, Quantity: -int(l.Quantity),
						Reason: "Sales Order", Reference: order.OrderNumber,
					})
				}
			}
			uc.postCOGS(ctx, order.ID, order.OrderNumber, order.Lines)
		}
	}
	if err := uc.repo.UpdateOrder(ctx, order); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update sales order")
	}
	return presentOrder(ctx, order), nil
}

// ApproveOrder advances a Sales Order routed through modules/approval
// (Status == "pending_approval") to its next approval step, mirroring
// procurement's ApprovePurchaseOrder. Once the workflow's final step
// approves, the order's original status effect (stock deduction, if a
// warehouse/lines were supplied) is applied - deferred from CreateOrder
// exactly because the order was not yet approved at that time.
func (uc *salesUseCase) ApproveOrder(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*SalesOrderResponseDTO, error) {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}
	if err := sod.ForbidSelfApproval(ctx, order.CreatedByEmail); err != nil {
		return nil, err
	}
	// "DP menyusul": the order may be created and submitted before the DP arrives, but it is
	// only released to PR/PO and production once the incoming PO / PI document is on file
	// and/or the DP has been received.
	if err := checkSubmitDocuments(order); err != nil {
		return nil, err
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, salesOrderDocumentType, order.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq == nil && (order.Status == "pending_approval" || order.Status == "submitted") {
			submitRes, submitErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
				DocumentType:           salesOrderDocumentType,
				DocumentID:             order.ID,
				DocumentNumber:         order.OrderNumber,
				Amount:                 order.TotalAmount,
				RequesterName:          order.CustomerName,
				RequesterEmail:         order.CreatedByEmail,
				SkipActorEmailFallback: true,
			})
			if submitErr == nil && submitRes != nil && submitRes.RequiresApproval && submitRes.Request != nil {
				activeReq = submitRes.Request
				order.Status = "pending_approval"
				_ = uc.repo.UpdateOrder(ctx, order)
			}
		}

		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.ApproveStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}

			order, err = uc.repo.GetOrderByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get sales order")
			}
			return presentOrder(ctx, order), nil
		}
	}

	if order.Status != "submitted" && order.Status != "pending_approval" {
		return nil, apperrors.NewConflict("This sales order is not awaiting approval")
	}

	order.Status = "approved"
	if order.WarehouseID != nil && uc.inventoryUC != nil {
		for _, l := range order.Lines {
			available, err := uc.inventoryUC.GetAvailability(ctx, l.ProductID, *order.WarehouseID)
			if err == nil && float64(available) >= l.Quantity {
				_, _ = uc.inventoryUC.AdjustStock(ctx, inventoryApp.AdjustStockDTO{
					ProductID: l.ProductID, WarehouseID: *order.WarehouseID, Quantity: -int(l.Quantity),
					Reason: "Sales Order", Reference: order.OrderNumber,
				})
			}
		}
		uc.postCOGS(ctx, order.ID, order.OrderNumber, order.Lines)
	}
	if err := uc.repo.UpdateOrder(ctx, order); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update sales order")
	}
	return presentOrder(ctx, order), nil
}

// FinalizeOrderApproved sets the order's status to "Confirmed" and performs
// the deferred stock deduction. It is the single place this happens,
// invoked either from ApproveOrder's call to approvalUC.ApproveStep (via
// the registered callback) or from the generic Approval Center's
// ApproveStep call on the same request - never both, and the
// pending_approval guard makes it a no-op if somehow invoked twice, so
// stock can never be deducted twice for the same order.
func (uc *salesUseCase) FinalizeOrderApproved(ctx context.Context, id uuid.UUID) error {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return apperrors.NewNotFound("Sales order not found")
	}
	if order.Status != "pending_approval" {
		return nil
	}

	order.Status = "approved"

	if order.WarehouseID != nil && uc.inventoryUC != nil {
		for _, l := range order.Lines {
			available, err := uc.inventoryUC.GetAvailability(ctx, l.ProductID, *order.WarehouseID)
			if err == nil && float64(available) >= l.Quantity {
				_, _ = uc.inventoryUC.AdjustStock(ctx, inventoryApp.AdjustStockDTO{
					ProductID: l.ProductID, WarehouseID: *order.WarehouseID, Quantity: -int(l.Quantity),
					Reason: "Sales Order", Reference: order.OrderNumber,
				})
			}
		}
		uc.postCOGS(ctx, order.ID, order.OrderNumber, order.Lines)
	}

	if err := uc.repo.UpdateOrder(ctx, order); err != nil {
		return apperrors.NewInternal(err, "Failed to update sales order")
	}
	return nil
}

// DeleteOrder removes a Sales Order that never took effect (draft or rejected)
// and is not referenced by invoices, deliveries, down payments, billing terms,
// trade invoices, or packing lists.
func (uc *salesUseCase) DeleteOrder(ctx context.Context, id uuid.UUID) error {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal mengambil data Sales Order")
	}
	if order == nil {
		return apperrors.NewNotFound("Sales Order tidak ditemukan")
	}
	status := strings.ToLower(strings.TrimSpace(order.Status))
	if status != "draft" && status != "rejected" {
		return apperrors.NewConflict("Sales Order hanya dapat dihapus saat berstatus Draft atau Ditolak")
	}
	used, err := uc.repo.OrderInUse(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memeriksa dokumen terkait")
	}
	if used {
		return apperrors.NewConflict("Sales Order sudah dipakai pada dokumen lain")
	}
	if err := uc.repo.DeleteOrder(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus Sales Order")
	}
	return nil
}

// RejectOrder mirrors procurement's RejectPurchaseOrder: rejecting any level
// immediately rejects the whole order, and stock (never deducted while the
// order was pending) stays untouched.
func (uc *salesUseCase) RejectOrder(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*SalesOrderResponseDTO, error) {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, salesOrderDocumentType, order.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq == nil && (order.Status == "pending_approval" || order.Status == "submitted") {
			submitRes, submitErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
				DocumentType:           salesOrderDocumentType,
				DocumentID:             order.ID,
				DocumentNumber:         order.OrderNumber,
				Amount:                 order.TotalAmount,
				RequesterName:          order.CustomerName,
				RequesterEmail:         order.CreatedByEmail,
				SkipActorEmailFallback: true,
			})
			if submitErr == nil && submitRes != nil && submitRes.RequiresApproval && submitRes.Request != nil {
				activeReq = submitRes.Request
				order.Status = "pending_approval"
				_ = uc.repo.UpdateOrder(ctx, order)
			}
		}

		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.RejectStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}

			order, err = uc.repo.GetOrderByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get sales order")
			}
			return presentOrder(ctx, order), nil
		}
	}

	if order.Status != "submitted" && order.Status != "pending_approval" {
		return nil, apperrors.NewConflict("This sales order cannot be rejected")
	}
	order.Status = "rejected"
	stampRejection(order, dto)
	if err := uc.repo.UpdateOrder(ctx, order); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to reject sales order")
	}
	return presentOrder(ctx, order), nil
}

// FinalizeOrderRejected mirrors FinalizeOrderApproved for the rejected
// path. Stock was never deducted while the order was pending, so there is
// nothing to reverse.
func (uc *salesUseCase) FinalizeOrderRejected(ctx context.Context, id uuid.UUID) error {
	return uc.FinalizeOrderRejectedWithReason(ctx, id, "", "")
}

func (uc *salesUseCase) FinalizeOrderRejectedWithReason(ctx context.Context, id uuid.UUID, reason, actorName string) error {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return apperrors.NewNotFound("Sales order not found")
	}
	if order.Status != "pending_approval" {
		return nil
	}
	order.Status = "rejected"
	if strings.TrimSpace(reason) != "" || strings.TrimSpace(actorName) != "" {
		stampRejection(order, SalesApprovalActionDTO{ActorName: actorName, Comments: reason})
	}
	if err := uc.repo.UpdateOrder(ctx, order); err != nil {
		return apperrors.NewInternal(err, "Failed to update sales order")
	}
	return nil
}

func (uc *salesUseCase) GetOrderByID(ctx context.Context, id uuid.UUID) (*SalesOrderResponseDTO, error) {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}
	return presentOrder(ctx, order), nil
}

// UpdateOrder lets the customer name and line items of a Sales Order be
// corrected after the fact. It is intentionally restricted to orders this
// module itself created without an external, authoritative source of truth:
// a marketplace-synced order (MarketplacePlatform set) must stay in sync
// with the marketplace, and a POS sale (Channel "POS") is a completed,
// already-paid transaction - both must be corrected at their own source
// instead. Quotation conversions and manually entered orders share neither
// trait, so both remain editable, matching CreateOrder's own line-item
// validation. Stock is deliberately left untouched here: CreateOrder only
// deducts stock for orders created with a warehouse, and reconciling stock
// against an edited quantity is a separate concern this endpoint does not
// attempt.
func (uc *salesUseCase) UpdateOrder(ctx context.Context, id uuid.UUID, dto UpdateSalesOrderDTO) (*SalesOrderResponseDTO, error) {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}
	if order.MarketplacePlatform != "" {
		return nil, apperrors.NewBadRequest("Marketplace orders must be edited from the marketplace itself")
	}
	if order.Channel == "POS" {
		return nil, apperrors.NewBadRequest("POS transactions cannot be edited")
	}
	normStatus := strings.ToLower(strings.TrimSpace(order.Status))
	if normStatus == "pending_approval" || normStatus == "approved" || normStatus == "confirmed" {
		if isReadinessOrDPOnlyUpdate(ctx, order, dto) {
			if dto.PackagingAvailability != nil {
				v, err := normalizeState("packagingAvailability", *dto.PackagingAvailability, "pending", packagingStates)
				if err != nil {
					return nil, err
				}
				order.PackagingAvailability = v
			}
			if dto.COAStatus != nil {
				v, err := normalizeState("coaStatus", *dto.COAStatus, "pending", coaStates)
				if err != nil {
					return nil, err
				}
				order.COAStatus = v
			}
			if dto.ProductionStatus != nil {
				v, err := normalizeState("productionStatus", *dto.ProductionStatus, "not_started", productionStates)
				if err != nil {
					return nil, err
				}
				order.ProductionStatus = v
			}
			if dto.DPPaid != nil {
				order.DPPaid = *dto.DPPaid
			}
			if dto.DPPercent != nil {
				order.DPPercent = *dto.DPPercent
			}
			if dto.DPAmount != nil {
				order.DPAmount = *dto.DPAmount
			}
			if err := uc.repo.UpdateOrder(ctx, order); err != nil {
				return nil, apperrors.NewInternal(err, "Failed to update sales order")
			}
			return presentOrder(ctx, order), nil
		}
		if normStatus == "pending_approval" {
			return nil, apperrors.NewBadRequest("Order is awaiting approval and cannot be edited")
		}
		if !actor.CanOverrideFinalDoc(ctx) {
			return nil, apperrors.NewForbidden("Sales Order yang sudah disetujui dikunci penuh dan memerlukan izin Override Dokumen Final")
		}
	} else if normStatus != "draft" && normStatus != "rejected" && normStatus != "revised" {
		if !actor.CanOverrideFinalDoc(ctx) {
			return nil, apperrors.NewConflict(fmt.Sprintf("Sales Order dengan status %s tidak dapat diubah", order.Status))
		}
	}
	if strings.TrimSpace(dto.CustomerName) == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}

	lines := make([]domain.SalesOrderLine, 0, len(dto.Lines))
	total := 0.0
	for _, l := range dto.Lines {
		if l.ProductID == uuid.Nil || l.Quantity <= 0 || l.UnitPrice < 0 {
			return nil, apperrors.NewBadRequest("Each line requires a productId, a positive quantity, and a non-negative unit price")
		}
		unitPrice := l.UnitPrice
		if !actor.MaySetPrices(ctx) {
			// The caller never saw the prices (they are redacted for staff), so what
			// they send back is meaningless: keep the price already on the order.
			unitPrice = existingUnitPrice(order.Lines, l.ProductID)
		}
		subtotal := l.Quantity * unitPrice
		total += subtotal
		lines = append(lines, domain.SalesOrderLine{ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: unitPrice, Subtotal: subtotal})
	}

	baseAmount := total
	if uc.currencyUC != nil {
		result, err := uc.currencyUC.Convert(ctx, total, order.Currency, order.OrderDate)
		if err != nil {
			return nil, err
		}
		baseAmount = result.BaseAmount
	}

	// Keep the previous version when the line items actually change, so a revised
	// order can still be analysed later. A reason is mandatory once past draft.
	if linesChanged(order.Lines, lines) {
		if !strings.EqualFold(order.Status, "draft") && strings.TrimSpace(dto.RevisionReason) == "" {
			return nil, apperrors.NewBadRequest("Revision reason is required when changing items of a submitted order")
		}
		snapshot, _ := json.Marshal(order.Lines)
		order.Revision++
		if err := uc.repo.CreateOrderRevision(ctx, &domain.SalesOrderRevision{
			SalesOrderID: order.ID, Revision: order.Revision, ChangedBy: actor.EmailFrom(ctx),
			Reason: strings.TrimSpace(dto.RevisionReason), TotalAmount: order.TotalAmount, LinesJSON: string(snapshot),
		}); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to record order revision")
		}
	}

	order.CustomerName = strings.TrimSpace(dto.CustomerName)
	if strings.EqualFold(order.Status, "rejected") {
		order.Status = "revised"
		order.RejectionReason = ""
		order.RejectedBy = ""
		order.RejectedAt = nil
	}
	order.TotalAmount = total
	order.BaseAmount = baseAmount
	if dto.EMKLCost != nil {
		order.EMKLCost = round2(*dto.EMKLCost)
	}
	if dto.FreightCost != nil {
		order.FreightCost = round2(*dto.FreightCost)
	}
	if dto.TransportCost != nil {
		order.TransportCost = round2(*dto.TransportCost)
	}
	if dto.SaleType != nil {
		order.SaleType = normalizeSaleType(*dto.SaleType, order.Currency)
	}
	if dto.ExchangeRate != nil && *dto.ExchangeRate > 0 {
		order.ExchangeRate = *dto.ExchangeRate
		if !strings.EqualFold(order.Currency, "IDR") {
			order.BaseAmount = round2(total * *dto.ExchangeRate)
		}
	}
	order.Lines = lines
	if dto.PackagingAvailability != nil {
		v, err := normalizeState("packagingAvailability", *dto.PackagingAvailability, "pending", packagingStates)
		if err != nil {
			return nil, err
		}
		order.PackagingAvailability = v
	}
	if dto.COAStatus != nil {
		v, err := normalizeState("coaStatus", *dto.COAStatus, "pending", coaStates)
		if err != nil {
			return nil, err
		}
		order.COAStatus = v
	}
	if dto.ProductionStatus != nil {
		v, err := normalizeState("productionStatus", *dto.ProductionStatus, "not_started", productionStates)
		if err != nil {
			return nil, err
		}
		order.ProductionStatus = v
	}
	if dto.VATExempt != nil {
		order.VATExempt = *dto.VATExempt
	}
	if dto.CustomerID != nil {
		order.CustomerID = dto.CustomerID
	}
	if dto.PaymentTermID != nil {
		order.PaymentTermID = dto.PaymentTermID
	}
	if dto.PaymentTerm != nil {
		order.PaymentTerm = *dto.PaymentTerm
	}
	if dto.DueDate != nil {
		order.DueDate = *dto.DueDate
	}
	if dto.TaxRateID != nil {
		order.TaxRateID = dto.TaxRateID
	}
	if dto.VATRate != nil {
		order.VATRate = *dto.VATRate
	}
	if dto.VATAmount != nil {
		order.VATAmount = *dto.VATAmount
	}
	if dto.CustomerPONumber != nil {
		order.CustomerPONumber = *dto.CustomerPONumber
	}
	if dto.CustomerPOAttachment != nil {
		order.CustomerPOAttachment = *dto.CustomerPOAttachment
	}
	if dto.DPPaid != nil {
		order.DPPaid = *dto.DPPaid
	}
	if dto.DPPercent != nil {
		order.DPPercent = *dto.DPPercent
	}
	if dto.DPAmount != nil {
		order.DPAmount = *dto.DPAmount
	}
	if dto.ShippingAddress != nil {
		order.ShippingAddress = *dto.ShippingAddress
	}
	if dto.ShippingCourier != nil {
		order.ShippingCourier = *dto.ShippingCourier
	}
	if dto.DeliveryDate != nil {
		order.DeliveryDate = *dto.DeliveryDate
	}
	if dto.InvoiceDocType != nil {
		order.InvoiceDocType = *dto.InvoiceDocType
	}
	if dto.InvoiceDocAttachment != nil {
		order.InvoiceDocAttachment = *dto.InvoiceDocAttachment
	}
	if dto.InvoiceDocNumber != nil {
		order.InvoiceDocNumber = *dto.InvoiceDocNumber
	}

	if err := uc.repo.UpdateOrderWithLines(ctx, order); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update sales order")
	}

	return presentOrder(ctx, order), nil
}

func (uc *salesUseCase) AttachInvoiceDocument(ctx context.Context, id uuid.UUID, dto AttachInvoiceDocDTO) (*SalesOrderResponseDTO, error) {
	if strings.TrimSpace(dto.InvoiceDocAttachment) == "" {
		return nil, apperrors.NewBadRequest("Invoice document attachment is required")
	}
	docType := strings.ToUpper(strings.TrimSpace(dto.InvoiceDocType))
	if docType != "CI" && docType != "PI" && docType != "PO" && docType != "PO_MASUK" && docType != "PI_KELUAR" && !strings.Contains(strings.ToLower(dto.InvoiceDocType), "invoice") && !strings.Contains(strings.ToLower(dto.InvoiceDocType), "po") {
		return nil, apperrors.NewBadRequest("Invoice document type must be CI (Commercial Invoice) or PI (Proforma Invoice) or PO")
	}

	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}

	order.InvoiceDocType = docType
	order.InvoiceDocNumber = strings.TrimSpace(dto.InvoiceDocNumber)
	order.InvoiceDocAttachment = strings.TrimSpace(dto.InvoiceDocAttachment)

	if err := uc.repo.UpdateOrder(ctx, order); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to attach invoice document to sales order")
	}

	return presentOrder(ctx, order), nil
}

func (uc *salesUseCase) ListOrders(ctx context.Context, query types.PaginationQuery) ([]SalesOrderResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	orders, total, err := uc.repo.ListOrders(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list orders")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return presentOrders(ctx, orders), meta, nil
}

func quotationLines(inputs []QuotationLineDTO) ([]domain.QuotationLine, float64, error) {
	if len(inputs) == 0 {
		return nil, 0, apperrors.NewBadRequest("At least one quotation item is required")
	}
	lines := make([]domain.QuotationLine, 0, len(inputs))
	total := 0.0
	for i, item := range inputs {
		if strings.TrimSpace(item.Description) == "" || len(strings.TrimSpace(item.Unit)) > 50 || math.IsNaN(item.Quantity) || math.IsInf(item.Quantity, 0) || item.Quantity <= 0 || math.IsNaN(item.UnitPrice) || math.IsInf(item.UnitPrice, 0) || item.UnitPrice < 0 || item.Quantity >= 1e13 || item.UnitPrice >= 1e13 {
			return nil, 0, apperrors.NewBadRequest(fmt.Sprintf("Invalid quotation item %d", i+1))
		}
		quantity := math.Round(item.Quantity*100) / 100
		price := math.Round(item.UnitPrice*100) / 100
		subtotal := math.Round(quantity*price*100) / 100
		total = math.Round((total+subtotal)*100) / 100
		if quantity <= 0 || total >= 1e13 {
			return nil, 0, apperrors.NewBadRequest("Quotation amount or quantity is out of range")
		}
		unit := strings.TrimSpace(item.Unit)
		if unit == "" {
			unit = "pcs"
		}
		lines = append(lines, domain.QuotationLine{ProductID: item.ProductID, Position: i, Description: strings.TrimSpace(item.Description), Unit: unit, Quantity: quantity, UnitPrice: price, Subtotal: subtotal})
	}
	return lines, total, nil
}

func (uc *salesUseCase) CreateQuotation(ctx context.Context, dto CreateQuotationDTO) (*QuotationResponseDTO, error) {
	if strings.TrimSpace(dto.CustomerName) == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}

	lines, total, err := quotationLines(dto.Lines)
	if err != nil {
		return nil, err
	}

	quoNum := dto.QuotationNumber
	parentQuoID := dto.ParentQuotationID
	parentQuoNum := dto.ParentQuotationNumber
	revNum := dto.RevisionNumber
	customerPOID := dto.CustomerPOID
	customerPONumber := strings.TrimSpace(dto.CustomerPONumber)

	// If this is a revision of an existing quotation
	if parentQuoID != nil {
		parentQuo, err := uc.repo.GetQuotationByID(ctx, *parentQuoID)
		if err == nil && parentQuo != nil {
			if customerPOID == nil && parentQuo.CustomerPOID != nil {
				customerPOID = parentQuo.CustomerPOID
				customerPONumber = parentQuo.CustomerPONumber
			}
			if parentQuoNum == "" {
				parentQuoNum = parentQuo.QuotationNumber
			}
			if revNum <= 0 {
				revNum = parentQuo.RevisionNumber + 1
			}
			if quoNum == "" {
				baseNum := parentQuo.QuotationNumber
				if idx := strings.LastIndex(baseNum, "-R"); idx != -1 {
					baseNum = baseNum[:idx]
				}
				quoNum = fmt.Sprintf("%s-R%d", baseNum, revNum)
			}
			// Mark parent quotation as Revised and superseded so it is hidden and traced as historical reference
			parentQuo.Status = "Revised"
			parentQuo.IsSuperseded = true
			if parentQuo.Notes == "" || strings.HasPrefix(parentQuo.Notes, "Telah direvisi") {
				parentQuo.Notes = fmt.Sprintf("Telah direvisi menjadi %s", quoNum)
			}
			_ = uc.repo.UpdateQuotation(ctx, parentQuo)
		}
	}

	if quoNum == "" {
		var err error
		quoNum, err = docseq.Next(ctx, uc.repo, "QUO", "")
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate quotation number")
		}
	}

	validUntil := dto.ValidUntil
	if validUntil == "" {
		validUntil = time.Now().AddDate(0, 1, 0).Format("2006-01-02")
	}

	currency := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if currency == "" {
		currency = uc.resolveCustomerCurrency(ctx, dto.CustomerID, dto.CustomerName)
	}
	if currency == "" {
		currency = "IDR"
	}

	quo := &domain.Quotation{
		LeadID:                dto.LeadID,
		CustomerID:            dto.CustomerID,
		CustomerPOID:          customerPOID,
		CustomerPONumber:      customerPONumber,
		PaymentTermID:         dto.PaymentTermID,
		PaymentTerm:           strings.TrimSpace(dto.PaymentTerm),
		TaxRateID:             dto.TaxRateID,
		VATRate:               dto.VATRate,
		VATAmount:             dto.VATAmount,
		VATExempt:             dto.VATExempt,
		QuotationNumber:       quoNum,
		CustomerName:          strings.TrimSpace(dto.CustomerName),
		TotalAmount:           total,
		Currency:              currency,
		Lines:                 lines,
		Status:                "Sent",
		ValidUntil:            validUntil,
		Notes:                 strings.TrimSpace(dto.Notes),
		ParentQuotationID:     parentQuoID,
		ParentQuotationNumber: parentQuoNum,
		RevisionNumber:        revNum,
		IsSuperseded:          false,
	}
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		quo.CreatedByID = &uid
	}
	if name := actor.DisplayNameFrom(ctx); name != "" {
		quo.CreatedByName = name
	}

	if err := uc.repo.CreateQuotation(ctx, quo); err != nil {
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		return nil, apperrors.NewInternal(err, "Failed to create quotation")
	}

	// Update Customer PO if linked: set status to Negotiating and link to this active quotation
	if customerPOID != nil {
		if po, err := uc.repo.GetCustomerPOByID(ctx, *customerPOID); err == nil && po != nil {
			po.Status = "Negotiating"
			po.QuotationID = &quo.ID
			po.QuotationNumber = quo.QuotationNumber
			_ = uc.repo.UpdateCustomerPO(ctx, po)
		}
	} else if customerPONumber != "" {
		pos, _, err := uc.repo.ListCustomerPOs(ctx, types.PaginationQuery{Search: customerPONumber, Page: 1, PerPage: 10})
		if err == nil {
			for _, po := range pos {
				if strings.EqualFold(strings.TrimSpace(po.PoNumber), customerPONumber) {
					po.Status = "Negotiating"
					po.QuotationID = &quo.ID
					po.QuotationNumber = quo.QuotationNumber
					_ = uc.repo.UpdateCustomerPO(ctx, &po)
					break
				}
			}
		}
	}

	return ToQuotationResponse(quo), nil
}

func (uc *salesUseCase) GetQuotationByID(ctx context.Context, id uuid.UUID) (*QuotationResponseDTO, error) {
	quo, err := uc.repo.GetQuotationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get quotation")
	}
	if quo == nil {
		return nil, apperrors.NewNotFound("Quotation not found")
	}
	return ToQuotationResponse(quo), nil
}

// UpdateQuotation replaces a quotation's customer name, validity, and line
// items. Only quotations that have not yet been converted to a sales order
// may be edited, since a converted quotation's totals are already reflected
// in a real order.
func (uc *salesUseCase) UpdateQuotation(ctx context.Context, id uuid.UUID, dto UpdateQuotationDTO) (*QuotationResponseDTO, error) {
	quo, err := uc.repo.GetQuotationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get quotation")
	}
	if quo == nil {
		return nil, apperrors.NewNotFound("Quotation not found")
	}
	if quo.Status == "Converted" {
		return nil, apperrors.NewBadRequest("Quotation has already been converted to a sales order and can no longer be edited")
	}
	if strings.TrimSpace(dto.CustomerName) == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}

	lines, total, err := quotationLines(dto.Lines)
	if err != nil {
		return nil, err
	}

	validUntil := dto.ValidUntil
	if validUntil == "" {
		validUntil = quo.ValidUntil
	}

	quo.CustomerName = strings.TrimSpace(dto.CustomerName)
	if dto.CustomerID != nil {
		quo.CustomerID = dto.CustomerID
	}
	if dto.PaymentTermID != nil {
		quo.PaymentTermID = dto.PaymentTermID
	}
	if dto.PaymentTerm != "" {
		quo.PaymentTerm = strings.TrimSpace(dto.PaymentTerm)
	}
	if dto.TaxRateID != nil {
		quo.TaxRateID = dto.TaxRateID
	}
	if dto.VATRate != nil {
		quo.VATRate = *dto.VATRate
	}
	if dto.VATAmount != nil {
		quo.VATAmount = *dto.VATAmount
	}
	if dto.VATExempt != nil {
		quo.VATExempt = *dto.VATExempt
	}
	quo.ValidUntil = validUntil
	quo.TotalAmount = total
	quo.Lines = lines
	if dto.Currency != "" {
		quo.Currency = strings.TrimSpace(dto.Currency)
	}
	if dto.Status != "" {
		quo.Status = strings.TrimSpace(dto.Status)
	}
	if dto.Notes != "" {
		quo.Notes = strings.TrimSpace(dto.Notes)
	}
	if dto.IsSuperseded != nil {
		quo.IsSuperseded = *dto.IsSuperseded
	}
	if dto.ParentQuotationID != nil {
		quo.ParentQuotationID = dto.ParentQuotationID
	}
	if dto.ParentQuotationNumber != "" {
		quo.ParentQuotationNumber = dto.ParentQuotationNumber
	}
	if dto.RevisionNumber != nil {
		quo.RevisionNumber = *dto.RevisionNumber
	}

	if err := uc.repo.UpdateQuotation(ctx, quo); err != nil {
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		return nil, apperrors.NewInternal(err, "Failed to update quotation")
	}

	return ToQuotationResponse(quo), nil
}

// CancelQuotation marks a quotation as Cancelled.
func (uc *salesUseCase) CancelQuotation(ctx context.Context, id uuid.UUID, reason string) (*QuotationResponseDTO, error) {
	quo, err := uc.repo.GetQuotationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get quotation")
	}
	if quo == nil {
		return nil, apperrors.NewNotFound("Quotation not found")
	}
	if quo.Status == "Converted" {
		return nil, apperrors.NewBadRequest("Quotation has already been converted to a sales order and cannot be cancelled")
	}
	quo.Status = "Cancelled"
	quo.CancellationReason = strings.TrimSpace(reason)
	if err := uc.repo.UpdateQuotation(ctx, quo); err != nil {
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) {
			return nil, appErr
		}
		return nil, apperrors.NewInternal(err, "Failed to cancel quotation")
	}

	return ToQuotationResponse(quo), nil
}

func (uc *salesUseCase) ListQuotations(ctx context.Context, query types.PaginationQuery) ([]QuotationResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	quotations, total, err := uc.repo.ListQuotations(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list quotations")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToQuotationResponseList(quotations), meta, nil
}

// ConvertQuotationToOrder turns a still-valid, not-yet-converted Quotation
// into a real Sales Order, reusing CreateOrder's stock-check-then-commit
// logic so a converted order behaves identically to a manually entered one.
// The quotation's line items and pricing carry over untouched.
func (uc *salesUseCase) ConvertQuotationToOrder(ctx context.Context, id uuid.UUID) (*SalesOrderResponseDTO, error) {
	quo, err := uc.repo.GetQuotationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get quotation")
	}
	if quo == nil {
		return nil, apperrors.NewNotFound("Quotation not found")
	}
	if quo.Status == "Converted" {
		return nil, apperrors.NewBadRequest("Quotation has already been converted to a sales order")
	}
	if quo.ValidUntil != "" {
		// ValidUntil parses to midnight of that day, so compare against the
		// end of that day (23:59:59) rather than its start - otherwise a
		// quotation reads as "expired" for the rest of its own valid day.
		if validUntil, err := time.Parse("2006-01-02", quo.ValidUntil); err == nil && time.Now().After(validUntil.Add(24*time.Hour-time.Nanosecond)) {
			return nil, apperrors.NewBadRequest("Quotation has expired and can no longer be converted")
		}
	}

	lines := make([]SalesOrderLineDTO, 0, len(quo.Lines))
	for _, l := range quo.Lines {
		if l.ProductID == nil {
			continue
		}
		lines = append(lines, SalesOrderLineDTO{ProductID: *l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice})
	}

	order, err := uc.CreateOrder(ctx, CreateSalesOrderDTO{
		CustomerID:       quo.CustomerID,
		CustomerName:     quo.CustomerName,
		TotalAmount:      quo.TotalAmount,
		Currency:         quo.Currency,
		CustomerPONumber: quo.CustomerPONumber,
		Status:           "draft",
		PaymentTermID:    quo.PaymentTermID,
		PaymentTerm:      quo.PaymentTerm,
		TaxRateID:        quo.TaxRateID,
		VATRate:          quo.VATRate,
		VATAmount:        quo.VATAmount,
		VATExempt:        quo.VATExempt,
		Lines:            lines,
	})
	if err != nil {
		return nil, err
	}

	quo.Status = "Converted"
	if err := uc.repo.UpdateQuotation(ctx, quo); err != nil {
		return nil, apperrors.NewInternal(err, "Sales order created but failed to mark quotation as converted")
	}

	// If linked to Customer PO, mark PO as Agreed
	if quo.CustomerPOID != nil {
		if po, err := uc.repo.GetCustomerPOByID(ctx, *quo.CustomerPOID); err == nil && po != nil {
			po.Status = "Agreed"
			po.QuotationID = &quo.ID
			po.QuotationNumber = quo.QuotationNumber
			_ = uc.repo.UpdateCustomerPO(ctx, po)
		}
	}

	return order, nil
}

func normalizeSaleType(explicit, curr string) string {
	st := strings.ToLower(strings.TrimSpace(explicit))
	if st == "local" || st == "export" {
		return st
	}
	if curr != "" && !strings.EqualFold(strings.TrimSpace(curr), "IDR") {
		return "export"
	}
	return "local"
}

func (uc *salesUseCase) CreateInvoice(ctx context.Context, dto CreateInvoiceDTO) (*InvoiceResponseDTO, error) {
	if dto.CustomerName == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}

	invDate := strings.TrimSpace(dto.InvoiceDate)
	if invDate == "" {
		invDate = time.Now().Format("2006-01-02")
	}
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, invDate); err != nil {
			return nil, err
		}
	}

	invNum := dto.InvoiceNumber
	if invNum == "" {
		var err error
		invNum, err = docseq.Next(ctx, uc.repo, "INV", invDate)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate invoice number")
		}
	}

	dueDate := dto.DueDate
	paymentTermID := dto.PaymentTermID
	paymentTerm := strings.TrimSpace(dto.PaymentTerm)
	taxRateID := dto.TaxRateID
	customerID := dto.CustomerID
	shippingCourier := strings.TrimSpace(dto.ShippingCourier)
	curr := strings.ToUpper(strings.TrimSpace(dto.Currency))
	saleType := strings.ToLower(strings.TrimSpace(dto.SaleType))
	var linkedOrderVATExempt bool

	if dto.SalesOrderID != nil {
		order, err := uc.repo.GetOrderByID(ctx, *dto.SalesOrderID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to get sales order")
		}
		if order == nil {
			return nil, apperrors.NewNotFound("Sales order not found")
		}
		if isUnapprovedOrderStatus(order.Status) {
			return nil, apperrors.NewConflict(fmt.Sprintf("Sales Order %s belum disetujui (status: %s) sehingga tidak dapat dibuatkan faktur", order.OrderNumber, order.Status))
		}
		// PPN switched off on the order (e.g. export): never add VAT to its invoices.
		if order.VATExempt {
			dto.ApplyVAT = false
			linkedOrderVATExempt = true
		}
		if saleType == "" {
			saleType = strings.ToLower(strings.TrimSpace(order.SaleType))
		}
		if customerID == nil {
			customerID = order.CustomerID
		}
		if paymentTermID == nil {
			paymentTermID = order.PaymentTermID
		}
		if paymentTerm == "" {
			paymentTerm = order.PaymentTerm
		}
		if taxRateID == nil {
			taxRateID = order.TaxRateID
		}
		if curr == "" {
			curr = order.Currency
		}
		if shippingCourier == "" {
			shippingCourier = strings.TrimSpace(order.ShippingCourier)
		}
	}
	if curr == "" {
		curr = uc.resolveCustomerCurrency(ctx, customerID, dto.CustomerName)
	}
	if curr == "" {
		curr = "IDR"
	}
	saleType = normalizeSaleType(saleType, curr)
	if saleType == "export" && linkedOrderVATExempt {
		dto.ApplyVAT = false
	}

	rate := dto.ExchangeRate
	if curr == "IDR" {
		rate = 1
	} else if rate <= 0 {
		if uc.currencyUC != nil {
			conv, err := uc.currencyUC.Convert(ctx, 1, curr, invDate)
			if err == nil && conv != nil && conv.RateToBase > 0 {
				rate = conv.RateToBase
			}
		}
		if rate <= 0 {
			return nil, apperrors.NewBadRequest("Kurs " + curr + " wajib diisi atau diatur di modul Mata Uang")
		}
	}

	if dueDate == "" {
		days := parseDaysFromTerm(paymentTerm)
		baseTime, parseErr := time.Parse("2006-01-02", invDate)
		if parseErr != nil {
			baseTime = time.Now()
		}
		if days > 0 {
			dueDate = baseTime.AddDate(0, 0, days).Format("2006-01-02")
		} else if isImmediateTerm(paymentTerm) {
			dueDate = baseTime.Format("2006-01-02")
		} else {
			dueDate = baseTime.AddDate(0, 1, 0).Format("2006-01-02")
		}
	}

	totalAdditional := round2(dto.AdditionalCost + dto.EMKLCost + dto.FreightCost + dto.TransportCost)
	amounts, err := financeApp.ComputeInvoiceAmounts(financeApp.InvoiceAdjustmentInput{
		Subtotal: dto.TotalAmount, DiscountPercent: dto.DiscountPercent, DiscountAmount: dto.DiscountAmount,
		AdditionalCost: totalAdditional, RoundTo: dto.RoundTo,
		VAT: financeApp.VATInput{Apply: dto.ApplyVAT, Rate: dto.VATRate, OtherValueBase: dto.VATOtherValueBase == nil || *dto.VATOtherValueBase},
	})
	if err != nil {
		return nil, err
	}

	if diff := round2(dto.TargetTotal - amounts.Total); dto.TargetTotal > 0 && math.Abs(diff) <= 1 {
		amounts.Rounding, amounts.Total = round2(amounts.Rounding+diff), dto.TargetTotal
	}

	baseTotal := math.Round(amounts.Total*rate*100) / 100
	inv := &domain.Invoice{
		TaxBase:           amounts.VAT.TaxBase,
		DPPOtherValue:     amounts.VAT.DPPOtherValue,
		VATRate:           amounts.VAT.Rate,
		VATOtherValueBase: amounts.VAT.OtherValueBase,
		VATAmount:         amounts.VAT.Amount,
		InvoiceNumber:     invNum,
		CustomerID:        customerID,
		CustomerName:      dto.CustomerName,
		PaymentTermID:     paymentTermID,
		PaymentTerm:       paymentTerm,
		TaxRateID:         taxRateID,
		Currency:          curr,
		ExchangeRate:      rate,
		BaseTotal:         baseTotal,
		SaleType:          saleType,
		TotalAmount:       amounts.Total,
		Subtotal:          amounts.Subtotal,
		DiscountAmount:    amounts.Discount,
		AdditionalCost:    round2(dto.AdditionalCost),
		EMKLCost:          round2(dto.EMKLCost),
		FreightCost:       round2(dto.FreightCost),
		TransportCost:     round2(dto.TransportCost),
		RoundingAmount:    amounts.Rounding,
		InvoiceDate:       invDate,
		DueDate:           dueDate,
		PaidAmount:        0,
		Status:            "draft",
		CreatedByEmail:    actor.EmailFrom(ctx),
		SalesOrderID:      dto.SalesOrderID,
		BankAccountID:     dto.BankAccountID,
		ShippingCourier:   shippingCourier,
		Notes:             strings.TrimSpace(dto.Notes),
	}

	if err := uc.repo.CreateInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create invoice")
	}

	return ToInvoiceResponse(inv), nil
}

func (uc *salesUseCase) postInvoiceAccounting(ctx context.Context, inv *domain.Invoice) {
	e := InvoiceLedgerEntry(inv)
	if dp, ok := uc.ledger.(financeApp.DetailedLedgerPoster); ok {
		srcID := inv.ID
		if _, err := dp.PostDetailedEntry(ctx, financeApp.DetailedLedgerEntry{
			Date:        inv.InvoiceDate,
			EntryPrefix: "AUTO",
			JournalType: "SI",
			SourceDoc:   e.SourceDoc,
			SourceType:  "sales_invoice",
			SourceID:    &srcID,
			Memo:        e.Memo,
			Lines:       e.Lines,
		}); err != nil {
			slog.Warn("sales: failed to post detailed invoice ledger entry", "sourceDoc", e.SourceDoc, "error", err)
		}
	} else {
		uc.postLedger(ctx, e.SourceDoc, e.Memo, e.Lines)
	}
	uc.syncReceivable(ctx, inv)
}

func (uc *salesUseCase) UpdateInvoice(ctx context.Context, id uuid.UUID, dto UpdateInvoiceDTO) (*InvoiceResponseDTO, error) {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Sales invoice not found")
	}
	norm := strings.ToLower(strings.TrimSpace(inv.Status))
	if norm != "draft" && norm != "rejected" && norm != "revised" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Faktur penjualan berstatus %s tidak dapat diubah", inv.Status))
	}
	if strings.TrimSpace(dto.CustomerName) == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}

	invDate := strings.TrimSpace(dto.InvoiceDate)
	if invDate == "" {
		invDate = inv.InvoiceDate
	}
	if invDate == "" {
		invDate = time.Now().Format("2006-01-02")
	}
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, invDate); err != nil {
			return nil, err
		}
	}

	curr := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if curr == "" {
		curr = inv.Currency
	}
	if curr == "" {
		curr = "IDR"
	}
	rate := dto.ExchangeRate
	if curr == "IDR" {
		rate = 1
	} else if rate <= 0 {
		if uc.currencyUC != nil {
			conv, err := uc.currencyUC.Convert(ctx, 1, curr, invDate)
			if err == nil && conv != nil && conv.RateToBase > 0 {
				rate = conv.RateToBase
			}
		}
		if rate <= 0 {
			rate = inv.ExchangeRate
		}
		if rate <= 0 {
			return nil, apperrors.NewBadRequest("Kurs " + curr + " wajib diisi atau diatur di modul Mata Uang")
		}
	}

	paymentTerm := strings.TrimSpace(dto.PaymentTerm)
	if paymentTerm == "" {
		paymentTerm = inv.PaymentTerm
	}
	dueDate := strings.TrimSpace(dto.DueDate)
	if dueDate == "" {
		dueDate = inv.DueDate
	}

	totalAdditionalUpd := round2(dto.AdditionalCost + dto.EMKLCost + dto.FreightCost + dto.TransportCost)
	amounts, err := financeApp.ComputeInvoiceAmounts(financeApp.InvoiceAdjustmentInput{
		Subtotal: dto.TotalAmount, DiscountPercent: dto.DiscountPercent, DiscountAmount: dto.DiscountAmount,
		AdditionalCost: totalAdditionalUpd, RoundTo: dto.RoundTo,
		VAT: financeApp.VATInput{Apply: dto.ApplyVAT, Rate: dto.VATRate, OtherValueBase: dto.VATOtherValueBase == nil || *dto.VATOtherValueBase},
	})
	if err != nil {
		return nil, err
	}

	inv.CustomerID = dto.CustomerID
	inv.CustomerName = strings.TrimSpace(dto.CustomerName)
	inv.PaymentTermID = dto.PaymentTermID
	inv.PaymentTerm = paymentTerm
	inv.TaxRateID = dto.TaxRateID
	inv.InvoiceDate = invDate
	inv.DueDate = dueDate
	inv.Currency = curr
	inv.ExchangeRate = rate
	inv.BaseTotal = math.Round(amounts.Total*rate*100) / 100
	inv.SaleType = normalizeSaleType(dto.SaleType, curr)
	inv.TotalAmount = amounts.Total
	inv.Subtotal = amounts.Subtotal
	inv.DiscountAmount = amounts.Discount
	inv.AdditionalCost = round2(dto.AdditionalCost)
	inv.EMKLCost = round2(dto.EMKLCost)
	inv.FreightCost = round2(dto.FreightCost)
	inv.TransportCost = round2(dto.TransportCost)
	inv.RoundingAmount = amounts.Rounding
	inv.TaxBase = amounts.VAT.TaxBase
	inv.DPPOtherValue = amounts.VAT.DPPOtherValue
	inv.VATRate = amounts.VAT.Rate
	inv.VATOtherValueBase = amounts.VAT.OtherValueBase
	inv.VATAmount = amounts.VAT.Amount
	inv.SalesOrderID = dto.SalesOrderID
	inv.BankAccountID = dto.BankAccountID
	inv.ShippingCourier = strings.TrimSpace(dto.ShippingCourier)
	inv.Notes = strings.TrimSpace(dto.Notes)

	if norm == "rejected" {
		inv.Status = "revised"
		inv.RejectionReason = ""
	}
	if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update sales invoice")
	}
	return ToInvoiceResponse(inv), nil
}

func (uc *salesUseCase) SubmitInvoice(ctx context.Context, id uuid.UUID) (*InvoiceResponseDTO, error) {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Sales invoice not found")
	}
	norm := strings.ToLower(strings.TrimSpace(inv.Status))
	if norm != "draft" && norm != "revised" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Faktur penjualan berstatus %s tidak dapat dikirim untuk approval", inv.Status))
	}

	requiresApproval := false
	if uc.approvalUC != nil {
		amt := inv.BaseTotal
		if amt <= 0 {
			amt = inv.TotalAmount
		}
		res, err := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   salesInvoiceDocumentType,
			DocumentID:     inv.ID,
			DocumentNumber: inv.InvoiceNumber,
			Amount:         amt,
			RequesterName:  inv.CreatedByEmail,
		})
		if err != nil {
			return nil, err
		}
		if res != nil && res.RequiresApproval {
			requiresApproval = true
		}
	}

	if requiresApproval {
		inv.Status = "pending_approval"
		if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update invoice status")
		}
		return ToInvoiceResponse(inv), nil
	}

	if err := uc.FinalizeInvoiceApproved(ctx, inv.ID); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetInvoiceByID(ctx, inv.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	return ToInvoiceResponse(updated), nil
}

func (uc *salesUseCase) ApproveInvoice(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*InvoiceResponseDTO, error) {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Sales invoice not found")
	}
	if err := sod.ForbidSelfApproval(ctx, inv.CreatedByEmail); err != nil {
		return nil, err
	}
	if strings.ToLower(strings.TrimSpace(inv.Status)) != "pending_approval" {
		return nil, apperrors.NewConflict("Faktur penjualan ini tidak sedang menunggu approval")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, salesInvoiceDocumentType, inv.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.ApproveStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			updated, err := uc.repo.GetInvoiceByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
			}
			return ToInvoiceResponse(updated), nil
		}
	}

	if dto.ActorName != "" && actor.NameFrom(ctx) == "" {
		ctx = actor.WithName(ctx, dto.ActorName)
	}
	if err := uc.FinalizeInvoiceApproved(ctx, id); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	return ToInvoiceResponse(updated), nil
}

func (uc *salesUseCase) RejectInvoice(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*InvoiceResponseDTO, error) {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Sales invoice not found")
	}
	if strings.ToLower(strings.TrimSpace(inv.Status)) != "pending_approval" {
		return nil, apperrors.NewConflict("Faktur penjualan ini tidak sedang menunggu approval")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, salesInvoiceDocumentType, inv.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.RejectStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			updated, err := uc.repo.GetInvoiceByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
			}
			return ToInvoiceResponse(updated), nil
		}
	}

	if err := uc.FinalizeInvoiceRejected(ctx, id, dto.Comments); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	return ToInvoiceResponse(updated), nil
}

func (uc *salesUseCase) FinalizeInvoiceApproved(ctx context.Context, id uuid.UUID) error {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	if inv == nil {
		return apperrors.NewNotFound("Sales invoice not found")
	}
	norm := strings.ToLower(strings.TrimSpace(inv.Status))
	if norm == "approved" || norm == "paid" || norm == "partial" || norm == "pending" {
		return nil
	}
	if norm != "pending_approval" && norm != "draft" && norm != "revised" {
		return nil
	}
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, inv.InvoiceDate); err != nil {
			return err
		}
	}
	inv.Status = "approved"
	now := time.Now()
	inv.ApprovedAt = &now
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		inv.ApprovedByID = &uid
	}
	if name := actor.DisplayNameFrom(ctx); name != "" {
		inv.ApprovedByName = name
	}
	if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
		return apperrors.NewInternal(err, "Failed to approve sales invoice")
	}
	uc.postInvoiceAccounting(ctx, inv)
	return nil
}

func (uc *salesUseCase) FinalizeInvoiceRejected(ctx context.Context, id uuid.UUID, reason string) error {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	if inv == nil {
		return apperrors.NewNotFound("Sales invoice not found")
	}
	if strings.ToLower(strings.TrimSpace(inv.Status)) != "pending_approval" {
		return nil
	}
	inv.Status = "rejected"
	if strings.TrimSpace(reason) != "" {
		inv.RejectionReason = strings.TrimSpace(reason)
	}
	if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
		return apperrors.NewInternal(err, "Failed to reject sales invoice")
	}
	return nil
}

type InvoicePrintPackageDTO struct {
	Invoice    *InvoiceResponseDTO     `json:"invoice"`
	SalesOrder *SalesOrderResponseDTO  `json:"salesOrder,omitempty"`
	Deliveries []DeliveryResponseDTO   `json:"deliveries"`
	Payments   []InvoicePaymentItemDTO `json:"payments"`
}

func (uc *salesUseCase) GetInvoicePrintPackage(ctx context.Context, id uuid.UUID) (*InvoicePrintPackageDTO, error) {
	inv, err := uc.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, err
	}
	pkg := &InvoicePrintPackageDTO{
		Invoice:    inv,
		Deliveries: []DeliveryResponseDTO{},
		Payments:   []InvoicePaymentItemDTO{},
	}
	if inv.SalesOrderID != nil && *inv.SalesOrderID != uuid.Nil {
		if so, err := uc.GetOrderByID(ctx, *inv.SalesOrderID); err == nil && so != nil {
			pkg.SalesOrder = so
		}
		if dels, err := uc.repo.ListDeliveriesByOrderID(ctx, *inv.SalesOrderID); err == nil {
			pkg.Deliveries = ToDeliveryResponseList(dels)
		}
	}
	if pays, err := uc.ListInvoicePayments(ctx, id); err == nil && pays != nil {
		pkg.Payments = pays
	}
	return pkg, nil
}

func (uc *salesUseCase) GetInvoiceByID(ctx context.Context, id uuid.UUID) (*InvoiceResponseDTO, error) {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Invoice not found")
	}
	resp := ToInvoiceResponse(inv)
	if resp.ShippingCourier == "" && inv.SalesOrderID != nil {
		if order, orderErr := uc.repo.GetOrderByID(ctx, *inv.SalesOrderID); orderErr == nil && order != nil {
			if c := strings.TrimSpace(order.ShippingCourier); c != "" {
				resp.ShippingCourier = c
			}
		}
	}
	return resp, nil
}

func (uc *salesUseCase) ListInvoices(ctx context.Context, query types.PaginationQuery) ([]InvoiceResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	invoices, total, err := uc.repo.ListInvoices(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list invoices")
	}

	resp := ToInvoiceResponseList(invoices)
	orderCouriers := make(map[uuid.UUID]string)
	for i := range resp {
		if resp[i].ShippingCourier != "" || resp[i].SalesOrderID == nil {
			continue
		}
		oid := *resp[i].SalesOrderID
		courier, cached := orderCouriers[oid]
		if !cached {
			if order, orderErr := uc.repo.GetOrderByID(ctx, oid); orderErr == nil && order != nil {
				courier = strings.TrimSpace(order.ShippingCourier)
			}
			orderCouriers[oid] = courier
		}
		if courier != "" {
			resp[i].ShippingCourier = courier
		}
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return resp, meta, nil
}

func (uc *salesUseCase) RecordInvoicePayment(ctx context.Context, id uuid.UUID, dto RecordSalesPaymentDTO) (*InvoiceResponseDTO, error) {
	if dto.Amount <= 0 {
		return nil, apperrors.NewBadRequest("Payment amount must be positive")
	}
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Sales invoice not found")
	}
	switch strings.ToLower(strings.TrimSpace(inv.Status)) {
	case "draft", "revised", "pending_approval", "rejected", "cancelled":
		return nil, apperrors.NewConflict(fmt.Sprintf("Faktur penjualan berstatus %s belum disetujui sehingga tidak dapat menerima pembayaran", inv.Status))
	}
	remaining := math.Round((inv.TotalAmount-inv.CreditedAmount-inv.PaidAmount)*100) / 100
	if dto.Amount > remaining+0.005 {
		return nil, apperrors.NewBadRequest("Payment amount would exceed the amount still owed on the invoice")
	}

	payDate := strings.TrimSpace(dto.Date)
	if payDate == "" {
		payDate = time.Now().Format("2006-01-02")
	}

	if uc.cashBank != nil {
		if dto.CashBankAccountID == nil || *dto.CashBankAccountID == uuid.Nil {
			return nil, apperrors.NewBadRequest("Pilih rekening Kas/Bank terlebih dahulu")
		}
		invCurr := inv.Currency
		if invCurr == "" {
			invCurr = "IDR"
		}
		invRate := inv.ExchangeRate
		if invRate <= 0 {
			invRate = 1
		}
		arApIDR := math.Round(dto.Amount*invRate*100) / 100
		newPaid := math.Round((inv.PaidAmount+dto.Amount)*100) / 100
		sourceDoc := fmt.Sprintf("%s%.2f", InvoicePaymentPrefix(inv), newPaid)
		desc := strings.TrimSpace(dto.Notes)
		if desc == "" {
			desc = "Pembayaran invoice " + inv.InvoiceNumber
		}
		if _, err := uc.cashBank.RecordFromSource(ctx, financeApp.SourceCashBankInput{
			Type:              "receipt",
			Date:              payDate,
			CashBankAccountID: *dto.CashBankAccountID,
			SourceDoc:         sourceDoc,
			SourceType:        "sales_invoice",
			SourceID:          inv.ID,
			SourceNo:          inv.InvoiceNumber,
			PartyType:         "customer",
			PartyID:           inv.CustomerID,
			PartyName:         inv.CustomerName,
			CounterAccount:    financeApp.AccountReceivble,
			Description:       desc,
			PaymentMethod:     dto.PaymentMethod,
			ReferenceNo:       dto.ReferenceNo,
			AmountFC:          dto.Amount,
			AmountIDR:         dto.AmountIDR,
			ExchangeRate:      dto.ExchangeRate,
			CounterAmountIDR:  arApIDR,
			CounterAmountFC:   dto.Amount,
			CounterCurrency:   invCurr,
			CounterRate:       invRate,
		}); err != nil {
			return nil, err
		}
		inv.PaidAmount = newPaid
		inv.Status = salesInvoiceStatus(inv.TotalAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
		if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update invoice paid amount")
		}
		uc.syncReceivable(ctx, inv)
		return ToInvoiceResponse(inv), nil
	}

	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, payDate); err != nil {
			return nil, err
		}
	}
	inv.PaidAmount += dto.Amount
	inv.Status = salesInvoiceStatus(inv.TotalAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
	if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to record payment")
	}

	e := InvoicePaymentLedgerEntry(inv, dto.Amount)
	uc.postLedger(ctx, e.SourceDoc, e.Memo, e.Lines)
	uc.syncReceivable(ctx, inv)
	return ToInvoiceResponse(inv), nil
}

func (uc *salesUseCase) ListInvoicePayments(ctx context.Context, id uuid.UUID) ([]InvoicePaymentItemDTO, error) {
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Sales invoice not found")
	}
	if uc.cashBank == nil {
		return []InvoicePaymentItemDTO{}, nil
	}
	vouchers, err := uc.cashBank.ListBySource(ctx, "sales_invoice", id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat pembayaran")
	}
	out := make([]InvoicePaymentItemDTO, 0, len(vouchers))
	for _, v := range vouchers {
		settled := v.TotalFC
		if len(v.Lines) > 0 && v.Lines[0].AmountFC > 0 {
			settled = v.Lines[0].AmountFC
		} else if settled <= 0 {
			settled = v.Total
		}
		curr := v.Currency
		if curr == "" {
			curr = "IDR"
		}
		out = append(out, InvoicePaymentItemDTO{
			ID:                v.ID,
			Number:            v.Number,
			Date:              v.Date,
			CashBankAccountID: v.CashBankAccountID,
			Currency:          curr,
			ExchangeRate:      v.ExchangeRate,
			TotalFC:           v.TotalFC,
			Total:             v.Total,
			SettledInvoiceAmt: settled,
			PaymentMethod:     v.PaymentMethod,
			ReferenceNo:       v.ReferenceNo,
			Status:            v.Status,
			Voided:            v.Voided,
			VoidReason:        v.VoidReason,
			CreatedAt:         v.CreatedAt,
		})
	}
	return out, nil
}

func (uc *salesUseCase) CancelInvoicePayment(ctx context.Context, id, voucherID uuid.UUID, reason string) (*InvoiceResponseDTO, error) {
	if uc.cashBank == nil {
		return nil, apperrors.NewInternal(nil, "CashBankService tidak tersedia")
	}
	inv, err := uc.repo.GetInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Sales invoice not found")
	}
	v, err := uc.cashBank.CancelFromSource(ctx, "sales_invoice", id, voucherID, reason)
	if err != nil {
		return nil, err
	}
	settledFC := v.TotalFC
	if len(v.Lines) > 0 && v.Lines[0].AmountFC > 0 {
		settledFC = v.Lines[0].AmountFC
	} else if settledFC <= 0 {
		settledFC = v.Total
	}
	inv.PaidAmount = math.Round((inv.PaidAmount-settledFC)*100) / 100
	if inv.PaidAmount < 0 {
		inv.PaidAmount = 0
	}
	inv.Status = salesInvoiceStatus(inv.TotalAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
	if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Pembayaran dibatalkan tetapi gagal memperbarui saldo invoice")
	}
	uc.syncReceivable(ctx, inv)
	return ToInvoiceResponse(inv), nil
}

// syncReceivable mirrors the invoice into finance's AR sub-ledger. Like
// postLedger, a failure is logged rather than failing the invoice.
func (uc *salesUseCase) syncReceivable(ctx context.Context, inv *domain.Invoice) {
	if uc.ledger == nil {
		return
	}
	if err := uc.ledger.UpsertReceivable(ctx, InvoiceSubledgerDoc(inv)); err != nil {
		slog.Warn("sales: failed to sync receivable", "invoice", inv.ID, "error", err)
	}
}

// postLedger records an automatic journal entry. A ledger failure must not
// roll back the business document, so it is logged for later reconciliation.
func (uc *salesUseCase) postLedger(ctx context.Context, sourceDoc, memo string, lines []financeApp.LedgerLine) {
	if uc.ledger == nil {
		return
	}
	if err := uc.ledger.PostEntry(ctx, sourceDoc, memo, lines); err != nil {
		slog.Warn("sales: failed to post ledger entry", "sourceDoc", sourceDoc, "error", err)
	}
}

// salesInvoiceStatus derives pending/partial/paid/overdue from amounts and due date,
// mirroring procurement's purchaseInvoiceStatus. Kept as a local copy rather than a
// cross-module call so sales and procurement can evolve independently.
func salesInvoiceStatus(total, paid float64, dueDate string) string {
	if paid >= total {
		return "paid"
	}
	if paid > 0 {
		if due, err := time.Parse("2006-01-02", dueDate); err == nil && time.Now().After(due) {
			return "overdue"
		}
		return "partial"
	}
	if due, err := time.Parse("2006-01-02", dueDate); err == nil && time.Now().After(due) {
		return "overdue"
	}
	return "pending"
}

func (uc *salesUseCase) CreateDelivery(ctx context.Context, dto CreateDeliveryDTO) (*DeliveryResponseDTO, error) {
	if dto.CustomerName == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}
	if dto.SalesOrderID == uuid.Nil {
		return nil, apperrors.NewBadRequest("A valid sales order must be selected")
	}
	var cco *domain.ContainerChecklistRef
	if dto.ContainerChecklistID != nil && *dto.ContainerChecklistID != uuid.Nil {
		var err error
		cco, err = uc.repo.GetContainerChecklistRef(ctx, *dto.ContainerChecklistID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to verify Checklist Container (CCO)")
		}
		if cco == nil {
			return nil, apperrors.NewNotFound("Dokumen Checklist Container (CCO) tidak ditemukan")
		}
		if !strings.EqualFold(cco.OverallDecision, "lolos") {
			return nil, apperrors.NewBadRequest("Checklist Container (CCO) harus berstatus LOLOS (Layak Muat) sebelum Surat Jalan dapat dibuat")
		}
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one delivery line item is required")
	}
	order, err := uc.repo.GetOrderByID(ctx, dto.SalesOrderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}
	if isUnapprovedOrderStatus(order.Status) {
		return nil, apperrors.NewConflict(fmt.Sprintf("Sales Order %s belum disetujui (status: %s) sehingga tidak dapat dibuatkan Surat Jalan", order.OrderNumber, order.Status))
	}

	// orderedQty/shippedQty are keyed by ProductID so a Sales Order that
	// happens to repeat the same product across two lines is still tracked
	// as one combined total to ship, matching how much of it the order
	// actually holds.
	orderedQty := map[uuid.UUID]float64{}
	for _, l := range order.Lines {
		orderedQty[l.ProductID] += l.Quantity
	}

	priorDeliveries, err := uc.repo.ListDeliveriesByOrderID(ctx, dto.SalesOrderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing deliveries for this sales order")
	}
	shippedQty := map[uuid.UUID]float64{}
	for _, prior := range priorDeliveries {
		for _, l := range prior.Lines {
			shippedQty[l.ProductID] += l.Quantity
		}
	}

	lines := make([]domain.DeliveryLine, 0, len(dto.Lines))
	for _, l := range dto.Lines {
		if l.ProductID == uuid.Nil || !(l.Quantity > 0) {
			return nil, apperrors.NewBadRequest("Each delivery line requires a productId and a positive quantity")
		}
		ordered, onOrder := orderedQty[l.ProductID]
		if !onOrder {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Product %s is not part of sales order %s", l.ProductID, order.OrderNumber))
		}
		remaining := ordered - shippedQty[l.ProductID]
		if l.Quantity > remaining {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Delivery quantity for product %s (%.2f) exceeds what's left to ship on this order (%.2f)", l.ProductID, l.Quantity, remaining))
		}
		shippedQty[l.ProductID] += l.Quantity
		lines = append(lines, domain.DeliveryLine{ProductID: l.ProductID, BatchNo: strings.TrimSpace(l.BatchNo), Quantity: l.Quantity})
	}

	deliveryDate := dto.DeliveryDate
	if deliveryDate == "" {
		if cco != nil && cco.CheckDate != "" {
			deliveryDate = cco.CheckDate
		} else {
			deliveryDate = time.Now().Format("2006-01-02")
		}
	}
	carrier := strings.TrimSpace(dto.Carrier)
	if carrier == "" && cco != nil {
		carrier = cco.TransporterCompany
	}
	deliveryNum, err := docseq.Next(ctx, uc.repo, "DO", deliveryDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate delivery number")
	}

	soID := dto.SalesOrderID
	d := &domain.Delivery{
		SalesOrderID:   &soID,
		DeliveryNumber: deliveryNum,
		SONumber:       order.OrderNumber,
		CustomerName:   dto.CustomerName,
		DeliveryDate:   deliveryDate,
		Carrier:        carrier,
		Status:         "processing",
		Lines:          lines,
	}
	if cco != nil {
		ccoID := cco.ID
		d.ContainerChecklistID = &ccoID
		d.CCODocumentNo = cco.DocumentNo
		d.ContainerNumber = cco.ContainerNumber
		d.SealNumber = cco.SealNumber
		d.DriverName = cco.DriverName
		d.VehicleLicensePlate = cco.VehicleLicensePlate
	}

	if err := uc.repo.CreateDelivery(ctx, d); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create delivery")
	}

	return ToDeliveryResponse(d), nil
}

func (uc *salesUseCase) ListDeliveries(ctx context.Context, query types.PaginationQuery) ([]DeliveryResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	deliveries, total, err := uc.repo.ListDeliveries(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list deliveries")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToDeliveryResponseList(deliveries), meta, nil
}

func (uc *salesUseCase) soNumberFor(ctx context.Context, soID uuid.UUID) string {
	order, err := uc.repo.GetOrderByID(ctx, soID)
	if err != nil || order == nil {
		return ""
	}
	return order.OrderNumber
}

// Sales down payments

func (uc *salesUseCase) CreateDownPayment(ctx context.Context, dto CreateSalesDownPaymentDTO) (*SalesDownPaymentResponseDTO, error) {
	if dto.SalesOrderID == uuid.Nil || dto.Amount <= 0 {
		return nil, apperrors.NewBadRequest("salesOrderId and a positive amount are required")
	}
	order, err := uc.repo.GetOrderByID(ctx, dto.SalesOrderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}

	customerName := dto.CustomerName
	if customerName == "" {
		customerName = order.CustomerName
	}

	paymentDate := dto.PaymentDate
	if paymentDate == "" {
		paymentDate = time.Now().Format("2006-01-02")
	}
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, paymentDate); err != nil {
			return nil, err
		}
	}

	curr := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if curr == "" {
		curr = order.Currency
	}
	if curr == "" {
		curr = "IDR"
	}
	rate := dto.ExchangeRate
	if curr == "IDR" {
		rate = 1
	} else if rate <= 0 {
		if uc.currencyUC != nil {
			if conv, err := uc.currencyUC.Convert(ctx, 1, curr, paymentDate); err == nil && conv != nil && conv.RateToBase > 0 {
				rate = conv.RateToBase
			}
		}
		if rate <= 0 {
			return nil, apperrors.NewBadRequest("Kurs " + curr + " wajib diisi untuk uang muka valas")
		}
	}
	baseAmt := math.Round(dto.Amount*rate*100) / 100

	dpNo, err := docseq.Next(ctx, uc.repo, "SDP", paymentDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate down payment number")
	}
	dp := &domain.SalesDownPayment{
		DPNumber:          dpNo,
		SalesOrderID:      dto.SalesOrderID,
		CustomerName:      customerName,
		Amount:            dto.Amount,
		Currency:          curr,
		ExchangeRate:      rate,
		BaseAmount:        baseAmt,
		CashBankAccountID: dto.CashBankAccountID,
		PaymentDate:       paymentDate,
		PaymentMethod:     dto.PaymentMethod,
		Status:            "unapplied",
		Notes:             dto.Notes,
	}
	if uc.cashBank != nil && dto.CashBankAccountID != nil && *dto.CashBankAccountID != uuid.Nil {
		dpID := uuid.New()
		dp.ID = dpID
		if _, err := uc.cashBank.RecordFromSource(ctx, financeApp.SourceCashBankInput{
			Type:              "receipt",
			Date:              paymentDate,
			CashBankAccountID: *dto.CashBankAccountID,
			SourceDoc:         SalesDownPaymentSourcePrefix + dpID.String(),
			SourceType:        "sales_dp",
			SourceID:          dpID,
			SourceNo:          dpNo,
			PartyType:         "customer",
			PartyID:           order.CustomerID,
			PartyName:         customerName,
			CounterAccount:    financeApp.AccountSalesAdvance,
			Description:       "Uang muka penjualan " + dpNo + " (" + order.OrderNumber + ")",
			PaymentMethod:     dto.PaymentMethod,
			ReferenceNo:       dto.ReferenceNo,
			AmountFC:          dto.Amount,
			AmountIDR:         baseAmt,
			ExchangeRate:      rate,
			CounterAmountIDR:  baseAmt,
			CounterAmountFC:   dto.Amount,
			CounterCurrency:   curr,
			CounterRate:       rate,
		}); err != nil {
			return nil, err
		}
	}
	if err := uc.repo.CreateDownPayment(ctx, dp); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to record down payment")
	}
	return ToSalesDownPaymentResponse(dp, order.OrderNumber), nil
}

// ApplyDownPayment offsets a target Invoice's outstanding balance by this
// down payment's remaining amount (same customer), then flips the down
// payment's status to applied/partially_applied so it can never be applied
// twice for more than it actually holds.
func (uc *salesUseCase) ApplyDownPayment(ctx context.Context, id uuid.UUID, dto ApplySalesDownPaymentDTO) (*SalesDownPaymentResponseDTO, error) {
	dp, err := uc.repo.GetDownPaymentByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get down payment")
	}
	if dp == nil {
		return nil, apperrors.NewNotFound("Down payment not found")
	}
	remaining := dp.Amount - dp.AppliedAmount
	if remaining <= 0 {
		return nil, apperrors.NewBadRequest("Down payment has already been fully applied")
	}
	if dto.InvoiceID == uuid.Nil {
		return nil, apperrors.NewBadRequest("invoiceId is required")
	}

	inv, err := uc.repo.GetInvoiceByID(ctx, dto.InvoiceID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Invoice not found")
	}
	if !strings.EqualFold(strings.TrimSpace(inv.CustomerName), strings.TrimSpace(dp.CustomerName)) {
		return nil, apperrors.NewBadRequest("Down payment customer does not match the selected invoice's customer")
	}
	dpCurr := dp.Currency
	if dpCurr == "" {
		dpCurr = "IDR"
	}
	invCurr := inv.Currency
	if invCurr == "" {
		invCurr = "IDR"
	}
	if dpCurr != invCurr {
		return nil, apperrors.NewBadRequest(fmt.Sprintf("Mata uang DP (%s) tidak cocok dengan mata uang invoice (%s)", dpCurr, invCurr))
	}

	today := time.Now().Format("2006-01-02")
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, today); err != nil {
			return nil, err
		}
	}

	outstanding := inv.TotalAmount - inv.CreditedAmount - inv.PaidAmount
	if outstanding <= 0 {
		return nil, apperrors.NewBadRequest("Selected invoice has no outstanding balance to apply against")
	}

	applyAmount := remaining
	if applyAmount > outstanding {
		applyAmount = outstanding
	}

	inv.PaidAmount += applyAmount
	inv.Status = salesInvoiceStatus(inv.TotalAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
	if err := uc.repo.UpdateInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to apply down payment to invoice")
	}

	dp.AppliedAmount += applyAmount
	if dp.AppliedAmount >= dp.Amount {
		dp.Status = "applied"
	} else {
		dp.Status = "partially_applied"
	}
	if err := uc.repo.UpdateDownPayment(ctx, dp); err != nil {
		return nil, apperrors.NewInternal(err, "Down payment applied to invoice but failed to update down payment record")
	}

	if dp.CashBankAccountID != nil || dp.BaseAmount > 0 {
		dpRate := dp.ExchangeRate
		if dpRate <= 0 {
			dpRate = 1
		}
		invRate := inv.ExchangeRate
		if invRate <= 0 {
			invRate = 1
		}
		dpIDR := math.Round(applyAmount*dpRate*100) / 100
		invIDR := math.Round(applyAmount*invRate*100) / 100
		lines := []financeApp.LedgerLine{
			{AccountCode: financeApp.AccountSalesAdvance, Debit: dpIDR, Currency: dpCurr, ExchangeRate: dpRate, DebitFC: applyAmount, PartyType: "customer", PartyID: inv.CustomerID, PartyName: inv.CustomerName, Description: dp.DPNumber},
			{AccountCode: financeApp.AccountReceivble, Credit: invIDR, Currency: invCurr, ExchangeRate: invRate, CreditFC: applyAmount, PartyType: "customer", PartyID: inv.CustomerID, PartyName: inv.CustomerName, Description: inv.InvoiceNumber},
		}
		diff := math.Round((dpIDR-invIDR)*100) / 100
		if diff > 0.005 {
			lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountFXGain, Credit: diff, Currency: "IDR", ExchangeRate: 1, CreditFC: diff, Description: "Selisih kurs aplikasi DP " + dp.DPNumber})
		} else if diff < -0.005 {
			lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountFXLoss, Debit: -diff, Currency: "IDR", ExchangeRate: 1, DebitFC: -diff, Description: "Selisih kurs aplikasi DP " + dp.DPNumber})
		}
		sourceDoc := fmt.Sprintf("sales-dp-apply:%s:%s:%.2f", dp.ID.String(), inv.ID.String(), dp.AppliedAmount)
		uc.postLedger(ctx, sourceDoc, "Aplikasi DP "+dp.DPNumber+" ke "+inv.InvoiceNumber, lines)
	}
	uc.syncReceivable(ctx, inv)

	return ToSalesDownPaymentResponse(dp, uc.soNumberFor(ctx, dp.SalesOrderID)), nil
}

func (uc *salesUseCase) ListDownPayments(ctx context.Context, query types.PaginationQuery) ([]SalesDownPaymentResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListDownPayments(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list down payments")
	}
	soNumbers := make(map[uuid.UUID]string)
	for _, dp := range items {
		if _, ok := soNumbers[dp.SalesOrderID]; !ok {
			soNumbers[dp.SalesOrderID] = uc.soNumberFor(ctx, dp.SalesOrderID)
		}
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToSalesDownPaymentResponseList(items, soNumbers), meta, nil
}

// Sales returns

func (uc *salesUseCase) GetSalesReturnByID(ctx context.Context, id uuid.UUID) (*SalesReturnResponseDTO, error) {
	ret, err := uc.repo.GetSalesReturnByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales return")
	}
	if ret == nil {
		return nil, apperrors.NewNotFound("Sales return not found")
	}
	return ToSalesReturnResponse(ret), nil
}

func (uc *salesUseCase) ListSalesReturns(ctx context.Context, query types.PaginationQuery) ([]SalesReturnResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListSalesReturns(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list sales returns")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToSalesReturnResponseList(items), meta, nil
}

func (uc *salesUseCase) SeedInitialData(ctx context.Context) error {
	count, err := uc.repo.CountOrders(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	orders := []CreateSalesOrderDTO{
		{
			OrderNumber:   "SO-2026-0814",
			CustomerName:  "PT Graha Konstruksi Nusantara",
			TotalAmount:   450000000,
			Channel:       "Direct B2B",
			PaymentStatus: "Paid",
			Status:        "Delivered",
		},
		{
			OrderNumber:   "SO-2026-0820",
			CustomerName:  "CV Surya Makmur Logistik",
			TotalAmount:   185000000,
			Channel:       "Direct B2B",
			PaymentStatus: "Paid",
			Status:        "Processing",
		},
		{
			OrderNumber:   "SO-2026-0902",
			CustomerName:  "Marketplace TikTok Shop",
			TotalAmount:   18200000,
			Channel:       "TikTok Shop",
			PaymentStatus: "Paid",
			Status:        "Confirmed",
		},
	}

	for _, item := range orders {
		_, _ = uc.CreateOrder(ctx, item)
	}

	quotations := []CreateQuotationDTO{
		{
			QuotationNumber: "QUO-2026-0814",
			CustomerName:    "PT Graha Konstruksi Nusantara",
			TotalAmount:     450000000,
			Lines:           []QuotationLineDTO{{Description: "Paket material konstruksi", Unit: "paket", Quantity: 1, UnitPrice: 450000000}},
			ValidUntil:      "2026-09-30",
		},
		{
			QuotationNumber: "QUO-2026-0901",
			CustomerName:    "PT Sentosa Jaya Abadi",
			TotalAmount:     230000000,
			Lines:           []QuotationLineDTO{{Description: "Paket material", Unit: "paket", Quantity: 1, UnitPrice: 230000000}},
			ValidUntil:      "2026-10-15",
		},
	}

	for _, item := range quotations {
		_, _ = uc.CreateQuotation(ctx, item)
	}

	return nil
}

func (uc *salesUseCase) ListOrderRevisions(ctx context.Context, id uuid.UUID) ([]domain.SalesOrderRevision, error) {
	order, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get sales order")
	}
	if order == nil {
		return nil, apperrors.NewNotFound("Sales order not found")
	}
	revs, err := uc.repo.ListOrderRevisions(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list order revisions")
	}
	return revs, nil
}

// linesChanged compares item sets by product, quantity and unit price.
// isReadinessOrDPOnlyUpdate reports whether dto only modifies operational
// fulfillment readiness (packaging, COA, production) or DP receipt fields
// without altering customer identity, commercial terms, documents, or lines.
func isReadinessOrDPOnlyUpdate(ctx context.Context, order *domain.SalesOrder, dto UpdateSalesOrderDTO) bool {
	hasReadinessOrDP := dto.PackagingAvailability != nil ||
		dto.COAStatus != nil ||
		dto.ProductionStatus != nil ||
		dto.DPPaid != nil ||
		dto.DPPercent != nil ||
		dto.DPAmount != nil
	if !hasReadinessOrDP {
		return false
	}

	if dto.CustomerID != nil ||
		dto.PaymentTermID != nil ||
		dto.PaymentTerm != nil ||
		dto.DueDate != nil ||
		dto.TaxRateID != nil ||
		dto.VATRate != nil ||
		dto.VATAmount != nil ||
		dto.VATExempt != nil ||
		dto.CustomerPONumber != nil ||
		dto.CustomerPOAttachment != nil ||
		dto.ShippingAddress != nil ||
		dto.ShippingCourier != nil ||
		dto.DeliveryDate != nil ||
		dto.InvoiceDocType != nil ||
		dto.InvoiceDocAttachment != nil ||
		dto.InvoiceDocNumber != nil ||
		strings.TrimSpace(dto.RevisionReason) != "" {
		return false
	}

	trimmedName := strings.TrimSpace(dto.CustomerName)
	if trimmedName != "" && trimmedName != strings.TrimSpace(order.CustomerName) {
		return false
	}

	if len(dto.Lines) > 0 {
		lines := make([]domain.SalesOrderLine, 0, len(dto.Lines))
		for _, l := range dto.Lines {
			unitPrice := l.UnitPrice
			if !actor.MaySetPrices(ctx) {
				unitPrice = existingUnitPrice(order.Lines, l.ProductID)
			}
			lines = append(lines, domain.SalesOrderLine{
				ProductID: l.ProductID,
				Quantity:  l.Quantity,
				UnitPrice: unitPrice,
			})
		}
		if linesChanged(order.Lines, lines) {
			return false
		}
	}

	return true
}

func linesChanged(old, next []domain.SalesOrderLine) bool {
	if len(old) != len(next) {
		return true
	}
	type key struct {
		p    uuid.UUID
		q, u float64
	}
	seen := make(map[key]int, len(old))
	for _, l := range old {
		seen[key{l.ProductID, l.Quantity, l.UnitPrice}]++
	}
	for _, l := range next {
		k := key{l.ProductID, l.Quantity, l.UnitPrice}
		if seen[k] == 0 {
			return true
		}
		seen[k]--
	}
	return false
}

func stampRejection(order *domain.SalesOrder, dto SalesApprovalActionDTO) {
	now := time.Now()
	order.RejectionReason = strings.TrimSpace(dto.Comments)
	order.RejectedBy = dto.ActorName
	order.RejectedAt = &now
}

// checkSubmitDocuments enforces the B2B rule: before an order is approved (released to PR/PO and production) the
// incoming PO / outgoing PI document must be uploaded (number or attachment) and/or the
// down payment received. Marketplace and POS orders are not B2B documents and are exempt.
func checkSubmitDocuments(o *domain.SalesOrder) error {
	if o.MarketplacePlatform != "" || o.Channel == "POS" {
		return nil
	}
	hasDoc := strings.TrimSpace(o.CustomerPONumber) != "" || strings.TrimSpace(o.CustomerPOAttachment) != ""
	if hasDoc || o.DPPaid {
		return nil
	}
	return apperrors.NewBadRequest("Upload the incoming PO / outgoing PI document, or mark the down payment as received, before approving this order")
}

// existingUnitPrice returns the price a product already has on the order, 0 for a new product.
func existingUnitPrice(lines []domain.SalesOrderLine, productID uuid.UUID) float64 {
	for _, l := range lines {
		if l.ProductID == productID {
			return l.UnitPrice
		}
	}
	return 0
}

// presentOrder maps an order for the caller, blanking every monetary field when the
// caller may not see prices (staff). PricesHidden tells the UI the zeros are redactions.
func presentOrder(ctx context.Context, o *domain.SalesOrder) *SalesOrderResponseDTO {
	r := ToSalesOrderResponse(o)
	if r != nil && !actor.MaySeePrices(ctx) {
		redactOrder(r)
	}
	return r
}

func presentOrders(ctx context.Context, orders []domain.SalesOrder) []SalesOrderResponseDTO {
	out := ToSalesOrderResponseList(orders)
	if !actor.MaySeePrices(ctx) {
		for i := range out {
			redactOrder(&out[i])
		}
	}
	return out
}

func redactOrder(r *SalesOrderResponseDTO) {
	r.PricesHidden = true
	r.TotalAmount, r.BaseAmount, r.DPAmount = 0, 0, 0
	for i := range r.Lines {
		r.Lines[i].UnitPrice, r.Lines[i].Subtotal = 0, 0
	}
}

func (uc *salesUseCase) LastSalePrice(ctx context.Context, customerName string, productID uuid.UUID) (float64, error) {
	if !actor.MaySeePrices(ctx) {
		return 0, nil
	}
	p, err := uc.repo.GetLastSalePrice(ctx, customerName, productID)
	if err != nil {
		return 0, apperrors.NewInternal(err, "Failed to look up last sale price")
	}
	return p, nil
}

func (uc *salesUseCase) CreateCustomerPO(ctx context.Context, dto CreateCustomerPODTO) (*CustomerPOResponseDTO, error) {
	poNumber := strings.TrimSpace(dto.PoNumber)
	customerName := strings.TrimSpace(dto.CustomerName)
	if customerName == "" {
		return nil, apperrors.NewBadRequest("Nama pelanggan wajib diisi")
	}

	cur := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if cur == "" {
		cur = uc.resolveCustomerCurrency(ctx, dto.CustomerID, customerName)
	}
	if cur == "" {
		cur = "IDR"
	}

	var total float64
	lines := make([]domain.CustomerPOLine, 0, len(dto.Lines))
	for _, l := range dto.Lines {
		qty := l.Quantity
		if qty < 0 {
			qty = 0
		}
		price := l.UnitPrice
		if price < 0 {
			price = 0
		}
		subtotal := math.Round(qty*price*100) / 100
		total += subtotal

		unit := strings.TrimSpace(l.Unit)
		if unit == "" {
			unit = "pcs"
		}
		lines = append(lines, domain.CustomerPOLine{
			ProductID:   l.ProductID,
			ProductName: strings.TrimSpace(l.ProductName),
			Unit:        unit,
			Quantity:    qty,
			UnitPrice:   price,
			Subtotal:    subtotal,
			Notes:       strings.TrimSpace(l.Notes),
		})
	}

	poDate := strings.TrimSpace(dto.PoDate)
	if poDate == "" {
		poDate = time.Now().Format("2006-01-02")
	}

	po := &domain.CustomerPO{
		PoNumber:      poNumber,
		CustomerID:    dto.CustomerID,
		CustomerName:  customerName,
		PoDate:        poDate,
		Attachment:    strings.TrimSpace(dto.Attachment),
		Currency:       cur,
		TotalAmount:    math.Round(total*100) / 100,
		Status:         customerPOStatusDraft,
		CreatedByEmail: actor.EmailFrom(ctx),
		PaymentTermID:  dto.PaymentTermID,
		PaymentTerm:   strings.TrimSpace(dto.PaymentTerm),
		TaxRateID:     dto.TaxRateID,
		VATRate:       dto.VATRate,
		VATAmount:     dto.VATAmount,
		Notes:         strings.TrimSpace(dto.Notes),
		Lines:         lines,
	}

	if err := uc.repo.CreateCustomerPO(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencatat PO Masuk")
	}

	return ToCustomerPOResponse(po), nil
}

func (uc *salesUseCase) GetCustomerPOByID(ctx context.Context, id uuid.UUID) (*CustomerPOResponseDTO, error) {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	return ToCustomerPOResponse(po), nil
}

func (uc *salesUseCase) UpdateCustomerPO(ctx context.Context, id uuid.UUID, dto UpdateCustomerPODTO) (*CustomerPOResponseDTO, error) {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	if po.Status != customerPOStatusDraft && po.Status != customerPOStatusRejected && po.Status != customerPOStatusRevised {
		return nil, apperrors.NewConflict("PO Masuk hanya dapat diubah saat berstatus Draft, Rejected, atau Revised")
	}

	if dto.PoNumber != nil {
		po.PoNumber = strings.TrimSpace(*dto.PoNumber)
	}
	if dto.CustomerName != "" {
		po.CustomerName = strings.TrimSpace(dto.CustomerName)
	}
	if dto.CustomerID != nil {
		po.CustomerID = dto.CustomerID
	}
	if dto.PoDate != "" {
		po.PoDate = strings.TrimSpace(dto.PoDate)
	}
	if dto.Attachment != "" {
		po.Attachment = strings.TrimSpace(dto.Attachment)
	}
	if dto.Currency != "" {
		po.Currency = strings.TrimSpace(dto.Currency)
	}
	if dto.Notes != "" {
		po.Notes = strings.TrimSpace(dto.Notes)
	}
	if po.Status == customerPOStatusRejected {
		po.Status = customerPOStatusRevised
	}
	if dto.PaymentTermID != nil {
		po.PaymentTermID = dto.PaymentTermID
	}
	if dto.PaymentTerm != "" {
		po.PaymentTerm = strings.TrimSpace(dto.PaymentTerm)
	}
	if dto.TaxRateID != nil {
		po.TaxRateID = dto.TaxRateID
	}
	if dto.VATRate != nil {
		po.VATRate = *dto.VATRate
	}
	if dto.VATAmount != nil {
		po.VATAmount = *dto.VATAmount
	}

	if len(dto.Lines) > 0 {
		var total float64
		lines := make([]domain.CustomerPOLine, 0, len(dto.Lines))
		for _, l := range dto.Lines {
			qty := l.Quantity
			if qty < 0 {
				qty = 0
			}
			price := l.UnitPrice
			if price < 0 {
				price = 0
			}
			subtotal := math.Round(qty*price*100) / 100
			total += subtotal

			unit := strings.TrimSpace(l.Unit)
			if unit == "" {
				unit = "pcs"
			}
			lines = append(lines, domain.CustomerPOLine{
				CustomerPOID: po.ID,
				ProductID:    l.ProductID,
				ProductName:  strings.TrimSpace(l.ProductName),
				Unit:         unit,
				Quantity:     qty,
				UnitPrice:    price,
				Subtotal:     subtotal,
				Notes:        strings.TrimSpace(l.Notes),
			})
		}
		po.Lines = lines
		po.TotalAmount = math.Round(total*100) / 100
	}

	if err := uc.repo.UpdateCustomerPO(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui PO Masuk")
	}

	return ToCustomerPOResponse(po), nil
}

func (uc *salesUseCase) ListCustomerPOs(ctx context.Context, query types.PaginationQuery) ([]CustomerPOResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	pos, total, err := uc.repo.ListCustomerPOs(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Gagal mengambil daftar PO Masuk")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToCustomerPOResponseList(pos), meta, nil
}

func (uc *salesUseCase) DeleteCustomerPO(ctx context.Context, id uuid.UUID) error {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	if po.Status != customerPOStatusDraft && po.Status != customerPOStatusRejected {
		return apperrors.NewConflict("PO Masuk hanya dapat dihapus saat berstatus Draft atau Rejected")
	}
	return uc.repo.DeleteCustomerPO(ctx, id)
}

func (uc *salesUseCase) MarkCustomerPOStatus(ctx context.Context, id uuid.UUID, status string) (*CustomerPOResponseDTO, error) {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	// A decision (Agree / Negotiate) is only valid once the PO has passed
	// approval; Draft, PendingApproval and Rejected POs cannot be decided.
	if status == "Agreed" || status == "Negotiating" {
		switch po.Status {
		case customerPOStatusDraft, customerPOStatusRevised, customerPOStatusPendingApproval, customerPOStatusRejected:
			return nil, apperrors.NewConflict("PO Masuk belum lolos approval, keputusan Agree/Tidak Setuju belum dapat diambil")
		}
	}
	po.Status = status
	if err := uc.repo.UpdateCustomerPO(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui status PO Masuk")
	}
	return ToCustomerPOResponse(po), nil
}

func (uc *salesUseCase) SubmitCustomerPO(ctx context.Context, id uuid.UUID) (*CustomerPOResponseDTO, error) {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	if po.Status != customerPOStatusDraft && po.Status != customerPOStatusRevised {
		return nil, apperrors.NewConflict("Hanya PO Masuk berstatus Draft atau Revised yang dapat dikirim untuk approval")
	}
	if len(po.Lines) == 0 {
		return nil, apperrors.NewBadRequest("PO Masuk belum memiliki barang")
	}

	// Nomor PO pelanggan opsional; approval tetap butuh label yang terbaca.
	documentNumber := po.PoNumber
	if documentNumber == "" {
		documentNumber = "Tanpa No. PO " + po.PoDate
	}

	requiresApproval := false
	if uc.approvalUC != nil {
		result, err := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   customerPODocumentType,
			DocumentID:     po.ID,
			DocumentNumber: documentNumber,
			Amount:         po.TotalAmount,
			RequesterName:  po.CustomerName,
		})
		if err != nil {
			return nil, err
		}
		if result != nil && result.RequiresApproval {
			requiresApproval = true
		}
	}
	if requiresApproval {
		po.Status = customerPOStatusPendingApproval
	} else {
		po.Status = customerPOStatusPending
	}
	if err := uc.repo.UpdateCustomerPO(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengirim PO Masuk untuk approval")
	}
	return ToCustomerPOResponse(po), nil
}

func (uc *salesUseCase) ApproveCustomerPO(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*CustomerPOResponseDTO, error) {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	if err := sod.ForbidSelfApproval(ctx, po.CreatedByEmail); err != nil {
		return nil, err
	}
	if po.Status != customerPOStatusPendingApproval {
		return nil, apperrors.NewConflict("PO Masuk ini tidak sedang menunggu approval")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, customerPODocumentType, po.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memeriksa status approval PO Masuk")
		}
		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.ApproveStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			updated, err := uc.repo.GetCustomerPOByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
			}
			return ToCustomerPOResponse(updated), nil
		}
	}

	if err := uc.FinalizeCustomerPOApproved(ctx, id); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	return ToCustomerPOResponse(updated), nil
}

func (uc *salesUseCase) RejectCustomerPO(ctx context.Context, id uuid.UUID, dto SalesApprovalActionDTO) (*CustomerPOResponseDTO, error) {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	if po.Status != customerPOStatusPendingApproval {
		return nil, apperrors.NewConflict("PO Masuk ini tidak sedang menunggu approval")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, customerPODocumentType, po.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memeriksa status approval PO Masuk")
		}
		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.RejectStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			updated, err := uc.repo.GetCustomerPOByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
			}
			return ToCustomerPOResponse(updated), nil
		}
	}

	if err := uc.FinalizeCustomerPORejected(ctx, id); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	return ToCustomerPOResponse(updated), nil
}

// FinalizeCustomerPOApproved moves an approved PO Masuk to "Pending"
// (Menunggu Review). The PendingApproval guard keeps it idempotent.
func (uc *salesUseCase) FinalizeCustomerPOApproved(ctx context.Context, id uuid.UUID) error {
	return uc.finalizeCustomerPO(ctx, id, customerPOStatusPending)
}

// FinalizeCustomerPORejected marks a rejected PO Masuk as "Rejected".
func (uc *salesUseCase) FinalizeCustomerPORejected(ctx context.Context, id uuid.UUID) error {
	return uc.finalizeCustomerPO(ctx, id, customerPOStatusRejected)
}

func (uc *salesUseCase) finalizeCustomerPO(ctx context.Context, id uuid.UUID, status string) error {
	po, err := uc.repo.GetCustomerPOByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal mengambil data PO Masuk")
	}
	if po == nil {
		return apperrors.NewNotFound("PO Masuk tidak ditemukan")
	}
	if po.Status != customerPOStatusPendingApproval {
		return nil
	}
	po.Status = status
	if err := uc.repo.UpdateCustomerPO(ctx, po); err != nil {
		return apperrors.NewInternal(err, "Gagal memperbarui status PO Masuk")
	}
	return nil
}
