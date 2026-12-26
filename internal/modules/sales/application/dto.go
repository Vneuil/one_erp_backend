package application

import (
	"time"

	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/google/uuid"
)

type SalesOrderLineDTO struct {
	ProductID uuid.UUID `json:"productId"`
	Quantity  float64   `json:"quantity"`
	UnitPrice float64   `json:"unitPrice"`
}

type CreateSalesOrderDTO struct {
	OrderNumber           string      `json:"orderNumber"`
	CustomerID            *uuid.UUID  `json:"customerId,omitempty"`
	CustomerName          string      `json:"customerName"`
	TotalAmount           float64     `json:"totalAmount"`
	Currency              string      `json:"currency"`
	ExchangeRate          float64     `json:"exchangeRate,omitempty"`
	SaleType              string      `json:"saleType,omitempty"`
	EMKLCost              float64     `json:"emklCost,omitempty"`
	FreightCost           float64     `json:"freightCost,omitempty"`
	TransportCost         float64     `json:"transportCost,omitempty"`
	Channel               string      `json:"channel"`
	PaymentStatus         string      `json:"paymentStatus"`
	PaymentTermID         *uuid.UUID  `json:"paymentTermId,omitempty"`
	PaymentTerm           string      `json:"paymentTerm,omitempty"`
	DueDate               string      `json:"dueDate,omitempty"`
	TaxRateID             *uuid.UUID  `json:"taxRateId,omitempty"`
	VATRate               float64     `json:"vatRate,omitempty"`
	VATAmount             float64     `json:"vatAmount,omitempty"`
	Status                string      `json:"status"`
	CustomerPONumber      string  `json:"customerPoNumber,omitempty"`
	CustomerPOAttachment  string  `json:"customerPoAttachment,omitempty"`
	DPPaid                bool    `json:"dpPaid"`
	DPPercent             float64 `json:"dpPercent"`
	DPAmount              float64 `json:"dpAmount"`
	InvoiceDocType        string  `json:"invoiceDocType,omitempty"`
	InvoiceDocAttachment  string  `json:"invoiceDocAttachment,omitempty"`
	InvoiceDocNumber      string  `json:"invoiceDocNumber,omitempty"`
	ShippingAddress       string  `json:"shippingAddress,omitempty"`
	ShippingCourier       string  `json:"shippingCourier,omitempty"`
	DeliveryDate          string  `json:"deliveryDate,omitempty"`
	PackagingAvailability string  `json:"packagingAvailability,omitempty"`
	COAStatus             string  `json:"coaStatus,omitempty"`
	ProductionStatus      string  `json:"productionStatus,omitempty"`
	VATExempt             bool    `json:"vatExempt"`
	// WarehouseID + Lines are optional. When both are set, stock for each
	// line is deducted from this warehouse - see usecase.CreateOrder.
	WarehouseID *uuid.UUID          `json:"warehouseId,omitempty"`
	Lines       []SalesOrderLineDTO `json:"lines,omitempty"`
	// MarketplacePlatform/MarketplaceOrderID are set only by the marketplace
	// sync use case (see internal/modules/marketplace) to tag orders created
	// from a synced marketplace order. Left empty for normal orders.
	MarketplacePlatform string `json:"marketplacePlatform,omitempty"`
	MarketplaceOrderID  string `json:"marketplaceOrderId,omitempty"`
}

// UpdateSalesOrderDTO carries the editable fields of an existing Sales
// Order: customer name and line items. Stock is not re-adjusted when lines
// change - see usecase.UpdateOrder for why - so this is meant for orders
// whose stock effect either never happened (quotation conversions, which
// carry no warehouse) or is corrected separately.
type UpdateSalesOrderDTO struct {
	CustomerID            *uuid.UUID          `json:"customerId,omitempty"`
	CustomerName          string              `json:"customerName"`
	PaymentTermID         *uuid.UUID          `json:"paymentTermId,omitempty"`
	PaymentTerm           *string             `json:"paymentTerm,omitempty"`
	DueDate               *string             `json:"dueDate,omitempty"`
	TaxRateID             *uuid.UUID          `json:"taxRateId,omitempty"`
	VATRate               *float64            `json:"vatRate,omitempty"`
	VATAmount             *float64            `json:"vatAmount,omitempty"`
	CustomerPONumber      *string             `json:"customerPoNumber,omitempty"`
	CustomerPOAttachment  *string  `json:"customerPoAttachment,omitempty"`
	DPPaid                *bool    `json:"dpPaid,omitempty"`
	DPPercent             *float64 `json:"dpPercent,omitempty"`
	DPAmount              *float64 `json:"dpAmount,omitempty"`
	InvoiceDocType        *string  `json:"invoiceDocType,omitempty"`
	InvoiceDocAttachment  *string  `json:"invoiceDocAttachment,omitempty"`
	InvoiceDocNumber      *string  `json:"invoiceDocNumber,omitempty"`
	ShippingAddress       *string  `json:"shippingAddress,omitempty"`
	ShippingCourier       *string  `json:"shippingCourier,omitempty"`
	DeliveryDate          *string  `json:"deliveryDate,omitempty"`
	PackagingAvailability *string  `json:"packagingAvailability,omitempty"`
	COAStatus             *string  `json:"coaStatus,omitempty"`
	ProductionStatus      *string  `json:"productionStatus,omitempty"`
	VATExempt             *bool    `json:"vatExempt,omitempty"`
	SaleType              *string  `json:"saleType,omitempty"`
	ExchangeRate          *float64 `json:"exchangeRate,omitempty"`
	EMKLCost              *float64 `json:"emklCost,omitempty"`
	FreightCost           *float64 `json:"freightCost,omitempty"`
	TransportCost         *float64 `json:"transportCost,omitempty"`
	// RevisionReason is required when the line items change on an order that has
	// already left draft: the previous version is kept in the revision history.
	RevisionReason string              `json:"revisionReason,omitempty"`
	Lines          []SalesOrderLineDTO `json:"lines"`
}

