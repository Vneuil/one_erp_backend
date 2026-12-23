package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

const (
	PackingListStatusDraft     = "draft"
	PackingListStatusIssued    = "issued"
	PackingListStatusCancelled = "cancelled"
)

// PackingList represents an export / container-scale Packing List (PL).
// It may be linked to a Commercial Invoice (CI) — deriving its number by replacing
// the CI prefix with PL (e.g. "CI 110.12.26" -> "PL 110.12.26") — or created standalone.
type PackingList struct {
	types.BaseEntity
	CompanyID          *uuid.UUID        `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID           *uuid.UUID        `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Number             string            `gorm:"type:varchar(80);not null;uniqueIndex:idx_packing_list_tenant_number,where:deleted_at IS NULL" json:"number"`
	TradeInvoiceID     *uuid.UUID        `gorm:"type:uuid;index" json:"tradeInvoiceId,omitempty"`
	TradeInvoiceNumber string            `gorm:"type:varchar(80);index" json:"tradeInvoiceNumber,omitempty"`
	SalesOrderID       *uuid.UUID        `gorm:"type:uuid;index" json:"salesOrderId,omitempty"`
	CustomerID         *uuid.UUID        `gorm:"type:uuid;index" json:"customerId,omitempty"`
	CustomerName       string            `gorm:"type:varchar(255)" json:"customerName,omitempty"`
	IssueDate          string            `gorm:"type:varchar(10);not null" json:"issueDate"`
	RefNumber          string            `gorm:"type:varchar(120)" json:"refNumber,omitempty"`
	RefLabel           string            `gorm:"type:varchar(20)" json:"refLabel,omitempty"` // printed label of RefNumber: "Ref #" or "PO. #"
	InvoiceTo          string            `gorm:"type:text" json:"invoiceTo,omitempty"`
	DeliverTo          string            `gorm:"type:text" json:"deliverTo,omitempty"`
	ConsigneeTaxID     string            `gorm:"type:varchar(120)" json:"consigneeTaxId,omitempty"`
	ConsigneePhone     string            `gorm:"type:varchar(80)" json:"consigneePhone,omitempty"`
	NotifyParty        string            `gorm:"type:text" json:"notifyParty,omitempty"`
	PurchaseContract   string            `gorm:"type:varchar(120)" json:"purchaseContract,omitempty"`
	UnloadingPort      string            `gorm:"type:varchar(255)" json:"unloadingPort,omitempty"`
	Destination        string            `gorm:"type:varchar(255)" json:"destination,omitempty"`
	ContainerNumber    string            `gorm:"type:varchar(120)" json:"containerNumber,omitempty"`
	SealNumber         string            `gorm:"type:varchar(120)" json:"sealNumber,omitempty"`
	PSSummary          string            `gorm:"type:text" json:"psSummary,omitempty"`
	Notes              string            `gorm:"type:text" json:"notes,omitempty"`
	TotalNetWeightKg   float64           `gorm:"type:decimal(18,3);default:0" json:"totalNetWeightKg"`
	TotalGrossWeightKg float64           `gorm:"type:decimal(18,3);default:0" json:"totalGrossWeightKg"`
	SayTotalText       string            `gorm:"type:text" json:"sayTotalText,omitempty"`
	Status             string            `gorm:"type:varchar(20);default:'draft';index" json:"status"`
	CreatedByID        *uuid.UUID        `gorm:"type:uuid;index" json:"createdById,omitempty"`
	CreatedBy          string            `gorm:"type:varchar(150)" json:"createdBy,omitempty"`
	IssuedByID         *uuid.UUID        `gorm:"type:uuid;index" json:"issuedById,omitempty"`
	IssuedBy           string            `gorm:"type:varchar(150)" json:"issuedBy,omitempty"`
	IssuedAt           *time.Time        `json:"issuedAt,omitempty"`
	CancelledAt        *time.Time        `json:"cancelledAt,omitempty"`
	CancelReason       string            `gorm:"type:text" json:"cancelReason,omitempty"`
	Lines              []PackingListLine `gorm:"foreignKey:PackingListID;constraint:OnDelete:CASCADE" json:"lines,omitempty"`
}

func (PackingList) TableName() string { return "sales_packing_lists" }

type PackingListLine struct {
	types.BaseEntity
	PackingListID uuid.UUID  `gorm:"type:uuid;not null;index" json:"packingListId"`
	SortOrder     int        `gorm:"default:0" json:"sortOrder"`
	ProductID     *uuid.UUID `gorm:"type:uuid;index" json:"productId,omitempty"`
	ItemCode      string     `gorm:"type:varchar(80)" json:"itemCode,omitempty"`
	Description   string     `gorm:"type:text;not null" json:"description"`
	BatchNumber   string     `gorm:"type:varchar(120)" json:"batchNumber,omitempty"`
	Quantity      float64    `gorm:"type:decimal(18,3);default:0" json:"quantity"`
	Unit          string     `gorm:"type:varchar(40);default:'Bags'" json:"unit"`
	NetWeightKg   float64    `gorm:"type:decimal(18,3);default:0" json:"netWeightKg"`
	GrossWeightKg float64    `gorm:"type:decimal(18,3);default:0" json:"grossWeightKg"`
	TotalLabel    string     `gorm:"type:varchar(120)" json:"totalLabel,omitempty"`
	IsSample      bool       `gorm:"default:false" json:"isSample"`
}

func (PackingListLine) TableName() string { return "sales_packing_list_lines" }

type PackingListFilter struct {
	types.PaginationQuery
	Status         string
	CustomerID     *uuid.UUID
	TradeInvoiceID *uuid.UUID
}

type PackingListRepository interface {
	Create(ctx context.Context, pl *PackingList) error
	Update(ctx context.Context, pl *PackingList) error
	ReplaceLines(ctx context.Context, packingListID uuid.UUID, lines []PackingListLine) error
	GetByID(ctx context.Context, id uuid.UUID) (*PackingList, error)
	GetByNumber(ctx context.Context, number string) (*PackingList, error)
	List(ctx context.Context, filter PackingListFilter) ([]PackingList, int64, error)
	Delete(ctx context.Context, id uuid.UUID) error
}
