package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// PurchaseRequest is an internal request to procure goods
type PurchaseRequest struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this request to one business unit within the company
	TenantID    *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	RequestNo   string     `gorm:"type:varchar(50);not null;index" json:"requestNo"`
	RequestedBy string     `gorm:"type:varchar(150);not null" json:"requestedBy"`
	Department  string     `gorm:"type:varchar(150)" json:"department"`
	// RequestDate is when the request was made (YYYY-MM-DD, defaults to the day it is entered); NeededByDate is the required date.
	// SupplierID is the suggested vendor (optional); SupplierName is a snapshot so it still shows if the vendor is later deactivated.
	SupplierID           *uuid.UUID            `gorm:"type:uuid;index" json:"supplierId,omitempty"`
	SupplierName         string                `gorm:"type:varchar(255)" json:"supplierName,omitempty"`
	RequestDate          string                `gorm:"type:varchar(20)" json:"requestDate"`
	NeededByDate         string                `gorm:"type:varchar(50)" json:"neededByDate"`
	Status               string                `gorm:"type:varchar(50);default:'draft'" json:"status"`
	Category             string                `gorm:"type:varchar(50);default:'inventory'" json:"category"` // inventory | non_inventory | fixed_asset
	SalesOrderID         *uuid.UUID            `gorm:"type:uuid;index" json:"salesOrderId,omitempty"`
	SalesOrderNo         string                `gorm:"type:varchar(50)" json:"salesOrderNo,omitempty"`
	SupervisorApprovedBy string                `gorm:"type:varchar(150)" json:"supervisorApprovedBy,omitempty"`
	SupervisorApprovedAt *time.Time            `json:"supervisorApprovedAt,omitempty"`
	OwnerApprovedBy      string                `gorm:"type:varchar(150)" json:"ownerApprovedBy,omitempty"`
	OwnerApprovedAt      *time.Time            `json:"ownerApprovedAt,omitempty"`
	RejectionReason      string                `gorm:"type:varchar(255)" json:"rejectionReason,omitempty"`
	Lines                []PurchaseRequestLine `gorm:"foreignKey:PurchaseRequestID" json:"lines,omitempty"`
}

func (PurchaseRequest) TableName() string {
	return "procurement_purchase_requests"
}

type PurchaseRequestLine struct {
	types.BaseEntity
	PurchaseRequestID uuid.UUID `gorm:"type:uuid;not null;index" json:"purchaseRequestId"`
	ProductID         uuid.UUID `gorm:"type:uuid;not null;index" json:"productId"`
	Quantity          float64   `gorm:"type:decimal(15,2);not null" json:"quantity"`
	Notes             string    `gorm:"type:varchar(255)" json:"notes"`
	// Unit/UnitFactor: satuan pesanan baris ini (mis. Jerigen) dan nilai 1 satuan itu
	// dalam satuan dasar produk (mis. 1 Jerigen = 20 Kg). Kosong/1 = satuan dasar produk.
	Unit       string  `gorm:"type:varchar(20)" json:"unit,omitempty"`
	UnitFactor float64 `gorm:"type:decimal(15,6);default:1" json:"unitFactor"`
	// SupplierID/SupplierName: vendor per baris barang (opsional), untuk mempercepat pencarian.
	SupplierID   *uuid.UUID `gorm:"type:uuid;index" json:"supplierId,omitempty"`
	SupplierName string     `gorm:"type:varchar(255)" json:"supplierName,omitempty"`
	// UnitPrice is the estimated price per ordered unit; 0 means "not set" (master price applies).
	UnitPrice float64 `gorm:"type:decimal(15,2);default:0" json:"unitPrice"`
}

func (PurchaseRequestLine) TableName() string {
	return "procurement_purchase_request_lines"
}

