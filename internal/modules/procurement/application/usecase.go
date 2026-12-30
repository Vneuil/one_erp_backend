package application

import (
	"context"
	"fmt"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"log/slog"
	"math"
	"strings"
	"time"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	currencyApp "github.com/divinecoid/one-backend/internal/modules/currency/application"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	inventoryApp "github.com/divinecoid/one-backend/internal/modules/inventory/application"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	productDomain "github.com/divinecoid/one-backend/internal/modules/product/domain"
	salesDomain "github.com/divinecoid/one-backend/internal/modules/sales/domain"
	supplierDomain "github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/withholding"
	"github.com/divinecoid/one-backend/internal/shared/sod"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// purchaseOrderDocumentType is the document type string this module submits
// to modules/approval when a Purchase Order is created. Any workflow an
// admin configures for this type (see /approval/workflows) automatically
// gates PO approval - no code change needed to adjust thresholds/levels.
const (
	purchaseOrderDocumentType   = "purchase_order"
	purchaseRequestDocumentType = "purchase_request"
	purchaseInvoiceDocumentType = "purchase_invoice"
)

type ProcurementUseCase interface {
	// Purchase requests
	GetLastPurchasePrice(ctx context.Context, productID uuid.UUID) (float64, error)
	CreatePurchaseRequest(ctx context.Context, dto CreatePurchaseRequestDTO) (*PurchaseRequestResponseDTO, error)
	GetPurchaseRequestByID(ctx context.Context, id uuid.UUID) (*PurchaseRequestResponseDTO, error)
	ListPurchaseRequests(ctx context.Context, query types.PaginationQuery) ([]PurchaseRequestResponseDTO, types.PaginationMeta, error)
	UpdatePurchaseRequest(ctx context.Context, id uuid.UUID, dto UpdatePurchaseRequestDTO) (*PurchaseRequestResponseDTO, error)
	DeletePurchaseRequest(ctx context.Context, id uuid.UUID) error
	SubmitPurchaseRequest(ctx context.Context, id uuid.UUID) (*PurchaseRequestResponseDTO, error)
	ApprovePurchaseRequest(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseRequestResponseDTO, error)
	RejectPurchaseRequest(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseRequestResponseDTO, error)
	FinalizePurchaseRequestApproved(ctx context.Context, id uuid.UUID) error
	FinalizePurchaseRequestRejected(ctx context.Context, id uuid.UUID) error

	// Purchase orders
	CreatePurchaseOrder(ctx context.Context, dto CreatePurchaseOrderDTO) (*PurchaseOrderResponseDTO, error)
	GetPurchaseOrderByID(ctx context.Context, id uuid.UUID) (*PurchaseOrderResponseDTO, error)
	ListPurchaseOrders(ctx context.Context, query types.PaginationQuery) ([]PurchaseOrderResponseDTO, types.PaginationMeta, error)
	UpdatePurchaseOrder(ctx context.Context, id uuid.UUID, dto UpdatePurchaseOrderDTO) (*PurchaseOrderResponseDTO, error)
	SetPurchaseOrderSupplierRef(ctx context.Context, id uuid.UUID, supplierRefNo string) (*PurchaseOrderResponseDTO, error)
	SubmitPurchaseOrder(ctx context.Context, id uuid.UUID) (*PurchaseOrderResponseDTO, error)
	ApprovePurchaseOrder(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseOrderResponseDTO, error)
	RejectPurchaseOrder(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseOrderResponseDTO, error)
	DeletePurchaseOrder(ctx context.Context, id uuid.UUID) error
	CancelPurchaseOrder(ctx context.Context, id uuid.UUID) (*PurchaseOrderResponseDTO, error)
	GetLastPOPrice(ctx context.Context, supplierID, productID uuid.UUID) (float64, error)
	ListSupplierUnitSizes(ctx context.Context, supplierID uuid.UUID) ([]domain.SupplierUnitSize, error)
	SaveSupplierUnitSize(ctx context.Context, dto SupplierUnitSizeDTO) (*domain.SupplierUnitSize, error)
	DeleteSupplierUnitSize(ctx context.Context, supplierID, productID uuid.UUID) error

	// FinalizePurchaseOrderApproved/Rejected are the single place that
	// applies the effect of a Purchase Order's approval workflow reaching a
	// final state: they set the PO's own status field. Both
	// ApprovePurchaseOrder/RejectPurchaseOrder (the module-specific
	// endpoints) and the approval module's DocumentStatusCallback (fired
	// when a PO is approved/rejected from the generic Approval Center) call
	// through here - never duplicated between the two paths.
	FinalizePurchaseOrderApproved(ctx context.Context, id uuid.UUID) error
	FinalizePurchaseOrderRejected(ctx context.Context, id uuid.UUID) error

	// Goods receipts
	CreateGoodsReceipt(ctx context.Context, dto CreateGoodsReceiptDTO) (*GoodsReceiptResponseDTO, error)
	UpdateGoodsReceipt(ctx context.Context, id uuid.UUID, dto UpdateGoodsReceiptDTO) (*GoodsReceiptResponseDTO, error)
	GetGoodsReceiptByID(ctx context.Context, id uuid.UUID) (*GoodsReceiptResponseDTO, error)
	ListGoodsReceipts(ctx context.Context, query types.PaginationQuery) ([]GoodsReceiptResponseDTO, types.PaginationMeta, error)
	GenerateBagEntries(ctx context.Context, goodsReceiptID uuid.UUID, dto GenerateBagEntriesDTO) ([]BagEntryResponseDTO, error)
	SaveBagEntries(ctx context.Context, goodsReceiptID uuid.UUID, dto SaveBagEntriesDTO) ([]BagEntryResponseDTO, error)
	ConfirmGoodsReceipt(ctx context.Context, id uuid.UUID) (*GoodsReceiptResponseDTO, error)

	// Purchase invoices
	CreatePurchaseInvoice(ctx context.Context, dto CreatePurchaseInvoiceDTO) (*PurchaseInvoiceResponseDTO, error)
	UpdatePurchaseInvoice(ctx context.Context, id uuid.UUID, dto UpdatePurchaseInvoiceDTO) (*PurchaseInvoiceResponseDTO, error)
	DeletePurchaseInvoice(ctx context.Context, id uuid.UUID) error
	SubmitPurchaseInvoice(ctx context.Context, id uuid.UUID) (*PurchaseInvoiceResponseDTO, error)
	ApprovePurchaseInvoice(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseInvoiceResponseDTO, error)
	RejectPurchaseInvoice(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseInvoiceResponseDTO, error)
	FinalizePurchaseInvoiceApproved(ctx context.Context, id uuid.UUID) error
	FinalizePurchaseInvoiceRejected(ctx context.Context, id uuid.UUID, reason string) error
	GetPurchaseInvoiceByID(ctx context.Context, id uuid.UUID) (*PurchaseInvoiceResponseDTO, error)
	ListPurchaseInvoices(ctx context.Context, query types.PaginationQuery) ([]PurchaseInvoiceResponseDTO, types.PaginationMeta, error)
	RecordInvoicePayment(ctx context.Context, id uuid.UUID, dto RecordInvoicePaymentDTO) (*PurchaseInvoiceResponseDTO, error)
	ListInvoicePayments(ctx context.Context, id uuid.UUID) ([]PurchaseInvoicePaymentItemDTO, error)
	CancelInvoicePayment(ctx context.Context, id, voucherID uuid.UUID, reason string) (*PurchaseInvoiceResponseDTO, error)

	// Purchase down payments
	CreateDownPayment(ctx context.Context, dto CreateDownPaymentDTO) (*PurchaseDownPaymentResponseDTO, error)
	ListDownPayments(ctx context.Context, query types.PaginationQuery) ([]PurchaseDownPaymentResponseDTO, types.PaginationMeta, error)

	// Purchase returns
	CreatePurchaseReturn(ctx context.Context, dto CreatePurchaseReturnDTO) (*PurchaseReturnResponseDTO, error)
	GetPurchaseReturnByID(ctx context.Context, id uuid.UUID) (*PurchaseReturnResponseDTO, error)
	ListPurchaseReturns(ctx context.Context, query types.PaginationQuery) ([]PurchaseReturnResponseDTO, types.PaginationMeta, error)

	// Invoice receipts
	CreateInvoiceReceipt(ctx context.Context, dto CreateInvoiceReceiptDTO) (*InvoiceReceiptResponseDTO, error)
	GetInvoiceReceiptByID(ctx context.Context, id uuid.UUID) (*InvoiceReceiptResponseDTO, error)
	ListInvoiceReceipts(ctx context.Context, query types.PaginationQuery) ([]InvoiceReceiptResponseDTO, types.PaginationMeta, error)

	SeedInitialData(ctx context.Context) error
}

type procurementUseCase struct {
	repo         domain.ProcurementRepository
	approvalUC   approvalApp.ApprovalUseCase
	inventoryUC  inventoryApp.InventoryUseCase
	currencyUC   currencyApp.CurrencyUseCase
	productRepo  productDomain.ProductRepository
	salesRepo    salesDomain.SalesRepository
	supplierRepo supplierDomain.SupplierRepository
	certRepo     supplierDomain.CertificateRepository
	ledger       financeApp.LedgerPoster    // optional; nil disables auto-posting to the general ledger
	cashBank     financeApp.CashBankService // optional; records payments via BKK/BBK vouchers
}

// Option customises optional collaborators of the procurement use case.
type Option func(*procurementUseCase)

// WithCashBank wires CashBankService so purchase invoice/DP payments record BKK/BBK vouchers.
func WithCashBank(cb financeApp.CashBankService) Option {
	return func(uc *procurementUseCase) { uc.cashBank = cb }
}

// WithLedger enables automatic journal posting for purchase invoices, payments and down payments.
func WithLedger(l financeApp.LedgerPoster) Option {
	return func(uc *procurementUseCase) { uc.ledger = l }
}

// WithProductRepo provides access to product catalog for pricing checks during approvals.
func WithProductRepo(pr productDomain.ProductRepository) Option {
	return func(uc *procurementUseCase) { uc.productRepo = pr }
}

// WithSalesRepo provides access to sales orders for eligibility check (SO -> PR gatekeeping).
func WithSalesRepo(sr salesDomain.SalesRepository) Option {
	return func(uc *procurementUseCase) { uc.salesRepo = sr }
}

// WithSupplierRepo provides access to supplier master data to block inactive vendors on new POs.
func WithSupplierRepo(sr supplierDomain.SupplierRepository) Option {
	return func(uc *procurementUseCase) { uc.supplierRepo = sr }
}

// WithCertificateRepo provides access to vendor certificates to enforce RequiredCertScheme on new POs.
func WithCertificateRepo(cr supplierDomain.CertificateRepository) Option {
	return func(uc *procurementUseCase) { uc.certRepo = cr }
}

func NewProcurementUseCase(repo domain.ProcurementRepository, approvalUC approvalApp.ApprovalUseCase, inventoryUC inventoryApp.InventoryUseCase, currencyUC currencyApp.CurrencyUseCase, opts ...Option) ProcurementUseCase {
	uc := &procurementUseCase{repo: repo, approvalUC: approvalUC, inventoryUC: inventoryUC, currencyUC: currencyUC}
	for _, o := range opts {
		o(uc)
	}
	return uc
}

// dotPeriod turns PO-012-1226 into PO-012.1226, the purchase order number format.
func dotPeriod(docNo string) string {
	if i := strings.LastIndex(docNo, "-"); i >= 0 {
		return docNo[:i] + "." + docNo[i+1:]
	}
	return docNo
}

func hasSalesOrder(id *uuid.UUID) bool { return id != nil && *id != uuid.Nil }

func prProductIDs(pr *domain.PurchaseRequest) []uuid.UUID {
	ids := make([]uuid.UUID, len(pr.Lines))
	for i, l := range pr.Lines {
		ids[i] = l.ProductID
	}
	return ids
}

func poProductIDs(po *domain.PurchaseOrder) []uuid.UUID {
	ids := make([]uuid.UUID, len(po.Lines))
	for i, l := range po.Lines {
		ids[i] = l.ProductID
	}
	return ids
}

// approvalCategory tags office supply (ATK) purchases for the approval centre.
func (uc *procurementUseCase) approvalCategory(ctx context.Context, productIDs []uuid.UUID) string {
	if uc.productRepo == nil {
		return ""
	}
	for _, id := range productIDs {
		if p, err := uc.productRepo.GetByID(ctx, id); err == nil && p != nil && strings.Contains(strings.ToUpper(p.Category), "ATK") {
			return "ATK"
		}
	}
	return ""
}

// Purchase requests

// prResponse hides the line prices from callers who may not see prices.
func (uc *procurementUseCase) prResponse(ctx context.Context, pr *domain.PurchaseRequest) *PurchaseRequestResponseDTO {
	resp := ToPurchaseRequestResponse(pr)
	if resp != nil && !actor.CanViewPricesFrom(ctx) {
		maskPRPrices(resp)
	}
	return resp
}

func maskPRPrices(pr *PurchaseRequestResponseDTO) {
	for i := range pr.Lines {
		pr.Lines[i].UnitPrice = 0
	}
}

// prLineApprovalAmount is the line value used for approval thresholds. A typed
// price can raise it above the master cost but never lower it below, so editing
// the estimate cannot move a request under an approval limit.
func prLineApprovalAmount(l domain.PurchaseRequestLine, costPrice float64) float64 {
	return float64(l.Quantity) * max(l.UnitPrice, lineFactor(l.UnitFactor)*costPrice)
}

func (uc *procurementUseCase) GetLastPurchasePrice(ctx context.Context, productID uuid.UUID) (float64, error) {
	if !actor.CanViewPricesFrom(ctx) {
		return 0, nil
	}
	return uc.repo.GetLastPurchasePrice(ctx, productID)
}

func (uc *procurementUseCase) CreatePurchaseRequest(ctx context.Context, dto CreatePurchaseRequestDTO) (*PurchaseRequestResponseDTO, error) {
	if dto.RequestedBy == "" {
		return nil, apperrors.NewBadRequest("Requested by is required")
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}
	lines := make([]domain.PurchaseRequestLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.ProductID == uuid.Nil || l.Quantity <= 0 {
			return nil, apperrors.NewBadRequest("Each line requires a productId and a positive quantity")
		}
		unit, factor, uerr := normalizeLineUnit(l.Unit, l.UnitFactor)
		if uerr != nil {
			return nil, uerr
		}
		lineSupID, lineSupName, serr := uc.resolvePRSupplier(ctx, l.SupplierID)
		if serr != nil {
			return nil, serr
		}
		lines[i] = domain.PurchaseRequestLine{ProductID: l.ProductID, Quantity: l.Quantity, Notes: l.Notes, Unit: unit, UnitFactor: factor, SupplierID: lineSupID, SupplierName: lineSupName, UnitPrice: max(l.UnitPrice, 0)}
	}

	category := dto.Category
	if category == "" {
		category = "inventory"
	}

	if dto.SalesOrderID != nil && *dto.SalesOrderID != uuid.Nil {
		if uc.salesRepo != nil {
			so, err := uc.salesRepo.GetOrderByID(ctx, *dto.SalesOrderID)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to verify referenced sales order")
			}
			if so == nil {
				return nil, apperrors.NewNotFound("Referenced sales order not found")
			}
			// Gatekeeper 1: Must be Approved / Confirmed
			if !strings.EqualFold(so.Status, "Confirmed") && !strings.EqualFold(so.Status, "approved") {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Sales Order %s belum disetujui (status: %s). Selesaikan proses approval terlebih dahulu sebelum membuat PR.", so.OrderNumber, so.Status))
			}
			// Gatekeeper 2: Must have CI/PI document attached
			if strings.TrimSpace(so.InvoiceDocAttachment) == "" && strings.TrimSpace(so.CustomerPOAttachment) == "" {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Sales Order %s belum memiliki dokumen Commercial Invoice (CI) atau Proforma Invoice (PI). Silakan unggah dokumen terlebih dahulu sebelum membuat PR.", so.OrderNumber))
			}
		}
	}

	reqNo, err := docseq.Next(ctx, uc.repo, "PR", "")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate purchase request number")
	}
	requestDate, err := normalizeRequestDate(dto.RequestDate)
	if err != nil {
		return nil, err
	}
	supplierID, supplierName, err := uc.resolvePRSupplier(ctx, dto.SupplierID)
	if err != nil {
		return nil, err
	}
	pr := &domain.PurchaseRequest{
		RequestNo:    reqNo,
		RequestedBy:  dto.RequestedBy,
		Department:   dto.Department,
		RequestDate:  requestDate,
		SupplierID:   supplierID,
		SupplierName: supplierName,
		NeededByDate: dto.NeededByDate,
		Category:     category,
		SalesOrderID: dto.SalesOrderID,
		SalesOrderNo: dto.SalesOrderNo,
		Status:       "draft",
		Lines:        lines,
	}
	if err := uc.repo.CreatePurchaseRequest(ctx, pr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create purchase request")
	}

	return uc.prResponse(ctx, pr), nil
}

