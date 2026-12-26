package domain

import (
	"errors"
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// SalesOrderRevision is the snapshot of a Sales Order *before* a revision was
// applied, so every earlier version stays available for later analysis.
type SalesOrderRevision struct {
	types.BaseEntity
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	SalesOrderID uuid.UUID  `gorm:"type:uuid;not null;index" json:"salesOrderId"`
	Revision     int        `gorm:"not null" json:"revision"` // the revision number this snapshot was REPLACED by
	ChangedBy    string     `gorm:"type:varchar(255)" json:"changedBy"`
	Reason       string     `gorm:"type:varchar(500)" json:"reason"`
	TotalAmount  float64    `gorm:"type:decimal(15,2)" json:"totalAmount"`
	LinesJSON    string     `gorm:"type:text" json:"linesJson"` // []SalesOrderLine as JSON
}

func (SalesOrderRevision) TableName() string { return "sales_order_revisions" }

// Trade invoice kinds: Proforma Invoice (sent before shipment / payment) and
// Commercial Invoice (the export billing document).
const (
	TradeKindPI = "PI"
	TradeKindCI = "CI"
	// TradeKindSC is the Sales Contract. It works like a PI (Sales Order, CI) but
	// has its own running number.
	TradeKindSC = "SC"
)

// IsContractKind reports whether kind agrees a sale before billing (PI or SC).
func IsContractKind(kind string) bool { return kind == TradeKindPI || kind == TradeKindSC }

const (
	TradeStatusDraft     = "draft"
	TradeStatusIssued    = "issued"
	TradeStatusCancelled = "cancelled"
)

// TradeInvoice is a PI or CI. It is created from a Quotation / Sales Order (a CI
// may also be created from its PI) and is managed by superadmin only.
type TradeInvoice struct {
	types.BaseEntity
	CompanyID           *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID            *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Kind                string     `gorm:"type:varchar(2);not null;index" json:"kind"`
	Number              string     `gorm:"type:varchar(50);not null;index" json:"number"`
	SalesOrderID        *uuid.UUID `gorm:"type:uuid;index" json:"salesOrderId,omitempty"`
	QuotationID         *uuid.UUID `gorm:"type:uuid;index" json:"quotationId,omitempty"`
	QuotationNumber     string     `gorm:"type:varchar(100)" json:"quotationNumber,omitempty"`
	CustomerPOID        *uuid.UUID `gorm:"type:uuid;index" json:"customerPoId,omitempty"`
	ParentID            *uuid.UUID `gorm:"type:uuid;index" json:"parentId,omitempty"` // PI this CI was made from
	ParentNumber        string     `gorm:"type:varchar(50)" json:"parentNumber,omitempty"`
	CustomerID          *uuid.UUID `gorm:"type:uuid;index" json:"customerId,omitempty"`
	CustomerName        string     `gorm:"type:varchar(255);not null" json:"customerName"`
	ContactPerson       string     `gorm:"type:varchar(150)" json:"contactPerson,omitempty"`
	ContactPhone        string     `gorm:"type:varchar(50)" json:"contactPhone,omitempty"`
	BankAccountID       *uuid.UUID `gorm:"type:uuid;index" json:"bankAccountId,omitempty"`
	// CustomerPO* reference the incoming PO (PO Masuk) the customer issued to us;
	// a PI is normally raised straight from it, before any Sales Order exists.
	CustomerPONumber     string `gorm:"type:varchar(100)" json:"customerPoNumber,omitempty"`
	CustomerPOAttachment string `gorm:"type:text" json:"customerPoAttachment,omitempty"`
	// DPPercent/DPAmount: the down payment this PI asks for (e.g. 50%).
	DPPercent           float64    `gorm:"type:decimal(5,2);default:0" json:"dpPercent"`
	DPAmount            float64    `gorm:"type:decimal(15,2);default:0" json:"dpAmount"`
	BillingAddr         string     `gorm:"type:text" json:"billingAddress,omitempty"`
	ShippingAddr        string     `gorm:"type:text" json:"shippingAddress,omitempty"`
	Currency            string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate        float64    `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	BaseTotal           float64    `gorm:"type:decimal(18,2);default:0" json:"baseTotal"`
	SaleType            string     `gorm:"type:varchar(16);default:'local';index" json:"saleType"`
	IssueDate           string     `gorm:"type:varchar(10)" json:"issueDate"`
	PaymentTermID       *uuid.UUID `gorm:"type:uuid;index" json:"paymentTermId,omitempty"`
	PaymentTerm         string     `gorm:"type:varchar(100)" json:"paymentTerm,omitempty"`
	TaxRateID           *uuid.UUID `gorm:"type:uuid;index" json:"taxRateId,omitempty"`
	DeliveryTermID      *uuid.UUID `gorm:"type:uuid;index" json:"deliveryTermId,omitempty"`
	Incoterm            string     `gorm:"type:varchar(100)" json:"incoterm,omitempty"`
	ShipmentSchedule    string     `gorm:"type:varchar(150)" json:"shipmentSchedule,omitempty"`
	PortOfLoading       string     `gorm:"type:varchar(150)" json:"portOfLoading,omitempty"`
	Destination         string     `gorm:"type:varchar(150)" json:"destination,omitempty"`
	AdditionalCostLabel string     `gorm:"type:varchar(100)" json:"additionalCostLabel,omitempty"`
	AdditionalCost      float64    `gorm:"type:decimal(15,2);default:0" json:"additionalCost"`
	EMKLCost            float64    `gorm:"type:decimal(15,2);default:0" json:"emklCost"`
	FreightCost         float64    `gorm:"type:decimal(15,2);default:0" json:"freightCost"`
	TransportCost       float64    `gorm:"type:decimal(15,2);default:0" json:"transportCost"`
	GrossWeightKg       float64    `gorm:"type:decimal(15,2);default:0" json:"grossWeightKg"`
	Notes               string     `gorm:"type:text" json:"notes,omitempty"`
	// VATExempt turns PPN off (export). When false, VATRate (default 11) applies.
	VATExempt bool               `gorm:"default:false" json:"vatExempt"`
	VATRate   float64            `gorm:"type:decimal(5,2);default:11" json:"vatRate"`
	Subtotal  float64            `gorm:"type:decimal(15,2);default:0" json:"subtotal"`
	VATAmount float64            `gorm:"type:decimal(15,2);default:0" json:"vatAmount"`
	Total     float64            `gorm:"type:decimal(15,2);default:0" json:"total"`
	Status        string             `gorm:"type:varchar(20);default:'draft';index" json:"status"`
	CreatedByID   *uuid.UUID         `gorm:"type:uuid;index" json:"createdById,omitempty"`
	CreatedByName string             `gorm:"type:varchar(150)" json:"createdByName,omitempty"`
	IssuedBy      string             `gorm:"type:varchar(255)" json:"issuedBy,omitempty"`
	IssuedByID    *uuid.UUID         `gorm:"type:uuid;index" json:"issuedById,omitempty"`
	IssuedByName  string             `gorm:"type:varchar(150)" json:"issuedByName,omitempty"`
	IssuedAt      *time.Time         `json:"issuedAt,omitempty"`
	Lines         []TradeInvoiceLine `gorm:"foreignKey:TradeInvoiceID" json:"lines,omitempty"`
}

// ErrTradeInvoiceInUse means another document still points at the invoice.
var ErrTradeInvoiceInUse = errors.New("trade invoice is referenced by another document")

func (TradeInvoice) TableName() string { return "sales_trade_invoices" }

type TradeInvoiceLine struct {
	types.BaseEntity
	TradeInvoiceID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"tradeInvoiceId"`
	ProductID       *uuid.UUID `gorm:"type:uuid;index" json:"productId,omitempty"`
	ItemCode        string     `gorm:"type:varchar(100)" json:"itemCode,omitempty"`
	Description     string     `gorm:"type:text" json:"description"`
	CountryOfOrigin string     `gorm:"type:varchar(100)" json:"countryOfOrigin,omitempty"`
	HSCode          string     `gorm:"type:varchar(50)" json:"hsCode,omitempty"`
	NetWeightKg     float64    `gorm:"type:decimal(15,2);default:0" json:"netWeightKg"`
	Unit            string     `gorm:"type:varchar(50)" json:"unit"`
	Quantity        float64    `gorm:"type:decimal(15,2);not null" json:"quantity"`
	UnitPrice       float64    `gorm:"type:decimal(15,2);not null" json:"unitPrice"`
	Subtotal        float64    `gorm:"type:decimal(15,2);not null" json:"subtotal"`
}

func (TradeInvoiceLine) TableName() string { return "sales_trade_invoice_lines" }

type TradeInvoiceRepository interface {
	Create(ctx context.Context, t *TradeInvoice) error
	GetByID(ctx context.Context, id uuid.UUID) (*TradeInvoice, error)
	Update(ctx context.Context, t *TradeInvoice) error
	ReplaceLines(ctx context.Context, tradeInvoiceID uuid.UUID, lines []TradeInvoiceLine) error
	List(ctx context.Context, kind string, query types.PaginationQuery) ([]TradeInvoice, int64, error)
	CountByKind(ctx context.Context, kind string) (int64, error)
	Delete(ctx context.Context, id uuid.UUID) error
}