// PurchaseOrder is issued to a supplier, optionally originating from a PR
type PurchaseOrder struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this order to one business unit within the company
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	OrderNo           string     `gorm:"type:varchar(50);not null;index" json:"orderNo"`
	SupplierID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"supplierId"`
	SupplierName      string     `gorm:"type:varchar(255)" json:"supplierName"`
	PurchaseRequestID *uuid.UUID `gorm:"type:uuid;index" json:"purchaseRequestId,omitempty"`
	SalesOrderID          *uuid.UUID `gorm:"type:uuid;index" json:"salesOrderId,omitempty"`
	SalesOrderNo          string     `gorm:"type:varchar(50)" json:"salesOrderNo,omitempty"`
	SupplierSONumber      string     `gorm:"type:varchar(100);index" json:"supplierSoNumber,omitempty"`
	SupplierInvoiceNumber string     `gorm:"type:varchar(100);index" json:"supplierInvoiceNumber,omitempty"`
	// SupplierRefNo is the supplier's own invoice / sales order number (free text).
	SupplierRefNo string `gorm:"type:varchar(100)" json:"supplierRefNo"`
	OrderDate     string `gorm:"type:varchar(50)" json:"orderDate"`
	ExpectedDate      string     `gorm:"type:varchar(50)" json:"expectedDate"`
	Status            string     `gorm:"type:varchar(50);default:'draft'" json:"status"`
	PaymentTermID     *uuid.UUID `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTerm       string     `gorm:"type:varchar(100)" json:"paymentTerm,omitempty"`
	TaxRateID         *uuid.UUID `gorm:"type:uuid;index" json:"taxRateId,omitempty"`
	VATRate           float64    `gorm:"type:decimal(5,2);default:0" json:"vatRate"`
	VATAmount         float64    `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	TotalAmount       float64    `gorm:"type:decimal(15,2);default:0" json:"totalAmount"`
	// PaymentSchedule is an optional staged TOP (percentages summing to 100).
	PaymentSchedule   []PaymentTermStep `gorm:"type:text;serializer:json" json:"paymentSchedule,omitempty"`
	FreightScheme     string     `gorm:"type:varchar(50);default:'franco'" json:"freightScheme"` // franco | loco
	FreightCost       float64    `gorm:"type:decimal(15,2);default:0" json:"freightCost"`
	AdditionalCost    float64    `gorm:"type:decimal(15,2);default:0" json:"additionalCost"`
	QualityNotes      string     `gorm:"type:text" json:"qualityNotes,omitempty"`
	// Currency/BaseAmount support multi-currency purchase orders (see
	// modules/currency): Currency is the code TotalAmount is denominated
	// in, BaseAmount is TotalAmount converted to the company's base
	// currency (IDR) using the exchange rate as of OrderDate. A PO that
	// never sets a currency simply has Currency == base and BaseAmount ==
	// TotalAmount always.
	// CreatedByEmail is the login email of whoever raised the order; used to stop
	// them approving it themselves.
	CreatedByEmail string              `gorm:"type:varchar(255);index" json:"createdByEmail,omitempty"`
	ApprovedByID   *uuid.UUID          `gorm:"type:uuid;index" json:"approvedById,omitempty"`
	ApprovedByName string              `gorm:"type:varchar(150)" json:"approvedByName,omitempty"`
	ApprovedAt     *time.Time          `json:"approvedAt,omitempty"`
	Currency       string              `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	BaseAmount     float64             `gorm:"type:decimal(15,2);not null;default:0" json:"baseAmount"`
	Lines          []PurchaseOrderLine `gorm:"foreignKey:PurchaseOrderID" json:"lines,omitempty"`
}

func (PurchaseOrder) TableName() string {
	return "procurement_purchase_orders"
}

type PurchaseOrderLine struct {
	types.BaseEntity
	PurchaseOrderID  uuid.UUID `gorm:"type:uuid;not null;index" json:"purchaseOrderId"`
	ProductID        uuid.UUID `gorm:"type:uuid;not null;index" json:"productId"`
	Quantity         float64   `gorm:"type:decimal(15,2);not null" json:"quantity"`
	UnitPrice        float64   `gorm:"type:decimal(15,2);not null" json:"unitPrice"`
	Subtotal         float64   `gorm:"type:decimal(15,2);not null" json:"subtotal"`
	QuantityReceived float64   `gorm:"type:decimal(15,2);default:0" json:"quantityReceived"`
	// Unit/UnitFactor: satuan pesanan baris ini (mis. Jerigen) dan nilai 1 satuan itu
	// dalam satuan dasar produk (mis. 1 Jerigen = 20 Kg). Kosong/1 = satuan dasar produk.
	Unit       string  `gorm:"type:varchar(20)" json:"unit,omitempty"`
	UnitFactor float64 `gorm:"type:decimal(15,6);default:1" json:"unitFactor"`
}

