package application

import (
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/google/uuid"
)

// Purchase requests

type PurchaseRequestLineDTO struct {
	ProductID  uuid.UUID  `json:"productId"`
	Quantity   float64    `json:"quantity"`
	Notes      string     `json:"notes"`
	Unit       string     `json:"unit,omitempty"`
	UnitFactor float64    `json:"unitFactor,omitempty"`
	SupplierID *uuid.UUID `json:"supplierId,omitempty"`
	// UnitPrice per ordered unit; editable estimate.
	UnitPrice float64 `json:"unitPrice,omitempty"`
}

type CreatePurchaseRequestDTO struct {
	Department   string                   `json:"department"`
	RequestDate  string                   `json:"requestDate,omitempty"`
	SupplierID   *uuid.UUID               `json:"supplierId,omitempty"`
	NeededByDate string                   `json:"neededByDate"`
	Category     string                   `json:"category"` // inventory | non_inventory | fixed_asset
	SalesOrderID *uuid.UUID               `json:"salesOrderId,omitempty"`
	SalesOrderNo string                   `json:"salesOrderNo,omitempty"`
	Lines        []PurchaseRequestLineDTO `json:"lines"`
	// RequestedBy is set by the handler from the authenticated caller, never
	// read from client-supplied JSON - there is no `json:"requestedBy"` tag
	// on purpose, so BodyParser can never populate it from the request body.
	RequestedBy string `json:"-"`
}

type UpdatePurchaseRequestDTO struct {
	Department  string `json:"department"`
	RequestDate string `json:"requestDate,omitempty"`
	// SupplierID: nil keeps the current vendor, uuid.Nil clears it.
	SupplierID   *uuid.UUID               `json:"supplierId,omitempty"`
	NeededByDate string                   `json:"neededByDate"`
	Category     string                   `json:"category"`
	SalesOrderID *uuid.UUID               `json:"salesOrderId,omitempty"`
	SalesOrderNo string                   `json:"salesOrderNo,omitempty"`
	Lines        []PurchaseRequestLineDTO `json:"lines"`
}

type PurchaseRequestLineResponseDTO struct {
	ID           uuid.UUID  `json:"id"`
	ProductID    uuid.UUID  `json:"productId"`
	Quantity     float64    `json:"quantity"`
	Notes        string     `json:"notes"`
	Unit         string     `json:"unit,omitempty"`
	UnitFactor   float64    `json:"unitFactor"`
	SupplierID   *uuid.UUID `json:"supplierId,omitempty"`
	SupplierName string     `json:"supplierName,omitempty"`
	UnitPrice    float64    `json:"unitPrice"`
}

type PurchaseRequestResponseDTO struct {
	ID                   uuid.UUID                        `json:"id"`
	RequestNo            string                           `json:"requestNo"`
	RequestedBy          string                           `json:"requestedBy"`
	Department           string                           `json:"department"`
	RequestDate          string                           `json:"requestDate"`
	SupplierID           *uuid.UUID                       `json:"supplierId,omitempty"`
	SupplierName         string                           `json:"supplierName,omitempty"`
	NeededByDate         string                           `json:"neededByDate"`
	Status               string                           `json:"status"`
	Category             string                           `json:"category"`
	SalesOrderID         *uuid.UUID                       `json:"salesOrderId,omitempty"`
	SalesOrderNo         string                           `json:"salesOrderNo,omitempty"`
	SupervisorApprovedBy string                           `json:"supervisorApprovedBy,omitempty"`
	SupervisorApprovedAt *time.Time                       `json:"supervisorApprovedAt,omitempty"`
	OwnerApprovedBy      string                           `json:"ownerApprovedBy,omitempty"`
	OwnerApprovedAt      *time.Time                       `json:"ownerApprovedAt,omitempty"`
	RejectionReason      string                           `json:"rejectionReason,omitempty"`
	Lines                []PurchaseRequestLineResponseDTO `json:"lines,omitempty"`
	CreatedAt            time.Time                        `json:"createdAt"`
}

func ToPurchaseRequestResponse(pr *domain.PurchaseRequest) *PurchaseRequestResponseDTO {
	if pr == nil {
		return nil
	}
	lines := make([]PurchaseRequestLineResponseDTO, len(pr.Lines))
	for i, l := range pr.Lines {
		lines[i] = PurchaseRequestLineResponseDTO{ID: l.ID, ProductID: l.ProductID, Quantity: l.Quantity, Notes: l.Notes, Unit: l.Unit, UnitFactor: lineFactor(l.UnitFactor), SupplierID: l.SupplierID, SupplierName: l.SupplierName, UnitPrice: l.UnitPrice}
	}
	return &PurchaseRequestResponseDTO{
		ID: pr.ID, RequestNo: pr.RequestNo, RequestedBy: pr.RequestedBy, Department: pr.Department,
		SupplierID: pr.SupplierID, SupplierName: pr.SupplierName, RequestDate: requestDateOf(pr), NeededByDate: pr.NeededByDate, Status: pr.Status, Category: pr.Category,
		SalesOrderID: pr.SalesOrderID, SalesOrderNo: pr.SalesOrderNo,
		SupervisorApprovedBy: pr.SupervisorApprovedBy, SupervisorApprovedAt: pr.SupervisorApprovedAt,
		OwnerApprovedBy: pr.OwnerApprovedBy, OwnerApprovedAt: pr.OwnerApprovedAt,
		RejectionReason: pr.RejectionReason, Lines: lines, CreatedAt: pr.CreatedAt,
	}
}

func ToPurchaseRequestResponseList(items []domain.PurchaseRequest) []PurchaseRequestResponseDTO {
	result := make([]PurchaseRequestResponseDTO, len(items))
	for i, pr := range items {
		result[i] = *ToPurchaseRequestResponse(&pr)
	}
	return result
}

