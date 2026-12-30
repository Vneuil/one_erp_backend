package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type SalesOrder struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this order to one business unit within the company
	// (see modules/workspace). Nil means it belongs to no specific tenant -
	// the default state for companies that never created more than their
	// seeded default Tenant.
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	OrderNumber  string     `gorm:"type:varchar(50);not null;index" json:"orderNumber"`
	CustomerName string     `gorm:"type:varchar(255);not null" json:"customerName"`
	CustomerID   *uuid.UUID `gorm:"type:uuid;index" json:"customerId,omitempty"`
	TotalAmount  float64    `gorm:"type:decimal(15,2);not null" json:"totalAmount"`
	// Currency/BaseAmount support multi-currency orders (see
	// modules/currency): Currency is the code TotalAmount is denominated
	// in, BaseAmount is TotalAmount converted to the company's base
	// currency using the exchange rate in effect on OrderDate - computed
	// once at creation time so later rate changes never shift a past
	// order's reported value. A company that never uses another currency
	// simply has Currency == base and BaseAmount == TotalAmount always.
	Currency             string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate         float64    `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	BaseAmount           float64    `gorm:"type:decimal(15,2);not null;default:0" json:"baseAmount"`
	SaleType             string     `gorm:"type:varchar(16);default:'local';index" json:"saleType"` // local | export
	EMKLCost             float64    `gorm:"type:decimal(15,2);default:0" json:"emklCost"`
	FreightCost          float64    `gorm:"type:decimal(15,2);default:0" json:"freightCost"`
	TransportCost        float64    `gorm:"type:decimal(15,2);default:0" json:"transportCost"`
	CreatedByEmail       string     `gorm:"type:varchar(255);index" json:"createdByEmail,omitempty"`
	Status               string     `gorm:"type:varchar(50);default:'Confirmed'" json:"status"`
	PaymentStatus        string     `gorm:"type:varchar(50);default:'Unpaid'" json:"paymentStatus"`
	PaymentTermID        *uuid.UUID `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTerm          string     `gorm:"type:varchar(100)" json:"paymentTerm,omitempty"`
	DueDate              string     `gorm:"type:varchar(50)" json:"dueDate,omitempty"`
	TaxRateID            *uuid.UUID `gorm:"type:uuid;index" json:"taxRateId,omitempty"`
	VATRate              float64    `gorm:"type:decimal(5,2);default:0" json:"vatRate"`
	VATAmount            float64    `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	Channel              string  `gorm:"type:varchar(50);default:'Direct B2B'" json:"channel"`
	OrderDate            string  `gorm:"type:varchar(50)" json:"orderDate"`
	CustomerPONumber     string  `gorm:"type:varchar(100)" json:"customerPoNumber,omitempty"`
	CustomerPOAttachment string  `gorm:"type:text" json:"customerPoAttachment,omitempty"`
	DPPaid               bool    `gorm:"default:false" json:"dpPaid"`
	DPPercent            float64 `gorm:"type:decimal(5,2);default:0" json:"dpPercent"`
	DPAmount             float64 `gorm:"type:decimal(15,2);default:0" json:"dpAmount"`
	InvoiceDocType       string  `gorm:"type:varchar(50)" json:"invoiceDocType,omitempty"`
	InvoiceDocAttachment string  `gorm:"type:text" json:"invoiceDocAttachment,omitempty"`
	InvoiceDocNumber     string  `gorm:"type:varchar(100)" json:"invoiceDocNumber,omitempty"`
	ShippingAddress      string  `gorm:"type:text" json:"shippingAddress,omitempty"`
	ShippingCourier      string  `gorm:"type:varchar(100)" json:"shippingCourier,omitempty"`
	DeliveryDate         string  `gorm:"type:varchar(50)" json:"deliveryDate,omitempty"`

	// Fulfilment readiness shown on the SO (feedback Tim Manna).
	// PackagingAvailability: pending | available | partial | unavailable
	// COAStatus:             not_required | pending | ready
	// ProductionStatus:      not_started | in_production | completed
	PackagingAvailability string `gorm:"type:varchar(20);default:'pending'" json:"packagingAvailability"`
	COAStatus             string `gorm:"type:varchar(20);default:'pending'" json:"coaStatus"`
	ProductionStatus      string `gorm:"type:varchar(20);default:'not_started'" json:"productionStatus"`
	// VATExempt switches PPN off for this order (e.g. export). Stored as an
	// "exempt" flag so the zero value keeps PPN on for every existing order.
	VATExempt bool `gorm:"default:false" json:"vatExempt"`
	// Revision counts line-level revisions; each one snapshots the previous
	// lines in SalesOrderRevision so a changed/rejected order can be analysed later.
	Revision        int        `gorm:"default:0" json:"revision"`
	RejectionReason string     `gorm:"type:varchar(500)" json:"rejectionReason,omitempty"`
	RejectedBy      string     `gorm:"type:varchar(255)" json:"rejectedBy,omitempty"`
	RejectedAt      *time.Time `json:"rejectedAt,omitempty"`

	// MarketplacePlatform/MarketplaceOrderID identify the source marketplace
	// order when this Sales Order was created by the marketplace sync (see
	// internal/modules/marketplace). Real dedupe (a DB-level unique
	// constraint on platform+marketplace order id) is enforced on the
	// marketplace module's own MarketplaceOrderSync table; these columns are
	// kept here for reporting/traceability on the order itself.
	MarketplacePlatform string `gorm:"type:varchar(30);index" json:"marketplacePlatform,omitempty"`
	MarketplaceOrderID  string `gorm:"type:varchar(150);index" json:"marketplaceOrderId,omitempty"`

	// WarehouseID + Lines are optional: when both are present, CreateOrder
	// deducts stock for each line from this warehouse (see modules/
	// inventory). Nil/empty means "no stock effect" - the behavior every
	// caller had before this field existed (marketplace sync, quick-total
	// order creation, etc. all still work unchanged).
	WarehouseID *uuid.UUID       `gorm:"type:uuid;index" json:"warehouseId,omitempty"`
	Lines       []SalesOrderLine `gorm:"foreignKey:SalesOrderID" json:"lines,omitempty"`
}

func (SalesOrder) TableName() string {
	return "sales_orders"
}

type SalesOrderLine struct {
	types.BaseEntity
	SalesOrderID uuid.UUID `gorm:"type:uuid;not null;index" json:"salesOrderId"`
	ProductID    uuid.UUID `gorm:"type:uuid;not null;index" json:"productId"`
	Quantity     float64   `gorm:"type:decimal(15,2);not null" json:"quantity"`
	UnitPrice    float64   `gorm:"type:decimal(15,2);not null" json:"unitPrice"`
	Subtotal     float64   `gorm:"type:decimal(15,2);not null" json:"subtotal"`
}

func (SalesOrderLine) TableName() string {
	return "sales_order_lines"
}

type QuotationLine struct {
	ProductID *uuid.UUID `gorm:"type:uuid;index" json:"productId,omitempty"`
	types.BaseEntity
	QuotationID uuid.UUID `gorm:"type:uuid;not null;index" json:"quotationId"`
	Position    int       `gorm:"not null" json:"position"`
	Description string    `gorm:"type:text;not null" json:"description"`
	Unit        string    `gorm:"type:varchar(50);not null" json:"unit"`
	Quantity    float64   `gorm:"type:decimal(15,2);not null" json:"quantity"`
	UnitPrice   float64   `gorm:"type:decimal(15,2);not null" json:"unitPrice"`
	Subtotal    float64   `gorm:"type:decimal(15,2);not null" json:"subtotal"`
}

func (QuotationLine) TableName() string { return "quotation_lines" }

type Quotation struct {
	LeadID                *uuid.UUID      `gorm:"type:uuid;index" json:"leadId,omitempty"`
	CustomerID            *uuid.UUID      `gorm:"type:uuid;index" json:"customerId,omitempty"`
	CustomerPOID          *uuid.UUID      `gorm:"type:uuid;index" json:"customerPoId,omitempty"`
	CustomerPONumber      string          `gorm:"type:varchar(100)" json:"customerPoNumber,omitempty"`
	PaymentTermID         *uuid.UUID      `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTerm           string          `gorm:"type:varchar(100)" json:"paymentTerm,omitempty"`
	TaxRateID             *uuid.UUID      `gorm:"type:uuid;index" json:"taxRateId,omitempty"`
	VATRate               float64         `gorm:"type:decimal(5,2);default:0" json:"vatRate"`
	VATAmount             float64         `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	VATExempt             bool            `gorm:"default:false" json:"vatExempt"`
	Lines                 []QuotationLine `gorm:"foreignKey:QuotationID" json:"lines"`
	types.BaseEntity
	CompanyID             *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID              *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	QuotationNumber       string     `gorm:"type:varchar(50);not null;index" json:"quotationNumber"`
	CustomerName          string     `gorm:"type:varchar(255);not null" json:"customerName"`
	TotalAmount           float64    `gorm:"type:decimal(15,2);not null" json:"totalAmount"`
	Currency              string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	SaleType              string     `gorm:"type:varchar(16);default:'local';index" json:"saleType"`
	Status                string     `gorm:"type:varchar(50);default:'Sent'" json:"status"`
	ValidUntil            string     `gorm:"type:varchar(50)" json:"validUntil"`
	Notes                 string     `gorm:"type:text" json:"notes,omitempty"`
	CancellationReason    string     `gorm:"type:text" json:"cancellationReason,omitempty"`
	ParentQuotationID     *uuid.UUID `gorm:"type:uuid;index" json:"parentQuotationId,omitempty"`
	ParentQuotationNumber string     `gorm:"type:varchar(50)" json:"parentQuotationNumber,omitempty"`
	RevisionNumber        int        `gorm:"default:0" json:"revisionNumber"`
	IsSuperseded          bool       `gorm:"default:false;index" json:"isSuperseded"`
	CreatedByID           *uuid.UUID `gorm:"type:uuid;index" json:"createdById,omitempty"`
	CreatedByName         string     `gorm:"type:varchar(150)" json:"createdByName,omitempty"`
}

func (Quotation) TableName() string {
	return "quotations"
}

type CustomerPOLine struct {
	types.BaseEntity
	CustomerPOID uuid.UUID  `gorm:"type:uuid;not null;index" json:"customerPoId"`
	ProductID    *uuid.UUID `gorm:"type:uuid;index" json:"productId,omitempty"`
	ProductName  string     `gorm:"type:varchar(255);not null" json:"productName"`
	Unit         string     `gorm:"type:varchar(50);not null;default:'pcs'" json:"unit"`
	Quantity     float64    `gorm:"type:decimal(15,2);not null" json:"quantity"`
	UnitPrice    float64    `gorm:"type:decimal(15,2);not null;default:0" json:"unitPrice"`
	Subtotal     float64    `gorm:"type:decimal(15,2);not null;default:0" json:"subtotal"`
	Notes        string     `gorm:"type:text" json:"notes,omitempty"`
}

func (CustomerPOLine) TableName() string { return "customer_po_lines" }

type CustomerPO struct {
	types.BaseEntity
	CompanyID      *uuid.UUID       `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID       *uuid.UUID       `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	PoNumber       string           `gorm:"type:varchar(100);not null;index" json:"poNumber"`
	CustomerID     *uuid.UUID       `gorm:"type:uuid;index" json:"customerId,omitempty"`
	CustomerName   string           `gorm:"type:varchar(255);not null" json:"customerName"`
	PaymentTermID  *uuid.UUID       `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTerm    string           `gorm:"type:varchar(100)" json:"paymentTerm,omitempty"`
	TaxRateID      *uuid.UUID       `gorm:"type:uuid;index" json:"taxRateId,omitempty"`
	VATRate        float64          `gorm:"type:decimal(5,2);default:0" json:"vatRate"`
	VATAmount      float64          `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	PoDate         string           `gorm:"type:varchar(20)" json:"poDate"`
	Attachment     string           `gorm:"type:text" json:"attachment,omitempty"`
	Currency       string           `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	TotalAmount    float64          `gorm:"type:decimal(15,2);not null;default:0" json:"totalAmount"`
	Status         string           `gorm:"type:varchar(50);default:'Pending'" json:"status"` // Pending | Agreed | Negotiating | Cancelled
	CreatedByEmail string           `gorm:"type:varchar(255);default:''" json:"createdByEmail,omitempty"`
	Notes              string           `gorm:"type:text" json:"notes,omitempty"`
	QuotationID        *uuid.UUID       `gorm:"type:uuid;index" json:"quotationId,omitempty"`
	QuotationNumber    string           `gorm:"type:varchar(100)" json:"quotationNumber,omitempty"`
	TradeInvoiceID     *uuid.UUID       `gorm:"type:uuid;index" json:"tradeInvoiceId,omitempty"`
	TradeInvoiceNumber string           `gorm:"type:varchar(100)" json:"tradeInvoiceNumber,omitempty"`
	Lines              []CustomerPOLine `gorm:"foreignKey:CustomerPOID;constraint:OnDelete:CASCADE" json:"lines"`
}