func (uc *procurementUseCase) GetPurchaseRequestByID(ctx context.Context, id uuid.UUID) (*PurchaseRequestResponseDTO, error) {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return nil, apperrors.NewNotFound("Purchase request not found")
	}
	return uc.prResponse(ctx, pr), nil
}

func (uc *procurementUseCase) ListPurchaseRequests(ctx context.Context, query types.PaginationQuery) ([]PurchaseRequestResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListPurchaseRequests(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list purchase requests")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	list := ToPurchaseRequestResponseList(items)
	if !actor.CanViewPricesFrom(ctx) {
		for i := range list {
			maskPRPrices(&list[i])
		}
	}
	return list, meta, nil
}

func (uc *procurementUseCase) UpdatePurchaseRequest(ctx context.Context, id uuid.UUID, dto UpdatePurchaseRequestDTO) (*PurchaseRequestResponseDTO, error) {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return nil, apperrors.NewNotFound("Purchase request not found")
	}
	if pr.Status != "draft" && pr.Status != "rejected" && pr.Status != "revised" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Purchase request in status %s cannot be edited", pr.Status))
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}
	lines := make([]domain.PurchaseRequestLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.ProductID == uuid.Nil || l.Quantity <= 0 {
			return nil, apperrors.NewBadRequest("Each line requires a productId and a positive quantity")
		}
		unit, factor, uerr := normalizeLineUnit(l.Unit, l.UnitFactor)
		if uerr != nil {
			return nil, uerr
		}
		lineSupID, lineSupName, serr := uc.resolvePRSupplier(ctx, l.SupplierID)
		if serr != nil {
			return nil, serr
		}
		lines[i] = domain.PurchaseRequestLine{ProductID: l.ProductID, Quantity: l.Quantity, Notes: l.Notes, Unit: unit, UnitFactor: factor, SupplierID: lineSupID, SupplierName: lineSupName, UnitPrice: max(l.UnitPrice, 0)}
	}
	if !actor.CanViewPricesFrom(ctx) {
		previous := map[uuid.UUID]float64{}
		for _, l := range pr.Lines {
			previous[l.ProductID] = l.UnitPrice
		}
		for i := range lines {
			lines[i].UnitPrice = previous[lines[i].ProductID]
		}
	}
	if dto.Department != "" {
		pr.Department = dto.Department
	}
	if dto.SupplierID != nil {
		sid, sname, serr := uc.resolvePRSupplier(ctx, dto.SupplierID)
		if serr != nil {
			return nil, serr
		}
		pr.SupplierID, pr.SupplierName = sid, sname
	}
	if dto.RequestDate != "" {
		d, derr := normalizeRequestDate(dto.RequestDate)
		if derr != nil {
			return nil, derr
		}
		pr.RequestDate = d
	}
	if dto.NeededByDate != "" {
		pr.NeededByDate = dto.NeededByDate
	}
	if dto.Category != "" {
		pr.Category = dto.Category
	}
	if dto.SalesOrderID != nil {
		pr.SalesOrderID = dto.SalesOrderID
		pr.SalesOrderNo = dto.SalesOrderNo
	}
	if pr.Status == "rejected" {
		pr.Status = "revised"
		pr.RejectionReason = ""
		pr.SupervisorApprovedBy = ""
		pr.SupervisorApprovedAt = nil
		pr.OwnerApprovedBy = ""
		pr.OwnerApprovedAt = nil
	}
	pr.Lines = lines
	if err := uc.repo.UpdatePurchaseRequest(ctx, pr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase request")
	}
	return uc.prResponse(ctx, pr), nil
}

func (uc *procurementUseCase) DeletePurchaseRequest(ctx context.Context, id uuid.UUID) error {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return apperrors.NewNotFound("Purchase request not found")
	}
	if pr.Status != "draft" && pr.Status != "rejected" {
		return apperrors.NewConflict(fmt.Sprintf("Purchase request in status %s cannot be deleted", pr.Status))
	}
	return uc.repo.DeletePurchaseRequest(ctx, id)
}

func (uc *procurementUseCase) SubmitPurchaseRequest(ctx context.Context, id uuid.UUID) (*PurchaseRequestResponseDTO, error) {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return nil, apperrors.NewNotFound("Purchase request not found")
	}
	if pr.Status != "draft" && pr.Status != "revised" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Purchase request in status %s cannot be submitted", pr.Status))
	}

	var totalAmount float64
	if uc.productRepo != nil {
		for _, l := range pr.Lines {
			if prod, err := uc.productRepo.GetByID(ctx, l.ProductID); err == nil && prod != nil {
				totalAmount += prLineApprovalAmount(l, prod.CostPrice)
			}
		}
	}

	requiresApproval := false
	if uc.approvalUC != nil {
		result, err := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   purchaseRequestDocumentType,
			DocumentID:     pr.ID,
			SalesOrderLinked: hasSalesOrder(pr.SalesOrderID),
			Category:         uc.approvalCategory(ctx, prProductIDs(pr)),
			DocumentNumber: pr.RequestNo,
			Amount:         totalAmount,
			RequesterName:  pr.RequestedBy,
			RequesterEmail: pr.RequestedBy,
		})
		if err != nil {
			return nil, err
		}
		if result != nil && result.RequiresApproval {
			requiresApproval = true
		}
	}
	if requiresApproval {
		pr.Status = "pending_approval"
	} else {
		pr.Status = "approved"
	}
	if err := uc.repo.UpdatePurchaseRequest(ctx, pr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase request")
	}
	return uc.prResponse(ctx, pr), nil
}

func (uc *procurementUseCase) ApprovePurchaseRequest(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseRequestResponseDTO, error) {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return nil, apperrors.NewNotFound("Purchase request not found")
	}
	if err := sod.ForbidSelfApproval(ctx, pr.RequestedBy); err != nil {
		return nil, err
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, purchaseRequestDocumentType, pr.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		// If there is no active approval request yet, but the document is in a pending state,
		// dynamically submit to approval workflow if a workflow matches the nominal:
		if activeReq == nil && (pr.Status == "pending_approval" || pr.Status == "pending_supervisor" || pr.Status == "pending_owner" || pr.Status == "pending" || pr.Status == "submitted") {
			var totalAmount float64
			if uc.productRepo != nil {
				for _, l := range pr.Lines {
					if prod, err := uc.productRepo.GetByID(ctx, l.ProductID); err == nil && prod != nil {
						totalAmount += prLineApprovalAmount(l, prod.CostPrice)
					}
				}
			}
			submitRes, submitErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
				DocumentType:           purchaseRequestDocumentType,
				DocumentID:             pr.ID,
				SalesOrderLinked: hasSalesOrder(pr.SalesOrderID),
				Category:         uc.approvalCategory(ctx, prProductIDs(pr)),
				DocumentNumber:         pr.RequestNo,
				Amount:                 totalAmount,
				RequesterName:          pr.RequestedBy,
				RequesterEmail:         pr.RequestedBy,
				SkipActorEmailFallback: true,
			})
			if submitErr == nil && submitRes != nil && submitRes.RequiresApproval && submitRes.Request != nil {
				activeReq = submitRes.Request
				pr.Status = "pending_approval"
				_ = uc.repo.UpdatePurchaseRequest(ctx, pr)
			}
		}

		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.ApproveStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			pr, err = uc.repo.GetPurchaseRequestByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get purchase request")
			}
			return uc.prResponse(ctx, pr), nil
		}
	}

	if pr.Status != "submitted" && pr.Status != "pending_supervisor" && pr.Status != "pending_owner" && pr.Status != "pending_approval" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Purchase request in status %s cannot be approved", pr.Status))
	}
	actorUser := actor.EmailFrom(ctx)
	now := time.Now()
	if pr.Status == "pending_supervisor" {
		pr.SupervisorApprovedBy = actorUser
		pr.Status = "pending_owner"
	} else {
		pr.OwnerApprovedBy = actorUser
		pr.OwnerApprovedAt = &now
		pr.Status = "approved"
	}
	if err := uc.repo.UpdatePurchaseRequest(ctx, pr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase request")
	}
	return uc.prResponse(ctx, pr), nil
}

func (uc *procurementUseCase) RejectPurchaseRequest(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseRequestResponseDTO, error) {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return nil, apperrors.NewNotFound("Purchase request not found")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, purchaseRequestDocumentType, pr.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq == nil && (pr.Status == "pending_approval" || pr.Status == "pending_supervisor" || pr.Status == "pending_owner" || pr.Status == "pending" || pr.Status == "submitted") {
			var totalAmount float64
			if uc.productRepo != nil {
				for _, l := range pr.Lines {
					if prod, err := uc.productRepo.GetByID(ctx, l.ProductID); err == nil && prod != nil {
						totalAmount += prLineApprovalAmount(l, prod.CostPrice)
					}
				}
			}
			submitRes, submitErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
				DocumentType:           purchaseRequestDocumentType,
				DocumentID:             pr.ID,
				SalesOrderLinked: hasSalesOrder(pr.SalesOrderID),
				Category:         uc.approvalCategory(ctx, prProductIDs(pr)),
				DocumentNumber:         pr.RequestNo,
				Amount:                 totalAmount,
				RequesterName:          pr.RequestedBy,
				RequesterEmail:         pr.RequestedBy,
				SkipActorEmailFallback: true,
			})
			if submitErr == nil && submitRes != nil && submitRes.RequiresApproval && submitRes.Request != nil {
				activeReq = submitRes.Request
				pr.Status = "pending_approval"
				_ = uc.repo.UpdatePurchaseRequest(ctx, pr)
			}
		}

		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.RejectStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			pr, err = uc.repo.GetPurchaseRequestByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get purchase request")
			}
			return uc.prResponse(ctx, pr), nil
		}
	}

	if pr.Status != "submitted" && pr.Status != "pending_supervisor" && pr.Status != "pending_owner" && pr.Status != "pending_approval" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Purchase request in status %s cannot be rejected", pr.Status))
	}
	pr.Status = "rejected"
	if dto.Comments != "" {
		pr.RejectionReason = dto.Comments
	}
	if err := uc.repo.UpdatePurchaseRequest(ctx, pr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase request")
	}
	return uc.prResponse(ctx, pr), nil
}