// Purchase orders

type PurchaseOrderLineDTO struct {
	ProductID  uuid.UUID `json:"productId"`
	Quantity   float64   `json:"quantity"`
	UnitPrice  float64   `json:"unitPrice"`
	Unit       string    `json:"unit,omitempty"`
	UnitFactor float64   `json:"unitFactor,omitempty"`
}

type CreatePurchaseOrderDTO struct {
	PaymentSchedule []domain.PaymentTermStep `json:"paymentSchedule,omitempty"`
	SupplierID         uuid.UUID  `json:"supplierId"`
	SupplierName       string     `json:"supplierName"`
	PaymentTermID      *uuid.UUID `json:"paymentTermId,omitempty"`
	PaymentTerm        string     `json:"paymentTerm,omitempty"`
	TaxRateID          *uuid.UUID `json:"taxRateId,omitempty"`
	VATRate            float64    `json:"vatRate,omitempty"`
	VATAmount          float64    `json:"vatAmount,omitempty"`
	PurchaseRequestID     *uuid.UUID `json:"purchaseRequestId,omitempty"`
	SalesOrderID          *uuid.UUID `json:"salesOrderId,omitempty"`
	SalesOrderNo          string     `json:"salesOrderNo,omitempty"`
	SupplierSONumber      string     `json:"supplierSoNumber,omitempty"`
	SupplierInvoiceNumber string     `json:"supplierInvoiceNumber,omitempty"`
	SupplierRefNo         string     `json:"supplierRefNo,omitempty"`
	OrderDate             string     `json:"orderDate"`
	ExpectedDate       string     `json:"expectedDate"`
	RequestedBy        string     `json:"requestedBy"`
	FreightScheme      string     `json:"freightScheme"` // franco | loco
	FreightCost        float64    `json:"freightCost"`
	AdditionalCost     float64    `json:"additionalCost"`
	QualityNotes       string     `json:"qualityNotes"`
	RequiredCertScheme string     `json:"requiredCertScheme,omitempty"`
	// Currency is the code TotalAmount is denominated in. Empty/IDR (the
	// base currency) skips conversion entirely - see application/usecase.go
	// CreatePurchaseOrder.
	Currency string                 `json:"currency"`
	Lines    []PurchaseOrderLineDTO `json:"lines"`
}

type UpdatePurchaseOrderDTO struct {
	PaymentSchedule *[]domain.PaymentTermStep `json:"paymentSchedule,omitempty"`
	SupplierID        uuid.UUID              `json:"supplierId"`
	SupplierName      string                 `json:"supplierName"`
	PaymentTermID     *uuid.UUID             `json:"paymentTermId,omitempty"`
	PaymentTerm       string                 `json:"paymentTerm,omitempty"`
	TaxRateID         *uuid.UUID             `json:"taxRateId,omitempty"`
	VATRate           *float64               `json:"vatRate,omitempty"`
	VATAmount         *float64               `json:"vatAmount,omitempty"`
	PurchaseRequestID     *uuid.UUID `json:"purchaseRequestId,omitempty"`
	SalesOrderID          *uuid.UUID `json:"salesOrderId,omitempty"`
	SalesOrderNo          string     `json:"salesOrderNo,omitempty"`
	SupplierSONumber      string     `json:"supplierSoNumber,omitempty"`
	SupplierInvoiceNumber string     `json:"supplierInvoiceNumber,omitempty"`
	SupplierRefNo         *string    `json:"supplierRefNo,omitempty"`
	ExpectedDate          string     `json:"expectedDate"`
	FreightScheme     string                 `json:"freightScheme"`
	FreightCost       float64                `json:"freightCost"`
	AdditionalCost    float64                `json:"additionalCost"`
	QualityNotes      string                 `json:"qualityNotes"`
	Currency          string                 `json:"currency"`
	Lines             []PurchaseOrderLineDTO `json:"lines"`
}

// ApprovalActionDTO carries the acting user's identity when approving or
// rejecting a document that may be routed through modules/approval.
type ApprovalActionDTO struct {
	ActorName string `json:"actorName"`
	ActorRole string `json:"actorRole"`
	Comments  string `json:"comments"`
}

type PurchaseOrderLineResponseDTO struct {
	ID               uuid.UUID `json:"id"`
	ProductID        uuid.UUID `json:"productId"`
	Quantity         float64   `json:"quantity"`
	UnitPrice        float64   `json:"unitPrice"`
	Subtotal         float64   `json:"subtotal"`
	QuantityReceived float64   `json:"quantityReceived"`
	Unit             string    `json:"unit,omitempty"`
	UnitFactor       float64   `json:"unitFactor"`
}

type PurchaseOrderResponseDTO struct {
	PaymentSchedule []domain.PaymentTermStep `json:"paymentSchedule,omitempty"`
	ID                uuid.UUID                      `json:"id"`
	OrderNo           string                         `json:"orderNo"`
	SupplierID        uuid.UUID                      `json:"supplierId"`
	SupplierName      string                         `json:"supplierName"`
	PurchaseRequestID     *uuid.UUID `json:"purchaseRequestId,omitempty"`
	SalesOrderID          *uuid.UUID `json:"salesOrderId,omitempty"`
	SalesOrderNo          string     `json:"salesOrderNo,omitempty"`
	SupplierSONumber      string     `json:"supplierSoNumber,omitempty"`
	SupplierInvoiceNumber string     `json:"supplierInvoiceNumber,omitempty"`
	SupplierRefNo         string     `json:"supplierRefNo"`
	OrderDate             string     `json:"orderDate"`
	ExpectedDate      string                         `json:"expectedDate"`
	PaymentTermID     *uuid.UUID                     `json:"paymentTermId,omitempty"`
	PaymentTerm       string                         `json:"paymentTerm,omitempty"`
	TaxRateID         *uuid.UUID                     `json:"taxRateId,omitempty"`
	VATRate           float64                        `json:"vatRate"`
	VATAmount         float64                        `json:"vatAmount"`
	Status            string                         `json:"status"`
	TotalAmount       float64                        `json:"totalAmount"`
	FreightScheme     string                         `json:"freightScheme"`
	FreightCost       float64                        `json:"freightCost"`
	AdditionalCost    float64                        `json:"additionalCost"`
	QualityNotes      string                         `json:"qualityNotes,omitempty"`
	CreatedByEmail    string                         `json:"createdByEmail,omitempty"`
	ApprovedByID      *uuid.UUID                     `json:"approvedById,omitempty"`
	ApprovedByName    string                         `json:"approvedByName,omitempty"`
	ApprovedAt        *time.Time                     `json:"approvedAt,omitempty"`
	Currency          string                         `json:"currency"`
	BaseAmount        float64                        `json:"baseAmount"`
	Lines             []PurchaseOrderLineResponseDTO `json:"lines,omitempty"`
	CreatedAt         time.Time                      `json:"createdAt"`
}

