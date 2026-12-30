package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	productDomain "github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// DefaultTradeVATRate is the PPN applied to a PI/CI unless it is switched off (export).
const DefaultTradeVATRate = 11.0

type TradeLineDTO struct {
	ProductID       *uuid.UUID `json:"productId,omitempty"`
	ItemCode        string     `json:"itemCode,omitempty"`
	Description     string     `json:"description"`
	CountryOfOrigin string     `json:"countryOfOrigin,omitempty"`
	HSCode          string     `json:"hsCode,omitempty"`
	NetWeightKg     float64    `json:"netWeightKg,omitempty"`
	Unit            string     `json:"unit"`
	Quantity        float64    `json:"quantity"`
	UnitPrice       float64    `json:"unitPrice"`
}

func (l *TradeLineDTO) UnmarshalJSON(data []byte) error {
	type Alias TradeLineDTO
	aux := struct {
		ProductID *string `json:"productId,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(l),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.ProductID != nil && strings.TrimSpace(*aux.ProductID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*aux.ProductID))
		if err != nil {
			return fmt.Errorf("invalid productId: %w", err)
		}
		l.ProductID = &id
	} else {
		l.ProductID = nil
	}
	return nil
}

// CreateTradeInvoiceDTO creates a PI/CI. At most one source may be given: a Sales
// Order, a Quotation, or (for a CI) the PI it is made from. With no source the
// document is raised directly from the customer's incoming PO (the usual PI flow:
// PO Masuk -> PI -> DP -> Sales Order), and customerName + lines are required.
// Lines, when supplied, override the ones copied from the source.
type CreateTradeInvoiceDTO struct {
	Kind                 string         `json:"kind"` // PI | SC | CI
	SalesOrderID         *uuid.UUID     `json:"salesOrderId,omitempty"`
	QuotationID          *uuid.UUID     `json:"quotationId,omitempty"`
	QuotationNumber      string         `json:"quotationNumber,omitempty"`
	CustomerPOID         *uuid.UUID     `json:"customerPoId,omitempty"`
	ParentID             *uuid.UUID     `json:"parentId,omitempty"`
	CustomerID           *uuid.UUID     `json:"customerId,omitempty"`
	CustomerName         string         `json:"customerName,omitempty"`
	ContactPerson        string         `json:"contactPerson,omitempty"`
	ContactPhone         string         `json:"contactPhone,omitempty"`
	BankAccountID        *uuid.UUID     `json:"bankAccountId,omitempty"`
	CustomerPONumber     string         `json:"customerPoNumber,omitempty"`
	CustomerPOAttachment string         `json:"customerPoAttachment,omitempty"`
	DPPercent            float64        `json:"dpPercent,omitempty"`
	BillingAddress       string         `json:"billingAddress,omitempty"`
	ShippingAddress      string         `json:"shippingAddress,omitempty"`
	Currency             string         `json:"currency,omitempty"`
	IssueDate            string         `json:"issueDate,omitempty"`
	PaymentTermID        *uuid.UUID     `json:"paymentTermId,omitempty"`
	PaymentTerm          string         `json:"paymentTerm,omitempty"`
	TaxRateID            *uuid.UUID     `json:"taxRateId,omitempty"`
	VATRate              *float64       `json:"vatRate,omitempty"`
	DeliveryTermID       *uuid.UUID     `json:"deliveryTermId,omitempty"`
	Incoterm             string         `json:"incoterm,omitempty"`
	ShipmentSchedule     string         `json:"shipmentSchedule,omitempty"`
	PortOfLoading        string         `json:"portOfLoading,omitempty"`
	Destination          string         `json:"destination,omitempty"`
	AdditionalCostLabel  string         `json:"additionalCostLabel,omitempty"`
	AdditionalCost  float64 `json:"additionalCost"`
	EMKLCost        float64 `json:"emklCost"`
	FreightCost     float64 `json:"freightCost"`
	TransportCost   float64 `json:"transportCost"`
	SaleType        string  `json:"saleType,omitempty"`
	ExchangeRate    float64 `json:"exchangeRate,omitempty"`
	GrossWeightKg   float64 `json:"grossWeightKg,omitempty"`
	Notes                string         `json:"notes,omitempty"`
	VATExempt            *bool          `json:"vatExempt,omitempty"`
	Lines                []TradeLineDTO `json:"lines,omitempty"`
}

func (dto *CreateTradeInvoiceDTO) UnmarshalJSON(data []byte) error {
	type Alias CreateTradeInvoiceDTO
	aux := struct {
		SalesOrderID  *string `json:"salesOrderId,omitempty"`
		QuotationID   *string `json:"quotationId,omitempty"`
		CustomerPOID  *string `json:"customerPoId,omitempty"`
		ParentID      *string `json:"parentId,omitempty"`
		CustomerID    *string `json:"customerId,omitempty"`
		BankAccountID *string `json:"bankAccountId,omitempty"`
		PaymentTermID  *string `json:"paymentTermId,omitempty"`
		TaxRateID      *string `json:"taxRateId,omitempty"`
		DeliveryTermID *string `json:"deliveryTermId,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(dto),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	parseOptionalUUID := func(s *string) (*uuid.UUID, error) {
		if s == nil || strings.TrimSpace(*s) == "" {
			return nil, nil
		}
		id, err := uuid.Parse(strings.TrimSpace(*s))
		if err != nil {
			return nil, err
		}
		return &id, nil
	}
	var err error
	if dto.SalesOrderID, err = parseOptionalUUID(aux.SalesOrderID); err != nil {
		return fmt.Errorf("invalid salesOrderId: %w", err)
	}
	if dto.QuotationID, err = parseOptionalUUID(aux.QuotationID); err != nil {
		return fmt.Errorf("invalid quotationId: %w", err)
	}
	if dto.CustomerPOID, err = parseOptionalUUID(aux.CustomerPOID); err != nil {
		return fmt.Errorf("invalid customerPoId: %w", err)
	}
	if dto.ParentID, err = parseOptionalUUID(aux.ParentID); err != nil {
		return fmt.Errorf("invalid parentId: %w", err)
	}
	if dto.CustomerID, err = parseOptionalUUID(aux.CustomerID); err != nil {
		return fmt.Errorf("invalid customerId: %w", err)
	}
	if dto.BankAccountID, err = parseOptionalUUID(aux.BankAccountID); err != nil {
		return fmt.Errorf("invalid bankAccountId: %w", err)
	}
	if dto.PaymentTermID, err = parseOptionalUUID(aux.PaymentTermID); err != nil {
		return fmt.Errorf("invalid paymentTermId: %w", err)
	}
	if dto.TaxRateID, err = parseOptionalUUID(aux.TaxRateID); err != nil {
		return fmt.Errorf("invalid taxRateId: %w", err)
	}
	if dto.DeliveryTermID, err = parseOptionalUUID(aux.DeliveryTermID); err != nil {
		return fmt.Errorf("invalid deliveryTermId: %w", err)
	}
	return nil
}