func (uc *procurementUseCase) FinalizePurchaseRequestApproved(ctx context.Context, id uuid.UUID) error {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return apperrors.NewNotFound("Purchase request not found")
	}
	if pr.Status != "pending_approval" {
		return nil
	}
	actorUser := actor.EmailFrom(ctx)
	now := time.Now()
	pr.OwnerApprovedBy = actorUser
	pr.OwnerApprovedAt = &now
	pr.Status = "approved"
	if err := uc.repo.UpdatePurchaseRequest(ctx, pr); err != nil {
		return apperrors.NewInternal(err, "Failed to approve purchase request")
	}
	return nil
}

func (uc *procurementUseCase) FinalizePurchaseRequestRejected(ctx context.Context, id uuid.UUID) error {
	pr, err := uc.repo.GetPurchaseRequestByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get purchase request")
	}
	if pr == nil {
		return apperrors.NewNotFound("Purchase request not found")
	}
	if pr.Status != "pending_approval" {
		return nil
	}
	pr.Status = "rejected"
	if err := uc.repo.UpdatePurchaseRequest(ctx, pr); err != nil {
		return apperrors.NewInternal(err, "Failed to reject purchase request")
	}
	return nil
}

// Purchase orders

func parseDaysFromTerm(term string) int {
	clean := strings.ToLower(strings.TrimSpace(term))
	if clean == "cod" || clean == "cash" || clean == "cash on delivery" {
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

// resolvePRSupplier validates the optional vendor on a purchase request and
// returns the ID plus a name snapshot. nil or uuid.Nil means "no vendor".
func (uc *procurementUseCase) resolvePRSupplier(ctx context.Context, id *uuid.UUID) (*uuid.UUID, string, error) {
	if id == nil || *id == uuid.Nil {
		return nil, "", nil
	}
	if uc.supplierRepo == nil {
		return id, "", nil
	}
	sup, err := uc.supplierRepo.GetByID(ctx, *id)
	if err != nil {
		return nil, "", apperrors.NewInternal(err, "Failed to verify supplier")
	}
	if sup == nil {
		return nil, "", apperrors.NewNotFound("Vendor not found")
	}
	if err := uc.ensureSupplierActive(ctx, *id); err != nil {
		return nil, "", err
	}
	return id, sup.Name, nil
}

func (uc *procurementUseCase) ensureSupplierActive(ctx context.Context, supplierID uuid.UUID) error {
	if uc.supplierRepo == nil || supplierID == uuid.Nil {
		return nil
	}
	sup, err := uc.supplierRepo.GetByID(ctx, supplierID)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to verify supplier status")
	}
	if sup != nil && strings.EqualFold(sup.Status, "Inactive") {
		return apperrors.NewBadRequest(fmt.Sprintf("Vendor %s berstatus Nonaktif dan tidak dapat dipilih untuk transaksi baru", sup.Name))
	}
	return nil
}

func (uc *procurementUseCase) ensureSupplierCertified(ctx context.Context, supplierID uuid.UUID, scheme string) error {
	reqScheme := strings.TrimSpace(scheme)
	if reqScheme == "" || uc.certRepo == nil || supplierID == uuid.Nil {
		return nil
	}
	certs, err := uc.certRepo.List(ctx, &supplierID)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to verify supplier certificates")
	}
	today := time.Now().Format("2006-01-02")
	for _, c := range certs {
		if !strings.EqualFold(strings.TrimSpace(c.Scheme), reqScheme) {
			continue
		}
		if c.Status != supplierDomain.CertStatusActive {
			continue
		}
		if c.ValidFrom != "" && c.ValidFrom > today {
			continue
		}
		if c.ValidUntil != "" && c.ValidUntil < today {
			continue
		}
		return nil
	}
	return apperrors.NewBadRequest(fmt.Sprintf("Vendor tidak memiliki sertifikat %s yang aktif dan masih berlaku untuk PO ini", reqScheme))
}

func (uc *procurementUseCase) CreatePurchaseOrder(ctx context.Context, dto CreatePurchaseOrderDTO) (*PurchaseOrderResponseDTO, error) {
	if dto.SupplierID == uuid.Nil {
		return nil, apperrors.NewBadRequest("supplierId is required")
	}
	if err := uc.ensureSupplierActive(ctx, dto.SupplierID); err != nil {
		return nil, err
	}
	if err := uc.ensureSupplierCertified(ctx, dto.SupplierID, dto.RequiredCertScheme); err != nil {
		return nil, err
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}

	var total float64
	lines := make([]domain.PurchaseOrderLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.ProductID == uuid.Nil {
			return nil, apperrors.NewBadRequest("Each line requires a productId")
		}
		if l.Quantity <= 0 || l.UnitPrice <= 0 {
			return nil, apperrors.NewBadRequest("Each line requires a positive quantity and unit price")
		}
		subtotal := l.Quantity * l.UnitPrice
		total += subtotal
		unit, factor, uerr := normalizeLineUnit(l.Unit, l.UnitFactor)
		if uerr != nil {
			return nil, uerr
		}
		lines[i] = domain.PurchaseOrderLine{ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Subtotal: subtotal, Unit: unit, UnitFactor: factor}
	}

	var inheritedSalesOrderID *uuid.UUID = dto.SalesOrderID
	var inheritedSalesOrderNo string = dto.SalesOrderNo

	if dto.PurchaseRequestID != nil {
		pr, err := uc.repo.GetPurchaseRequestByID(ctx, *dto.PurchaseRequestID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to get purchase request")
		}
		if pr == nil {
			return nil, apperrors.NewNotFound("Purchase request not found")
		}
		if pr.Status != "approved" {
			return nil, apperrors.NewBadRequest("Purchase order can only be created from an approved purchase request")
		}
		pr.Status = "converted"
		if err := uc.repo.UpdatePurchaseRequest(ctx, pr); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update purchase request")
		}
		if inheritedSalesOrderID == nil && pr.SalesOrderID != nil {
			inheritedSalesOrderID = pr.SalesOrderID
			inheritedSalesOrderNo = pr.SalesOrderNo
		}
	}

	orderDate := dto.OrderDate
	if orderDate == "" {
		orderDate = time.Now().Format("2006-01-02")
	}

	orderNo, err := docseq.Next(ctx, uc.repo, "PO", orderDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate purchase order number")
	}
	orderNo = dotPeriod(orderNo)

	if dto.FreightCost < 0 || dto.AdditionalCost < 0 {
		return nil, apperrors.NewBadRequest("Biaya ongkir dan biaya tambahan tidak boleh negatif")
	}

	freightScheme := strings.ToLower(strings.TrimSpace(dto.FreightScheme))
	if freightScheme == "" {
		freightScheme = "franco"
	}
	effectiveFreight := 0.0
	if freightScheme == "loco" {
		effectiveFreight = round2(dto.FreightCost)
	}
	additionalCost := round2(dto.AdditionalCost)
	taxBase := round2(total + effectiveFreight + additionalCost)
	vatAmount, err := purchaseOrderVAT(taxBase, dto.VATRate)
	if err != nil {
		return nil, err
	}
	grandTotal := round2(taxBase + vatAmount)

	currency := dto.Currency
	baseAmount := grandTotal
	if uc.currencyUC != nil {
		result, err := uc.currencyUC.Convert(ctx, grandTotal, dto.Currency, orderDate)
		if err != nil {
			return nil, err
		}
		currency = result.OriginalCurrency
		baseAmount = result.BaseAmount
	}

	paymentTermID := dto.PaymentTermID
	paymentTerm := strings.TrimSpace(dto.PaymentTerm)
	if paymentTerm == "" && uc.supplierRepo != nil {
		if sup, err := uc.supplierRepo.GetByID(ctx, dto.SupplierID); err == nil && sup != nil && sup.PaymentTerm != "" {
			paymentTerm = sup.PaymentTerm
		}
	}

	paymentSchedule, err := domain.NormalizePaymentSchedule(dto.PaymentSchedule)
	if err != nil {
		return nil, apperrors.NewBadRequest(err.Error())
	}

	po := &domain.PurchaseOrder{
		PaymentSchedule:   paymentSchedule,
		OrderNo:           orderNo,
		SupplierID:        dto.SupplierID,
		SupplierName:      dto.SupplierName,
		PaymentTermID:     paymentTermID,
		PaymentTerm:       paymentTerm,
		TaxRateID:         dto.TaxRateID,
		VATRate:           dto.VATRate,
		VATAmount:             vatAmount,
		PurchaseRequestID:     dto.PurchaseRequestID,
		SalesOrderID:          inheritedSalesOrderID,
		SalesOrderNo:          inheritedSalesOrderNo,
		SupplierSONumber:      strings.TrimSpace(dto.SupplierSONumber),
		SupplierInvoiceNumber: strings.TrimSpace(dto.SupplierInvoiceNumber),
		OrderDate:             orderDate,
		ExpectedDate:      dto.ExpectedDate,
		Status:            "draft",
		CreatedByEmail:    actor.EmailFrom(ctx),
		TotalAmount:       grandTotal,
		FreightScheme:     freightScheme,
		FreightCost:       effectiveFreight,
		AdditionalCost:    additionalCost,
		QualityNotes:      dto.QualityNotes,
		SupplierRefNo:     strings.TrimSpace(dto.SupplierRefNo),
		Currency:          currency,
		BaseAmount:        baseAmount,
		Lines:             lines,
	}
	if err := uc.repo.CreatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create purchase order")
	}

	resp := ToPurchaseOrderResponse(po)
	if !actor.CanViewPricesFrom(ctx) {
		MaskPurchaseOrderPrices(resp)
	}
	return resp, nil
}

func (uc *procurementUseCase) UpdatePurchaseOrder(ctx context.Context, id uuid.UUID, dto UpdatePurchaseOrderDTO) (*PurchaseOrderResponseDTO, error) {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	if po.Status != "draft" && po.Status != "rejected" && po.Status != "revised" {
		return nil, apperrors.NewConflict("Only draft, rejected, or revised purchase orders can be edited")
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}
	var total float64
	lines := make([]domain.PurchaseOrderLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.ProductID == uuid.Nil || l.Quantity <= 0 || l.UnitPrice <= 0 {
			return nil, apperrors.NewBadRequest("Each line requires a productId, positive quantity and unit price")
		}
		subtotal := l.Quantity * l.UnitPrice
		total += subtotal
		unit, factor, uerr := normalizeLineUnit(l.Unit, l.UnitFactor)
		if uerr != nil {
			return nil, uerr
		}
		lines[i] = domain.PurchaseOrderLine{ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Subtotal: subtotal, Unit: unit, UnitFactor: factor}
	}
	if dto.SupplierID != uuid.Nil {
		if dto.SupplierID != po.SupplierID {
			if err := uc.ensureSupplierActive(ctx, dto.SupplierID); err != nil {
				return nil, err
			}
		}
		po.SupplierID = dto.SupplierID
	}
	if dto.SupplierName != "" {
		po.SupplierName = dto.SupplierName
	}
	if dto.PurchaseRequestID != nil {
		po.PurchaseRequestID = dto.PurchaseRequestID
	}
	if dto.SalesOrderID != nil {
		po.SalesOrderID = dto.SalesOrderID
		po.SalesOrderNo = dto.SalesOrderNo
	}
	if dto.ExpectedDate != "" {
		po.ExpectedDate = dto.ExpectedDate
	}
	if dto.FreightCost < 0 || dto.AdditionalCost < 0 {
		return nil, apperrors.NewBadRequest("Biaya ongkir dan biaya tambahan tidak boleh negatif")
	}
	if dto.FreightScheme != "" {
		po.FreightScheme = strings.ToLower(strings.TrimSpace(dto.FreightScheme))
	}
	if strings.TrimSpace(po.FreightScheme) == "" {
		po.FreightScheme = "franco"
	}
	if dto.PaymentTermID != nil {
		po.PaymentTermID = dto.PaymentTermID
	}
	if dto.PaymentTerm != "" {
		po.PaymentTerm = strings.TrimSpace(dto.PaymentTerm)
	}
	if dto.PaymentSchedule != nil {
		schedule, err := domain.NormalizePaymentSchedule(*dto.PaymentSchedule)
		if err != nil {
			return nil, apperrors.NewBadRequest(err.Error())
		}
		po.PaymentSchedule = schedule
	}
	if dto.TaxRateID != nil {
		po.TaxRateID = dto.TaxRateID
	}
	if dto.VATRate != nil {
		po.VATRate = *dto.VATRate
	}
	effectiveFreight := 0.0
	if strings.ToLower(po.FreightScheme) == "loco" {
		effectiveFreight = round2(dto.FreightCost)
	}
	additionalCost := round2(dto.AdditionalCost)
	taxBase := round2(total + effectiveFreight + additionalCost)
	vatAmount, err := purchaseOrderVAT(taxBase, po.VATRate)
	if err != nil {
		return nil, err
	}
	po.VATAmount = vatAmount
	grandTotal := round2(taxBase + vatAmount)
	po.FreightCost = effectiveFreight
	po.AdditionalCost = additionalCost
	po.QualityNotes = dto.QualityNotes
	po.SupplierSONumber = strings.TrimSpace(dto.SupplierSONumber)
	po.SupplierInvoiceNumber = strings.TrimSpace(dto.SupplierInvoiceNumber)
	if dto.SupplierRefNo != nil {
		po.SupplierRefNo = strings.TrimSpace(*dto.SupplierRefNo)
	}
	po.TotalAmount = grandTotal
	po.BaseAmount = grandTotal
	if uc.currencyUC != nil && po.Currency != "" && strings.ToUpper(strings.TrimSpace(po.Currency)) != "IDR" {
		result, cerr := uc.currencyUC.Convert(ctx, grandTotal, po.Currency, po.OrderDate)
		if cerr != nil {
			return nil, cerr
		}
		po.Currency = result.OriginalCurrency
		po.BaseAmount = result.BaseAmount
	}
	po.Lines = lines
	if po.Status == "rejected" {
		po.Status = "revised"
	}
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase order")
	}
	resp := ToPurchaseOrderResponse(po)
	if !actor.CanViewPricesFrom(ctx) {
		MaskPurchaseOrderPrices(resp)
	}
	return resp, nil
}