// SalesApprovalActionDTO carries the acting user's identity when approving
// or rejecting a Sales Order that may be routed through modules/approval,
// mirroring procurement's ApprovalActionDTO.
type SalesApprovalActionDTO struct {
	ActorName string `json:"actorName"`
	ActorRole string `json:"actorRole"`
	Comments  string `json:"comments"`
}

// AttachInvoiceDocDTO carries the CI/PI document metadata and attachment key
// when an approved Sales Order is updated with its mandatory invoice document.
type AttachInvoiceDocDTO struct {
	InvoiceDocType       string `json:"invoiceDocType"`
	InvoiceDocNumber     string `json:"invoiceDocNumber,omitempty"`
	InvoiceDocAttachment string `json:"invoiceDocAttachment"`
}

type SalesOrderLineResponseDTO struct {
	ID        uuid.UUID `json:"id"`
	ProductID uuid.UUID `json:"productId"`
	Quantity  float64   `json:"quantity"`
	UnitPrice float64   `json:"unitPrice"`
	Subtotal  float64   `json:"subtotal"`
}

type SalesOrderResponseDTO struct {
	ID                    uuid.UUID `json:"id"`
	OrderNumber           string    `json:"orderNumber"`
	CustomerID            *uuid.UUID `json:"customerId,omitempty"`
	CustomerName          string    `json:"customerName"`
	TotalAmount           float64   `json:"totalAmount"`
	Currency              string    `json:"currency"`
	ExchangeRate          float64   `json:"exchangeRate"`
	BaseAmount            float64   `json:"baseAmount"`
	SaleType              string    `json:"saleType"`
	EMKLCost              float64   `json:"emklCost"`
	FreightCost           float64   `json:"freightCost"`
	TransportCost         float64   `json:"transportCost"`
	Status                string    `json:"status"`
	CreatedByEmail        string    `json:"createdByEmail,omitempty"`
	PaymentStatus         string    `json:"paymentStatus"`
	PaymentTermID         *uuid.UUID `json:"paymentTermId,omitempty"`
	PaymentTerm           string    `json:"paymentTerm,omitempty"`
	DueDate               string    `json:"dueDate,omitempty"`
	TaxRateID             *uuid.UUID `json:"taxRateId,omitempty"`
	VATRate               float64   `json:"vatRate"`
	VATAmount             float64   `json:"vatAmount"`
	Channel               string    `json:"channel"`
	OrderDate             string    `json:"orderDate"`
	CustomerPONumber      string    `json:"customerPoNumber,omitempty"`
	CustomerPOAttachment  string    `json:"customerPoAttachment,omitempty"`
	DPPaid                bool      `json:"dpPaid"`
	DPPercent             float64   `json:"dpPercent"`
	DPAmount              float64   `json:"dpAmount"`
	InvoiceDocType        string    `json:"invoiceDocType,omitempty"`
	InvoiceDocAttachment  string    `json:"invoiceDocAttachment,omitempty"`
	InvoiceDocNumber      string    `json:"invoiceDocNumber,omitempty"`
	ShippingAddress       string    `json:"shippingAddress,omitempty"`
	ShippingCourier       string    `json:"shippingCourier,omitempty"`
	DeliveryDate          string    `json:"deliveryDate,omitempty"`
	PackagingAvailability string    `json:"packagingAvailability"`
	COAStatus             string    `json:"coaStatus"`
	ProductionStatus      string    `json:"productionStatus"`
	VATExempt             bool      `json:"vatExempt"`
	// PricesHidden is true when the amounts were blanked for a caller who may not see prices.
	PricesHidden    bool                        `json:"pricesHidden,omitempty"`
	Revision        int                         `json:"revision"`
	RejectionReason string                      `json:"rejectionReason,omitempty"`
	RejectedBy      string                      `json:"rejectedBy,omitempty"`
	RejectedAt      *time.Time                  `json:"rejectedAt,omitempty"`
	WarehouseID     *uuid.UUID                  `json:"warehouseId,omitempty"`
	Lines           []SalesOrderLineResponseDTO `json:"lines,omitempty"`
	CreatedAt       time.Time                   `json:"createdAt"`
}

type QuotationLineDTO struct {
	ProductID   *uuid.UUID `json:"productId"`
	Description string     `json:"description"`
	Unit        string     `json:"unit"`
	Quantity    float64    `json:"quantity"`
	UnitPrice   float64    `json:"unitPrice"`
}