type UpdateTradeInvoiceDTO struct {
	CustomerID          *uuid.UUID     `json:"customerId,omitempty"`
	CustomerName        *string        `json:"customerName,omitempty"`
	ContactPerson       *string        `json:"contactPerson,omitempty"`
	ContactPhone        *string        `json:"contactPhone,omitempty"`
	BankAccountID       *uuid.UUID     `json:"bankAccountId,omitempty"`
	ClearBankAccount    bool           `json:"clearBankAccount,omitempty"`
	CustomerPONumber    *string        `json:"customerPoNumber,omitempty"`
	DPPercent           *float64       `json:"dpPercent,omitempty"`
	BillingAddress      *string        `json:"billingAddress,omitempty"`
	ShippingAddress     *string        `json:"shippingAddress,omitempty"`
	Currency            *string        `json:"currency,omitempty"`
	IssueDate           *string        `json:"issueDate,omitempty"`
	PaymentTermID       *uuid.UUID     `json:"paymentTermId,omitempty"`
	PaymentTerm         *string        `json:"paymentTerm,omitempty"`
	TaxRateID           *uuid.UUID     `json:"taxRateId,omitempty"`
	VATRate             *float64       `json:"vatRate,omitempty"`
	VATExempt           *bool          `json:"vatExempt,omitempty"`
	DeliveryTermID      *uuid.UUID     `json:"deliveryTermId,omitempty"`
	ClearDeliveryTerm   bool           `json:"clearDeliveryTerm,omitempty"`
	Incoterm            *string        `json:"incoterm,omitempty"`
	ShipmentSchedule    *string        `json:"shipmentSchedule,omitempty"`
	PortOfLoading       *string        `json:"portOfLoading,omitempty"`
	Destination         *string        `json:"destination,omitempty"`
	AdditionalCostLabel *string        `json:"additionalCostLabel,omitempty"`
	AdditionalCost      *float64       `json:"additionalCost,omitempty"`
	EMKLCost            *float64       `json:"emklCost,omitempty"`
	FreightCost         *float64       `json:"freightCost,omitempty"`
	TransportCost       *float64       `json:"transportCost,omitempty"`
	SaleType            *string        `json:"saleType,omitempty"`
	ExchangeRate        *float64       `json:"exchangeRate,omitempty"`
	GrossWeightKg       *float64       `json:"grossWeightKg,omitempty"`
	Notes               *string        `json:"notes,omitempty"`
	Lines               []TradeLineDTO `json:"lines,omitempty"`
}