func (uc *procurementUseCase) SubmitPurchaseOrder(ctx context.Context, id uuid.UUID) (*PurchaseOrderResponseDTO, error) {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	if po.Status != "draft" && po.Status != "revised" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Purchase order in status %s cannot be submitted", po.Status))
	}
	requiresApproval := false
	if uc.approvalUC != nil {
		result, err := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   purchaseOrderDocumentType,
			DocumentID:     po.ID,
			SalesOrderLinked: hasSalesOrder(po.SalesOrderID),
			Category:         uc.approvalCategory(ctx, poProductIDs(po)),
			DocumentNumber: po.OrderNo,
			Amount:         po.TotalAmount,
			RequesterName:  po.CreatedByEmail,
			RequesterEmail: po.CreatedByEmail,
		})
		if err != nil {
			return nil, err
		}
		if result != nil && result.RequiresApproval {
			requiresApproval = true
		}
	}
	if requiresApproval {
		po.Status = "pending_approval"
	} else {
		po.Status = "approved"
	}
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase order")
	}
	resp := ToPurchaseOrderResponse(po)
	if !actor.CanViewPricesFrom(ctx) {
		MaskPurchaseOrderPrices(resp)
	}
	return resp, nil
}

// SetPurchaseOrderSupplierRef records the supplier's invoice / sales order
// number. It usually arrives after approval, so any status is allowed.
func (uc *procurementUseCase) SetPurchaseOrderSupplierRef(ctx context.Context, id uuid.UUID, supplierRefNo string) (*PurchaseOrderResponseDTO, error) {
	supplierRefNo = strings.TrimSpace(supplierRefNo)
	if len([]rune(supplierRefNo)) > 100 {
		return nil, apperrors.NewBadRequest("Referensi supplier maksimal 100 karakter")
	}
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	po.SupplierRefNo = supplierRefNo
	// Saved without lines: the repository would otherwise recreate them under
	// new IDs, which goods receipts point to.
	lines := po.Lines
	po.Lines = nil
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase order")
	}
	po.Lines = lines
	return ToPurchaseOrderResponse(po), nil
}

func (uc *procurementUseCase) GetPurchaseOrderByID(ctx context.Context, id uuid.UUID) (*PurchaseOrderResponseDTO, error) {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	resp := ToPurchaseOrderResponse(po)
	if !actor.CanViewPricesFrom(ctx) {
		MaskPurchaseOrderPrices(resp)
	}
	return resp, nil
}

func (uc *procurementUseCase) ListPurchaseOrders(ctx context.Context, query types.PaginationQuery) ([]PurchaseOrderResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListPurchaseOrders(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list purchase orders")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	out := ToPurchaseOrderResponseList(items)
	if !actor.CanViewPricesFrom(ctx) {
		for i := range out {
			MaskPurchaseOrderPrices(&out[i])
		}
	}
	return out, meta, nil
}

// ApprovePurchaseOrder is the module-specific approve endpoint. When the PO
// is routed through an approval workflow, it drives the workflow's current
// step via approvalUC.ApproveStep - the PO's own status field is NOT
// updated here directly. Instead, ApproveStep synchronously invokes the
// DocumentStatusCallback this module registers with the approval module
// (see module.go / callback.go), which calls FinalizePurchaseOrderApproved.
// That is the ONLY place the PO's status is set, so this endpoint and the
// generic Approval Center ("/approval/requests/:id/approve") can never
// double-fire the update: whichever one calls ApproveStep triggers the
// callback exactly once, and the PO is re-read afterward to reflect it.
func (uc *procurementUseCase) ApprovePurchaseOrder(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseOrderResponseDTO, error) {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	if err := sod.ForbidSelfApproval(ctx, po.CreatedByEmail); err != nil {
		return nil, err
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, purchaseOrderDocumentType, po.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq == nil && (po.Status == "pending_approval" || po.Status == "submitted") {
			submitRes, submitErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
				DocumentType:           purchaseOrderDocumentType,
				DocumentID:             po.ID,
				SalesOrderLinked: hasSalesOrder(po.SalesOrderID),
				Category:         uc.approvalCategory(ctx, poProductIDs(po)),
				DocumentNumber:         po.OrderNo,
				Amount:                 po.TotalAmount,
				RequesterName:          po.CreatedByEmail,
				RequesterEmail:         po.CreatedByEmail,
				SkipActorEmailFallback: true,
			})
			if submitErr == nil && submitRes != nil && submitRes.RequiresApproval && submitRes.Request != nil {
				activeReq = submitRes.Request
				po.Status = "pending_approval"
				_ = uc.repo.UpdatePurchaseOrder(ctx, po)
			}
		}
		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.ApproveStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			// Re-read: if that was the final approval level, the callback
			// above has already set po.Status = "approved". If it was an
			// intermediate level, the PO correctly remains pending_approval.
			po, err = uc.repo.GetPurchaseOrderByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get purchase order")
			}
			return ToPurchaseOrderResponse(po), nil
		}
	}

	if po.Status != "submitted" && po.Status != "pending_approval" {
		return nil, apperrors.NewConflict("Only submitted or pending purchase orders can be approved")
	}
	po.Status = "approved"
	stampPOApproval(ctx, po, dto.ActorName)
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to approve purchase order")
	}
	return ToPurchaseOrderResponse(po), nil
}

// RejectPurchaseOrder mirrors ApprovePurchaseOrder: it drives the workflow
// via approvalUC.RejectStep, which synchronously invokes
// FinalizePurchaseOrderRejected through the registered callback - the only
// place the PO's status is set to "rejected".
func (uc *procurementUseCase) RejectPurchaseOrder(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseOrderResponseDTO, error) {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, purchaseOrderDocumentType, po.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq == nil && (po.Status == "pending_approval" || po.Status == "submitted") {
			submitRes, submitErr := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
				DocumentType:           purchaseOrderDocumentType,
				DocumentID:             po.ID,
				SalesOrderLinked: hasSalesOrder(po.SalesOrderID),
				Category:         uc.approvalCategory(ctx, poProductIDs(po)),
				DocumentNumber:         po.OrderNo,
				Amount:                 po.TotalAmount,
				RequesterName:          po.CreatedByEmail,
				RequesterEmail:         po.CreatedByEmail,
				SkipActorEmailFallback: true,
			})
			if submitErr == nil && submitRes != nil && submitRes.RequiresApproval && submitRes.Request != nil {
				activeReq = submitRes.Request
				po.Status = "pending_approval"
				_ = uc.repo.UpdatePurchaseOrder(ctx, po)
			}
		}

		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.RejectStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}

			po, err = uc.repo.GetPurchaseOrderByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get purchase order")
			}
			return ToPurchaseOrderResponse(po), nil
		}
	}

	if po.Status != "submitted" && po.Status != "pending_approval" {
		return nil, apperrors.NewConflict("This purchase order cannot be rejected")
	}
	po.Status = "rejected"
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to reject purchase order")
	}
	return ToPurchaseOrderResponse(po), nil
}

// FinalizePurchaseOrderApproved sets the PO's status to "approved". It is
// the single place this happens, called either synchronously from within
// ApprovePurchaseOrder's call to approvalUC.ApproveStep (via the registered
// callback) or from the generic Approval Center's ApproveStep call on the
// same request. The pending_approval guard makes it idempotent if it were
// ever invoked more than once for the same request.
func stampPOApproval(ctx context.Context, po *domain.PurchaseOrder, fallbackName string) {
	now := time.Now()
	po.ApprovedAt = &now
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		po.ApprovedByID = &uid
	}
	name := actor.DisplayNameFrom(ctx)
	if name == "" {
		name = strings.TrimSpace(fallbackName)
	}
	if name != "" {
		po.ApprovedByName = name
	}
}

func (uc *procurementUseCase) FinalizePurchaseOrderApproved(ctx context.Context, id uuid.UUID) error {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return apperrors.NewNotFound("Purchase order not found")
	}
	if po.Status != "pending_approval" {
		return nil
	}
	po.Status = "approved"
	stampPOApproval(ctx, po, "")
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return apperrors.NewInternal(err, "Failed to approve purchase order")
	}
	return nil
}

// FinalizePurchaseOrderRejected mirrors FinalizePurchaseOrderApproved for
// the rejected path.
func (uc *procurementUseCase) FinalizePurchaseOrderRejected(ctx context.Context, id uuid.UUID) error {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return apperrors.NewNotFound("Purchase order not found")
	}
	if po.Status != "pending_approval" {
		return nil
	}
	po.Status = "rejected"
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return apperrors.NewInternal(err, "Failed to update purchase order")
	}
	return nil
}

func (uc *procurementUseCase) GetLastPOPrice(ctx context.Context, supplierID, productID uuid.UUID) (float64, error) {
	if !actor.CanViewPricesFrom(ctx) {
		return 0, nil
	}
	return uc.repo.GetLastPOPrice(ctx, supplierID, productID)
}

// DeletePurchaseOrder removes a PO that never took effect (draft or rejected).
func (uc *procurementUseCase) DeletePurchaseOrder(ctx context.Context, id uuid.UUID) error {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal mengambil data Pesanan Pembelian")
	}
	if po == nil {
		return apperrors.NewNotFound("Pesanan Pembelian tidak ditemukan")
	}
	if po.Status != "draft" && po.Status != "rejected" {
		return apperrors.NewConflict("Pesanan Pembelian hanya dapat dihapus saat berstatus Draft atau Ditolak")
	}
	used, err := uc.repo.PurchaseOrderInUse(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memeriksa dokumen terkait")
	}
	if used {
		return apperrors.NewConflict("Pesanan Pembelian sudah dipakai di penerimaan, tagihan, atau uang muka")
	}
	if err := uc.repo.DeletePurchaseOrder(ctx, po); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus Pesanan Pembelian")
	}
	return nil
}

func (uc *procurementUseCase) CancelPurchaseOrder(ctx context.Context, id uuid.UUID) (*PurchaseOrderResponseDTO, error) {
	po, err := uc.repo.GetPurchaseOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	if po.Status == "completed" || po.Status == "cancelled" {
		return nil, apperrors.NewConflict("Purchase order cannot be cancelled in its current status")
	}
	po.Status = "cancelled"
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to cancel purchase order")
	}
	return ToPurchaseOrderResponse(po), nil
}

// Goods receipts