type CreateQuotationDTO struct {
	LeadID                *uuid.UUID         `json:"leadId"`
	CustomerID            *uuid.UUID         `json:"customerId,omitempty"`
	CustomerPOID          *uuid.UUID         `json:"customerPoId,omitempty"`
	CustomerPONumber      string             `json:"customerPoNumber,omitempty"`
	PaymentTermID         *uuid.UUID         `json:"paymentTermId,omitempty"`
	PaymentTerm           string             `json:"paymentTerm,omitempty"`
	TaxRateID             *uuid.UUID         `json:"taxRateId,omitempty"`
	VATRate               float64            `json:"vatRate,omitempty"`
	VATAmount             float64            `json:"vatAmount,omitempty"`
	VATExempt             bool               `json:"vatExempt,omitempty"`
	Lines                 []QuotationLineDTO `json:"lines"`
	QuotationNumber       string             `json:"quotationNumber"`
	CustomerName          string             `json:"customerName"`
	TotalAmount           float64            `json:"totalAmount"`
	Currency              string             `json:"currency,omitempty"`
	ValidUntil            string             `json:"validUntil"`
	Notes                 string             `json:"notes,omitempty"`
	ParentQuotationID     *uuid.UUID         `json:"parentQuotationId,omitempty"`
	ParentQuotationNumber string             `json:"parentQuotationNumber,omitempty"`
	RevisionNumber        int                `json:"revisionNumber,omitempty"`
}

// UpdateQuotationDTO carries the editable fields of an existing, not-yet-converted
// Quotation. LeadID is intentionally omitted - the linked CRM lead cannot be
// changed after creation, only the customer's items and validity.
type UpdateQuotationDTO struct {
	CustomerID            *uuid.UUID         `json:"customerId,omitempty"`
	CustomerPOID          *uuid.UUID         `json:"customerPoId,omitempty"`
	CustomerPONumber      string             `json:"customerPoNumber,omitempty"`
	PaymentTermID         *uuid.UUID         `json:"paymentTermId,omitempty"`
	PaymentTerm           string             `json:"paymentTerm,omitempty"`
	TaxRateID             *uuid.UUID         `json:"taxRateId,omitempty"`
	VATRate               *float64           `json:"vatRate,omitempty"`
	VATAmount             *float64           `json:"vatAmount,omitempty"`
	VATExempt             *bool              `json:"vatExempt,omitempty"`
	Lines                 []QuotationLineDTO `json:"lines"`
	CustomerName          string             `json:"customerName"`
	Currency              string             `json:"currency,omitempty"`
	ValidUntil            string             `json:"validUntil"`
	Status                string             `json:"status,omitempty"`
	Notes                 string             `json:"notes,omitempty"`
	IsSuperseded          *bool              `json:"isSuperseded,omitempty"`
	ParentQuotationID     *uuid.UUID         `json:"parentQuotationId,omitempty"`
	ParentQuotationNumber string             `json:"parentQuotationNumber,omitempty"`
	RevisionNumber        *int               `json:"revisionNumber,omitempty"`
}

type QuotationResponseDTO struct {
	LeadID                *uuid.UUID             `json:"leadId,omitempty"`
	CustomerID            *uuid.UUID             `json:"customerId,omitempty"`
	CustomerPOID          *uuid.UUID             `json:"customerPoId,omitempty"`
	CustomerPONumber      string                 `json:"customerPoNumber,omitempty"`
	PaymentTermID         *uuid.UUID             `json:"paymentTermId,omitempty"`
	PaymentTerm           string                 `json:"paymentTerm,omitempty"`
	TaxRateID             *uuid.UUID             `json:"taxRateId,omitempty"`
	VATRate               float64                `json:"vatRate"`
	VATAmount             float64                `json:"vatAmount"`
	VATExempt             bool                   `json:"vatExempt"`
	Lines                 []domain.QuotationLine `json:"lines"`
	ID                    uuid.UUID              `json:"id"`
	QuotationNumber       string                 `json:"quotationNumber"`
	CustomerName          string                 `json:"customerName"`
	TotalAmount           float64                `json:"totalAmount"`
	Currency              string                 `json:"currency"`
	Status                string                 `json:"status"`
	ValidUntil            string                 `json:"validUntil"`
	Notes                 string                 `json:"notes,omitempty"`
	CancellationReason    string                 `json:"cancellationReason,omitempty"`
	ParentQuotationID     *uuid.UUID             `json:"parentQuotationId,omitempty"`
	ParentQuotationNumber string                 `json:"parentQuotationNumber,omitempty"`
	RevisionNumber        int                    `json:"revisionNumber"`
	IsSuperseded          bool                   `json:"isSuperseded"`
	CreatedByID           *uuid.UUID             `json:"createdById,omitempty"`
	CreatedByName         string                 `json:"createdByName,omitempty"`
	CreatedAt             time.Time              `json:"createdAt"`
}

type CustomerPOLineDTO struct {
	ID          *uuid.UUID `json:"id,omitempty"`
	ProductID   *uuid.UUID `json:"productId,omitempty"`
	ProductName string     `json:"productName"`
	Unit        string     `json:"unit"`
	Quantity    float64    `json:"quantity"`
	UnitPrice   float64    `json:"unitPrice"`
	Subtotal    float64    `json:"subtotal"`
	Notes       string     `json:"notes,omitempty"`
}

type CreateCustomerPODTO struct {
	PoNumber      string              `json:"poNumber"`
	CustomerID    *uuid.UUID          `json:"customerId,omitempty"`
	CustomerName  string              `json:"customerName"`
	PaymentTermID *uuid.UUID          `json:"paymentTermId,omitempty"`
	PaymentTerm   string              `json:"paymentTerm,omitempty"`
	TaxRateID     *uuid.UUID          `json:"taxRateId,omitempty"`
	VATRate       float64             `json:"vatRate,omitempty"`
	VATAmount     float64             `json:"vatAmount,omitempty"`
	PoDate        string              `json:"poDate"`
	Attachment    string              `json:"attachment,omitempty"`
	Currency      string              `json:"currency,omitempty"`
	Notes         string              `json:"notes,omitempty"`
	Lines         []CustomerPOLineDTO `json:"lines"`
}