func (dto *UpdateTradeInvoiceDTO) UnmarshalJSON(data []byte) error {
	type Alias UpdateTradeInvoiceDTO
	aux := struct {
		CustomerID    *string `json:"customerId,omitempty"`
		BankAccountID *string `json:"bankAccountId,omitempty"`
		PaymentTermID  *string `json:"paymentTermId,omitempty"`
		TaxRateID      *string `json:"taxRateId,omitempty"`
		DeliveryTermID *string `json:"deliveryTermId,omitempty"`
		*Alias
	}{
		Alias: (*Alias)(dto),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	parseOpt := func(s *string) (*uuid.UUID, bool, error) {
		if s == nil {
			return nil, false, nil
		}
		trimmed := strings.TrimSpace(*s)
		if trimmed == "" {
			return nil, true, nil
		}
		id, err := uuid.Parse(trimmed)
		if err != nil {
			return nil, false, err
		}
		return &id, false, nil
	}
	var err error
	if dto.CustomerID, _, err = parseOpt(aux.CustomerID); err != nil {
		return fmt.Errorf("invalid customerId: %w", err)
	}
	var bankCleared bool
	if dto.BankAccountID, bankCleared, err = parseOpt(aux.BankAccountID); err != nil {
		return fmt.Errorf("invalid bankAccountId: %w", err)
	}
	if bankCleared {
		dto.ClearBankAccount = true
	}
	if dto.PaymentTermID, _, err = parseOpt(aux.PaymentTermID); err != nil {
		return fmt.Errorf("invalid paymentTermId: %w", err)
	}
	if dto.TaxRateID, _, err = parseOpt(aux.TaxRateID); err != nil {
		return fmt.Errorf("invalid taxRateId: %w", err)
	}
	var deliveryTermCleared bool
	if dto.DeliveryTermID, deliveryTermCleared, err = parseOpt(aux.DeliveryTermID); err != nil {
		return fmt.Errorf("invalid deliveryTermId: %w", err)
	}
	if deliveryTermCleared {
		dto.ClearDeliveryTerm = true
	}
	return nil
}

type TradeInvoiceUseCase interface {
	Create(ctx context.Context, dto CreateTradeInvoiceDTO) (*domain.TradeInvoice, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateTradeInvoiceDTO) (*domain.TradeInvoice, error)
	Get(ctx context.Context, id uuid.UUID) (*domain.TradeInvoice, error)
	List(ctx context.Context, kind string, q types.PaginationQuery) ([]domain.TradeInvoice, types.PaginationMeta, error)
	Issue(ctx context.Context, id uuid.UUID) (*domain.TradeInvoice, error)
	Cancel(ctx context.Context, id uuid.UUID) (*domain.TradeInvoice, error)
	// Delete removes a draft that was never issued.
	Delete(ctx context.Context, id uuid.UUID) error
	// LinkOrder records the Sales Order that was created from this PI.
	LinkOrder(ctx context.Context, id, orderID uuid.UUID) (*domain.TradeInvoice, error)
}

// OrderFromPIDTO are the choices made when a Sales Order is created from a PI.
type OrderFromPIDTO struct {
	WarehouseID     *uuid.UUID `json:"warehouseId,omitempty"`
	DPPaid          bool       `json:"dpPaid"` // false = "DP menyusul": production may start, DP is ticked later
	DeliveryDate    string     `json:"deliveryDate,omitempty"`
	ShippingCourier string     `json:"shippingCourier,omitempty"`
}

// OrderFromPI builds the Sales Order a PI turns into: same customer, items, prices,
// PO reference, PPN setting and DP terms. The PI must be issued, be a PI, not yet be
// linked to an order, and every line must point at a master product.
func OrderFromPI(pi *domain.TradeInvoice, dto OrderFromPIDTO) (CreateSalesOrderDTO, error) {
	if !domain.IsContractKind(pi.Kind) {
		return CreateSalesOrderDTO{}, apperrors.NewBadRequest("Only a Proforma Invoice or Sales Contract can be turned into a Sales Order")
	}
	if pi.Status != domain.TradeStatusIssued {
		return CreateSalesOrderDTO{}, apperrors.NewConflict("Issue the proforma invoice before creating a Sales Order from it")
	}
	if pi.SalesOrderID != nil {
		return CreateSalesOrderDTO{}, apperrors.NewConflict("This proforma invoice already has a Sales Order")
	}
	lines := make([]SalesOrderLineDTO, 0, len(pi.Lines))
	for _, l := range pi.Lines {
		if l.Quantity <= 0 {
			continue
		}
		if l.ProductID == nil {
			return CreateSalesOrderDTO{}, apperrors.NewBadRequest("Every PI line must reference a master product before a Sales Order can be created")
		}
		lines = append(lines, SalesOrderLineDTO{ProductID: *l.ProductID, Quantity: l.Quantity, UnitPrice: l.UnitPrice})
	}
	if len(lines) == 0 {
		return CreateSalesOrderDTO{}, apperrors.NewBadRequest("At least one line with positive quantity is required to create a Sales Order")
	}
	// The PI itself is the outgoing document; keep its number as the reference when
	// the customer sent no PO number.
	poNumber := pi.CustomerPONumber
	if poNumber == "" {
		poNumber = pi.Number
	}
	return CreateSalesOrderDTO{
		CustomerName: pi.CustomerName, TotalAmount: pi.Total, Currency: pi.Currency,
		CustomerPONumber: poNumber, CustomerPOAttachment: pi.CustomerPOAttachment,
		PaymentTermID: pi.PaymentTermID, PaymentTerm: pi.PaymentTerm,
		TaxRateID: pi.TaxRateID, VATRate: pi.VATRate, VATAmount: pi.VATAmount,
		DPPaid: dto.DPPaid, DPPercent: pi.DPPercent, DPAmount: pi.DPAmount,
		ShippingAddress: pi.ShippingAddr, ShippingCourier: dto.ShippingCourier, DeliveryDate: dto.DeliveryDate,
		VATExempt: pi.VATExempt, WarehouseID: dto.WarehouseID, Lines: lines, Status: "draft",
	}, nil
}

type tradeInvoiceUseCase struct {
	repo     domain.TradeInvoiceRepository
	sales    domain.SalesRepository
	products productDomain.ProductRepository // optional: fills line descriptions from the product master
}

func NewTradeInvoiceUseCase(repo domain.TradeInvoiceRepository, sales domain.SalesRepository, products productDomain.ProductRepository) TradeInvoiceUseCase {
	return &tradeInvoiceUseCase{repo: repo, sales: sales, products: products}
}

func (uc *tradeInvoiceUseCase) Create(ctx context.Context, dto CreateTradeInvoiceDTO) (*domain.TradeInvoice, error) {
	kind := strings.ToUpper(strings.TrimSpace(dto.Kind))
	if !domain.IsContractKind(kind) && kind != domain.TradeKindCI {
		return nil, apperrors.NewBadRequest("kind must be PI (Proforma Invoice), SC (Sales Contract) or CI (Commercial Invoice)")
	}
	sources := 0
	for _, set := range []bool{dto.SalesOrderID != nil, dto.QuotationID != nil, dto.ParentID != nil} {
		if set {
			sources++
		}
	}
	if sources > 1 {
		return nil, apperrors.NewBadRequest("Provide at most one source: salesOrderId, quotationId or parentId")
	}
	if dto.DPPercent < 0 || dto.DPPercent > 100 {
		return nil, apperrors.NewBadRequest("dpPercent must be between 0 and 100")
	}

	vatRate := DefaultTradeVATRate
	if dto.VATRate != nil && *dto.VATRate >= 0 {
		vatRate = *dto.VATRate
	}

	issueDate := strings.TrimSpace(dto.IssueDate)
	if issueDate == "" {
		issueDate = time.Now().Format("2006-01-02")
	}

	t := &domain.TradeInvoice{
		Kind: kind, Status: domain.TradeStatusDraft, IssueDate: issueDate,
		CustomerID: dto.CustomerID, CustomerName: strings.TrimSpace(dto.CustomerName),
		ContactPerson: strings.TrimSpace(dto.ContactPerson), ContactPhone: strings.TrimSpace(dto.ContactPhone),
		BankAccountID: dto.BankAccountID,
		BillingAddr:   dto.BillingAddress, ShippingAddr: dto.ShippingAddress,
		Currency: dto.Currency, PaymentTermID: dto.PaymentTermID, PaymentTerm: dto.PaymentTerm,
		TaxRateID: dto.TaxRateID, DeliveryTermID: dto.DeliveryTermID, Incoterm: strings.TrimSpace(dto.Incoterm),
		ShipmentSchedule: strings.TrimSpace(dto.ShipmentSchedule),
		PortOfLoading:    strings.TrimSpace(dto.PortOfLoading),
		Destination:      strings.TrimSpace(dto.Destination),
		AdditionalCostLabel: strings.TrimSpace(dto.AdditionalCostLabel),
		AdditionalCost:      round2(dto.AdditionalCost),
		EMKLCost:            round2(dto.EMKLCost),
		FreightCost:         round2(dto.FreightCost),
		TransportCost:       round2(dto.TransportCost),
		SaleType:            normalizeSaleType(dto.SaleType, dto.Currency),
		ExchangeRate:        dto.ExchangeRate,
		GrossWeightKg:       round2(dto.GrossWeightKg),
		Notes:            dto.Notes,
		VATRate:          vatRate,
		CustomerPONumber: strings.TrimSpace(dto.CustomerPONumber), CustomerPOAttachment: strings.TrimSpace(dto.CustomerPOAttachment),
		DPPercent:    dto.DPPercent,
		SalesOrderID: dto.SalesOrderID, QuotationID: dto.QuotationID, QuotationNumber: strings.TrimSpace(dto.QuotationNumber),
		CustomerPOID: dto.CustomerPOID, ParentID: dto.ParentID,
	}
	t.CreatedBy = actor.DisplayNameFrom(ctx)
	var lines []domain.TradeInvoiceLine

	// If direct CustomerPO reference is passed
	if dto.CustomerPOID != nil {
		if po, err := uc.sales.GetCustomerPOByID(ctx, *dto.CustomerPOID); err == nil && po != nil {
			if t.CustomerID == nil {
				t.CustomerID = po.CustomerID
			}
			if t.CustomerPONumber == "" {
				t.CustomerPONumber = po.PoNumber
			}
			if t.CustomerPOAttachment == "" {
				t.CustomerPOAttachment = po.Attachment
			}
			if t.CustomerName == "" {
				t.CustomerName = po.CustomerName
			}
			if t.Currency == "" {
				t.Currency = po.Currency
			}
			if len(dto.Lines) == 0 && len(po.Lines) > 0 {
				for _, l := range po.Lines {
					lines = append(lines, domain.TradeInvoiceLine{
						ProductID:   l.ProductID,
						Description: l.ProductName,
						Unit:        l.Unit,
						Quantity:    l.Quantity,
						UnitPrice:   l.UnitPrice,
					})
				}
			}
		}
	}

	switch {
	case dto.SalesOrderID != nil:
		o, err := uc.sales.GetOrderByID(ctx, *dto.SalesOrderID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to get sales order")
		}
		if o == nil {
			return nil, apperrors.NewNotFound("Sales order not found")
		}
		if t.CustomerID == nil {
			t.CustomerID = o.CustomerID
		}
		if t.CustomerName == "" {
			t.CustomerName = o.CustomerName
		}
		if t.ShippingAddr == "" {
			t.ShippingAddr = o.ShippingAddress
		}
		if t.Currency == "" {
			t.Currency = o.Currency
		}
		t.VATExempt = o.VATExempt
		if t.TaxRateID == nil {
			t.TaxRateID = o.TaxRateID
		}
		if dto.VATRate == nil && o.VATRate > 0 {
			t.VATRate = o.VATRate
		}
		if t.CustomerPONumber == "" {
			t.CustomerPONumber = o.CustomerPONumber
		}
		if t.CustomerPOAttachment == "" {
			t.CustomerPOAttachment = o.CustomerPOAttachment
		}
		if t.DPPercent == 0 {
			t.DPPercent = o.DPPercent
		}
		for _, l := range o.Lines {
			pid := l.ProductID
			lines = append(lines, domain.TradeInvoiceLine{ProductID: &pid, Quantity: l.Quantity, UnitPrice: l.UnitPrice})
		}
	case dto.QuotationID != nil:
		q, err := uc.sales.GetQuotationByID(ctx, *dto.QuotationID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to get quotation")
		}
		if q == nil {
			return nil, apperrors.NewNotFound("Quotation not found")
		}
		t.QuotationID = dto.QuotationID
		t.QuotationNumber = q.QuotationNumber
		if t.CustomerID == nil {
			t.CustomerID = q.CustomerID
		}
		if q.CustomerPOID != nil {
			t.CustomerPOID = q.CustomerPOID
			t.CustomerPONumber = q.CustomerPONumber
		} else if q.CustomerPONumber != "" && t.CustomerPONumber == "" {
			t.CustomerPONumber = q.CustomerPONumber
		}
		if t.CustomerName == "" {
			t.CustomerName = q.CustomerName
		}
		if t.Currency == "" {
			t.Currency = q.Currency
		}
		t.VATExempt = q.VATExempt
		if t.TaxRateID == nil {
			t.TaxRateID = q.TaxRateID
		}
		if dto.VATRate == nil && q.VATRate > 0 {
			t.VATRate = q.VATRate
		}
		for _, l := range q.Lines {
			lines = append(lines, domain.TradeInvoiceLine{ProductID: l.ProductID, Description: l.Description, Unit: l.Unit, Quantity: l.Quantity, UnitPrice: l.UnitPrice})
		}
		q.Status = "Converted"
		_ = uc.sales.UpdateQuotation(ctx, q)
	case dto.ParentID != nil:
		if kind != domain.TradeKindCI {
			return nil, apperrors.NewBadRequest("Only a Commercial Invoice can be created from a Proforma Invoice or Sales Contract")
		}
		p, err := uc.repo.GetByID(ctx, *dto.ParentID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to get proforma invoice")
		}
		if p == nil || !domain.IsContractKind(p.Kind) {
			return nil, apperrors.NewNotFound("Proforma invoice not found")
		}
		if p.Status != domain.TradeStatusIssued {
			return nil, apperrors.NewConflict("Issue the proforma invoice before creating a commercial invoice from it")
		}
		t.SalesOrderID, t.QuotationID = p.SalesOrderID, p.QuotationID
		t.ParentNumber = p.Number
		if t.CustomerID == nil {
			t.CustomerID = p.CustomerID
		}
		if t.CustomerName == "" {
			t.CustomerName = p.CustomerName
		}
		if t.ContactPerson == "" {
			t.ContactPerson = p.ContactPerson
		}
		if t.ContactPhone == "" {
			t.ContactPhone = p.ContactPhone
		}
		if t.BankAccountID == nil {
			t.BankAccountID = p.BankAccountID
		}
		if t.BillingAddr == "" {
			t.BillingAddr = p.BillingAddr
		}
		if t.ShippingAddr == "" {
			t.ShippingAddr = p.ShippingAddr
		}
		if t.Currency == "" {
			t.Currency = p.Currency
		}
		if t.PaymentTerm == "" {
			t.PaymentTerm = p.PaymentTerm
		}
		if t.PaymentTermID == nil {
			t.PaymentTermID = p.PaymentTermID
		}
		if t.DeliveryTermID == nil {
			t.DeliveryTermID = p.DeliveryTermID
		}
		if t.Incoterm == "" {
			t.Incoterm = p.Incoterm
		}
		if t.ShipmentSchedule == "" {
			t.ShipmentSchedule = p.ShipmentSchedule
		}
		if t.PortOfLoading == "" {
			t.PortOfLoading = p.PortOfLoading
		}
		if t.Destination == "" {
			t.Destination = p.Destination
		}
		t.VATExempt = p.VATExempt
		if t.TaxRateID == nil {
			t.TaxRateID = p.TaxRateID
		}
		if dto.VATRate == nil && p.VATRate > 0 {
			t.VATRate = p.VATRate
		}
		if t.CustomerPONumber == "" {
			t.CustomerPONumber = p.CustomerPONumber
		}
		if t.CustomerPOAttachment == "" {
			t.CustomerPOAttachment = p.CustomerPOAttachment
		}
		if t.DPPercent == 0 {
			t.DPPercent = p.DPPercent
		}
		for _, l := range p.Lines {
			lines = append(lines, domain.TradeInvoiceLine{
				ProductID:       l.ProductID,
				ItemCode:        l.ItemCode,
				Description:     l.Description,
				CountryOfOrigin: l.CountryOfOrigin,
				HSCode:          l.HSCode,
				NetWeightKg:     l.NetWeightKg,
				Unit:            l.Unit,
				Quantity:        l.Quantity,
				UnitPrice:       l.UnitPrice,
			})
		}
	}
	if dto.VATExempt != nil {
		t.VATExempt = *dto.VATExempt
	}
	if len(dto.Lines) > 0 {
		lines = lines[:0]
		for _, l := range dto.Lines {
			lines = append(lines, domain.TradeInvoiceLine{
				ProductID:       l.ProductID,
				ItemCode:        strings.TrimSpace(l.ItemCode),
				Description:     l.Description,
				CountryOfOrigin: strings.TrimSpace(l.CountryOfOrigin),
				HSCode:          strings.TrimSpace(l.HSCode),
				NetWeightKg:     round2(l.NetWeightKg),
				Unit:            l.Unit,
				Quantity:        l.Quantity,
				UnitPrice:       l.UnitPrice,
			})
		}
	}
	if t.CustomerName == "" {
		return nil, apperrors.NewBadRequest("Customer name is required")
	}
	if t.Currency == "" {
		t.Currency = "IDR"
	}
	if len(lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one line item is required")
	}
	hasPositiveQty := false
	for i := range lines {
		uc.enrichLineFromProduct(ctx, &lines[i])
		if lines[i].Quantity < 0 || lines[i].UnitPrice < 0 {
			return nil, apperrors.NewBadRequest("Each line needs a non-negative quantity and price")
		}
		if lines[i].Quantity > 0 {
			hasPositiveQty = true
		}
		lines[i].Subtotal = round2(lines[i].Quantity * lines[i].UnitPrice)
	}
	if !hasPositiveQty {
		return nil, apperrors.NewBadRequest("At least one line item must have a positive quantity")
	}
	t.Lines = lines
	computeTradeTotals(t)
	t.DPAmount = round2(t.Total * t.DPPercent / 100)

	var err error
	t.Number, err = docseq.Next(ctx, uc.repo, kind, t.IssueDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to number the invoice")
	}

	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		t.CreatedByID = &uid
	}
	if name := actor.DisplayNameFrom(ctx); name != "" {
		t.CreatedByName = name
	}

	if err := uc.repo.Create(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create invoice")
	}

	// Synchronize with Customer PO: mark status as Agreed and store generated PI number & ID
	if t.CustomerPOID != nil {
		if po, err := uc.sales.GetCustomerPOByID(ctx, *t.CustomerPOID); err == nil && po != nil {
			po.Status = "Agreed"
			po.TradeInvoiceID = &t.ID
			po.TradeInvoiceNumber = t.Number
			if t.QuotationID != nil && po.QuotationID == nil {
				po.QuotationID = t.QuotationID
				po.QuotationNumber = t.QuotationNumber
			}
			_ = uc.sales.UpdateCustomerPO(ctx, po)
		}
	} else if t.CustomerPONumber != "" {
		pos, _, err := uc.sales.ListCustomerPOs(ctx, types.PaginationQuery{Search: t.CustomerPONumber, Page: 1, PerPage: 10})
		if err == nil {
			for _, po := range pos {
				if strings.EqualFold(strings.TrimSpace(po.PoNumber), t.CustomerPONumber) {
					po.Status = "Agreed"
					po.TradeInvoiceID = &t.ID
					po.TradeInvoiceNumber = t.Number
					if t.QuotationID != nil && po.QuotationID == nil {
						po.QuotationID = t.QuotationID
						po.QuotationNumber = t.QuotationNumber
					}
					_ = uc.sales.UpdateCustomerPO(ctx, &po)
					break
				}
			}
		}
	}

	return t, nil
}