func (uc *procurementUseCase) CreateGoodsReceipt(ctx context.Context, dto CreateGoodsReceiptDTO) (*GoodsReceiptResponseDTO, error) {
	if dto.PurchaseOrderID == uuid.Nil {
		return nil, apperrors.NewBadRequest("purchaseOrderId is required")
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}

	po, err := uc.repo.GetPurchaseOrderByID(ctx, dto.PurchaseOrderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	if po.Status == "cancelled" || po.Status == "draft" {
		return nil, apperrors.NewBadRequest("Purchase order must be approved before receiving goods")
	}

	if dto.WarehouseID == nil {
		return nil, apperrors.NewBadRequest("A destination warehouse is required to receive goods")
	}
	if uc.inventoryUC != nil {
		if checker, ok := uc.inventoryUC.(interface {
			EnsureActiveWarehouse(context.Context, uuid.UUID) error
		}); ok {
			if err := checker.EnsureActiveWarehouse(ctx, *dto.WarehouseID); err != nil {
				return nil, err
			}
		}
	}

	poLineByProduct := make(map[uuid.UUID]*domain.PurchaseOrderLine, len(po.Lines))
	for i := range po.Lines {
		poLineByProduct[po.Lines[i].ProductID] = &po.Lines[i]
	}

	lines := make([]domain.GoodsReceiptLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.ProductID == uuid.Nil || l.QuantityReceived <= 0 {
			return nil, apperrors.NewBadRequest("Each line requires a productId and a positive quantity received")
		}
		poLine, ok := poLineByProduct[l.ProductID]
		if !ok {
			return nil, apperrors.NewBadRequest("Product is not part of the referenced purchase order")
		}
		if l.WeightAdjustment != 0 && strings.TrimSpace(l.AdjustmentReason) == "" {
			return nil, apperrors.NewBadRequest("A manual weight adjustment requires a reason (needed for the organic audit trail)")
		}
		factor := lineFactor(poLine.UnitFactor)
		remaining := poLine.Quantity - poLine.QuantityReceived
		toleranceReason := strings.TrimSpace(l.ToleranceReason)
		if !isConvertedLine(factor) && l.QuantityReceived > remaining {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Received quantity exceeds remaining ordered quantity (%.2f) for product", remaining))
		}
		// QuantityReceived is entered in the PO line's unit; the stored figure
		// (stock, QC) is always in the product's base unit.
		net := l.QuantityReceived * factor
		if l.WeightNet != nil && *l.WeightNet > 0 {
			net = *l.WeightNet
		} else if l.WeightGross != nil && l.WeightTare != nil {
			calcNet := *l.WeightGross - *l.WeightTare
			net = calcNet
			l.WeightNet = &calcNet
		}
		if isConvertedLine(factor) {
			limit := receiptLimit(poLine.Quantity, factor) - poLine.QuantityReceived
			if net/factor > limit+1e-9 && toleranceReason == "" {
				unitName := poLine.Unit
				if unitName == "" {
					unitName = "satuan pesanan"
				}
				return nil, apperrors.NewBadRequest(fmt.Sprintf(
					"Received quantity %.2f %s exceeds remaining ordered quantity (%.2f %s) plus the %.0f%% tolerance. Fill in a tolerance reason to continue",
					net/factor, unitName, remaining, unitName, receiptTolerancePct))
			}
		} else {
			toleranceReason = ""
		}
		var diffPO *float64
		if poLine.Quantity > 0 {
			diff := net - poLine.Quantity*factor
			diffPO = &diff
		}
		lines[i] = domain.GoodsReceiptLine{
			ProductID:          l.ProductID,
			QuantityReceived:   net,
			QuantityOrderedRef: poLine.Quantity * factor,
			Unit:               poLine.Unit,
			UnitFactor:         factor,
			ToleranceReason:    toleranceReason,
			WeightGross:        l.WeightGross,
			WeightTare:         l.WeightTare,
			WeightNet:          l.WeightNet,
			WeightDiffPO:       diffPO,
			BagWeights:         l.BagWeights,
			LotNumber:          strings.ToUpper(strings.TrimSpace(l.LotNumber)),
			WeightAdjustment:   l.WeightAdjustment,
			AdjustmentReason:   strings.TrimSpace(l.AdjustmentReason),
			PackageSize:        l.PackageSize,
			Notes:              strings.TrimSpace(l.Notes),
		}
	}

	receivedDate := dto.ReceivedDate
	if receivedDate == "" {
		receivedDate = time.Now().Format("2006-01-02")
	}

	receiptType := strings.ToLower(strings.TrimSpace(dto.ReceiptType))
	if receiptType != "lbm" && receiptType != "lbk" {
		// Auto-detect LBK when all received items are packaging (ItemType=KM or category pack/kemas).
		allPkg := len(lines) > 0 && uc.productRepo != nil
		for _, l := range lines {
			if !allPkg {
				break
			}
			prod, pErr := uc.productRepo.GetByID(ctx, l.ProductID)
			if pErr != nil || prod == nil {
				allPkg = false
				break
			}
			catLow := strings.ToLower(prod.Category)
			if strings.ToUpper(prod.ItemType) != "KM" && !strings.Contains(catLow, "pack") && !strings.Contains(catLow, "kemas") {
				allPkg = false
			}
		}
		if allPkg {
			receiptType = "lbk"
		} else {
			receiptType = "lbm"
		}
	}
	prefix, docCode := "LBM", "GDG-001-LBM"
	if receiptType == "lbk" {
		prefix, docCode = "LBK", "GDG-001-LBK"
	}

	seq, receiptNo, err := docseq.NextSeq(ctx, uc.repo, prefix, receivedDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate goods receipt number")
	}
	for i := range lines {
		if lines[i].LotNumber == "" {
			lines[i].LotNumber = GenerateLotNumber(docseq.ParseDate(receivedDate), int(seq), i+1)
		}
	}
	revCode := strings.TrimSpace(dto.RevisionCode)
	if revCode == "" {
		revCode = "00"
	}
	plasticTare := 0.0
	if dto.PlasticTare != nil {
		if *dto.PlasticTare >= 0 {
			plasticTare = *dto.PlasticTare
		}
	} else if receiptType == "lbm" {
		plasticTare = 0.15
	}
	defaultBagWeight := dto.DefaultBagWeight
	if receiptType == "lbm" && defaultBagWeight <= 0 {
		defaultBagWeight = 10
	}
	now := time.Now()
	adminSigner := strings.TrimSpace(dto.ReceivedBy)
	if adminSigner == "" {
		adminSigner = strings.TrimSpace(actor.DisplayNameFrom(ctx))
	}
	gr := &domain.GoodsReceipt{
		ReceiptNo:        receiptNo,
		DocumentCode:     docCode,
		RevisionCode:     revCode,
		ReceiptType:      receiptType,
		PurchaseOrderID:  dto.PurchaseOrderID,
		ReceivedDate:     receivedDate,
		WarehouseID:      dto.WarehouseID,
		ReceivedBy:       dto.ReceivedBy,
		AdminSignedBy:    adminSigner,
		AdminSignedAt:    &now,
		Status:           "draft",
		DeliveryNoteNo:   dto.DeliveryNoteNo,
		SuratJalanQty:    dto.SuratJalanQty,
		SuratJalanMatch:  strings.ToUpper(strings.TrimSpace(dto.SuratJalanMatch)),
		SugarCondition:   dto.SugarCondition,
		PackageCondition: dto.PackageCondition,
		PlasticTare:      plasticTare,
		DefaultBagWeight: defaultBagWeight,
		PalletCapacity:   dto.PalletCapacity,
		Notes:            strings.TrimSpace(dto.Notes),
		Lines:            lines,
	}
	if err := uc.repo.CreateGoodsReceipt(ctx, gr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create goods receipt")
	}

	return uc.enrichGoodsReceiptResponse(ctx, ToGoodsReceiptResponse(gr)), nil
}

func (uc *procurementUseCase) GenerateBagEntries(ctx context.Context, goodsReceiptID uuid.UUID, dto GenerateBagEntriesDTO) ([]BagEntryResponseDTO, error) {
	if dto.LineID == uuid.Nil {
		return nil, apperrors.NewBadRequest("lineId is required")
	}
	if dto.PackageSize <= 0 {
		return nil, apperrors.NewBadRequest("packageSize must be positive")
	}
	if dto.TotalCount <= 0 {
		return nil, apperrors.NewBadRequest("totalCount must be positive")
	}
	if dto.TotalCount > 5000 {
		return nil, apperrors.NewBadRequest("totalCount cannot exceed 5000")
	}

	gr, err := uc.repo.GetGoodsReceiptByID(ctx, goodsReceiptID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get goods receipt")
	}
	if gr == nil {
		return nil, apperrors.NewNotFound("Goods receipt not found")
	}
	if gr.Status == "completed" {
		return nil, apperrors.NewConflict("Cannot modify bag entries on completed goods receipt")
	}

	line, err := uc.repo.GetGoodsReceiptLineByID(ctx, dto.LineID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get line item")
	}
	if line == nil || line.GoodsReceiptID != goodsReceiptID {
		return nil, apperrors.NewNotFound("Line item not found for this goods receipt")
	}

	line.PackageSize = dto.PackageSize
	if err := uc.repo.UpdateGoodsReceiptLine(ctx, line); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update package size on line")
	}

	if err := uc.repo.DeleteBagEntriesForLine(ctx, dto.LineID); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to reset old bag entries")
	}

	entries := make([]domain.GoodsReceiptBagEntry, dto.TotalCount)
	for i := 0; i < dto.TotalCount; i++ {
		entries[i] = domain.GoodsReceiptBagEntry{
			GoodsReceiptLineID: dto.LineID,
			RowNumber:          i + 1,
			WeightActual:       nil,
		}
	}

	if err := uc.repo.CreateBagEntries(ctx, entries); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create bag entries")
	}

	saved, err := uc.repo.ListBagEntriesForLine(ctx, dto.LineID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list created bag entries")
	}

	resp := make([]BagEntryResponseDTO, len(saved))
	for i, e := range saved {
		resp[i] = BagEntryResponseDTO{
			ID:           e.ID,
			RowNumber:    e.RowNumber,
			WeightActual: e.WeightActual,
		}
	}
	return resp, nil
}

func (uc *procurementUseCase) SaveBagEntries(ctx context.Context, goodsReceiptID uuid.UUID, dto SaveBagEntriesDTO) ([]BagEntryResponseDTO, error) {
	if dto.LineID == uuid.Nil {
		return nil, apperrors.NewBadRequest("lineId is required")
	}
	gr, err := uc.repo.GetGoodsReceiptByID(ctx, goodsReceiptID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get goods receipt")
	}
	if gr == nil {
		return nil, apperrors.NewNotFound("Goods receipt not found")
	}
	if gr.Status == "completed" {
		return nil, apperrors.NewConflict("Cannot modify bag entries on completed goods receipt")
	}

	line, err := uc.repo.GetGoodsReceiptLineByID(ctx, dto.LineID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get line item")
	}
	if line == nil || line.GoodsReceiptID != goodsReceiptID {
		return nil, apperrors.NewNotFound("Line item not found for this goods receipt")
	}

	existing, err := uc.repo.ListBagEntriesForLine(ctx, dto.LineID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list existing bag entries")
	}
	entryByRow := make(map[int]*domain.GoodsReceiptBagEntry, len(existing))
	for i := range existing {
		entryByRow[existing[i].RowNumber] = &existing[i]
	}

	toUpdate := make([]domain.GoodsReceiptBagEntry, 0, len(dto.Entries))
	for _, req := range dto.Entries {
		if cur, ok := entryByRow[req.RowNumber]; ok {
			cur.WeightActual = req.WeightActual
			if req.Notes != nil {
				cur.Notes = strings.TrimSpace(*req.Notes)
			}
			toUpdate = append(toUpdate, *cur)
		} else {
			notes := ""
			if req.Notes != nil {
				notes = strings.TrimSpace(*req.Notes)
			}
			toUpdate = append(toUpdate, domain.GoodsReceiptBagEntry{
				GoodsReceiptLineID: dto.LineID,
				RowNumber:          req.RowNumber,
				WeightActual:       req.WeightActual,
				Notes:              notes,
			})
		}
	}

	if err := uc.repo.SaveBagEntries(ctx, dto.LineID, toUpdate); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save bag entries")
	}
	// Stamp warehouse staff signer/timestamp when saving per-sack entries (S2-07)
	now := time.Now()
	whSigner := strings.TrimSpace(actor.DisplayNameFrom(ctx))
	if whSigner == "" {
		whSigner = strings.TrimSpace(actor.EmailFrom(ctx))
	}
	if whSigner != "" {
		gr.WarehouseSignedBy = whSigner
		gr.WarehouseSignedAt = &now
		_ = uc.repo.UpdateGoodsReceipt(ctx, gr)
	}

	saved, err := uc.repo.ListBagEntriesForLine(ctx, dto.LineID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list updated bag entries")
	}

	resp := make([]BagEntryResponseDTO, len(saved))
	for i, e := range saved {
		resp[i] = BagEntryResponseDTO{
			ID:           e.ID,
			RowNumber:    e.RowNumber,
			WeightActual: e.WeightActual,
			Notes:        e.Notes,
		}
	}
	return resp, nil
}

func (uc *procurementUseCase) ConfirmGoodsReceipt(ctx context.Context, id uuid.UUID) (*GoodsReceiptResponseDTO, error) {
	gr, err := uc.repo.GetGoodsReceiptByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get goods receipt")
	}
	if gr == nil {
		return nil, apperrors.NewNotFound("Goods receipt not found")
	}
	if gr.Status == "completed" {
		return ToGoodsReceiptResponse(gr), nil
	}

	po, err := uc.repo.GetPurchaseOrderByID(ctx, gr.PurchaseOrderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}

	poLineByProduct := make(map[uuid.UUID]*domain.PurchaseOrderLine, len(po.Lines))
	for i := range po.Lines {
		poLineByProduct[po.Lines[i].ProductID] = &po.Lines[i]
	}

	// Recalculate WeightGross, WeightTare, WeightNet & QuantityReceived from weighed bag entries if present
	for i := range gr.Lines {
		l := &gr.Lines[i]
		if len(l.BagEntries) > 0 {
			var sumGross float64
			var weighedCount int
			for _, be := range l.BagEntries {
				if be.WeightActual != nil && *be.WeightActual > 0 {
					sumGross += *be.WeightActual
					weighedCount++
				}
			}
			if weighedCount > 0 {
				tare := 0.0
				if gr.PlasticTare > 0 {
					tare = gr.PlasticTare * float64(weighedCount)
				}
				net := math.Max(0, sumGross-tare) + l.WeightAdjustment
				if net < 0 {
					net = 0
				}
				// Re-check PO max quantity limit after bag entry recalculation (S2-06)
				if poLine, ok := poLineByProduct[l.ProductID]; ok {
					factor := lineFactor(poLine.UnitFactor)
					remaining := poLine.Quantity - poLine.QuantityReceived
					if !isConvertedLine(factor) && net/factor > remaining+1e-6 {
						return nil, apperrors.NewBadRequest(fmt.Sprintf("Total berat netto hasil timbang (%.2f) melebihi sisa kuantitas PO (%.2f)", net/factor, remaining))
					}
					if isConvertedLine(factor) {
						limit := receiptLimit(poLine.Quantity, factor) - poLine.QuantityReceived
						if net/factor > limit+1e-6 && strings.TrimSpace(l.ToleranceReason) == "" {
							return nil, apperrors.NewBadRequest(fmt.Sprintf("Total hasil timbang (%.2f) melebihi batas toleransi PO (+%.0f%%)", net/factor, receiptTolerancePct))
						}
					}
				}
				l.WeightGross = &sumGross
				l.WeightTare = &tare
				l.WeightNet = &net
				l.QuantityReceived = net
				_ = uc.repo.UpdateGoodsReceiptLine(ctx, l)
			}
		}
	}

	// Increase on-hand stock for each received line (Type: "in" so KSB classifies cleanly)
	if uc.inventoryUC != nil && gr.WarehouseID != nil {
		for _, l := range gr.Lines {
			if _, err := uc.inventoryUC.AdjustStock(ctx, inventoryApp.AdjustStockDTO{
				ProductID: l.ProductID, WarehouseID: *gr.WarehouseID, Quantity: int(l.QuantityReceived),
				Type:    "in",
				BatchNo: l.LotNumber,
				Reason:  "Goods Receipt", Reference: gr.ReceiptNo, CreatedBy: gr.ReceivedBy,
			}); err != nil {
				return nil, apperrors.NewInternal(err, "Failed to increase stock for product "+l.ProductID.String())
			}
		}
	}

	// Update PO lines & status
	for _, l := range gr.Lines {
		if poLine, ok := poLineByProduct[l.ProductID]; ok {
			poLine.QuantityReceived += l.QuantityReceived / lineFactor(poLine.UnitFactor)
		}
	}

	allReceived := true
	anyReceived := false
	for _, l := range po.Lines {
		if l.QuantityReceived > 0 {
			anyReceived = true
		}
		if !receiptFulfilled(l.Quantity, l.QuantityReceived, l.UnitFactor) {
			allReceived = false
		}
	}
	if allReceived {
		po.Status = "completed"
	} else if anyReceived {
		po.Status = "partially_received"
	}
	if err := uc.repo.UpdatePurchaseOrder(ctx, po); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase order status")
	}

	if gr.WarehouseSignedBy == "" {
		now := time.Now()
		signer := strings.TrimSpace(actor.DisplayNameFrom(ctx))
		if signer == "" {
			signer = gr.ReceivedBy
		}
		gr.WarehouseSignedBy = signer
		gr.WarehouseSignedAt = &now
	}
	gr.Status = "completed"
	if err := uc.repo.UpdateGoodsReceipt(ctx, gr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update goods receipt status")
	}

	return uc.enrichGoodsReceiptResponse(ctx, ToGoodsReceiptResponse(gr)), nil
}