func ToPurchaseOrderResponse(po *domain.PurchaseOrder) *PurchaseOrderResponseDTO {
	if po == nil {
		return nil
	}
	lines := make([]PurchaseOrderLineResponseDTO, len(po.Lines))
	for i, l := range po.Lines {
		lines[i] = PurchaseOrderLineResponseDTO{
			ID: l.ID, ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			Subtotal: l.Subtotal, QuantityReceived: l.QuantityReceived,
			Unit: l.Unit, UnitFactor: lineFactor(l.UnitFactor),
		}
	}
	return &PurchaseOrderResponseDTO{
		ID: po.ID, OrderNo: po.OrderNo, SupplierID: po.SupplierID, SupplierName: po.SupplierName, PurchaseRequestID: po.PurchaseRequestID,
		SalesOrderID: po.SalesOrderID, SalesOrderNo: po.SalesOrderNo,
		SupplierSONumber: po.SupplierSONumber, SupplierInvoiceNumber: po.SupplierInvoiceNumber, SupplierRefNo: po.SupplierRefNo,
		OrderDate: po.OrderDate, ExpectedDate: po.ExpectedDate, Status: po.Status, TotalAmount: po.TotalAmount,
		PaymentTermID: po.PaymentTermID, PaymentTerm: po.PaymentTerm, TaxRateID: po.TaxRateID, VATRate: po.VATRate, VATAmount: po.VATAmount,
		Currency: po.Currency, BaseAmount: po.BaseAmount, CreatedByEmail: po.CreatedByEmail,
		ApprovedByID: po.ApprovedByID, ApprovedByName: po.ApprovedByName, ApprovedAt: po.ApprovedAt,
		FreightScheme: po.FreightScheme, FreightCost: po.FreightCost, AdditionalCost: po.AdditionalCost, QualityNotes: po.QualityNotes,
		Lines: lines, CreatedAt: po.CreatedAt, PaymentSchedule: po.PaymentSchedule,
	}
}

func ToPurchaseOrderResponseList(items []domain.PurchaseOrder) []PurchaseOrderResponseDTO {
	result := make([]PurchaseOrderResponseDTO, len(items))
	for i, po := range items {
		result[i] = *ToPurchaseOrderResponse(&po)
	}
	return result
}

// MaskPurchaseOrderPrices zeroes unit and total pricing fields on a PO response
// when the actor does not hold permission to view prices.
func MaskPurchaseOrderPrices(po *PurchaseOrderResponseDTO) {
	if po == nil {
		return
	}
	po.TotalAmount = 0
	po.BaseAmount = 0
	po.VATAmount = 0
	po.FreightCost = 0
	po.AdditionalCost = 0
	for i := range po.Lines {
		po.Lines[i].UnitPrice = 0
		po.Lines[i].Subtotal = 0
	}
}

// Goods receipts

type GoodsReceiptLineDTO struct {
	ProductID        uuid.UUID `json:"productId"`
	QuantityReceived float64   `json:"quantityReceived"`
	WeightGross      *float64  `json:"weightGross,omitempty"`
	WeightTare       *float64  `json:"weightTare,omitempty"`
	WeightNet        *float64  `json:"weightNet,omitempty"`
	WeightDiffPO     *float64  `json:"weightDiffPo,omitempty"`
	BagWeights       string    `json:"bagWeights,omitempty"`
	// ToleranceReason is required when the quantity exceeds the remaining
	// ordered quantity plus the receipt tolerance.
	ToleranceReason string `json:"toleranceReason,omitempty"`
	// LotNumber is optional: generated (LOT-YYMMDD-<receipt>-<line>) when empty.
	LotNumber string `json:"lotNumber,omitempty"`
	// Manual adjustment on top of the per-sak total (kg, signed) + mandatory reason.
	WeightAdjustment float64 `json:"weightAdjustment,omitempty"`
	AdjustmentReason string  `json:"adjustmentReason,omitempty"`
	PackageSize      float64 `json:"packageSize,omitempty"`
	Notes            string  `json:"notes,omitempty"`
}

type GenerateBagEntriesDTO struct {
	LineID      uuid.UUID `json:"lineId"`
	PackageSize float64   `json:"packageSize"`
	TotalCount  int       `json:"totalCount"`
}

type UpdateBagEntryDTO struct {
	RowNumber    int      `json:"rowNumber"`
	WeightActual *float64 `json:"weightActual"`
	Notes        *string  `json:"notes,omitempty"`
}

type SaveBagEntriesDTO struct {
	LineID  uuid.UUID           `json:"lineId"`
	Entries []UpdateBagEntryDTO `json:"entries"`
}