// defaultNetWeightKg fills a line's net weight when none was entered. Keep it in step with
// lib/net-weight.ts in the frontend. sku and name are empty for lines without a product.
func defaultNetWeightKg(qty float64, unit, sku, name string) float64 {
	if qty <= 0 {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "kg", "kgs", "kilogram", "kilograms":
		return round2(qty)
	case "mt", "ton", "tons", "metric ton", "metric tons":
		return round2(qty * 1000)
	case "g", "gr", "gram", "grams":
		return round2(qty / 1000)
	case "l", "liter", "litre", "ml":
		return 0
	default:
		return round2(qty * packWeightKg(sku, name))
	}
}

var packSizePattern = regexp.MustCompile(`(?i)(?:(\d+)\s*[x×]\s*)?(\d+(?:[.,]\d+)?)\s*(kg|gr|g)\b`)

// packWeightKg reads the content of one pack of a finished good from its name ("... 7 kg",
// "1x25 kg"). Only FG- codes: packaging ("Box 12,5 kg") and services also mention kg.
func packWeightKg(sku, name string) float64 {
	if !strings.HasPrefix(strings.ToUpper(sku), "FG-") {
		return 0
	}
	all := packSizePattern.FindAllStringSubmatch(name, -1)
	if len(all) == 0 {
		return 0
	}
	m := all[len(all)-1]
	size, err := strconv.ParseFloat(strings.Replace(m[2], ",", ".", 1), 64)
	if err != nil {
		return 0
	}
	if count, err := strconv.ParseFloat(m[1], 64); err == nil {
		size *= count
	}
	if !strings.EqualFold(m[3], "kg") {
		size /= 1000
	}
	return size
}