func (CustomerPO) TableName() string { return "customer_pos" }

type Invoice struct {
	types.BaseEntity
	CompanyID     *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID      *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	InvoiceNumber string     `gorm:"type:varchar(50);not null;index" json:"invoiceNumber"`
	CustomerID    *uuid.UUID `gorm:"type:uuid;index" json:"customerId,omitempty"`
	CustomerName  string     `gorm:"type:varchar(255);not null" json:"customerName"`
	PaymentTermID *uuid.UUID `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTerm   string     `gorm:"type:varchar(100)" json:"paymentTerm,omitempty"`
	TaxRateID     *uuid.UUID `gorm:"type:uuid;index" json:"taxRateId,omitempty"`
	InvoiceDate   string     `gorm:"type:varchar(50)" json:"invoiceDate"`
	DueDate       string     `gorm:"type:varchar(50)" json:"dueDate"`
	TotalAmount   float64    `gorm:"type:decimal(15,2);not null" json:"totalAmount"`
	// Subtotal is the amount before adjustments; TotalAmount is the final
	// billed total = Subtotal - DiscountAmount + AdditionalCost + RoundingAmount.
	// Legacy rows have all four adjustment columns at 0 and TotalAmount alone.
	Subtotal       float64 `gorm:"type:decimal(15,2);default:0" json:"subtotal"`
	DiscountAmount float64 `gorm:"type:decimal(15,2);default:0" json:"discountAmount"`
	AdditionalCost float64 `gorm:"type:decimal(15,2);default:0" json:"additionalCost"`
	EMKLCost       float64 `gorm:"type:decimal(15,2);default:0" json:"emklCost"`
	FreightCost    float64 `gorm:"type:decimal(15,2);default:0" json:"freightCost"`
	TransportCost  float64 `gorm:"type:decimal(15,2);default:0" json:"transportCost"`
	RoundingAmount float64 `gorm:"type:decimal(15,2);default:0" json:"roundingAmount"`
	// PPN (VAT). TaxBase is the DPP (subtotal - discount + additional cost);
	// DPPOtherValue is the 11/12 "nilai lain" base when VATOtherValueBase is
	// set. TotalAmount includes VATAmount. All zero for invoices without PPN.
	TaxBase           float64 `gorm:"type:decimal(15,2);default:0" json:"taxBase"`
	DPPOtherValue     float64 `gorm:"type:decimal(15,2);default:0" json:"dppOtherValue"`
	VATRate           float64 `gorm:"type:decimal(5,2);default:0" json:"vatRate"`
	VATOtherValueBase bool    `gorm:"default:false" json:"vatOtherValueBase"`
	VATAmount         float64 `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	PaidAmount        float64 `gorm:"type:decimal(15,2);not null;default:0" json:"paidAmount"`
	// CreditedAmount is the value of goods returned against this invoice
	// (sales returns / nota retur); the amount still owed is
	// TotalAmount - CreditedAmount - PaidAmount.
	CreditedAmount float64 `gorm:"type:decimal(15,2);not null;default:0" json:"creditedAmount"`
	Currency       string  `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate   float64 `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	BaseTotal      float64 `gorm:"type:decimal(18,2);default:0" json:"baseTotal"`
	SaleType       string  `gorm:"type:varchar(16);default:'local';index" json:"saleType"`
	Status          string     `gorm:"type:varchar(50);default:'draft'" json:"status"`
	CreatedByEmail  string     `gorm:"type:varchar(150)" json:"createdByEmail,omitempty"`
	ApprovedByID    *uuid.UUID `gorm:"type:uuid;index" json:"approvedById,omitempty"`
	ApprovedByName  string     `gorm:"type:varchar(150)" json:"approvedByName,omitempty"`
	ApprovedAt      *time.Time `json:"approvedAt,omitempty"`
	RejectionReason string     `gorm:"type:text" json:"rejectionReason,omitempty"`
	// SalesOrderID optionally links this invoice back to the Sales Order it
	// was billed against. Nil for invoices that predate this field or that
	// were never tied to a specific order - both remain fully valid.
	SalesOrderID    *uuid.UUID `gorm:"type:uuid;index" json:"salesOrderId,omitempty"`
	BankAccountID   *uuid.UUID `gorm:"type:uuid;index" json:"bankAccountId,omitempty"`
	ShippingCourier string     `gorm:"type:varchar(150)" json:"shippingCourier,omitempty"`
	Notes           string     `gorm:"type:text" json:"notes,omitempty"`
}