type BagEntryResponseDTO struct {
	ID           uuid.UUID `json:"id"`
	RowNumber    int       `json:"rowNumber"`
	WeightActual *float64  `json:"weightActual,omitempty"`
	Notes        string    `json:"notes,omitempty"`
}

type CreateGoodsReceiptDTO struct {
	PurchaseOrderID  uuid.UUID             `json:"purchaseOrderId"`
	ReceivedDate     string                `json:"receivedDate"`
	WarehouseID      *uuid.UUID            `json:"warehouseId,omitempty"`
	DeliveryNoteNo   string                `json:"deliveryNoteNo,omitempty"`
	SuratJalanQty    float64               `json:"suratJalanQty,omitempty"`
	SuratJalanMatch  string                `json:"suratJalanMatch,omitempty"`
	SugarCondition   string                `json:"sugarCondition,omitempty"`
	PackageCondition string                `json:"packageCondition,omitempty"`
	PlasticTare      *float64              `json:"plasticTare,omitempty"`
	ReceiptType      string                `json:"receiptType,omitempty"`
	DefaultBagWeight float64               `json:"defaultBagWeight,omitempty"`
	PalletCapacity   int                   `json:"palletCapacity,omitempty"`
	RevisionCode     string                `json:"revisionCode,omitempty"`
	Notes            string                `json:"notes,omitempty"`
	Lines            []GoodsReceiptLineDTO `json:"lines"`
	// ReceivedBy is set by the handler from the authenticated caller, never
	// read from client-supplied JSON - there is no `json:"receivedBy"` tag
	// on purpose, so BodyParser can never populate it from the request body.
	ReceivedBy string `json:"-"`
}

type UpdateGoodsReceiptDTO struct {
	ReceivedDate     *string            `json:"receivedDate,omitempty"`
	DeliveryNoteNo   *string            `json:"deliveryNoteNo,omitempty"`
	SuratJalanQty    *float64           `json:"suratJalanQty,omitempty"`
	SuratJalanMatch  *string            `json:"suratJalanMatch,omitempty"`
	SugarCondition   *string            `json:"sugarCondition,omitempty"`
	PackageCondition *string            `json:"packageCondition,omitempty"`
	PlasticTare      *float64           `json:"plasticTare,omitempty"`
	DefaultBagWeight *float64           `json:"defaultBagWeight,omitempty"`
	PalletCapacity   *int               `json:"palletCapacity,omitempty"`
	Notes            *string            `json:"notes,omitempty"`
	LineNotes        map[string]string  `json:"lineNotes,omitempty"`
}

type GoodsReceiptLineResponseDTO struct {
	ID                       uuid.UUID             `json:"id"`
	ProductID                uuid.UUID             `json:"productId"`
	ProductCode              string                `json:"productCode,omitempty"`
	ProductName              string                `json:"productName,omitempty"`
	QuantityReceived         float64               `json:"quantityReceived"`
	QuantityOrderedReference float64               `json:"quantityOrderedReference"`
	WeightGross              *float64              `json:"weightGross,omitempty"`
	WeightTare               *float64              `json:"weightTare,omitempty"`
	WeightNet                *float64              `json:"weightNet,omitempty"`
	WeightDiffPO             *float64              `json:"weightDiffPo,omitempty"`
	BagWeights               string                `json:"bagWeights,omitempty"`
	LotNumber                string                `json:"lotNumber,omitempty"`
	WeightAdjustment         float64               `json:"weightAdjustment,omitempty"`
	AdjustmentReason         string                `json:"adjustmentReason,omitempty"`
	PackageSize              float64               `json:"packageSize,omitempty"`
	BagEntries               []BagEntryResponseDTO `json:"bagEntries,omitempty"`
	Unit                     string                `json:"unit,omitempty"`
	UnitFactor               float64               `json:"unitFactor"`
	ToleranceReason          string                `json:"toleranceReason,omitempty"`
	Notes                    string                `json:"notes,omitempty"`
	// QuantityReceivedInUnit / QuantityOrderedInUnit are the same figures in the PO line's unit.
	QuantityReceivedInUnit float64 `json:"quantityReceivedInUnit"`
	QuantityOrderedInUnit  float64 `json:"quantityOrderedInUnit"`
}

type GoodsReceiptResponseDTO struct {
	ID                uuid.UUID                     `json:"id"`
	ReceiptNo         string                        `json:"receiptNo"`
	DocumentCode      string                        `json:"documentCode"`
	RevisionCode      string                        `json:"revisionCode"`
	ReceiptType       string                        `json:"receiptType"`
	PurchaseOrderID   uuid.UUID                     `json:"purchaseOrderId"`
	ReceivedDate      string                        `json:"receivedDate"`
	WarehouseID       *uuid.UUID                    `json:"warehouseId,omitempty"`
	ReceivedBy        string                        `json:"receivedBy"`
	Status            string                        `json:"status"`
	DeliveryNoteNo    string                        `json:"deliveryNoteNo,omitempty"`
	SuratJalanQty     float64                       `json:"suratJalanQty,omitempty"`
	SuratJalanMatch   string                        `json:"suratJalanMatch,omitempty"`
	SugarCondition    string                        `json:"sugarCondition,omitempty"`
	PackageCondition  string                        `json:"packageCondition,omitempty"`
	PlasticTare       float64                       `json:"plasticTare"`
	DefaultBagWeight  float64                       `json:"defaultBagWeight"`
	PalletCapacity    int                           `json:"palletCapacity"`
	AdminSignedBy     string                        `json:"adminSignedBy,omitempty"`
	AdminSignedAt     *time.Time                    `json:"adminSignedAt,omitempty"`
	WarehouseSignedBy string                        `json:"warehouseSignedBy,omitempty"`
	WarehouseSignedAt *time.Time                    `json:"warehouseSignedAt,omitempty"`
	Notes             string                        `json:"notes,omitempty"`
	Lines             []GoodsReceiptLineResponseDTO `json:"lines,omitempty"`
	CreatedAt         time.Time                     `json:"createdAt"`
}