type UpdateCustomerPODTO struct {
	PoNumber      *string             `json:"poNumber"`
	CustomerID    *uuid.UUID          `json:"customerId,omitempty"`
	CustomerName  string              `json:"customerName"`
	PaymentTermID *uuid.UUID          `json:"paymentTermId,omitempty"`
	PaymentTerm   string              `json:"paymentTerm,omitempty"`
	TaxRateID     *uuid.UUID          `json:"taxRateId,omitempty"`
	VATRate       *float64            `json:"vatRate,omitempty"`
	VATAmount     *float64            `json:"vatAmount,omitempty"`
	PoDate        string              `json:"poDate"`
	Attachment    string              `json:"attachment,omitempty"`
	Currency      string              `json:"currency,omitempty"`
	Notes         string              `json:"notes,omitempty"`
	Status        string              `json:"status,omitempty"`
	Lines         []CustomerPOLineDTO `json:"lines"`
}

type CustomerPOResponseDTO struct {
	ID                 uuid.UUID               `json:"id"`
	PoNumber           string                  `json:"poNumber"`
	CustomerID         *uuid.UUID              `json:"customerId,omitempty"`
	CustomerName       string                  `json:"customerName"`
	PaymentTermID      *uuid.UUID              `json:"paymentTermId,omitempty"`
	PaymentTerm        string                  `json:"paymentTerm,omitempty"`
	TaxRateID          *uuid.UUID              `json:"taxRateId,omitempty"`
	VATRate            float64                 `json:"vatRate"`
	VATAmount          float64                 `json:"vatAmount"`
	PoDate             string                  `json:"poDate"`
	Attachment         string                  `json:"attachment,omitempty"`
	Currency           string                  `json:"currency"`
	TotalAmount        float64                 `json:"totalAmount"`
	Status             string                  `json:"status"`
	CreatedByEmail     string                  `json:"createdByEmail,omitempty"`
	Notes              string                  `json:"notes,omitempty"`
	QuotationID        *uuid.UUID              `json:"quotationId,omitempty"`
	QuotationNumber    string                  `json:"quotationNumber,omitempty"`
	TradeInvoiceID     *uuid.UUID              `json:"tradeInvoiceId,omitempty"`
	TradeInvoiceNumber string                  `json:"tradeInvoiceNumber,omitempty"`
	Lines              []domain.CustomerPOLine `json:"lines"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
}

func ToCustomerPOResponse(p *domain.CustomerPO) *CustomerPOResponseDTO {
	if p == nil {
		return nil
	}
	return &CustomerPOResponseDTO{
		ID:                 p.ID,
		PoNumber:           p.PoNumber,
		CustomerID:         p.CustomerID,
		CustomerName:       p.CustomerName,
		PaymentTermID:      p.PaymentTermID,
		PaymentTerm:        p.PaymentTerm,
		TaxRateID:          p.TaxRateID,
		VATRate:            p.VATRate,
		VATAmount:          p.VATAmount,
		PoDate:             p.PoDate,
		Attachment:         p.Attachment,
		Currency:           p.Currency,
		TotalAmount:        p.TotalAmount,
		Status:             p.Status,
		CreatedByEmail:     p.CreatedByEmail,
		Notes:              p.Notes,
		QuotationID:        p.QuotationID,
		QuotationNumber:    p.QuotationNumber,
		TradeInvoiceID:     p.TradeInvoiceID,
		TradeInvoiceNumber: p.TradeInvoiceNumber,
		Lines:              p.Lines,
		CreatedAt:          p.CreatedAt,
		UpdatedAt:          p.UpdatedAt,
	}
}

func ToCustomerPOResponseList(pos []domain.CustomerPO) []CustomerPOResponseDTO {
	res := make([]CustomerPOResponseDTO, len(pos))
	for i := range pos {
		res[i] = *ToCustomerPOResponse(&pos[i])
	}
	return res
}

func ToSalesOrderResponse(o *domain.SalesOrder) *SalesOrderResponseDTO {
	if o == nil {
		return nil
	}
	lines := make([]SalesOrderLineResponseDTO, len(o.Lines))
	for i, l := range o.Lines {
		lines[i] = SalesOrderLineResponseDTO{ID: l.ID, ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Subtotal: l.Subtotal}
	}
	return &SalesOrderResponseDTO{
		ID:                    o.ID,
		OrderNumber:           o.OrderNumber,
		CustomerID:            o.CustomerID,
		CustomerName:          o.CustomerName,
		TotalAmount:           o.TotalAmount,
		Currency:              o.Currency,
		ExchangeRate:          o.ExchangeRate,
		BaseAmount:            o.BaseAmount,
		SaleType:              o.SaleType,
		EMKLCost:              o.EMKLCost,
		FreightCost:           o.FreightCost,
		TransportCost:         o.TransportCost,
		Status:                o.Status,
		CreatedByEmail:        o.CreatedByEmail,
		PaymentStatus:         o.PaymentStatus,
		PaymentTermID:         o.PaymentTermID,
		PaymentTerm:           o.PaymentTerm,
		DueDate:               o.DueDate,
		TaxRateID:             o.TaxRateID,
		VATRate:               o.VATRate,
		VATAmount:             o.VATAmount,
		Channel:               o.Channel,
		OrderDate:             o.OrderDate,
		CustomerPONumber:      o.CustomerPONumber,
		CustomerPOAttachment:  o.CustomerPOAttachment,
		DPPaid:                o.DPPaid,
		DPPercent:             o.DPPercent,
		DPAmount:              o.DPAmount,
		InvoiceDocType:        o.InvoiceDocType,
		InvoiceDocAttachment:  o.InvoiceDocAttachment,
		InvoiceDocNumber:      o.InvoiceDocNumber,
		ShippingAddress:       o.ShippingAddress,
		ShippingCourier:       o.ShippingCourier,
		DeliveryDate:          o.DeliveryDate,
		PackagingAvailability: o.PackagingAvailability,
		COAStatus:             o.COAStatus,
		ProductionStatus:      o.ProductionStatus,
		VATExempt:             o.VATExempt,
		Revision:              o.Revision,
		RejectionReason:       o.RejectionReason,
		RejectedBy:            o.RejectedBy,
		RejectedAt:            o.RejectedAt,
		WarehouseID:           o.WarehouseID,
		Lines:                 lines,
		CreatedAt:             o.CreatedAt,
	}
}

func ToSalesOrderResponseList(orders []domain.SalesOrder) []SalesOrderResponseDTO {
	result := make([]SalesOrderResponseDTO, len(orders))
	for i, o := range orders {
		result[i] = *ToSalesOrderResponse(&o)
	}
	return result
}

func ToQuotationResponse(q *domain.Quotation) *QuotationResponseDTO {
	if q == nil {
		return nil
	}
	return &QuotationResponseDTO{
		ID:                    q.ID,
		QuotationNumber:       q.QuotationNumber,
		LeadID:                q.LeadID,
		CustomerID:            q.CustomerID,
		CustomerPOID:          q.CustomerPOID,
		CustomerPONumber:      q.CustomerPONumber,
		PaymentTermID:         q.PaymentTermID,
		PaymentTerm:           q.PaymentTerm,
		TaxRateID:             q.TaxRateID,
		VATRate:               q.VATRate,
		VATAmount:             q.VATAmount,
		VATExempt:             q.VATExempt,
		Lines:                 q.Lines,
		CustomerName:          q.CustomerName,
		TotalAmount:           q.TotalAmount,
		Currency:              q.Currency,
		Status:                q.Status,
		ValidUntil:            q.ValidUntil,
		Notes:                 q.Notes,
		CancellationReason:    q.CancellationReason,
		ParentQuotationID:     q.ParentQuotationID,
		ParentQuotationNumber: q.ParentQuotationNumber,
		RevisionNumber:        q.RevisionNumber,
		IsSuperseded:          q.IsSuperseded,
		CreatedByID:           q.CreatedByID,
		CreatedByName:         q.CreatedByName,
		CreatedAt:             q.CreatedAt,
	}
}

func ToQuotationResponseList(quotations []domain.Quotation) []QuotationResponseDTO {
	result := make([]QuotationResponseDTO, len(quotations))
	for i, q := range quotations {
		result[i] = *ToQuotationResponse(&q)
	}
	return result
}

type CreateInvoiceDTO struct {
	InvoiceNumber string     `json:"invoiceNumber"`
	CustomerID    *uuid.UUID `json:"customerId,omitempty"`
	CustomerName  string     `json:"customerName"`
	PaymentTermID *uuid.UUID `json:"paymentTermId,omitempty"`
	PaymentTerm   string     `json:"paymentTerm,omitempty"`
	TaxRateID     *uuid.UUID `json:"taxRateId,omitempty"`
	// TotalAmount is the invoice amount before adjustments. With none of the
	// fields below it is also the final total (the original behaviour).
	TotalAmount     float64 `json:"totalAmount"`
	DiscountPercent float64 `json:"discountPercent"`
	DiscountAmount  float64 `json:"discountAmount"`
	AdditionalCost  float64 `json:"additionalCost"`
	EMKLCost        float64 `json:"emklCost"`
	FreightCost     float64 `json:"freightCost"`
	TransportCost   float64 `json:"transportCost"`
	SaleType        string  `json:"saleType,omitempty"`
	// RoundTo rounds the final total to this step (e.g. 100 or 1000); 0 = off.
	RoundTo float64 `json:"roundTo"`
	// ApplyVAT adds PPN on top of the amount after discount and additional
	// cost. VATRate 0 means the statutory rate (12%); VATOtherValueBase
	// defaults to true (DPP nilai lain 11/12, effective 11%).
	ApplyVAT          bool    `json:"applyVat"`
	VATRate           float64 `json:"vatRate"`
	VATOtherValueBase *bool   `json:"vatOtherValueBase,omitempty"`
	InvoiceDate       string  `json:"invoiceDate,omitempty"`
	DueDate           string  `json:"dueDate"`
	Currency          string  `json:"currency,omitempty"`
	ExchangeRate      float64 `json:"exchangeRate,omitempty"`
	// SalesOrderID is optional - when supplied it must reference a real
	// Sales Order, but an invoice can still be created without one so
	// existing callers/invoices keep working unchanged.
	SalesOrderID    *uuid.UUID `json:"salesOrderId,omitempty"`
	BankAccountID   *uuid.UUID `json:"bankAccountId,omitempty"`
	ShippingCourier string     `json:"shippingCourier,omitempty"`
	Notes           string     `json:"notes,omitempty"`
	// TargetTotal absorbs a sub-unit PPN rounding difference so billing terms
	// add up to the order exactly. Set internally, never by API clients.
	TargetTotal float64 `json:"-"`
}

type UpdateInvoiceDTO = CreateInvoiceDTO

type RecordSalesPaymentDTO struct {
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

type InvoicePaymentItemDTO struct {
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

type InvoiceResponseDTO struct {
	ID                uuid.UUID  `json:"id"`
	InvoiceNumber     string     `json:"invoiceNumber"`
	CustomerID        *uuid.UUID `json:"customerId,omitempty"`
	CustomerName      string     `json:"customerName"`
	PaymentTermID     *uuid.UUID `json:"paymentTermId,omitempty"`
	PaymentTerm       string     `json:"paymentTerm,omitempty"`
	TaxRateID         *uuid.UUID `json:"taxRateId,omitempty"`
	InvoiceDate       string     `json:"invoiceDate"`
	DueDate           string     `json:"dueDate"`
	Currency          string     `json:"currency"`
	ExchangeRate      float64    `json:"exchangeRate"`
	BaseTotal         float64    `json:"baseTotal"`
	TotalAmount       float64    `json:"totalAmount"`
	Subtotal          float64    `json:"subtotal"`
	DiscountAmount    float64    `json:"discountAmount"`
	AdditionalCost    float64    `json:"additionalCost"`
	EMKLCost          float64    `json:"emklCost"`
	FreightCost       float64    `json:"freightCost"`
	TransportCost     float64    `json:"transportCost"`
	SaleType          string     `json:"saleType"`
	RoundingAmount    float64    `json:"roundingAmount"`
	TaxBase           float64    `json:"taxBase"`
	DPPOtherValue     float64    `json:"dppOtherValue"`
	VATRate           float64    `json:"vatRate"`
	VATOtherValueBase bool       `json:"vatOtherValueBase"`
	VATAmount         float64    `json:"vatAmount"`
	PaidAmount        float64    `json:"paidAmount"`
	CreditedAmount    float64    `json:"creditedAmount"`
	Outstanding       float64    `json:"outstanding"`
	Status            string     `json:"status"`
	CreatedByEmail    string     `json:"createdByEmail,omitempty"`
	ApprovedByID      *uuid.UUID `json:"approvedById,omitempty"`
	ApprovedByName    string     `json:"approvedByName,omitempty"`
	ApprovedAt        *time.Time `json:"approvedAt,omitempty"`
	RejectionReason   string     `json:"rejectionReason,omitempty"`
	SalesOrderID      *uuid.UUID `json:"salesOrderId,omitempty"`
	BankAccountID     *uuid.UUID `json:"bankAccountId,omitempty"`
	ShippingCourier   string     `json:"shippingCourier,omitempty"`
	Notes             string     `json:"notes,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
}