func (Invoice) TableName() string {
	return "sales_invoices"
}

type Delivery struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID  *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	// SalesOrderID is the validated FK to the originating Sales Order -
	// picked from a real dropdown on the frontend, never typed free-text.
	// SONumber is kept in sync from the order for display/backwards
	// compatibility with older deliveries that predate this field. One
	// Sales Order may have many Deliveries (partial shipments) - see
	// usecase.CreateDelivery, which validates each line's quantity against
	// what the order still has left to ship across every prior Delivery.
	SalesOrderID   *uuid.UUID `gorm:"type:uuid;index" json:"salesOrderId,omitempty"`
	DeliveryNumber string     `gorm:"type:varchar(50);not null;index" json:"deliveryNumber"`
	SONumber       string     `gorm:"type:varchar(50)" json:"soNumber"`
	CustomerName   string     `gorm:"type:varchar(255);not null" json:"customerName"`
	DeliveryDate   string     `gorm:"type:varchar(50)" json:"deliveryDate"`
	Carrier        string     `gorm:"type:varchar(255)" json:"carrier"`
	Status         string     `gorm:"type:varchar(50);default:'processing'" json:"status"`
	TrackingNumber string     `gorm:"type:varchar(100)" json:"trackingNumber,omitempty"`
	// ShippingCost is what the carrier charged the company for this delivery. It
	// is set once and booked as a delivery expense; ShippingPaid says whether it
	// was settled in cash (true) or left owing to the carrier (false).
	ShippingCost         float64        `gorm:"type:decimal(15,2);default:0" json:"shippingCost"`
	EMKLCost             float64        `gorm:"type:decimal(15,2);default:0" json:"emklCost"`
	FreightCost          float64        `gorm:"type:decimal(15,2);default:0" json:"freightCost"`
	TransportCost        float64        `gorm:"type:decimal(15,2);default:0" json:"transportCost"`
	Currency             string         `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate         float64        `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	ShippingPaid         bool           `gorm:"default:false" json:"shippingPaid"`
	ContainerChecklistID *uuid.UUID     `gorm:"type:uuid;index" json:"containerChecklistId,omitempty"`
	CCODocumentNo        string         `gorm:"type:varchar(50);index" json:"ccoDocumentNo,omitempty"`
	ContainerNumber      string         `gorm:"type:varchar(100)" json:"containerNumber,omitempty"`
	SealNumber           string         `gorm:"type:varchar(100)" json:"sealNumber,omitempty"`
	DriverName           string         `gorm:"type:varchar(150)" json:"driverName,omitempty"`
	VehicleLicensePlate  string         `gorm:"type:varchar(50)" json:"vehicleLicensePlate,omitempty"`
	Lines                []DeliveryLine `gorm:"foreignKey:DeliveryID" json:"lines,omitempty"`
}