func (PurchaseOrderLine) TableName() string {
	return "procurement_purchase_order_lines"
}

// GoodsReceipt records inbound goods against a purchase order
type GoodsReceipt struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this receipt to one business unit within the company
	TenantID        *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	ReceiptNo       string     `gorm:"type:varchar(50);not null;index" json:"receiptNo"`
	DocumentCode    string     `gorm:"type:varchar(50);default:'GDG-001-LBM'" json:"documentCode"`
	RevisionCode    string     `gorm:"type:varchar(10);default:'00'" json:"revisionCode"`
	PurchaseOrderID uuid.UUID  `gorm:"type:uuid;not null;index" json:"purchaseOrderId"`
	ReceivedDate    string     `gorm:"type:varchar(50)" json:"receivedDate"`
	WarehouseID     *uuid.UUID `gorm:"type:uuid;index" json:"warehouseId,omitempty"`
	// ReceivedBy is always set server-side from the authenticated caller
	// (see handler.CreateGoodsReceipt) - never trust a client-supplied
	// value for who received a shipment.
	ReceivedBy       string             `gorm:"type:varchar(255)" json:"receivedBy"`
	Status           string             `gorm:"type:varchar(50);default:'draft'" json:"status"`
	DeliveryNoteNo   string             `gorm:"type:varchar(100)" json:"deliveryNoteNo,omitempty"`
	SuratJalanQty    float64            `gorm:"type:decimal(14,4);default:0" json:"suratJalanQty,omitempty"`
	SuratJalanMatch  string             `gorm:"type:varchar(20)" json:"suratJalanMatch,omitempty"` // SESUAI, TIDAK SESUAI
	SugarCondition   string             `gorm:"type:varchar(100)" json:"sugarCondition,omitempty"`
	PackageCondition string             `gorm:"type:varchar(100)" json:"packageCondition,omitempty"`
	PlasticTare       float64            `gorm:"type:decimal(10,3);default:0" json:"plasticTare"`
	ReceiptType       string             `gorm:"type:varchar(10);default:'lbm';index" json:"receiptType"` // lbm | lbk
	DefaultBagWeight  float64            `gorm:"type:decimal(10,3);default:10" json:"defaultBagWeight"`
	PalletCapacity    int                `gorm:"default:0" json:"palletCapacity"`
	AdminSignedBy     string             `gorm:"type:varchar(150)" json:"adminSignedBy,omitempty"`
	AdminSignedAt     *time.Time         `json:"adminSignedAt,omitempty"`
	WarehouseSignedBy string             `gorm:"type:varchar(150)" json:"warehouseSignedBy,omitempty"`
	WarehouseSignedAt *time.Time         `json:"warehouseSignedAt,omitempty"`
	Notes             string             `gorm:"type:varchar(500)" json:"notes,omitempty"`
	Lines             []GoodsReceiptLine `gorm:"foreignKey:GoodsReceiptID" json:"lines,omitempty"`
}

func (GoodsReceipt) TableName() string {
	return "procurement_goods_receipts"
}