func ToInvoiceResponse(inv *domain.Invoice) *InvoiceResponseDTO {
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
	return &InvoiceResponseDTO{
		ID: inv.ID, InvoiceNumber: inv.InvoiceNumber, CustomerID: inv.CustomerID, CustomerName: inv.CustomerName,
		PaymentTermID: inv.PaymentTermID, PaymentTerm: inv.PaymentTerm, TaxRateID: inv.TaxRateID,
		InvoiceDate: inv.InvoiceDate, DueDate: inv.DueDate, Currency: curr, ExchangeRate: rate, BaseTotal: baseTotal,
		TotalAmount: inv.TotalAmount,
		Subtotal: inv.Subtotal, DiscountAmount: inv.DiscountAmount, AdditionalCost: inv.AdditionalCost,
		EMKLCost: inv.EMKLCost, FreightCost: inv.FreightCost, TransportCost: inv.TransportCost,
		SaleType: inv.SaleType, RoundingAmount: inv.RoundingAmount,
		TaxBase: inv.TaxBase, DPPOtherValue: inv.DPPOtherValue, VATRate: inv.VATRate, VATOtherValueBase: inv.VATOtherValueBase, VATAmount: inv.VATAmount,
		PaidAmount: inv.PaidAmount, CreditedAmount: inv.CreditedAmount, Outstanding: inv.TotalAmount - inv.CreditedAmount - inv.PaidAmount,
		Status: inv.Status, CreatedByEmail: inv.CreatedByEmail,
		ApprovedByID: inv.ApprovedByID, ApprovedByName: inv.ApprovedByName, ApprovedAt: inv.ApprovedAt,
		RejectionReason: inv.RejectionReason,
		SalesOrderID: inv.SalesOrderID, BankAccountID: inv.BankAccountID, ShippingCourier: inv.ShippingCourier, Notes: inv.Notes, CreatedAt: inv.CreatedAt,
	}
}