// ContainerChecklistRef is a lightweight read-only snapshot of a QC
// Container Checklist (CCO) record used when creating a Delivery / Surat Jalan.
type ContainerChecklistRef struct {
	ID                  uuid.UUID
	DocumentNo          string
	CheckDate           string
	DriverName          string
	TransporterCompany  string
	VehicleLicensePlate string
	ContainerNumber     string
	SealNumber          string
	OverallDecision     string
	DocumentStatus      string
}

func (Delivery) TableName() string {
	return "sales_deliveries"
}

// DeliveryLine records how much of one Sales Order line this particular
// Delivery ships. A Sales Order line's total shipped quantity is the sum of
// its DeliveryLine rows across every Delivery for that order.
type DeliveryLine struct {
	types.BaseEntity
	DeliveryID uuid.UUID `gorm:"type:uuid;not null;index" json:"deliveryId"`
	ProductID  uuid.UUID `gorm:"type:uuid;not null;index" json:"productId"`
	BatchNo    string    `gorm:"type:varchar(100);index" json:"batchNo,omitempty"`
	Quantity   float64   `gorm:"type:decimal(15,2);not null" json:"quantity"`
}

func (DeliveryLine) TableName() string {
	return "sales_delivery_lines"
}

// SalesDownPayment is an advance payment collected from a customer against a
// Sales Order, recorded before the final Sales Invoice. Mirrors
// procurement's PurchaseDownPayment for symmetry between the two flows.
type SalesDownPayment struct {
	types.BaseEntity
	CompanyID     *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID      *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	DPNumber          string     `gorm:"type:varchar(50);not null;index" json:"dpNumber"`
	SalesOrderID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"salesOrderId"`
	CustomerName      string     `gorm:"type:varchar(255);not null" json:"customerName"`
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

func (SalesDownPayment) TableName() string {
	return "sales_down_payments"
}

// SalesReturn is a return of previously delivered goods (see Delivery) back
// from the customer - damaged, wrong items, etc.
type SalesReturn struct {
	types.BaseEntity
	CompanyID    *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	ReturnNo     string     `gorm:"type:varchar(50);not null;index" json:"returnNo"`
	DeliveryID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"deliveryId"`
	CustomerName string     `gorm:"type:varchar(255);not null" json:"customerName"`
	ReturnDate   string     `gorm:"type:varchar(50)" json:"returnDate"`
	Reason       string     `gorm:"type:varchar(255)" json:"reason"`
	Status       string     `gorm:"type:varchar(50);default:'draft'" json:"status"` // draft | completed
	TotalAmount  float64    `gorm:"type:decimal(15,2);default:0" json:"totalAmount"`
	// Credit note (nota retur) booked against the order's invoices: the part
	// of the return that was invoiced, split into revenue and PPN, and the
	// cost of the goods put back in stock.
	CreditedAmount float64           `gorm:"type:decimal(15,2);default:0" json:"creditedAmount"`
	VATAmount      float64           `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	CostAmount     float64           `gorm:"type:decimal(15,2);default:0" json:"costAmount"`
	Currency       string            `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate   float64           `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	Lines          []SalesReturnLine `gorm:"foreignKey:SalesReturnID" json:"lines,omitempty"`
}

func (SalesReturn) TableName() string {
	return "sales_returns"
}

type SalesReturnLine struct {
	types.BaseEntity
	SalesReturnID uuid.UUID `gorm:"type:uuid;not null;index" json:"salesReturnId"`
	ProductID     uuid.UUID `gorm:"type:uuid;not null;index" json:"productId"`
	Quantity      float64   `gorm:"type:decimal(15,2);not null" json:"quantity"`
	UnitPrice     float64   `gorm:"type:decimal(15,2);default:0" json:"unitPrice"`
	Subtotal      float64   `gorm:"type:decimal(15,2);default:0" json:"subtotal"`
}

func (SalesReturnLine) TableName() string {
	return "sales_return_lines"
}

// BillingTerm is one instalment of a Sales Order's billing schedule (termin):
// a share of the order to be invoiced by a due date. Invoicing a term creates a
// sub-invoice linked to the order and records it here.
type BillingTerm struct {
	types.BaseEntity
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	SalesOrderID uuid.UUID  `gorm:"type:uuid;not null;index" json:"salesOrderId"`
	Seq          int        `gorm:"not null" json:"seq"`
	Label        string     `gorm:"type:varchar(100);not null" json:"label"`
	Percent      float64    `gorm:"type:decimal(6,3);not null" json:"percent"`
	Amount       float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	Currency     string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	DueDate      string     `gorm:"type:varchar(10)" json:"dueDate"`
	InvoiceID    *uuid.UUID `gorm:"type:uuid;index" json:"invoiceId,omitempty"`
	Status       string     `gorm:"type:varchar(20);not null;default:'scheduled'" json:"status"` // scheduled | invoiced
}

func (BillingTerm) TableName() string { return "sales_billing_terms" }

type SalesRepository interface {
	// GetLastSalePrice is the unit price this customer was last sold the product at
	// (0 when never sold), used to prefill the price on a new order/PI.
	GetLastSalePrice(ctx context.Context, customerName string, productID uuid.UUID) (float64, error)
	// Order revision history
	CreateOrderRevision(ctx context.Context, rev *SalesOrderRevision) error
	ListOrderRevisions(ctx context.Context, orderID uuid.UUID) ([]SalesOrderRevision, error)

	// Billing schedule (termin)
	ReplaceBillingTerms(ctx context.Context, orderID uuid.UUID, terms []BillingTerm) error
	ListBillingTerms(ctx context.Context, orderID uuid.UUID) ([]BillingTerm, error)
	GetBillingTerm(ctx context.Context, id uuid.UUID) (*BillingTerm, error)
	UpdateBillingTerm(ctx context.Context, t *BillingTerm) error

	CreateOrder(ctx context.Context, order *SalesOrder) error
	GetOrderByID(ctx context.Context, id uuid.UUID) (*SalesOrder, error)
	UpdateOrder(ctx context.Context, order *SalesOrder) error
	// UpdateOrderWithLines is UpdateOrder plus a full replace of the order's
	// line items (delete then recreate), for editing an order's contents -
	// UpdateOrder alone leaves stale/removed line rows behind since a plain
	// Save never deletes association rows missing from the slice.
	UpdateOrderWithLines(ctx context.Context, order *SalesOrder) error
	OrderInUse(ctx context.Context, id uuid.UUID) (bool, error)
	DeleteOrder(ctx context.Context, id uuid.UUID) error
	ListOrders(ctx context.Context, query types.PaginationQuery) ([]SalesOrder, int64, error)
	CountOrders(ctx context.Context) (int64, error)

	CreateQuotation(ctx context.Context, quo *Quotation) error
	GetQuotationByID(ctx context.Context, id uuid.UUID) (*Quotation, error)
	UpdateQuotation(ctx context.Context, quo *Quotation) error
	ListQuotations(ctx context.Context, query types.PaginationQuery) ([]Quotation, int64, error)

	CreateInvoice(ctx context.Context, inv *Invoice) error
	GetInvoiceByID(ctx context.Context, id uuid.UUID) (*Invoice, error)
	ListInvoices(ctx context.Context, query types.PaginationQuery) ([]Invoice, int64, error)
	UpdateInvoice(ctx context.Context, inv *Invoice) error

	CreateDelivery(ctx context.Context, d *Delivery) error
	GetDeliveryByID(ctx context.Context, id uuid.UUID) (*Delivery, error)
	UpdateDelivery(ctx context.Context, d *Delivery) error
	ListDeliveries(ctx context.Context, query types.PaginationQuery) ([]Delivery, int64, error)
	// ListDeliveriesByOrderID returns every Delivery (with lines) already
	// recorded against one Sales Order, so CreateDelivery can sum what has
	// already shipped per product before accepting a new one.
	ListDeliveriesByOrderID(ctx context.Context, orderID uuid.UUID) ([]Delivery, error)
	GetContainerChecklistRef(ctx context.Context, id uuid.UUID) (*ContainerChecklistRef, error)

	// Sales down payments
	CreateDownPayment(ctx context.Context, dp *SalesDownPayment) error
	GetDownPaymentByID(ctx context.Context, id uuid.UUID) (*SalesDownPayment, error)
	UpdateDownPayment(ctx context.Context, dp *SalesDownPayment) error
	ListDownPayments(ctx context.Context, query types.PaginationQuery) ([]SalesDownPayment, int64, error)

	// Sales returns
	CreateSalesReturn(ctx context.Context, r *SalesReturn) error
	GetSalesReturnByID(ctx context.Context, id uuid.UUID) (*SalesReturn, error)
	ListSalesReturns(ctx context.Context, query types.PaginationQuery) ([]SalesReturn, int64, error)
	ListSalesReturnsByDelivery(ctx context.Context, deliveryID uuid.UUID) ([]SalesReturn, error)
	// ListInvoicesByOrder returns the invoices billed against one order, oldest first.
	ListInvoicesByOrder(ctx context.Context, orderID uuid.UUID) ([]Invoice, error)

	// Customer POs (PO Masuk)
	CreateCustomerPO(ctx context.Context, po *CustomerPO) error
	GetCustomerPOByID(ctx context.Context, id uuid.UUID) (*CustomerPO, error)
	UpdateCustomerPO(ctx context.Context, po *CustomerPO) error
	ListCustomerPOs(ctx context.Context, query types.PaginationQuery) ([]CustomerPO, int64, error)
	DeleteCustomerPO(ctx context.Context, id uuid.UUID) error
}