func ToGoodsReceiptResponse(gr *domain.GoodsReceipt) *GoodsReceiptResponseDTO {
	if gr == nil {
		return nil
	}
	lines := make([]GoodsReceiptLineResponseDTO, len(gr.Lines))
	for i, l := range gr.Lines {
		bagEntries := make([]BagEntryResponseDTO, len(l.BagEntries))
		for j, be := range l.BagEntries {
			bagEntries[j] = BagEntryResponseDTO{
				ID:           be.ID,
				RowNumber:    be.RowNumber,
				WeightActual: be.WeightActual,
				Notes:        be.Notes,
			}
		}
		lines[i] = GoodsReceiptLineResponseDTO{
			ID:                       l.ID,
			ProductID:                l.ProductID,
			QuantityReceived:         l.QuantityReceived,
			QuantityOrderedReference: l.QuantityOrderedRef,
			WeightGross:              l.WeightGross,
			WeightTare:               l.WeightTare,
			WeightNet:                l.WeightNet,
			WeightDiffPO:             l.WeightDiffPO,
			BagWeights:               l.BagWeights,
			LotNumber:                l.LotNumber,
			WeightAdjustment:         l.WeightAdjustment,
			AdjustmentReason:         l.AdjustmentReason,
			PackageSize:              l.PackageSize,
			BagEntries:               bagEntries,
			Unit:                     l.Unit,
			UnitFactor:               lineFactor(l.UnitFactor),
			ToleranceReason:          l.ToleranceReason,
			Notes:                    l.Notes,
			QuantityReceivedInUnit:   l.QuantityReceived / lineFactor(l.UnitFactor),
			QuantityOrderedInUnit:    l.QuantityOrderedRef / lineFactor(l.UnitFactor),
		}
	}
	rev := gr.RevisionCode
	if rev == "" {
		rev = "00"
	}
	receiptType := strings.ToLower(strings.TrimSpace(gr.ReceiptType))
	if receiptType == "" {
		if strings.HasPrefix(strings.ToUpper(gr.ReceiptNo), "LBK") {
			receiptType = "lbk"
		} else {
			receiptType = "lbm"
		}
	}
	docCode := gr.DocumentCode
	if docCode == "" || docCode == "GD-007-LBM" {
		if receiptType == "lbk" {
			docCode = "GDG-001-LBK"
		} else {
			docCode = "GDG-001-LBM"
		}
	}
	defaultBagWeight := gr.DefaultBagWeight
	if receiptType == "lbm" && defaultBagWeight <= 0 {
		defaultBagWeight = 10
	}
	return &GoodsReceiptResponseDTO{
		ID: gr.ID, ReceiptNo: gr.ReceiptNo, DocumentCode: docCode, RevisionCode: rev, ReceiptType: receiptType,
		PurchaseOrderID: gr.PurchaseOrderID, ReceivedDate: gr.ReceivedDate,
		WarehouseID: gr.WarehouseID, ReceivedBy: gr.ReceivedBy, Status: gr.Status,
		DeliveryNoteNo: gr.DeliveryNoteNo, SuratJalanQty: gr.SuratJalanQty, SuratJalanMatch: gr.SuratJalanMatch,
		SugarCondition: gr.SugarCondition, PackageCondition: gr.PackageCondition,
		PlasticTare: gr.PlasticTare, DefaultBagWeight: defaultBagWeight, PalletCapacity: gr.PalletCapacity,
		AdminSignedBy: gr.AdminSignedBy, AdminSignedAt: gr.AdminSignedAt,
		WarehouseSignedBy: gr.WarehouseSignedBy, WarehouseSignedAt: gr.WarehouseSignedAt,
		Notes: gr.Notes, Lines: lines, CreatedAt: gr.CreatedAt,
	}
}

func ToGoodsReceiptResponseList(items []domain.GoodsReceipt) []GoodsReceiptResponseDTO {
	result := make([]GoodsReceiptResponseDTO, len(items))
	for i, gr := range items {
		result[i] = *ToGoodsReceiptResponse(&gr)
	}
	return result
}

// Purchase invoices

type CreatePurchaseInvoiceDTO struct {
	SupplierID      uuid.UUID  `json:"supplierId"`
	SupplierName    string     `json:"supplierName"`
	PaymentTermID   *uuid.UUID `json:"paymentTermId,omitempty"`
	PaymentTerm     string     `json:"paymentTerm,omitempty"`
	TaxRateID       *uuid.UUID `json:"taxRateId,omitempty"`
	PurchaseOrderID       *uuid.UUID `json:"purchaseOrderId,omitempty"`
	InvoiceNumber         string     `json:"invoiceNumber"`
	SupplierInvoiceNumber string     `json:"supplierInvoiceNumber,omitempty"`
	SupplierSONumber      string     `json:"supplierSoNumber,omitempty"`
	InvoiceDate           string     `json:"invoiceDate"`
	DueDate         string     `json:"dueDate"`
	// TotalAmount is the amount before adjustments; with none of the fields
	// below it is also the final total (the original behaviour).
	TotalAmount     float64 `json:"totalAmount"`
	DiscountPercent float64 `json:"discountPercent"`
	DiscountAmount  float64 `json:"discountAmount"`
	AdditionalCost  float64 `json:"additionalCost"`
	RoundTo         float64 `json:"roundTo"`
	// ApplyVAT records the supplier's PPN on top of the amount after discount
	// and additional cost. VATRate 0 = statutory rate; VATOtherValueBase
	// defaults to true; VATCreditable defaults to true (PPN Masukan).
	ApplyVAT          bool    `json:"applyVat"`
	VATRate           float64 `json:"vatRate"`
	VATOtherValueBase *bool   `json:"vatOtherValueBase,omitempty"`
	VATCreditable     *bool   `json:"vatCreditable,omitempty"`
	PPhType           string  `json:"pphType,omitempty"`
	PPhRate           float64 `json:"pphRate,omitempty"`
	Currency          string  `json:"currency,omitempty"`
	ExchangeRate      float64 `json:"exchangeRate,omitempty"`
}