type GoodsReceiptLine struct {
	types.BaseEntity
	GoodsReceiptID     uuid.UUID `gorm:"type:uuid;not null;index" json:"goodsReceiptId"`
	ProductID          uuid.UUID `gorm:"type:uuid;not null;index" json:"productId"`
	QuantityReceived   float64   `gorm:"type:decimal(15,2);not null" json:"quantityReceived"`
	QuantityOrderedRef float64   `gorm:"type:decimal(15,2);default:0" json:"quantityOrderedReference"`
	// Timbang terima aktual (BR-10, BR-12, Q5)
	WeightGross  *float64 `gorm:"type:decimal(15,3)" json:"weightGross,omitempty"`
	WeightTare   *float64 `gorm:"type:decimal(15,3)" json:"weightTare,omitempty"`
	WeightNet    *float64 `gorm:"type:decimal(15,3)" json:"weightNet,omitempty"`
	WeightDiffPO *float64 `gorm:"type:decimal(15,3)" json:"weightDiffPo,omitempty"`
	BagWeights   string   `gorm:"type:text" json:"bagWeights,omitempty"`
	// WeightAdjustment is a manual correction (kg, may be negative) applied on top
	// of the sum of the per-sak weights. Organic audit requires a reason whenever
	// it is non-zero.
	// LotNumber follows this material from receipt through production to the COI;
	// it is also the stock batch number the received quantity is booked under.
	LotNumber        string  `gorm:"type:varchar(60);index" json:"lotNumber,omitempty"`
	WeightAdjustment float64 `gorm:"type:decimal(15,3);default:0" json:"weightAdjustment,omitempty"`
	AdjustmentReason string  `gorm:"type:varchar(255)" json:"adjustmentReason,omitempty"`
	PackageSize      float64 `gorm:"type:decimal(10,3);default:0" json:"packageSize,omitempty"`
	// Unit/UnitFactor disalin dari baris PO. QuantityReceived tetap dalam satuan dasar produk (stok, QC).
	Unit       string  `gorm:"type:varchar(20)" json:"unit,omitempty"`
	UnitFactor float64 `gorm:"type:decimal(15,6);default:1" json:"unitFactor"`
	// ToleranceReason diisi bila penerimaan melebihi sisa pesanan + toleransi.
	ToleranceReason string                 `gorm:"type:varchar(255)" json:"toleranceReason,omitempty"`
	Notes           string                 `gorm:"type:text" json:"notes,omitempty"`
	BagEntries      []GoodsReceiptBagEntry `gorm:"foreignKey:GoodsReceiptLineID;constraint:OnDelete:CASCADE" json:"bagEntries,omitempty"`
}

func (GoodsReceiptLine) TableName() string {
	return "procurement_goods_receipt_lines"
}

// GoodsReceiptBagEntry stores one physical package/sack weight
// for a GoodsReceiptLine. Generated when warehouse staff inputs
// per-package weights on the LBM detail page.
type GoodsReceiptBagEntry struct {
	types.BaseEntity
	GoodsReceiptLineID uuid.UUID `gorm:"type:uuid;not null;index" json:"goodsReceiptLineId"`
	RowNumber          int       `gorm:"not null" json:"rowNumber"`
	WeightActual       *float64  `gorm:"type:decimal(10,3)" json:"weightActual,omitempty"`
	Notes              string    `gorm:"type:text" json:"notes,omitempty"`
}

func (GoodsReceiptBagEntry) TableName() string {
	return "procurement_goods_receipt_bag_entries"
}