func (uc *procurementUseCase) UpdateGoodsReceipt(ctx context.Context, id uuid.UUID, dto UpdateGoodsReceiptDTO) (*GoodsReceiptResponseDTO, error) {
	gr, err := uc.repo.GetGoodsReceiptByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get goods receipt")
	}
	if gr == nil {
		return nil, apperrors.NewNotFound("Goods receipt not found")
	}
	if gr.Status == "completed" {
		return nil, apperrors.NewConflict("Cannot modify a completed goods receipt")
	}
	if dto.ReceivedDate != nil && strings.TrimSpace(*dto.ReceivedDate) != "" {
		gr.ReceivedDate = strings.TrimSpace(*dto.ReceivedDate)
	}
	if dto.DeliveryNoteNo != nil {
		gr.DeliveryNoteNo = strings.TrimSpace(*dto.DeliveryNoteNo)
	}
	if dto.SuratJalanQty != nil {
		gr.SuratJalanQty = *dto.SuratJalanQty
	}
	if dto.SuratJalanMatch != nil {
		gr.SuratJalanMatch = strings.ToUpper(strings.TrimSpace(*dto.SuratJalanMatch))
	}
	if dto.SugarCondition != nil {
		gr.SugarCondition = strings.TrimSpace(*dto.SugarCondition)
	}
	if dto.PackageCondition != nil {
		gr.PackageCondition = strings.TrimSpace(*dto.PackageCondition)
	}
	if dto.PlasticTare != nil {
		if *dto.PlasticTare < 0 {
			gr.PlasticTare = 0
		} else {
			gr.PlasticTare = *dto.PlasticTare
		}
	}
	if dto.DefaultBagWeight != nil && *dto.DefaultBagWeight > 0 {
		gr.DefaultBagWeight = *dto.DefaultBagWeight
	}
	if dto.PalletCapacity != nil && *dto.PalletCapacity >= 0 {
		gr.PalletCapacity = *dto.PalletCapacity
	}
	if dto.Notes != nil {
		gr.Notes = strings.TrimSpace(*dto.Notes)
	}
	if len(dto.LineNotes) > 0 {
		for i := range gr.Lines {
			if n, ok := dto.LineNotes[gr.Lines[i].ID.String()]; ok {
				gr.Lines[i].Notes = strings.TrimSpace(n)
				_ = uc.repo.UpdateGoodsReceiptLine(ctx, &gr.Lines[i])
			}
		}
	}
	if gr.DocumentCode == "" || gr.DocumentCode == "GD-007-LBM" {
		gr.DocumentCode = "GDG-001-LBM"
	}
	if gr.RevisionCode == "" {
		gr.RevisionCode = "00"
	}
	if err := uc.repo.UpdateGoodsReceipt(ctx, gr); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update goods receipt")
	}
	return uc.enrichGoodsReceiptResponse(ctx, ToGoodsReceiptResponse(gr)), nil
}

func (uc *procurementUseCase) enrichGoodsReceiptResponse(ctx context.Context, resp *GoodsReceiptResponseDTO) *GoodsReceiptResponseDTO {
	if resp == nil || uc.productRepo == nil {
		return resp
	}
	for i := range resp.Lines {
		if prod, err := uc.productRepo.GetByID(ctx, resp.Lines[i].ProductID); err == nil && prod != nil {
			resp.Lines[i].ProductCode = prod.SKU
			resp.Lines[i].ProductName = prod.Name
		}
	}
	return resp
}

func (uc *procurementUseCase) GetGoodsReceiptByID(ctx context.Context, id uuid.UUID) (*GoodsReceiptResponseDTO, error) {
	gr, err := uc.repo.GetGoodsReceiptByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get goods receipt")
	}
	if gr == nil {
		return nil, apperrors.NewNotFound("Goods receipt not found")
	}
	return uc.enrichGoodsReceiptResponse(ctx, ToGoodsReceiptResponse(gr)), nil
}

func (uc *procurementUseCase) ListGoodsReceipts(ctx context.Context, query types.PaginationQuery) ([]GoodsReceiptResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListGoodsReceipts(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list goods receipts")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	list := ToGoodsReceiptResponseList(items)
	for i := range list {
		uc.enrichGoodsReceiptResponse(ctx, &list[i])
	}
	return list, meta, nil
}

// Purchase invoices

func (uc *procurementUseCase) CreatePurchaseInvoice(ctx context.Context, dto CreatePurchaseInvoiceDTO) (*PurchaseInvoiceResponseDTO, error) {
	if dto.SupplierID == uuid.Nil || dto.TotalAmount <= 0 {
		return nil, apperrors.NewBadRequest("supplierId and a positive totalAmount are required")
	}
	amounts, err := financeApp.ComputeInvoiceAmounts(financeApp.InvoiceAdjustmentInput{
		Subtotal: dto.TotalAmount, DiscountPercent: dto.DiscountPercent, DiscountAmount: dto.DiscountAmount,
		AdditionalCost: dto.AdditionalCost, RoundTo: dto.RoundTo,
		VAT: financeApp.VATInput{Apply: dto.ApplyVAT, Rate: dto.VATRate, OtherValueBase: dto.VATOtherValueBase == nil || *dto.VATOtherValueBase},
	})
	if err != nil {
		return nil, err
	}
	invoiceDate := dto.InvoiceDate
	if invoiceDate == "" {
		invoiceDate = time.Now().Format("2006-01-02")
	}
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, invoiceDate); err != nil {
			return nil, err
		}
	}
	invoiceNumber := dto.InvoiceNumber
	if invoiceNumber == "" {
		var err error
		invoiceNumber, err = docseq.Next(ctx, uc.repo, "PINV", invoiceDate)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate purchase invoice number")
		}
	}

	paymentTermID := dto.PaymentTermID
	paymentTerm := strings.TrimSpace(dto.PaymentTerm)
	taxRateID := dto.TaxRateID
	curr := strings.ToUpper(strings.TrimSpace(dto.Currency))
	supplierSONo := strings.TrimSpace(dto.SupplierSONumber)
	supplierInvNo := strings.TrimSpace(dto.SupplierInvoiceNumber)

	if dto.PurchaseOrderID != nil {
		if po, err := uc.repo.GetPurchaseOrderByID(ctx, *dto.PurchaseOrderID); err == nil && po != nil {
			if paymentTermID == nil {
				paymentTermID = po.PaymentTermID
			}
			if paymentTerm == "" {
				paymentTerm = po.PaymentTerm
			}
			if taxRateID == nil {
				taxRateID = po.TaxRateID
			}
			if curr == "" {
				curr = po.Currency
			}
			if supplierSONo == "" {
				supplierSONo = po.SupplierSONumber
			}
			if supplierInvNo == "" {
				supplierInvNo = po.SupplierInvoiceNumber
			}
		}
	}
	if curr == "" {
		curr = "IDR"
	}
	rate := dto.ExchangeRate
	if curr == "IDR" {
		rate = 1
	} else if rate <= 0 {
		if uc.currencyUC != nil {
			if conv, err := uc.currencyUC.Convert(ctx, 1, curr, invoiceDate); err == nil && conv != nil && conv.RateToBase > 0 {
				rate = conv.RateToBase
			}
		}
		if rate <= 0 {
			return nil, apperrors.NewBadRequest("Kurs " + curr + " wajib diisi atau diatur di modul Mata Uang")
		}
	}
	if paymentTerm == "" && uc.supplierRepo != nil {
		if sup, err := uc.supplierRepo.GetByID(ctx, dto.SupplierID); err == nil && sup != nil && sup.PaymentTerm != "" {
			paymentTerm = sup.PaymentTerm
		}
	}

	dueDate := dto.DueDate
	if dueDate == "" {
		days := parseDaysFromTerm(paymentTerm)
		if parsedDate, err := time.Parse("2006-01-02", invoiceDate); err == nil {
			dueDate = parsedDate.AddDate(0, 0, days).Format("2006-01-02")
		} else {
			dueDate = time.Now().AddDate(0, 1, 0).Format("2006-01-02")
		}
	}

	baseTotal := math.Round(amounts.Total*rate*100) / 100
	pphType := withholding.NormalizeType(dto.PPhType)
	pphBase, pphRate, pphAmount := withholding.Calculate(pphType, amounts.Total, amounts.VAT.TaxBase, dto.PPhRate)
	inv := &domain.PurchaseInvoice{
		SupplierID:            dto.SupplierID,
		SupplierName:          dto.SupplierName,
		PurchaseOrderID:       dto.PurchaseOrderID,
		PaymentTermID:         paymentTermID,
		PaymentTerm:           paymentTerm,
		TaxRateID:             taxRateID,
		InvoiceNumber:         invoiceNumber,
		SupplierInvoiceNumber: supplierInvNo,
		SupplierSONumber:      supplierSONo,
		InvoiceDate:           invoiceDate,
		DueDate:               dueDate,
		Currency:              curr,
		ExchangeRate:          rate,
		BaseTotal:             baseTotal,
		TotalAmount:           amounts.Total,
		Subtotal:              amounts.Subtotal,
		DiscountAmount:        amounts.Discount,
		AdditionalCost:        amounts.AdditionalCost,
		RoundingAmount:        amounts.Rounding,
		TaxBase:               amounts.VAT.TaxBase,
		DPPOtherValue:         amounts.VAT.DPPOtherValue,
		VATRate:               amounts.VAT.Rate,
		VATOtherValueBase:     amounts.VAT.OtherValueBase,
		VATAmount:             amounts.VAT.Amount,
		VATCreditable:         amounts.VAT.Amount > 0 && (dto.VATCreditable == nil || *dto.VATCreditable),
		PPhType:               pphType,
		PPhRate:               pphRate,
		PPhBase:               pphBase,
		PPhAmount:             pphAmount,
		Status:                "draft",
		CreatedByEmail:        actor.EmailFrom(ctx),
	}
	if err := uc.repo.CreatePurchaseInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create purchase invoice")
	}

	return ToPurchaseInvoiceResponse(inv, uc.poNumberFor(ctx, inv.PurchaseOrderID)), nil
}

func (uc *procurementUseCase) postPurchaseInvoiceAccounting(ctx context.Context, inv *domain.PurchaseInvoice) {
	e := PurchaseInvoiceLedgerEntry(inv)
	if dp, ok := uc.ledger.(financeApp.DetailedLedgerPoster); ok {
		srcID := inv.ID
		if _, err := dp.PostDetailedEntry(ctx, financeApp.DetailedLedgerEntry{
			Date:        inv.InvoiceDate,
			EntryPrefix: "AUTO",
			JournalType: "PI",
			SourceDoc:   e.SourceDoc,
			SourceType:  "purchase_invoice",
			SourceID:    &srcID,
			Memo:        e.Memo,
			Lines:       e.Lines,
		}); err != nil {
			slog.Warn("procurement: failed to post detailed invoice ledger entry", "sourceDoc", e.SourceDoc, "error", err)
		}
	} else {
		uc.postLedger(ctx, e.SourceDoc, e.Memo, e.Lines)
	}
	uc.syncPayable(ctx, inv)
}