type UpdatePurchaseInvoiceDTO = CreatePurchaseInvoiceDTO

type RecordInvoicePaymentDTO struct {
	Amount            float64    `json:"amount"`
	CashBankAccountID *uuid.UUID `json:"cashBankAccountId,omitempty"`
	Date              string     `json:"date,omitempty"`
	ExchangeRate      float64    `json:"exchangeRate,omitempty"`
	AmountIDR         float64    `json:"amountIdr,omitempty"`
	PaymentMethod     string     `json:"paymentMethod,omitempty"`
	ReferenceNo       string     `json:"referenceNo,omitempty"`
	Notes             string     `json:"notes,omitempty"`
}

type CancelInvoicePaymentDTO struct {
	Reason string `json:"reason"`
}

type PurchaseInvoicePaymentItemDTO struct {
	ID                uuid.UUID  `json:"id"`
	Number            string     `json:"number"`
	Date              string     `json:"date"`
	CashBankAccountID *uuid.UUID `json:"cashBankAccountId,omitempty"`
	Currency          string     `json:"currency"`
	ExchangeRate      float64    `json:"exchangeRate"`
	TotalFC           float64    `json:"totalFc"`
	Total             float64    `json:"total"`
	SettledInvoiceAmt float64    `json:"settledInvoiceAmount"`
	PaymentMethod     string     `json:"paymentMethod,omitempty"`
	ReferenceNo       string     `json:"referenceNo,omitempty"`
	Status            string     `json:"status"`
	Voided            bool       `json:"voided"`
	VoidReason        string     `json:"voidReason,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
}

type PurchaseInvoiceResponseDTO struct {
	ID                  uuid.UUID  `json:"id"`
	SupplierID          uuid.UUID  `json:"supplierId"`
	SupplierName        string     `json:"supplierName"`
	PurchaseOrderID     *uuid.UUID `json:"purchaseOrderId,omitempty"`
	PurchaseOrderNumber   string     `json:"purchaseOrderNumber,omitempty"`
	InvoiceNumber         string     `json:"invoiceNumber"`
	SupplierInvoiceNumber string     `json:"supplierInvoiceNumber,omitempty"`
	SupplierSONumber      string     `json:"supplierSoNumber,omitempty"`
	PaymentTermID         *uuid.UUID `json:"paymentTermId,omitempty"`
	PaymentTerm         string     `json:"paymentTerm,omitempty"`
	TaxRateID           *uuid.UUID `json:"taxRateId,omitempty"`
	InvoiceDate         string     `json:"invoiceDate"`
	DueDate             string     `json:"dueDate"`
	Currency            string     `json:"currency"`
	ExchangeRate        float64    `json:"exchangeRate"`
	BaseTotal           float64    `json:"baseTotal"`
	TotalAmount         float64    `json:"totalAmount"`
	Subtotal            float64    `json:"subtotal"`
	DiscountAmount      float64    `json:"discountAmount"`
	AdditionalCost      float64    `json:"additionalCost"`
	RoundingAmount      float64    `json:"roundingAmount"`
	TaxBase             float64    `json:"taxBase"`
	DPPOtherValue       float64    `json:"dppOtherValue"`
	VATRate             float64    `json:"vatRate"`
	VATOtherValueBase   bool       `json:"vatOtherValueBase"`
	VATAmount           float64    `json:"vatAmount"`
	VATCreditable       bool       `json:"vatCreditable"`
	PPhType             string     `json:"pphType,omitempty"`
	PPhRate             float64    `json:"pphRate"`
	PPhBase             float64    `json:"pphBase"`
	PPhAmount           float64    `json:"pphAmount"`
	NetPayable          float64    `json:"netPayable"`
	PaidAmount          float64    `json:"paidAmount"`
	CreditedAmount      float64    `json:"creditedAmount"`
	Outstanding         float64    `json:"outstanding"`
	Status              string     `json:"status"`
	CreatedByEmail      string     `json:"createdByEmail,omitempty"`
	RejectionReason     string     `json:"rejectionReason,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
}

func ToPurchaseInvoiceResponse(inv *domain.PurchaseInvoice, poNumber string) *PurchaseInvoiceResponseDTO {
	if inv == nil {
		return nil
	}
	curr := inv.Currency
	if curr == "" {
		curr = "IDR"
	}
	rate := inv.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	baseTotal := inv.BaseTotal
	if baseTotal == 0 && inv.TotalAmount > 0 {
		baseTotal = inv.TotalAmount * rate
	}
	return &PurchaseInvoiceResponseDTO{
		ID: inv.ID, SupplierID: inv.SupplierID, SupplierName: inv.SupplierName, PurchaseOrderID: inv.PurchaseOrderID,
		PurchaseOrderNumber: poNumber,
		PaymentTermID:       inv.PaymentTermID,
		PaymentTerm:         inv.PaymentTerm,
		TaxRateID:           inv.TaxRateID,
		InvoiceNumber:         inv.InvoiceNumber,
		SupplierInvoiceNumber: inv.SupplierInvoiceNumber,
		SupplierSONumber:      inv.SupplierSONumber,
		InvoiceDate:           inv.InvoiceDate, DueDate: inv.DueDate,
		Currency: curr, ExchangeRate: rate, BaseTotal: baseTotal,
		TotalAmount: inv.TotalAmount, PaidAmount: inv.PaidAmount, CreditedAmount: inv.CreditedAmount,
		PPhType: inv.PPhType, PPhRate: inv.PPhRate, PPhBase: inv.PPhBase, PPhAmount: inv.PPhAmount,
		NetPayable:  inv.TotalAmount - inv.PPhAmount,
		Outstanding: inv.TotalAmount - inv.PPhAmount - inv.CreditedAmount - inv.PaidAmount,
		Subtotal: inv.Subtotal, DiscountAmount: inv.DiscountAmount, AdditionalCost: inv.AdditionalCost, RoundingAmount: inv.RoundingAmount,
		TaxBase: inv.TaxBase, DPPOtherValue: inv.DPPOtherValue, VATRate: inv.VATRate, VATOtherValueBase: inv.VATOtherValueBase,
		VATAmount: inv.VATAmount, VATCreditable: inv.VATCreditable,
		Status: inv.Status, CreatedByEmail: inv.CreatedByEmail, RejectionReason: inv.RejectionReason, CreatedAt: inv.CreatedAt,
	}
}