// PurchaseInvoice is a vendor/purchase invoice for a supplier, optionally tied to a PO
type PurchaseInvoice struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this invoice to one business unit within the company
	TenantID        *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	SupplierID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"supplierId"`
	SupplierName    string     `gorm:"type:varchar(255)" json:"supplierName"`
	PurchaseOrderID       *uuid.UUID `gorm:"type:uuid;index" json:"purchaseOrderId,omitempty"`
	InvoiceNumber         string     `gorm:"type:varchar(50);not null;index" json:"invoiceNumber"`
	SupplierInvoiceNumber string     `gorm:"type:varchar(100);index" json:"supplierInvoiceNumber,omitempty"`
	SupplierSONumber      string     `gorm:"type:varchar(100);index" json:"supplierSoNumber,omitempty"`
	PaymentTermID         *uuid.UUID `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTerm     string     `gorm:"type:varchar(100)" json:"paymentTerm,omitempty"`
	TaxRateID       *uuid.UUID `gorm:"type:uuid;index" json:"taxRateId,omitempty"`
	InvoiceDate     string     `gorm:"type:varchar(50)" json:"invoiceDate"`
	DueDate         string     `gorm:"type:varchar(50)" json:"dueDate"`
	TotalAmount     float64    `gorm:"type:decimal(15,2);not null" json:"totalAmount"`
	// Subtotal is the amount before adjustments; TotalAmount is the final
	// billed total = Subtotal - DiscountAmount + AdditionalCost + RoundingAmount.
	// Legacy rows have all four adjustment columns at 0 and TotalAmount alone.
	Subtotal       float64 `gorm:"type:decimal(15,2);default:0" json:"subtotal"`
	DiscountAmount float64 `gorm:"type:decimal(15,2);default:0" json:"discountAmount"`
	AdditionalCost float64 `gorm:"type:decimal(15,2);default:0" json:"additionalCost"`
	RoundingAmount float64 `gorm:"type:decimal(15,2);default:0" json:"roundingAmount"`
	// PPN Masukan. TaxBase is the DPP (subtotal - discount + additional cost);
	// TotalAmount includes VATAmount. A creditable VAT is booked to Input VAT
	// (1600); otherwise it is part of the inventory cost. All zero without PPN.
	TaxBase           float64 `gorm:"type:decimal(15,2);default:0" json:"taxBase"`
	DPPOtherValue     float64 `gorm:"type:decimal(15,2);default:0" json:"dppOtherValue"`
	VATRate           float64 `gorm:"type:decimal(5,2);default:0" json:"vatRate"`
	VATOtherValueBase bool    `gorm:"default:false" json:"vatOtherValueBase"`
	VATAmount         float64 `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	VATCreditable     bool    `gorm:"default:false" json:"vatCreditable"`
	PPhType           string  `gorm:"type:varchar(30);index" json:"pphType,omitempty"`
	PPhRate           float64 `gorm:"type:decimal(6,3);default:0" json:"pphRate"`
	PPhBase           float64 `gorm:"type:decimal(15,2);default:0" json:"pphBase"`
	PPhAmount         float64 `gorm:"type:decimal(15,2);default:0" json:"pphAmount"`
	PaidAmount        float64 `gorm:"type:decimal(15,2);default:0" json:"paidAmount"`
	// CreditedAmount is the value of goods returned to the supplier against
	// this invoice (purchase returns / nota retur); the amount still owed is
	// TotalAmount - CreditedAmount - PaidAmount.
	CreditedAmount float64 `gorm:"type:decimal(15,2);not null;default:0" json:"creditedAmount"`
	Currency       string  `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate   float64 `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	BaseTotal      float64 `gorm:"type:decimal(18,2);default:0" json:"baseTotal"`
	Status          string `gorm:"type:varchar(50);default:'draft'" json:"status"`
	CreatedByEmail  string `gorm:"type:varchar(150)" json:"createdByEmail,omitempty"`
	RejectionReason string `gorm:"type:text" json:"rejectionReason,omitempty"`
}

func (PurchaseInvoice) TableName() string {
	return "procurement_purchase_invoices"
}

// PurchaseDownPayment is an advance payment made to a supplier against a
// Purchase Order, recorded before (or independent of) the final Purchase
// Invoice. AppliedAmount tracks how much of it has been offset against an
// invoice so far; RemainingAmount = Amount - AppliedAmount is computed in
// the response DTO, not stored.
type PurchaseDownPayment struct {
	types.BaseEntity
	CompanyID         *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	DPNumber          string     `gorm:"type:varchar(50);not null;index" json:"dpNumber"`
	PurchaseOrderID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"purchaseOrderId"`
	SupplierID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"supplierId"`
	SupplierName      string     `gorm:"type:varchar(255)" json:"supplierName"`
	Amount            float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	AppliedAmount     float64    `gorm:"type:decimal(15,2);default:0" json:"appliedAmount"`
	Currency          string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate      float64    `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	BaseAmount        float64    `gorm:"type:decimal(18,2);default:0" json:"baseAmount"`
	CashBankAccountID *uuid.UUID `gorm:"type:uuid;index" json:"cashBankAccountId,omitempty"`
	PaymentDate       string     `gorm:"type:varchar(50)" json:"paymentDate"`
	PaymentMethod     string     `gorm:"type:varchar(50)" json:"paymentMethod"`
	Status            string     `gorm:"type:varchar(50);default:'unapplied'" json:"status"` // unapplied | partially_applied | applied
	Notes             string     `gorm:"type:varchar(255)" json:"notes,omitempty"`
}

func (PurchaseDownPayment) TableName() string {
	return "procurement_purchase_down_payments"
}