func (uc *tradeInvoiceUseCase) enrichLineFromProduct(ctx context.Context, line *domain.TradeInvoiceLine) {
	var sku, name string
	if uc.products != nil && line.ProductID != nil {
		if p, err := uc.products.GetByID(ctx, *line.ProductID); err == nil && p != nil {
			sku, name = p.SKU, p.Name
			if line.ItemCode == "" {
				line.ItemCode = p.SKU
			}
			if line.Description == "" {
				line.Description = p.Name
			}
			if line.Unit == "" {
				line.Unit = p.Unit
			}
			if line.HSCode == "" {
				line.HSCode = p.HSCode
			}
			if line.CountryOfOrigin == "" {
				line.CountryOfOrigin = p.CountryOfOrigin
			}
		}
	}
	if line.NetWeightKg <= 0 {
		line.NetWeightKg = defaultNetWeightKg(line.Quantity, line.Unit, sku, name)
	}
}

func (uc *tradeInvoiceUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateTradeInvoiceDTO) (*domain.TradeInvoice, error) {
	t, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Status != domain.TradeStatusDraft {
		return nil, apperrors.NewConflict("Hanya dokumen berstatus draft yang dapat diubah")
	}
	if dto.CustomerID != nil {
		t.CustomerID = dto.CustomerID
	}
	if dto.CustomerName != nil {
		name := strings.TrimSpace(*dto.CustomerName)
		if name == "" {
			return nil, apperrors.NewBadRequest("Customer name is required")
		}
		t.CustomerName = name
	}
	if dto.ContactPerson != nil {
		t.ContactPerson = strings.TrimSpace(*dto.ContactPerson)
	}
	if dto.ContactPhone != nil {
		t.ContactPhone = strings.TrimSpace(*dto.ContactPhone)
	}
	if dto.ClearBankAccount {
		t.BankAccountID = nil
	} else if dto.BankAccountID != nil {
		t.BankAccountID = dto.BankAccountID
	}
	if dto.CustomerPONumber != nil {
		t.CustomerPONumber = strings.TrimSpace(*dto.CustomerPONumber)
	}
	if dto.DPPercent != nil {
		if *dto.DPPercent < 0 || *dto.DPPercent > 100 {
			return nil, apperrors.NewBadRequest("dpPercent must be between 0 and 100")
		}
		t.DPPercent = *dto.DPPercent
	}
	if dto.BillingAddress != nil {
		t.BillingAddr = *dto.BillingAddress
	}
	if dto.ShippingAddress != nil {
		t.ShippingAddr = *dto.ShippingAddress
	}
	if dto.Currency != nil {
		if c := strings.TrimSpace(strings.ToUpper(*dto.Currency)); c != "" {
			t.Currency = c
		}
	}
	if dto.IssueDate != nil {
		if d := strings.TrimSpace(*dto.IssueDate); d != "" {
			t.IssueDate = d
		}
	}
	if dto.PaymentTermID != nil {
		t.PaymentTermID = dto.PaymentTermID
	}
	if dto.PaymentTerm != nil {
		t.PaymentTerm = *dto.PaymentTerm
	}
	if dto.TaxRateID != nil {
		t.TaxRateID = dto.TaxRateID
	}
	if dto.VATRate != nil && *dto.VATRate >= 0 {
		t.VATRate = *dto.VATRate
	}
	if dto.VATExempt != nil {
		t.VATExempt = *dto.VATExempt
	}
	if dto.ClearDeliveryTerm {
		t.DeliveryTermID = nil
	} else if dto.DeliveryTermID != nil {
		t.DeliveryTermID = dto.DeliveryTermID
	}
	if dto.Incoterm != nil {
		t.Incoterm = strings.TrimSpace(*dto.Incoterm)
	}
	if dto.ShipmentSchedule != nil {
		t.ShipmentSchedule = strings.TrimSpace(*dto.ShipmentSchedule)
	}
	if dto.PortOfLoading != nil {
		t.PortOfLoading = strings.TrimSpace(*dto.PortOfLoading)
	}
	if dto.Destination != nil {
		t.Destination = strings.TrimSpace(*dto.Destination)
	}
	if dto.AdditionalCostLabel != nil {
		t.AdditionalCostLabel = strings.TrimSpace(*dto.AdditionalCostLabel)
	}
	if dto.AdditionalCost != nil {
		t.AdditionalCost = round2(*dto.AdditionalCost)
	}
	if dto.EMKLCost != nil {
		t.EMKLCost = round2(*dto.EMKLCost)
	}
	if dto.FreightCost != nil {
		t.FreightCost = round2(*dto.FreightCost)
	}
	if dto.TransportCost != nil {
		t.TransportCost = round2(*dto.TransportCost)
	}
	if dto.SaleType != nil {
		t.SaleType = normalizeSaleType(*dto.SaleType, t.Currency)
	}
	if dto.ExchangeRate != nil && *dto.ExchangeRate > 0 {
		t.ExchangeRate = *dto.ExchangeRate
	}
	if dto.GrossWeightKg != nil {
		t.GrossWeightKg = round2(*dto.GrossWeightKg)
	}
	if dto.Notes != nil {
		t.Notes = *dto.Notes
	}
	if dto.Lines != nil {
		if len(dto.Lines) == 0 {
			return nil, apperrors.NewBadRequest("At least one line item is required")
		}
		newLines := make([]domain.TradeInvoiceLine, 0, len(dto.Lines))
		hasPositiveQty := false
		for _, l := range dto.Lines {
			line := domain.TradeInvoiceLine{
				ProductID:       l.ProductID,
				ItemCode:        strings.TrimSpace(l.ItemCode),
				Description:     l.Description,
				CountryOfOrigin: strings.TrimSpace(l.CountryOfOrigin),
				HSCode:          strings.TrimSpace(l.HSCode),
				NetWeightKg:     round2(l.NetWeightKg),
				Unit:            l.Unit,
				Quantity:        l.Quantity,
				UnitPrice:       l.UnitPrice,
			}
			uc.enrichLineFromProduct(ctx, &line)
			if line.Quantity < 0 || line.UnitPrice < 0 {
				return nil, apperrors.NewBadRequest("Each line needs a non-negative quantity and price")
			}
			if line.Quantity > 0 {
				hasPositiveQty = true
			}
			line.Subtotal = round2(line.Quantity * line.UnitPrice)
			newLines = append(newLines, line)
		}
		if !hasPositiveQty {
			return nil, apperrors.NewBadRequest("At least one line item must have a positive quantity")
		}
		if err := uc.repo.ReplaceLines(ctx, t.ID, newLines); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update invoice lines")
		}
		t.Lines = newLines
	}

	computeTradeTotals(t)
	t.DPAmount = round2(t.Total * t.DPPercent / 100)

	if err := uc.repo.Update(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update invoice")
	}
	return uc.Get(ctx, id)
}