func (uc *procurementUseCase) UpdatePurchaseInvoice(ctx context.Context, id uuid.UUID, dto UpdatePurchaseInvoiceDTO) (*PurchaseInvoiceResponseDTO, error) {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	norm := strings.ToLower(strings.TrimSpace(inv.Status))
	if norm != "draft" && norm != "rejected" && norm != "revised" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Faktur pembelian berstatus %s tidak dapat diubah", inv.Status))
	}
	if dto.SupplierID == uuid.Nil || dto.TotalAmount <= 0 {
		return nil, apperrors.NewBadRequest("supplierId and a positive totalAmount are required")
	}

	amounts, err := financeApp.ComputeInvoiceAmounts(financeApp.InvoiceAdjustmentInput{
		Subtotal: dto.TotalAmount, DiscountPercent: dto.DiscountPercent, DiscountAmount: dto.DiscountAmount,
		AdditionalCost: dto.AdditionalCost, RoundTo: dto.RoundTo,
		VAT: financeApp.VATInput{Apply: dto.ApplyVAT, Rate: dto.VATRate, OtherValueBase: dto.VATOtherValueBase == nil || *dto.VATOtherValueBase},
	})
	if err != nil {
		return nil, err
	}

	invoiceDate := strings.TrimSpace(dto.InvoiceDate)
	if invoiceDate == "" {
		invoiceDate = inv.InvoiceDate
	}
	if invoiceDate == "" {
		invoiceDate = time.Now().Format("2006-01-02")
	}
	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, invoiceDate); err != nil {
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
			if conv, err := uc.currencyUC.Convert(ctx, 1, curr, invoiceDate); err == nil && conv != nil && conv.RateToBase > 0 {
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

	dueDate := strings.TrimSpace(dto.DueDate)
	if dueDate == "" {
		dueDate = inv.DueDate
	}

	inv.SupplierID = dto.SupplierID
	inv.SupplierName = dto.SupplierName
	inv.PurchaseOrderID = dto.PurchaseOrderID
	inv.PaymentTermID = dto.PaymentTermID
	inv.PaymentTerm = strings.TrimSpace(dto.PaymentTerm)
	inv.TaxRateID = dto.TaxRateID
	if strings.TrimSpace(dto.InvoiceNumber) != "" {
		inv.InvoiceNumber = strings.TrimSpace(dto.InvoiceNumber)
	}
	inv.SupplierInvoiceNumber = strings.TrimSpace(dto.SupplierInvoiceNumber)
	inv.SupplierSONumber = strings.TrimSpace(dto.SupplierSONumber)
	inv.InvoiceDate = invoiceDate
	inv.DueDate = dueDate
	inv.Currency = curr
	inv.ExchangeRate = rate
	inv.BaseTotal = math.Round(amounts.Total*rate*100) / 100
	inv.TotalAmount = amounts.Total
	inv.Subtotal = amounts.Subtotal
	inv.DiscountAmount = amounts.Discount
	inv.AdditionalCost = amounts.AdditionalCost
	inv.RoundingAmount = amounts.Rounding
	inv.TaxBase = amounts.VAT.TaxBase
	inv.DPPOtherValue = amounts.VAT.DPPOtherValue
	inv.VATRate = amounts.VAT.Rate
	inv.VATOtherValueBase = amounts.VAT.OtherValueBase
	inv.VATAmount = amounts.VAT.Amount
	inv.VATCreditable = amounts.VAT.Amount > 0 && (dto.VATCreditable == nil || *dto.VATCreditable)
	pphType := withholding.NormalizeType(dto.PPhType)
	inv.PPhType = pphType
	inv.PPhBase, inv.PPhRate, inv.PPhAmount = withholding.Calculate(pphType, amounts.Total, amounts.VAT.TaxBase, dto.PPhRate)

	if norm == "rejected" {
		inv.Status = "revised"
		inv.RejectionReason = ""
	}
	if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update purchase invoice")
	}
	return ToPurchaseInvoiceResponse(inv, uc.poNumberFor(ctx, inv.PurchaseOrderID)), nil
}

func (uc *procurementUseCase) SubmitPurchaseInvoice(ctx context.Context, id uuid.UUID) (*PurchaseInvoiceResponseDTO, error) {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	norm := strings.ToLower(strings.TrimSpace(inv.Status))
	if norm != "draft" && norm != "revised" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Faktur pembelian berstatus %s tidak dapat dikirim untuk approval", inv.Status))
	}

	requiresApproval := false
	if uc.approvalUC != nil {
		amt := inv.BaseTotal
		if amt <= 0 {
			amt = inv.TotalAmount
		}
		res, err := uc.approvalUC.SubmitDocument(ctx, approvalApp.SubmitDocumentDTO{
			DocumentType:   purchaseInvoiceDocumentType,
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
		if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update purchase invoice status")
		}
		return ToPurchaseInvoiceResponse(inv, uc.poNumberFor(ctx, inv.PurchaseOrderID)), nil
	}

	if err := uc.FinalizePurchaseInvoiceApproved(ctx, inv.ID); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetPurchaseInvoiceByID(ctx, inv.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	return ToPurchaseInvoiceResponse(updated, uc.poNumberFor(ctx, updated.PurchaseOrderID)), nil
}

func (uc *procurementUseCase) ApprovePurchaseInvoice(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseInvoiceResponseDTO, error) {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	if err := sod.ForbidSelfApproval(ctx, inv.CreatedByEmail); err != nil {
		return nil, err
	}
	if strings.ToLower(strings.TrimSpace(inv.Status)) != "pending_approval" {
		return nil, apperrors.NewConflict("Faktur pembelian ini tidak sedang menunggu approval")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, purchaseInvoiceDocumentType, inv.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.ApproveStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			updated, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
			}
			return ToPurchaseInvoiceResponse(updated, uc.poNumberFor(ctx, updated.PurchaseOrderID)), nil
		}
	}

	if err := uc.FinalizePurchaseInvoiceApproved(ctx, id); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	return ToPurchaseInvoiceResponse(updated, uc.poNumberFor(ctx, updated.PurchaseOrderID)), nil
}

func (uc *procurementUseCase) RejectPurchaseInvoice(ctx context.Context, id uuid.UUID, dto ApprovalActionDTO) (*PurchaseInvoiceResponseDTO, error) {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	if strings.ToLower(strings.TrimSpace(inv.Status)) != "pending_approval" {
		return nil, apperrors.NewConflict("Faktur pembelian ini tidak sedang menunggu approval")
	}

	if uc.approvalUC != nil {
		activeReq, err := uc.approvalUC.GetActiveRequestForDocument(ctx, purchaseInvoiceDocumentType, inv.ID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check approval status")
		}
		if activeReq != nil && activeReq.Status == "pending" {
			if _, err := uc.approvalUC.RejectStep(ctx, activeReq.ID, approvalApp.ActOnStepDTO{
				ActorName: dto.ActorName, ActorRole: dto.ActorRole, Comments: dto.Comments,
			}); err != nil {
				return nil, err
			}
			updated, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
			}
			return ToPurchaseInvoiceResponse(updated, uc.poNumberFor(ctx, updated.PurchaseOrderID)), nil
		}
	}

	if err := uc.FinalizePurchaseInvoiceRejected(ctx, id, dto.Comments); err != nil {
		return nil, err
	}
	updated, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	return ToPurchaseInvoiceResponse(updated, uc.poNumberFor(ctx, updated.PurchaseOrderID)), nil
}

func (uc *procurementUseCase) FinalizePurchaseInvoiceApproved(ctx context.Context, id uuid.UUID) error {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return apperrors.NewNotFound("Purchase invoice not found")
	}
	norm := strings.ToLower(strings.TrimSpace(inv.Status))
	if norm == "approved" || norm == "paid" || norm == "partial" || norm == "unpaid" {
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
	if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
		return apperrors.NewInternal(err, "Failed to approve purchase invoice")
	}
	uc.postPurchaseInvoiceAccounting(ctx, inv)
	return nil
}

func (uc *procurementUseCase) FinalizePurchaseInvoiceRejected(ctx context.Context, id uuid.UUID, reason string) error {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return apperrors.NewNotFound("Purchase invoice not found")
	}
	if strings.ToLower(strings.TrimSpace(inv.Status)) != "pending_approval" {
		return nil
	}
	inv.Status = "rejected"
	if strings.TrimSpace(reason) != "" {
		inv.RejectionReason = strings.TrimSpace(reason)
	}
	if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
		return apperrors.NewInternal(err, "Failed to reject purchase invoice")
	}
	return nil
}

func (uc *procurementUseCase) poNumberFor(ctx context.Context, poID *uuid.UUID) string {
	if poID == nil {
		return ""
	}
	po, err := uc.repo.GetPurchaseOrderByID(ctx, *poID)
	if err != nil || po == nil {
		return ""
	}
	return po.OrderNo
}

func (uc *procurementUseCase) GetPurchaseInvoiceByID(ctx context.Context, id uuid.UUID) (*PurchaseInvoiceResponseDTO, error) {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	return ToPurchaseInvoiceResponse(inv, uc.poNumberFor(ctx, inv.PurchaseOrderID)), nil
}

// DeletePurchaseInvoice removes a Purchase Invoice that never took effect (draft or rejected)
// and has no recorded payment.
func (uc *procurementUseCase) DeletePurchaseInvoice(ctx context.Context, id uuid.UUID) error {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal mengambil data Tagihan Pembelian")
	}
	if inv == nil {
		return apperrors.NewNotFound("Tagihan Pembelian tidak ditemukan")
	}
	status := strings.ToLower(strings.TrimSpace(inv.Status))
	if status != "draft" && status != "rejected" {
		return apperrors.NewConflict("Tagihan Pembelian hanya dapat dihapus saat berstatus Draft atau Ditolak")
	}
	if inv.PaidAmount > 0 {
		return apperrors.NewConflict("Tagihan Pembelian sudah memiliki pembayaran")
	}
	if err := uc.repo.DeletePurchaseInvoice(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus Tagihan Pembelian")
	}
	return nil
}

func (uc *procurementUseCase) ListPurchaseInvoices(ctx context.Context, query types.PaginationQuery) ([]PurchaseInvoiceResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListPurchaseInvoices(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list purchase invoices")
	}
	poNumbers := make(map[uuid.UUID]string)
	for _, inv := range items {
		if inv.PurchaseOrderID != nil {
			if _, ok := poNumbers[*inv.PurchaseOrderID]; !ok {
				poNumbers[*inv.PurchaseOrderID] = uc.poNumberFor(ctx, inv.PurchaseOrderID)
			}
		}
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToPurchaseInvoiceResponseList(items, poNumbers), meta, nil
}

func (uc *procurementUseCase) RecordInvoicePayment(ctx context.Context, id uuid.UUID, dto RecordInvoicePaymentDTO) (*PurchaseInvoiceResponseDTO, error) {
	if dto.Amount <= 0 {
		return nil, apperrors.NewBadRequest("Payment amount must be positive")
	}
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	switch strings.ToLower(strings.TrimSpace(inv.Status)) {
	case "draft", "revised", "pending_approval", "rejected", "cancelled":
		return nil, apperrors.NewConflict(fmt.Sprintf("Faktur pembelian berstatus %s belum disetujui sehingga tidak dapat dibayar", inv.Status))
	}
	remaining := math.Round((inv.TotalAmount-inv.PPhAmount-inv.CreditedAmount-inv.PaidAmount)*100) / 100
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
		apIDR := math.Round(dto.Amount*invRate*100) / 100
		newPaid := math.Round((inv.PaidAmount+dto.Amount)*100) / 100
		sourceDoc := fmt.Sprintf("%s%.2f", PurchaseInvoicePaymentPrefix(inv), newPaid)
		desc := strings.TrimSpace(dto.Notes)
		if desc == "" {
			desc = "Pembayaran invoice pembelian " + inv.InvoiceNumber
		}
		supID := inv.SupplierID
		if _, err := uc.cashBank.RecordFromSource(ctx, financeApp.SourceCashBankInput{
			Type:              "payment",
			Date:              payDate,
			CashBankAccountID: *dto.CashBankAccountID,
			SourceDoc:         sourceDoc,
			SourceType:        "purchase_invoice",
			SourceID:          inv.ID,
			SourceNo:          inv.InvoiceNumber,
			PartyType:         "supplier",
			PartyID:           &supID,
			PartyName:         inv.SupplierName,
			CounterAccount:    financeApp.AccountPayable,
			Description:       desc,
			PaymentMethod:     dto.PaymentMethod,
			ReferenceNo:       dto.ReferenceNo,
			AmountFC:          dto.Amount,
			AmountIDR:         dto.AmountIDR,
			ExchangeRate:      dto.ExchangeRate,
			CounterAmountIDR:  apIDR,
			CounterAmountFC:   dto.Amount,
			CounterCurrency:   invCurr,
			CounterRate:       invRate,
		}); err != nil {
			return nil, err
		}
		inv.PaidAmount = newPaid
		inv.Status = purchaseInvoiceStatus(inv.TotalAmount-inv.PPhAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
		if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update purchase invoice paid amount")
		}
		uc.syncPayable(ctx, inv)
		return ToPurchaseInvoiceResponse(inv, uc.poNumberFor(ctx, inv.PurchaseOrderID)), nil
	}

	if pg, ok := uc.ledger.(financeApp.PeriodGuard); ok {
		if err := pg.EnsureOpen(ctx, payDate); err != nil {
			return nil, err
		}
	}
	inv.PaidAmount += dto.Amount
	inv.Status = purchaseInvoiceStatus(inv.TotalAmount-inv.PPhAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
	if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to record payment")
	}

	e := PurchaseInvoicePaymentLedgerEntry(inv, dto.Amount)
	uc.postLedger(ctx, e.SourceDoc, e.Memo, e.Lines)
	uc.syncPayable(ctx, inv)
	return ToPurchaseInvoiceResponse(inv, uc.poNumberFor(ctx, inv.PurchaseOrderID)), nil
}