// PurchaseReturn is a return of previously received goods (see GoodsReceipt)
// back to the supplier - e.g. damaged or wrong items.
type PurchaseReturn struct {
	types.BaseEntity
	CompanyID      *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	ReturnNo       string     `gorm:"type:varchar(50);not null;index" json:"returnNo"`
	GoodsReceiptID uuid.UUID  `gorm:"type:uuid;not null;index" json:"goodsReceiptId"`
	SupplierID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"supplierId"`
	SupplierName   string     `gorm:"type:varchar(255)" json:"supplierName"`
	ReturnDate     string     `gorm:"type:varchar(50)" json:"returnDate"`
	Reason         string     `gorm:"type:varchar(255)" json:"reason"`
	Status         string     `gorm:"type:varchar(50);default:'draft'" json:"status"` // draft | completed
	TotalAmount    float64    `gorm:"type:decimal(15,2);default:0" json:"totalAmount"`
	// Debit note (nota retur) against the PO's invoices: the invoiced part of
	// the return incl. PPN, and the PPN Masukan reversed within it.
	CreditedAmount float64 `gorm:"type:decimal(15,2);default:0" json:"creditedAmount"`
	VATAmount      float64 `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	// CreditableVATAmount is the part of VATAmount that was booked as PPN Masukan.
	CreditableVATAmount float64              `gorm:"type:decimal(15,2);default:0" json:"creditableVatAmount"`
	PPhType             string               `gorm:"type:varchar(30);index" json:"pphType,omitempty"`
	PPhRate             float64              `gorm:"type:decimal(6,3);default:0" json:"pphRate"`
	PPhBase             float64              `gorm:"type:decimal(15,2);default:0" json:"pphBase"`
	PPhAmount           float64              `gorm:"type:decimal(15,2);default:0" json:"pphAmount"`
	Lines               []PurchaseReturnLine `gorm:"foreignKey:PurchaseReturnID" json:"lines,omitempty"`
}

func (PurchaseReturn) TableName() string {
	return "procurement_purchase_returns"
}

type PurchaseReturnLine struct {
	types.BaseEntity
	PurchaseReturnID uuid.UUID `gorm:"type:uuid;not null;index" json:"purchaseReturnId"`
	ProductID        uuid.UUID `gorm:"type:uuid;not null;index" json:"productId"`
	Quantity         float64   `gorm:"type:decimal(15,2);not null" json:"quantity"`
	UnitPrice        float64   `gorm:"type:decimal(15,2);default:0" json:"unitPrice"`
	Subtotal         float64   `gorm:"type:decimal(15,2);default:0" json:"subtotal"`
}

func (PurchaseReturnLine) TableName() string {
	return "procurement_purchase_return_lines"
}

// ProcurementDocument stores scanned purchase document sets (invoice,
// surat jalan, faktur pajak, etc.) with automatic compression metadata and a
// 5-year archival retention lock (S3-05).
type ProcurementDocument struct {
	types.BaseEntity
	CompanyID      *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EntityType     string     `gorm:"type:varchar(40);not null;index:idx_proc_doc_entity" json:"entityType"` // purchase_order | purchase_invoice | goods_receipt
	EntityID       uuid.UUID  `gorm:"type:uuid;not null;index:idx_proc_doc_entity" json:"entityId"`
	DocType        string     `gorm:"type:varchar(40);not null;default:'other'" json:"docType"` // invoice | surat_jalan | faktur_pajak | other
	FileName       string     `gorm:"type:varchar(255);not null" json:"fileName"`
	ContentType    string     `gorm:"type:varchar(120)" json:"contentType"`
	OriginalSize   int64      `gorm:"default:0" json:"originalSize"`
	StoredSize     int64      `gorm:"default:0" json:"storedSize"`
	Compressed     bool       `gorm:"default:false" json:"compressed"`
	StorageKey     string     `gorm:"type:varchar(500);not null" json:"storageKey"`
	UploadedByID   *uuid.UUID `gorm:"type:uuid;index" json:"uploadedById,omitempty"`
	UploadedByName string     `gorm:"type:varchar(150)" json:"uploadedByName,omitempty"`
	RetentionYears int        `gorm:"default:5" json:"retentionYears"`
	RetainUntil    time.Time  `gorm:"index" json:"retainUntil"`
	Notes          string     `gorm:"type:varchar(500)" json:"notes,omitempty"`
}