func ToInvoiceResponseList(invoices []domain.Invoice) []InvoiceResponseDTO {
	result := make([]InvoiceResponseDTO, len(invoices))
	for i, inv := range invoices {
		result[i] = *ToInvoiceResponse(&inv)
	}
	return result
}

type DeliveryLineDTO struct {
	ProductID uuid.UUID `json:"productId"`
	BatchNo   string    `json:"batchNo,omitempty"`
	Quantity  float64   `json:"quantity"`
}

type CreateDeliveryDTO struct {
	// SalesOrderID is the real Sales Order this delivery fulfills, picked
	// from a dropdown on the frontend (see soNumber below for legacy
	// free-text support).
	SalesOrderID         uuid.UUID  `json:"salesOrderId"`
	ContainerChecklistID *uuid.UUID `json:"containerChecklistId,omitempty"`
	// SONumber is retained for backwards compatibility with any caller
	// still posting the legacy free-text field, but it is ignored whenever
	// SalesOrderID is supplied - the order's real number is used instead.
	SONumber     string `json:"soNumber"`
	CustomerName string `json:"customerName"`
	Carrier      string `json:"carrier"`
	DeliveryDate string `json:"deliveryDate"`
	// Lines is how much of each of the order's own products this delivery
	// ships. Required - see usecase.CreateDelivery, which rejects any line
	// whose product isn't on the order or whose quantity would push that
	// product's total shipped-to-date over what the order itself has.
	Lines []DeliveryLineDTO `json:"lines"`
}