// computeTradeTotals sets Subtotal, VATAmount, Total and BaseTotal.
// PPN is zero when exempt.
func computeTradeTotals(t *domain.TradeInvoice) {
	sub := 0.0
	for _, l := range t.Lines {
		sub += l.Subtotal
	}
	t.Subtotal = round2(sub)
	t.VATAmount = 0
	if !t.VATExempt {
		t.VATAmount = round2(t.Subtotal * t.VATRate / 100)
	}
	charges := round2(t.AdditionalCost + t.EMKLCost + t.FreightCost + t.TransportCost)
	t.Total = round2(t.Subtotal + t.VATAmount + charges)
	rate := t.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	t.BaseTotal = round2(t.Total * rate)
}

func (uc *tradeInvoiceUseCase) Get(ctx context.Context, id uuid.UUID) (*domain.TradeInvoice, error) {
	t, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get invoice")
	}
	if t == nil {
		return nil, apperrors.NewNotFound("Invoice not found")
	}
	return t, nil
}

func (uc *tradeInvoiceUseCase) List(ctx context.Context, kind string, q types.PaginationQuery) ([]domain.TradeInvoice, types.PaginationMeta, error) {
	q.SetDefaults()
	kind = strings.ToUpper(strings.TrimSpace(kind))
	items, total, err := uc.repo.List(ctx, kind, q)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list invoices")
	}
	return items, types.NewPaginationMeta(total, q.Page, q.PerPage), nil
}