func (ProcurementDocument) TableName() string {
	return "procurement_documents"
}

// InvoiceReceipt records the receipt of supplier invoices (Tanda Terima Nota/Faktur)
type InvoiceReceipt struct {
	types.BaseEntity
	CompanyID    *uuid.UUID           `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID     *uuid.UUID           `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	ReceiptNo    string               `gorm:"type:varchar(50);not null;index" json:"receiptNo"`
	Date         string               `gorm:"type:varchar(50)" json:"date"`
	SupplierID   uuid.UUID            `gorm:"type:uuid;not null;index" json:"supplierId"`
	SupplierName string               `gorm:"type:varchar(255)" json:"supplierName"`
	Notes        string               `gorm:"type:varchar(255)" json:"notes"`
	Status       string               `gorm:"type:varchar(50);default:'draft'" json:"status"`
	Lines        []InvoiceReceiptLine `gorm:"foreignKey:InvoiceReceiptID" json:"lines,omitempty"`
}

func (InvoiceReceipt) TableName() string {
	return "procurement_invoice_receipts"
}

type InvoiceReceiptLine struct {
	types.BaseEntity
	InvoiceReceiptID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"invoiceReceiptId"`
	PurchaseInvoiceID *uuid.UUID `gorm:"type:uuid;index" json:"purchaseInvoiceId,omitempty"`
	InvoiceNo         string     `gorm:"type:varchar(50);not null" json:"invoiceNo"`
	Amount            float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	Remarks           string     `gorm:"type:varchar(255)" json:"remarks"`
}

func (InvoiceReceiptLine) TableName() string {
	return "procurement_invoice_receipt_lines"
}

// SupplierUnitSize: ukuran standar satuan beli (mis. 1 Jerigen = 20 L) untuk pasangan vendor + produk.
type SupplierUnitSize struct {
	types.BaseEntity
	SupplierID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_supplier_unit_size" json:"supplierId"`
	ProductID  uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_supplier_unit_size" json:"productId"`
	Unit       string    `gorm:"type:varchar(20);not null" json:"unit"`
	UnitFactor float64   `gorm:"type:decimal(15,6);not null" json:"unitFactor"`
}

func (SupplierUnitSize) TableName() string {
	return "procurement_supplier_unit_sizes"
}