type DeliveryResponseDTO struct {
	ID             uuid.UUID             `json:"id"`
	DeliveryNumber string                `json:"deliveryNumber"`
	SalesOrderID   *uuid.UUID            `json:"salesOrderId,omitempty"`
	SONumber       string                `json:"soNumber"`
	CustomerName   string                `json:"customerName"`
	DeliveryDate   string                `json:"deliveryDate"`
	Carrier        string                `json:"carrier"`
	Status         string                `json:"status"`
	TrackingNumber string                `json:"trackingNumber,omitempty"`
	ShippingCost         float64               `json:"shippingCost"`
	EMKLCost             float64               `json:"emklCost"`
	FreightCost          float64               `json:"freightCost"`
	TransportCost        float64               `json:"transportCost"`
	Currency             string                `json:"currency"`
	ExchangeRate         float64               `json:"exchangeRate"`
	ShippingPaid         bool                  `json:"shippingPaid"`
	ContainerChecklistID *uuid.UUID            `json:"containerChecklistId,omitempty"`
	CCODocumentNo        string                `json:"ccoDocumentNo,omitempty"`
	ContainerNumber      string                `json:"containerNumber,omitempty"`
	SealNumber           string                `json:"sealNumber,omitempty"`
	DriverName           string                `json:"driverName,omitempty"`
	VehicleLicensePlate  string                `json:"vehicleLicensePlate,omitempty"`
	Lines                []domain.DeliveryLine `json:"lines,omitempty"`
	CreatedAt            time.Time             `json:"createdAt"`
}

func ToDeliveryResponse(d *domain.Delivery) *DeliveryResponseDTO {
	if d == nil {
		return nil
	}
	return &DeliveryResponseDTO{
		ID: d.ID, DeliveryNumber: d.DeliveryNumber, SalesOrderID: d.SalesOrderID, SONumber: d.SONumber, CustomerName: d.CustomerName,
		DeliveryDate: d.DeliveryDate, Carrier: d.Carrier, Status: d.Status, TrackingNumber: d.TrackingNumber,
		ShippingCost: d.ShippingCost, EMKLCost: d.EMKLCost, FreightCost: d.FreightCost, TransportCost: d.TransportCost,
		Currency: d.Currency, ExchangeRate: d.ExchangeRate, ShippingPaid: d.ShippingPaid,
		ContainerChecklistID: d.ContainerChecklistID, CCODocumentNo: d.CCODocumentNo,
		ContainerNumber: d.ContainerNumber, SealNumber: d.SealNumber,
		DriverName: d.DriverName, VehicleLicensePlate: d.VehicleLicensePlate,
		Lines: d.Lines, CreatedAt: d.CreatedAt,
	}
}

func ToDeliveryResponseList(deliveries []domain.Delivery) []DeliveryResponseDTO {
	result := make([]DeliveryResponseDTO, len(deliveries))
	for i, d := range deliveries {
		result[i] = *ToDeliveryResponse(&d)
	}
	return result
}

// Sales down payments

type CreateSalesDownPaymentDTO struct {
	SalesOrderID      uuid.UUID  `json:"salesOrderId"`
	CustomerName      string     `json:"customerName"`
	Amount            float64    `json:"amount"`
	Currency          string     `json:"currency,omitempty"`
	ExchangeRate      float64    `json:"exchangeRate,omitempty"`
	CashBankAccountID *uuid.UUID `json:"cashBankAccountId,omitempty"`
	PaymentDate       string     `json:"paymentDate"`
	PaymentMethod     string     `json:"paymentMethod"`
	ReferenceNo       string     `json:"referenceNo,omitempty"`
	Notes             string     `json:"notes"`
}

type SalesDownPaymentResponseDTO struct {
	ID                uuid.UUID  `json:"id"`
	DPNumber          string     `json:"dpNumber"`
	SalesOrderID      uuid.UUID  `json:"salesOrderId"`
	SalesOrderNumber  string     `json:"salesOrderNumber,omitempty"`
	CustomerName      string     `json:"customerName"`
	Amount            float64    `json:"amount"`
	AppliedAmount     float64    `json:"appliedAmount"`
	RemainingAmount   float64    `json:"remainingAmount"`
	Currency          string     `json:"currency"`
	ExchangeRate      float64    `json:"exchangeRate"`
	BaseAmount        float64    `json:"baseAmount"`
	CashBankAccountID *uuid.UUID `json:"cashBankAccountId,omitempty"`
	PaymentDate       string     `json:"paymentDate"`
	PaymentMethod     string     `json:"paymentMethod"`
	Status            string     `json:"status"`
	Notes             string     `json:"notes,omitempty"`
	CreatedAt         time.Time  `json:"createdAt"`
}