func (uc *tradeInvoiceUseCase) Issue(ctx context.Context, id uuid.UUID) (*domain.TradeInvoice, error) {
	t, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Status != domain.TradeStatusDraft {
		return nil, apperrors.NewConflict("Only a draft invoice can be issued")
	}
	now := time.Now()
	t.Status, t.IssuedAt, t.IssuedBy = domain.TradeStatusIssued, &now, actor.EmailFrom(ctx)
	if uid := actor.UserIDFrom(ctx); uid != uuid.Nil {
		t.IssuedByID = &uid
	}
	if name := actor.DisplayNameFrom(ctx); name != "" {
		t.IssuedByName = name
	}
	if err := uc.repo.Update(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to issue invoice")
	}
	return t, nil
}

func (uc *tradeInvoiceUseCase) Cancel(ctx context.Context, id uuid.UUID) (*domain.TradeInvoice, error) {
	t, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Status == domain.TradeStatusCancelled {
		return t, nil
	}
	t.Status = domain.TradeStatusCancelled
	if err := uc.repo.Update(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to cancel invoice")
	}
	return t, nil
}

func (uc *tradeInvoiceUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	t, err := uc.Get(ctx, id)
	if err != nil {
		return err
	}
	if t.Status != domain.TradeStatusDraft {
		return apperrors.NewConflict("Hanya dokumen berstatus draft yang dapat dihapus")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		if errors.Is(err, domain.ErrTradeInvoiceInUse) {
			return apperrors.NewConflict("Dokumen sudah dipakai Packing List; hapus Packing List-nya dulu")
		}
		return apperrors.NewInternal(err, "Gagal menghapus dokumen")
	}

	// Release the incoming PO this draft had claimed so it can get a new PI.
	if t.CustomerPOID != nil || t.CustomerPONumber != "" {
		var po *domain.CustomerPO
		if t.CustomerPOID != nil {
			po, _ = uc.sales.GetCustomerPOByID(ctx, *t.CustomerPOID)
		} else if pos, _, err := uc.sales.ListCustomerPOs(ctx, types.PaginationQuery{Search: t.CustomerPONumber, Page: 1, PerPage: 10}); err == nil {
			for i := range pos {
				if pos[i].TradeInvoiceID != nil && *pos[i].TradeInvoiceID == id {
					po = &pos[i]
					break
				}
			}
		}
		if po != nil && po.TradeInvoiceID != nil && *po.TradeInvoiceID == id {
			po.TradeInvoiceID, po.TradeInvoiceNumber = nil, ""
			if po.Status == "Agreed" {
				po.Status = customerPOStatusPending
			}
			_ = uc.sales.UpdateCustomerPO(ctx, po)
		}
	}
	return nil
}

func (uc *tradeInvoiceUseCase) LinkOrder(ctx context.Context, id, orderID uuid.UUID) (*domain.TradeInvoice, error) {
	t, err := uc.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	t.SalesOrderID = &orderID
	if err := uc.repo.Update(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to link the Sales Order to the invoice")
	}
	return t, nil
}