func ToPurchaseInvoiceResponseList(items []domain.PurchaseInvoice, poNumbers map[uuid.UUID]string) []PurchaseInvoiceResponseDTO {
	result := make([]PurchaseInvoiceResponseDTO, len(items))
	for i, inv := range items {
		poNumber := ""
		if inv.PurchaseOrderID != nil {
			poNumber = poNumbers[*inv.PurchaseOrderID]
		}
		result[i] = *ToPurchaseInvoiceResponse(&inv, poNumber)
	}
	return result
}

// Purchase down payments

type CreateDownPaymentDTO struct {
	PurchaseOrderID   uuid.UUID  `json:"purchaseOrderId"`
	SupplierID        uuid.UUID  `json:"supplierId"`
	SupplierName      string     `json:"supplierName"`
	Amount            float64    `json:"amount"`
	Currency          string     `json:"currency,omitempty"`
	ExchangeRate      float64    `json:"exchangeRate,omitempty"`
	CashBankAccountID *uuid.UUID `json:"cashBankAccountId,omitempty"`
	PaymentDate       string     `json:"paymentDate"`
	PaymentMethod     string     `json:"paymentMethod"`
	ReferenceNo       string     `json:"referenceNo,omitempty"`
	Notes             string     `json:"notes"`
}

type PurchaseDownPaymentResponseDTO struct {
	ID                  uuid.UUID  `json:"id"`
	DPNumber            string     `json:"dpNumber"`
	PurchaseOrderID     uuid.UUID  `json:"purchaseOrderId"`
	PurchaseOrderNumber string     `json:"purchaseOrderNumber,omitempty"`
	SupplierID          uuid.UUID  `json:"supplierId"`
	SupplierName        string     `json:"supplierName"`
	Amount              float64    `json:"amount"`
	AppliedAmount       float64    `json:"appliedAmount"`
	RemainingAmount     float64    `json:"remainingAmount"`
	Currency            string     `json:"currency"`
	ExchangeRate        float64    `json:"exchangeRate"`
	BaseAmount          float64    `json:"baseAmount"`
	CashBankAccountID   *uuid.UUID `json:"cashBankAccountId,omitempty"`
	PaymentDate         string     `json:"paymentDate"`
	PaymentMethod       string     `json:"paymentMethod"`
	Status              string     `json:"status"`
	Notes               string     `json:"notes,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
}

func ToDownPaymentResponse(dp *domain.PurchaseDownPayment, poNumber string) *PurchaseDownPaymentResponseDTO {
	if dp == nil {
		return nil
	}
	curr := dp.Currency
	if curr == "" {
		curr = "IDR"
	}
	rate := dp.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	baseAmt := dp.BaseAmount
	if baseAmt == 0 && dp.Amount > 0 {
		baseAmt = dp.Amount * rate
	}
	return &PurchaseDownPaymentResponseDTO{
		ID: dp.ID, DPNumber: dp.DPNumber, PurchaseOrderID: dp.PurchaseOrderID, PurchaseOrderNumber: poNumber,
		SupplierID: dp.SupplierID, SupplierName: dp.SupplierName, Amount: dp.Amount, AppliedAmount: dp.AppliedAmount,
		RemainingAmount: dp.Amount - dp.AppliedAmount, Currency: curr, ExchangeRate: rate, BaseAmount: baseAmt,
		CashBankAccountID: dp.CashBankAccountID, PaymentDate: dp.PaymentDate, PaymentMethod: dp.PaymentMethod,
		Status: dp.Status, Notes: dp.Notes, CreatedAt: dp.CreatedAt,
	}
}

func ToDownPaymentResponseList(items []domain.PurchaseDownPayment, poNumbers map[uuid.UUID]string) []PurchaseDownPaymentResponseDTO {
	result := make([]PurchaseDownPaymentResponseDTO, len(items))
	for i, dp := range items {
		result[i] = *ToDownPaymentResponse(&dp, poNumbers[dp.PurchaseOrderID])
	}
	return result
}

// Purchase returns

type PurchaseReturnLineDTO struct {
	ProductID uuid.UUID `json:"productId"`
	Quantity  float64   `json:"quantity"`
	UnitPrice float64   `json:"unitPrice"`
}

type CreatePurchaseReturnDTO struct {
	GoodsReceiptID uuid.UUID               `json:"goodsReceiptId"`
	ReturnDate     string                  `json:"returnDate"`
	Reason         string                  `json:"reason"`
	ApplyPPh       bool                    `json:"applyPph,omitempty"`
	PPhType        string                  `json:"pphType,omitempty"`
	PPhRate        float64                 `json:"pphRate,omitempty"`
	PPhAmount      float64                 `json:"pphAmount,omitempty"`
	Lines          []PurchaseReturnLineDTO `json:"lines"`
}

type PurchaseReturnLineResponseDTO struct {
	ID        uuid.UUID `json:"id"`
	ProductID uuid.UUID `json:"productId"`
	Quantity  float64   `json:"quantity"`
	UnitPrice float64   `json:"unitPrice"`
	Subtotal  float64   `json:"subtotal"`
}

type PurchaseReturnResponseDTO struct {
	ID             uuid.UUID                       `json:"id"`
	ReturnNo       string                          `json:"returnNo"`
	GoodsReceiptID uuid.UUID                       `json:"goodsReceiptId"`
	SupplierID     uuid.UUID                       `json:"supplierId"`
	SupplierName   string                          `json:"supplierName"`
	ReturnDate     string                          `json:"returnDate"`
	Reason         string                          `json:"reason"`
	Status         string                          `json:"status"`
	TotalAmount    float64                         `json:"totalAmount"`
	CreditedAmount float64                         `json:"creditedAmount"`
	VATAmount      float64                         `json:"vatAmount"`
	PPhType        string                          `json:"pphType,omitempty"`
	PPhRate        float64                         `json:"pphRate"`
	PPhBase        float64                         `json:"pphBase"`
	PPhAmount      float64                         `json:"pphAmount"`
	Lines          []PurchaseReturnLineResponseDTO `json:"lines,omitempty"`
	CreatedAt      time.Time                       `json:"createdAt"`
}

func ToPurchaseReturnResponse(r *domain.PurchaseReturn) *PurchaseReturnResponseDTO {
	if r == nil {
		return nil
	}
	lines := make([]PurchaseReturnLineResponseDTO, len(r.Lines))
	for i, l := range r.Lines {
		lines[i] = PurchaseReturnLineResponseDTO{
			ID: l.ID, ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Subtotal: l.Subtotal,
		}
	}
	return &PurchaseReturnResponseDTO{
		ID: r.ID, ReturnNo: r.ReturnNo, GoodsReceiptID: r.GoodsReceiptID, SupplierID: r.SupplierID,
		SupplierName: r.SupplierName, ReturnDate: r.ReturnDate, Reason: r.Reason, Status: r.Status,
		TotalAmount: r.TotalAmount, CreditedAmount: r.CreditedAmount, VATAmount: r.VATAmount,
		PPhType: r.PPhType, PPhRate: r.PPhRate, PPhBase: r.PPhBase, PPhAmount: r.PPhAmount,
		Lines: lines, CreatedAt: r.CreatedAt,
	}
}

func ToPurchaseReturnResponseList(items []domain.PurchaseReturn) []PurchaseReturnResponseDTO {
	result := make([]PurchaseReturnResponseDTO, len(items))
	for i, r := range items {
		result[i] = *ToPurchaseReturnResponse(&r)
	}
	return result
}

// Invoice receipts

type InvoiceReceiptLineDTO struct {
	PurchaseInvoiceID *uuid.UUID `json:"purchaseInvoiceId,omitempty"`
	InvoiceNo         string     `json:"invoiceNo"`
	Amount            float64    `json:"amount"`
	Remarks           string     `json:"remarks"`
}

type CreateInvoiceReceiptDTO struct {
	Date         string                  `json:"date"`
	SupplierID   uuid.UUID               `json:"supplierId"`
	SupplierName string                  `json:"supplierName"`
	Notes        string                  `json:"notes"`
	Lines        []InvoiceReceiptLineDTO `json:"lines"`
}

type InvoiceReceiptLineResponseDTO struct {
	ID                uuid.UUID  `json:"id"`
	PurchaseInvoiceID *uuid.UUID `json:"purchaseInvoiceId,omitempty"`
	InvoiceNo         string     `json:"invoiceNo"`
	Amount            float64    `json:"amount"`
	Remarks           string     `json:"remarks"`
}

type InvoiceReceiptResponseDTO struct {
	ID           uuid.UUID                       `json:"id"`
	ReceiptNo    string                          `json:"receiptNo"`
	Date         string                          `json:"date"`
	SupplierID   uuid.UUID                       `json:"supplierId"`
	SupplierName string                          `json:"supplierName"`
	Notes        string                          `json:"notes"`
	Status       string                          `json:"status"`
	Lines        []InvoiceReceiptLineResponseDTO `json:"lines,omitempty"`
	CreatedAt    time.Time                       `json:"createdAt"`
}

func ToInvoiceReceiptResponse(ir *domain.InvoiceReceipt) *InvoiceReceiptResponseDTO {
	if ir == nil {
		return nil
	}
	lines := make([]InvoiceReceiptLineResponseDTO, len(ir.Lines))
	for i, l := range ir.Lines {
		lines[i] = InvoiceReceiptLineResponseDTO{
			ID: l.ID, PurchaseInvoiceID: l.PurchaseInvoiceID, InvoiceNo: l.InvoiceNo, Amount: l.Amount, Remarks: l.Remarks,
		}
	}
	return &InvoiceReceiptResponseDTO{
		ID: ir.ID, ReceiptNo: ir.ReceiptNo, Date: ir.Date, SupplierID: ir.SupplierID,
		SupplierName: ir.SupplierName, Notes: ir.Notes, Status: ir.Status, Lines: lines, CreatedAt: ir.CreatedAt,
	}
}

func ToInvoiceReceiptResponseList(items []domain.InvoiceReceipt) []InvoiceReceiptResponseDTO {
	result := make([]InvoiceReceiptResponseDTO, len(items))
	for i, ir := range items {
		result[i] = *ToInvoiceReceiptResponse(&ir)
	}
	return result
}

type SupplierUnitSizeDTO struct {
	SupplierID uuid.UUID `json:"supplierId"`
	ProductID  uuid.UUID `json:"productId"`
	Unit       string    `json:"unit"`
	UnitFactor float64   `json:"unitFactor"`
}