func ToSalesDownPaymentResponse(dp *domain.SalesDownPayment, soNumber string) *SalesDownPaymentResponseDTO {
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
	return &SalesDownPaymentResponseDTO{
		ID: dp.ID, DPNumber: dp.DPNumber, SalesOrderID: dp.SalesOrderID, SalesOrderNumber: soNumber,
		CustomerName: dp.CustomerName, Amount: dp.Amount, AppliedAmount: dp.AppliedAmount,
		RemainingAmount: dp.Amount - dp.AppliedAmount, Currency: curr, ExchangeRate: rate, BaseAmount: baseAmt,
		CashBankAccountID: dp.CashBankAccountID, PaymentDate: dp.PaymentDate, PaymentMethod: dp.PaymentMethod,
		Status: dp.Status, Notes: dp.Notes, CreatedAt: dp.CreatedAt,
	}
}

// ApplySalesDownPaymentDTO applies a down payment to a target invoice,
// reducing its outstanding balance by the down payment's amount.
type ApplySalesDownPaymentDTO struct {
	InvoiceID uuid.UUID `json:"invoiceId"`
}

func ToSalesDownPaymentResponseList(items []domain.SalesDownPayment, soNumbers map[uuid.UUID]string) []SalesDownPaymentResponseDTO {
	result := make([]SalesDownPaymentResponseDTO, len(items))
	for i, dp := range items {
		result[i] = *ToSalesDownPaymentResponse(&dp, soNumbers[dp.SalesOrderID])
	}
	return result
}

// Sales returns

type SalesReturnLineDTO struct {
	ProductID uuid.UUID `json:"productId"`
	Quantity  float64   `json:"quantity"`
	UnitPrice float64   `json:"unitPrice"`
}

type CreateSalesReturnDTO struct {
	DeliveryID uuid.UUID            `json:"deliveryId"`
	ReturnDate string               `json:"returnDate"`
	Reason     string               `json:"reason"`
	Lines      []SalesReturnLineDTO `json:"lines"`
}

type SalesReturnLineResponseDTO struct {
	ID        uuid.UUID `json:"id"`
	ProductID uuid.UUID `json:"productId"`
	Quantity  float64   `json:"quantity"`
	UnitPrice float64   `json:"unitPrice"`
	Subtotal  float64   `json:"subtotal"`
}

type SalesReturnResponseDTO struct {
	ID             uuid.UUID                    `json:"id"`
	ReturnNo       string                       `json:"returnNo"`
	DeliveryID     uuid.UUID                    `json:"deliveryId"`
	CustomerName   string                       `json:"customerName"`
	ReturnDate     string                       `json:"returnDate"`
	Reason         string                       `json:"reason"`
	Status         string                       `json:"status"`
	TotalAmount    float64                      `json:"totalAmount"`
	CreditedAmount float64                      `json:"creditedAmount"`
	VATAmount      float64                      `json:"vatAmount"`
	CostAmount     float64                      `json:"costAmount"`
	Currency       string                       `json:"currency"`
	ExchangeRate   float64                      `json:"exchangeRate"`
	Lines          []SalesReturnLineResponseDTO `json:"lines,omitempty"`
	CreatedAt      time.Time                    `json:"createdAt"`
}

func ToSalesReturnResponse(r *domain.SalesReturn) *SalesReturnResponseDTO {
	if r == nil {
		return nil
	}
	lines := make([]SalesReturnLineResponseDTO, len(r.Lines))
	for i, l := range r.Lines {
		lines[i] = SalesReturnLineResponseDTO{
			ID: l.ID, ProductID: l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice, Subtotal: l.Subtotal,
		}
	}
	return &SalesReturnResponseDTO{
		ID: r.ID, ReturnNo: r.ReturnNo, DeliveryID: r.DeliveryID, CustomerName: r.CustomerName,
		ReturnDate: r.ReturnDate, Reason: r.Reason, Status: r.Status, TotalAmount: r.TotalAmount,
		CreditedAmount: r.CreditedAmount, VATAmount: r.VATAmount, CostAmount: r.CostAmount,
		Currency: r.Currency, ExchangeRate: r.ExchangeRate, Lines: lines, CreatedAt: r.CreatedAt,
	}
}

func ToSalesReturnResponseList(items []domain.SalesReturn) []SalesReturnResponseDTO {
	result := make([]SalesReturnResponseDTO, len(items))
	for i, r := range items {
		result[i] = *ToSalesReturnResponse(&r)
	}
	return result
}

// ShippingCostDTO records what the carrier charged for a delivery.
type ShippingCostDTO struct {
	Amount         float64 `json:"amount"`
	EMKLCost       float64 `json:"emklCost,omitempty"`
	FreightCost    float64 `json:"freightCost,omitempty"`
	TransportCost  float64 `json:"transportCost,omitempty"`
	Currency       string  `json:"currency,omitempty"`
	ExchangeRate   float64 `json:"exchangeRate,omitempty"`
	Carrier        string  `json:"carrier"`
	TrackingNumber string  `json:"trackingNumber"`
	// PaidNow books the cost against cash; otherwise it is owed to the carrier.
	PaidNow bool `json:"paidNow"`
}