func (uc *procurementUseCase) ListInvoicePayments(ctx context.Context, id uuid.UUID) ([]PurchaseInvoicePaymentItemDTO, error) {
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	if uc.cashBank == nil {
		return []PurchaseInvoicePaymentItemDTO{}, nil
	}
	vouchers, err := uc.cashBank.ListBySource(ctx, "purchase_invoice", id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat pembayaran")
	}
	out := make([]PurchaseInvoicePaymentItemDTO, 0, len(vouchers))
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
		out = append(out, PurchaseInvoicePaymentItemDTO{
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

func (uc *procurementUseCase) CancelInvoicePayment(ctx context.Context, id, voucherID uuid.UUID, reason string) (*PurchaseInvoiceResponseDTO, error) {
	if uc.cashBank == nil {
		return nil, apperrors.NewInternal(nil, "CashBankService tidak tersedia")
	}
	inv, err := uc.repo.GetPurchaseInvoiceByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase invoice")
	}
	if inv == nil {
		return nil, apperrors.NewNotFound("Purchase invoice not found")
	}
	v, err := uc.cashBank.CancelFromSource(ctx, "purchase_invoice", id, voucherID, reason)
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
	inv.Status = purchaseInvoiceStatus(inv.TotalAmount-inv.PPhAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate)
	if err := uc.repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
		return nil, apperrors.NewInternal(err, "Pembayaran dibatalkan tetapi gagal memperbarui saldo invoice")
	}
	uc.syncPayable(ctx, inv)
	return ToPurchaseInvoiceResponse(inv, uc.poNumberFor(ctx, inv.PurchaseOrderID)), nil
}

// syncPayable mirrors the invoice into finance's AP sub-ledger. Like
// postLedger, a failure is logged rather than failing the invoice.
func (uc *procurementUseCase) syncPayable(ctx context.Context, inv *domain.PurchaseInvoice) {
	if uc.ledger == nil {
		return
	}
	if err := uc.ledger.UpsertPayable(ctx, PurchaseInvoiceSubledgerDoc(inv)); err != nil {
		slog.Warn("procurement: failed to sync payable", "invoice", inv.ID, "error", err)
	}
}

// postLedger records an automatic journal entry. A ledger failure must not
// roll back the business document, so it is logged for later reconciliation.
func (uc *procurementUseCase) postLedger(ctx context.Context, sourceDoc, memo string, lines []financeApp.LedgerLine) {
	if uc.ledger == nil {
		return
	}
	if err := uc.ledger.PostEntry(ctx, sourceDoc, memo, lines); err != nil {
		slog.Warn("procurement: failed to post ledger entry", "sourceDoc", sourceDoc, "error", err)
	}
}

// purchaseInvoiceStatus derives unpaid/partial/paid/overdue from amounts and due date,
// mirroring the finance module's Payable status derivation (internal/modules/finance/application/usecase.go).
// Kept as a local copy so status derivation does not need a finance call.
func purchaseInvoiceStatus(total, paid float64, dueDate string) string {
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
	return "unpaid"
}

func formatMoneyNum(v float64) string {
	r := round2(v)
	if r == math.Trunc(r) {
		return fmt.Sprintf("%.0f", r)
	}
	return fmt.Sprintf("%.2f", r)
}

// Purchase down payments

func (uc *procurementUseCase) CreateDownPayment(ctx context.Context, dto CreateDownPaymentDTO) (*PurchaseDownPaymentResponseDTO, error) {
	if dto.PurchaseOrderID == uuid.Nil || dto.SupplierID == uuid.Nil || dto.Amount <= 0 {
		return nil, apperrors.NewBadRequest("purchaseOrderId, supplierId and a positive amount are required")
	}
	po, err := uc.repo.GetPurchaseOrderByID(ctx, dto.PurchaseOrderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase order")
	}
	if po == nil {
		return nil, apperrors.NewNotFound("Purchase order not found")
	}
	poStatus := strings.ToLower(strings.TrimSpace(po.Status))
	if poStatus != "approved" && poStatus != "partially_received" && poStatus != "completed" {
		return nil, apperrors.NewBadRequest("Uang muka hanya dapat dicatat untuk PO yang sudah disetujui")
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
		curr = po.Currency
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

	existingDPs, err := uc.repo.ListDownPaymentsByOrder(ctx, po.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing down payments")
	}
	poCurr := strings.ToUpper(strings.TrimSpace(po.Currency))
	if poCurr == "" {
		poCurr = "IDR"
	}
	sameCurrency := strings.EqualFold(curr, poCurr)
	for _, d := range existingDPs {
		if strings.ToLower(strings.TrimSpace(d.Status)) == "voided" {
			continue
		}
		dCurr := strings.ToUpper(strings.TrimSpace(d.Currency))
		if dCurr == "" {
			dCurr = poCurr
		}
		if !strings.EqualFold(dCurr, poCurr) {
			sameCurrency = false
			break
		}
	}
	if sameCurrency {
		var existingTotal float64
		for _, d := range existingDPs {
			if strings.ToLower(strings.TrimSpace(d.Status)) == "voided" {
				continue
			}
			existingTotal += d.Amount
		}
		remaining := math.Max(round2(po.TotalAmount-existingTotal), 0)
		if round2(existingTotal+dto.Amount) > round2(po.TotalAmount)+0.005 {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Jumlah uang muka (%s) melebihi sisa nilai PO yang dapat dibayarkan (maksimal %s dari total PO %s).", formatMoneyNum(dto.Amount), formatMoneyNum(remaining), formatMoneyNum(po.TotalAmount)))
		}
	} else {
		var existingBaseTotal float64
		for _, d := range existingDPs {
			if strings.ToLower(strings.TrimSpace(d.Status)) == "voided" {
				continue
			}
			dBase := d.BaseAmount
			if dBase <= 0 {
				dBase = d.Amount
			}
			existingBaseTotal += dBase
		}
		poLimit := po.BaseAmount
		if poLimit <= 0 {
			poLimit = po.TotalAmount
		}
		remaining := math.Max(round2(poLimit-existingBaseTotal), 0)
		if round2(existingBaseTotal+baseAmt) > round2(poLimit)+0.005 {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Jumlah uang muka (%s IDR) melebihi sisa nilai PO yang dapat dibayarkan (maksimal %s IDR dari total PO %s IDR).", formatMoneyNum(baseAmt), formatMoneyNum(remaining), formatMoneyNum(poLimit)))
		}
	}

	dpNo, err := docseq.Next(ctx, uc.repo, "PDP", paymentDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate down payment number")
	}
	dp := &domain.PurchaseDownPayment{
		DPNumber:          dpNo,
		PurchaseOrderID:   dto.PurchaseOrderID,
		SupplierID:        dto.SupplierID,
		SupplierName:      dto.SupplierName,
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
		supID := dto.SupplierID
		if _, err := uc.cashBank.RecordFromSource(ctx, financeApp.SourceCashBankInput{
			Type:              "payment",
			Date:              paymentDate,
			CashBankAccountID: *dto.CashBankAccountID,
			SourceDoc:         PurchaseDownPaymentSourcePrefix + dpID.String(),
			SourceType:        "purchase_dp",
			SourceID:          dpID,
			SourceNo:          dpNo,
			PartyType:         "supplier",
			PartyID:           &supID,
			PartyName:         dto.SupplierName,
			CounterAccount:    financeApp.AccountSupplierAdvance,
			Description:       "Uang muka pembelian " + dpNo + " (" + po.OrderNo + ")",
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
		if err := uc.repo.CreateDownPayment(ctx, dp); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to record down payment")
		}
		return ToDownPaymentResponse(dp, po.OrderNo), nil
	}

	if err := uc.repo.CreateDownPayment(ctx, dp); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to record down payment")
	}

	e := DownPaymentLedgerEntry(dp)
	uc.postLedger(ctx, e.SourceDoc, e.Memo, e.Lines)
	return ToDownPaymentResponse(dp, po.OrderNo), nil
}

func (uc *procurementUseCase) ListDownPayments(ctx context.Context, query types.PaginationQuery) ([]PurchaseDownPaymentResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListDownPayments(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list down payments")
	}
	poNumbers := make(map[uuid.UUID]string)
	for _, dp := range items {
		if _, ok := poNumbers[dp.PurchaseOrderID]; !ok {
			poNumbers[dp.PurchaseOrderID] = uc.poNumberFor(ctx, &dp.PurchaseOrderID)
		}
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToDownPaymentResponseList(items, poNumbers), meta, nil
}

// Purchase returns

func (uc *procurementUseCase) GetPurchaseReturnByID(ctx context.Context, id uuid.UUID) (*PurchaseReturnResponseDTO, error) {
	ret, err := uc.repo.GetPurchaseReturnByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get purchase return")
	}
	if ret == nil {
		return nil, apperrors.NewNotFound("Purchase return not found")
	}
	return ToPurchaseReturnResponse(ret), nil
}

func (uc *procurementUseCase) ListPurchaseReturns(ctx context.Context, query types.PaginationQuery) ([]PurchaseReturnResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListPurchaseReturns(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list purchase returns")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToPurchaseReturnResponseList(items), meta, nil
}

// Invoice receipts

func (uc *procurementUseCase) CreateInvoiceReceipt(ctx context.Context, dto CreateInvoiceReceiptDTO) (*InvoiceReceiptResponseDTO, error) {
	if dto.SupplierID == uuid.Nil {
		return nil, apperrors.NewBadRequest("supplierId is required")
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}

	date := dto.Date
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	lines := make([]domain.InvoiceReceiptLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.InvoiceNo == "" {
			return nil, apperrors.NewBadRequest("Each line requires an invoiceNo")
		}
		lines[i] = domain.InvoiceReceiptLine{
			PurchaseInvoiceID: l.PurchaseInvoiceID,
			InvoiceNo:         l.InvoiceNo,
			Amount:            l.Amount,
			Remarks:           l.Remarks,
		}
	}

	irNo, err := docseq.Next(ctx, uc.repo, "TTN", date)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate invoice receipt number")
	}
	ir := &domain.InvoiceReceipt{
		ReceiptNo:    irNo,
		Date:         date,
		SupplierID:   dto.SupplierID,
		SupplierName: dto.SupplierName,
		Notes:        dto.Notes,
		Status:       "completed",
		Lines:        lines,
	}

	if err := uc.repo.CreateInvoiceReceipt(ctx, ir); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create invoice receipt")
	}
	return ToInvoiceReceiptResponse(ir), nil
}

func (uc *procurementUseCase) GetInvoiceReceiptByID(ctx context.Context, id uuid.UUID) (*InvoiceReceiptResponseDTO, error) {
	ir, err := uc.repo.GetInvoiceReceiptByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get invoice receipt")
	}
	if ir == nil {
		return nil, apperrors.NewNotFound("Invoice receipt not found")
	}
	return ToInvoiceReceiptResponse(ir), nil
}

func (uc *procurementUseCase) ListInvoiceReceipts(ctx context.Context, query types.PaginationQuery) ([]InvoiceReceiptResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListInvoiceReceipts(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list invoice receipts")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToInvoiceReceiptResponseList(items), meta, nil
}

// SeedInitialData populates a couple of sample procurement records on first boot
func (uc *procurementUseCase) SeedInitialData(ctx context.Context) error {
	count, err := uc.repo.CountPurchaseRequests(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	pr := &domain.PurchaseRequest{
		RequestNo:    "PR-SEED-0001",
		RequestedBy:  "System Seed",
		Department:   "Operations",
		NeededByDate: time.Now().AddDate(0, 0, 14).Format("2006-01-02"),
		Status:       "draft",
	}
	_ = uc.repo.CreatePurchaseRequest(ctx, pr)
	return nil
}

func (uc *procurementUseCase) ListSupplierUnitSizes(ctx context.Context, supplierID uuid.UUID) ([]domain.SupplierUnitSize, error) {
	return uc.repo.ListSupplierUnitSizes(ctx, supplierID)
}

func (uc *procurementUseCase) SaveSupplierUnitSize(ctx context.Context, dto SupplierUnitSizeDTO) (*domain.SupplierUnitSize, error) {
	if dto.SupplierID == uuid.Nil || dto.ProductID == uuid.Nil {
		return nil, apperrors.NewBadRequest("supplierId and productId are required")
	}
	unit, factor, err := normalizeLineUnit(dto.Unit, dto.UnitFactor)
	if err != nil {
		return nil, err
	}
	if unit == "" || factor <= 0 {
		return nil, apperrors.NewBadRequest("Unit name and a positive unit factor are required")
	}
	if err := uc.ensureSupplierActive(ctx, dto.SupplierID); err != nil {
		return nil, err
	}
	item := &domain.SupplierUnitSize{SupplierID: dto.SupplierID, ProductID: dto.ProductID, Unit: unit, UnitFactor: factor}
	if err := uc.repo.UpsertSupplierUnitSize(ctx, item); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save supplier unit size")
	}
	return item, nil
}

func (uc *procurementUseCase) DeleteSupplierUnitSize(ctx context.Context, supplierID, productID uuid.UUID) error {
	if err := uc.repo.DeleteSupplierUnitSize(ctx, supplierID, productID); err != nil {
		return apperrors.NewInternal(err, "Failed to delete supplier unit size")
	}
	return nil
}