type ProcurementRepository interface {
	// GetLastPurchasePrice is the price per base unit on the latest purchase order
	// of the product, from any supplier (0 when it was never ordered).
	GetLastPurchasePrice(ctx context.Context, productID uuid.UUID) (float64, error)

	// Supplier unit sizes
	ListSupplierUnitSizes(ctx context.Context, supplierID uuid.UUID) ([]SupplierUnitSize, error)
	UpsertSupplierUnitSize(ctx context.Context, s *SupplierUnitSize) error
	DeleteSupplierUnitSize(ctx context.Context, supplierID, productID uuid.UUID) error

	// Purchase requests
	CreatePurchaseRequest(ctx context.Context, pr *PurchaseRequest) error
	GetPurchaseRequestByID(ctx context.Context, id uuid.UUID) (*PurchaseRequest, error)
	ListPurchaseRequests(ctx context.Context, query types.PaginationQuery) ([]PurchaseRequest, int64, error)
	UpdatePurchaseRequest(ctx context.Context, pr *PurchaseRequest) error
	DeletePurchaseRequest(ctx context.Context, id uuid.UUID) error
	CountPurchaseRequests(ctx context.Context) (int64, error)

	// Purchase orders
	CreatePurchaseOrder(ctx context.Context, po *PurchaseOrder) error
	GetPurchaseOrderByID(ctx context.Context, id uuid.UUID) (*PurchaseOrder, error)
	ListPurchaseOrders(ctx context.Context, query types.PaginationQuery) ([]PurchaseOrder, int64, error)
	UpdatePurchaseOrder(ctx context.Context, po *PurchaseOrder) error
	// PurchaseOrderInUse reports whether a receipt, invoice or down payment points at the PO.
	PurchaseOrderInUse(ctx context.Context, id uuid.UUID) (bool, error)
	// DeletePurchaseOrder removes the PO; a PR it had converted becomes approved again.
	DeletePurchaseOrder(ctx context.Context, po *PurchaseOrder) error
	CountPurchaseOrders(ctx context.Context) (int64, error)
	GetLastPOPrice(ctx context.Context, supplierID, productID uuid.UUID) (float64, error)

	// Goods receipts
	CreateGoodsReceipt(ctx context.Context, gr *GoodsReceipt) error
	GetGoodsReceiptByID(ctx context.Context, id uuid.UUID) (*GoodsReceipt, error)
	ListGoodsReceipts(ctx context.Context, query types.PaginationQuery) ([]GoodsReceipt, int64, error)
	CountGoodsReceipts(ctx context.Context) (int64, error)
	UpdateGoodsReceipt(ctx context.Context, gr *GoodsReceipt) error
	GetGoodsReceiptLineByID(ctx context.Context, lineID uuid.UUID) (*GoodsReceiptLine, error)
	UpdateGoodsReceiptLine(ctx context.Context, line *GoodsReceiptLine) error
	DeleteBagEntriesForLine(ctx context.Context, lineID uuid.UUID) error
	CreateBagEntries(ctx context.Context, entries []GoodsReceiptBagEntry) error
	SaveBagEntries(ctx context.Context, lineID uuid.UUID, entries []GoodsReceiptBagEntry) error
	ListBagEntriesForLine(ctx context.Context, lineID uuid.UUID) ([]GoodsReceiptBagEntry, error)

	// Purchase invoices
	CreatePurchaseInvoice(ctx context.Context, inv *PurchaseInvoice) error
	GetPurchaseInvoiceByID(ctx context.Context, id uuid.UUID) (*PurchaseInvoice, error)
	ListPurchaseInvoices(ctx context.Context, query types.PaginationQuery) ([]PurchaseInvoice, int64, error)
	UpdatePurchaseInvoice(ctx context.Context, inv *PurchaseInvoice) error
	DeletePurchaseInvoice(ctx context.Context, id uuid.UUID) error
	CountPurchaseInvoices(ctx context.Context) (int64, error)

	// Purchase down payments
	CreateDownPayment(ctx context.Context, dp *PurchaseDownPayment) error
	GetDownPaymentByID(ctx context.Context, id uuid.UUID) (*PurchaseDownPayment, error)
	ListDownPayments(ctx context.Context, query types.PaginationQuery) ([]PurchaseDownPayment, int64, error)
	ListDownPaymentsByOrder(ctx context.Context, poID uuid.UUID) ([]PurchaseDownPayment, error)
	UpdateDownPayment(ctx context.Context, dp *PurchaseDownPayment) error
	CountDownPayments(ctx context.Context) (int64, error)

	// Purchase returns
	CreatePurchaseReturn(ctx context.Context, r *PurchaseReturn) error
	GetPurchaseReturnByID(ctx context.Context, id uuid.UUID) (*PurchaseReturn, error)
	ListPurchaseReturns(ctx context.Context, query types.PaginationQuery) ([]PurchaseReturn, int64, error)
	CountPurchaseReturns(ctx context.Context) (int64, error)
	ListPurchaseReturnsByReceipt(ctx context.Context, goodsReceiptID uuid.UUID) ([]PurchaseReturn, error)
	// ListPurchaseInvoicesByOrder returns the invoices of one PO, oldest first.
	ListPurchaseInvoicesByOrder(ctx context.Context, orderID uuid.UUID) ([]PurchaseInvoice, error)

	// Invoice receipts (Tanda Terima Nota)
	CreateInvoiceReceipt(ctx context.Context, ir *InvoiceReceipt) error
	GetInvoiceReceiptByID(ctx context.Context, id uuid.UUID) (*InvoiceReceipt, error)
	ListInvoiceReceipts(ctx context.Context, query types.PaginationQuery) ([]InvoiceReceipt, int64, error)
	UpdateInvoiceReceipt(ctx context.Context, ir *InvoiceReceipt) error
	CountInvoiceReceipts(ctx context.Context) (int64, error)
}
