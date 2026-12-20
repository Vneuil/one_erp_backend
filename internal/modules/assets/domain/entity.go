package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

const (
	BookTypeCommercial = "commercial"
	BookTypeFiscal     = "fiscal"

	MethodStraightLine = "straight_line"

	FrequencyMonthly   = "monthly"
	FrequencyQuarterly = "quarterly"
	FrequencyAnnually  = "annually"

	ResidualBasisEstimatedResale     = "estimated_resale"
	ResidualBasisHistoricalData      = "historical_data"
	ResidualBasisMarketValue         = "market_value"
	ResidualBasisTechnicalEstimation = "technical_estimation"
	ResidualBasisZeroValue           = "zero_value"

	ReassessmentStatusDraft           = "draft"
	ReassessmentStatusRevised         = "revised"
	ReassessmentStatusPendingApproval = "pending_approval"
	ReassessmentStatusApproved        = "approved"
	ReassessmentStatusRejected        = "rejected"
	ReassessmentStatusCancelled       = "cancelled"
)

// FixedAsset represents a company fixed asset tracked for depreciation.
type FixedAsset struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this asset to a branch/subsidiary Tenant within the
	// Company's database (nil for companies with only their default Tenant).
	TenantID                *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	AssetCode               string     `gorm:"type:varchar(50);not null;index" json:"assetCode"`
	Name                    string     `gorm:"type:varchar(255);not null" json:"name"`
	Category                string     `gorm:"type:varchar(50);not null" json:"category"`
	Location                string     `gorm:"type:varchar(255)" json:"location"`
	PurchaseDate            string     `gorm:"type:varchar(50);not null" json:"purchaseDate"`
	PurchasePrice           float64    `gorm:"type:decimal(15,2);not null" json:"purchasePrice"`
	UsefulLifeYears         int        `gorm:"not null" json:"usefulLifeYears"`
	AccumulatedDepreciation float64    `gorm:"type:decimal(15,2);default:0" json:"accumulatedDepreciation"`
	CurrentBookValue        float64    `gorm:"type:decimal(15,2);not null" json:"currentBookValue"`
	Status                  string     `gorm:"type:varchar(50);default:'In Use'" json:"status"`
	// AcquisitionDoc is the ledger source doc of the Dr Fixed Assets entry;
	// empty until the acquisition has been posted.
	AcquisitionDoc string `gorm:"type:varchar(120)" json:"acquisitionDoc,omitempty"`
	// Disposal (sale / write-off) details, set by DisposeAsset.
	DisposedAt             string  `gorm:"type:varchar(20)" json:"disposedAt,omitempty"`
	DisposalProceeds       float64 `gorm:"type:decimal(15,2);default:0" json:"disposalProceeds"`
	DisposalGainLoss       float64 `gorm:"type:decimal(15,2);default:0" json:"disposalGainLoss"`
	FiscalDisposalGainLoss float64 `gorm:"type:decimal(15,2);default:0" json:"fiscalDisposalGainLoss"`
	DisposalDoc            string  `gorm:"type:varchar(120)" json:"disposalDoc,omitempty"`
}

func (FixedAsset) TableName() string {
	return "assets_fixed_assets"
}

// AssetCategory is a tenant-managed fixed asset category. Value is the key
// stored in FixedAsset.Category (immutable once created); Label is the display name.
type AssetCategory struct {
	types.BaseEntity
	Value string `gorm:"type:varchar(50);not null;uniqueIndex" json:"value"`
	Label string `gorm:"type:varchar(100);not null" json:"label"`
}

func (AssetCategory) TableName() string {
	return "assets_categories"
}

// AssetDepreciationBook stores independent depreciation parameters and running
// balances for either the Commercial (GL) or Fiscal (tax) book of an asset.
type AssetDepreciationBook struct {
	types.BaseEntity
	TenantID                *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	AssetID                 uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_asset_book_type;index" json:"assetId"`
	BookType                string     `gorm:"type:varchar(20);not null;uniqueIndex:idx_asset_book_type" json:"bookType"`
	DepreciationMethod      string     `gorm:"type:varchar(30);not null;default:'straight_line'" json:"depreciationMethod"`
	UsefulLifeMonths        int        `gorm:"not null" json:"usefulLifeMonths"`
	ResidualValue           float64    `gorm:"type:decimal(15,2);not null;default:0" json:"residualValue"`
	ResidualValueBasis      string     `gorm:"type:varchar(40);not null;default:'zero_value'" json:"residualValueBasis"`
	ResidualValueNotes      string     `gorm:"type:text" json:"residualValueNotes,omitempty"`
	DepreciationStartDate   string     `gorm:"type:varchar(20);not null" json:"depreciationStartDate"`
	DepreciationFrequency   string     `gorm:"type:varchar(20);not null;default:'monthly'" json:"depreciationFrequency"`
	FiscalGroup             string     `gorm:"type:varchar(40)" json:"fiscalGroup,omitempty"`
	PostToGL                bool       `gorm:"not null;default:true" json:"postToGl"`
	AccumulatedDepreciation float64    `gorm:"type:decimal(15,2);default:0" json:"accumulatedDepreciation"`
	CurrentBookValue        float64    `gorm:"type:decimal(15,2);not null;default:0" json:"currentBookValue"`
	ActiveReassessmentID    *uuid.UUID `gorm:"type:uuid" json:"activeReassessmentId,omitempty"`
	LastReassessedAt        *time.Time `json:"lastReassessedAt,omitempty"`
}

func (AssetDepreciationBook) TableName() string {
	return "assets_depreciation_books"
}

// DepreciationPosting records that one asset's depreciation for one period
// (YYYY-MM) and book has been recorded (and posted to GL for commercial book).
type DepreciationPosting struct {
	types.BaseEntity
	TenantID *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	AssetID  uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_dep_asset_book_period;index" json:"assetId"`
	BookType string     `gorm:"type:varchar(20);not null;default:'commercial';uniqueIndex:idx_dep_asset_book_period;index" json:"bookType"`
	Period   string     `gorm:"type:varchar(7);not null;uniqueIndex:idx_dep_asset_book_period;index" json:"period"`
	Frequency string    `gorm:"type:varchar(20);not null;default:'monthly'" json:"frequency"`
	Amount   float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	// JournalSourceDoc is the source-doc key of the ledger entry (empty for fiscal).
	JournalSourceDoc         string     `gorm:"type:varchar(120)" json:"journalSourceDoc"`
	MethodSnapshot           string     `gorm:"type:varchar(30);default:'straight_line'" json:"methodSnapshot"`
	ResidualValueSnapshot    float64    `gorm:"type:decimal(15,2);default:0" json:"residualValueSnapshot"`
	UsefulLifeMonthsSnapshot int        `gorm:"default:0" json:"usefulLifeMonthsSnapshot"`
	ReassessmentID           *uuid.UUID `gorm:"type:uuid" json:"reassessmentId,omitempty"`
}

func (DepreciationPosting) TableName() string { return "assets_depreciation_postings" }

// AssetReassessment represents a controlled request to modify depreciation
// estimates (residual value, useful life, frequency) prospectively from an effective date.
type AssetReassessment struct {
	types.BaseEntity
	TenantID                *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	ReassessmentNumber      string     `gorm:"type:varchar(50);not null;index" json:"reassessmentNumber"`
	AssetID                 uuid.UUID  `gorm:"type:uuid;not null;index" json:"assetId"`
	BookType                string     `gorm:"type:varchar(20);not null;index" json:"bookType"`
	EffectiveDate           string     `gorm:"type:varchar(20);not null" json:"effectiveDate"`
	OldResidualValue        float64    `gorm:"type:decimal(15,2);not null;default:0" json:"oldResidualValue"`
	NewResidualValue        float64    `gorm:"type:decimal(15,2);not null;default:0" json:"newResidualValue"`
	OldResidualValueBasis   string     `gorm:"type:varchar(40)" json:"oldResidualValueBasis"`
	NewResidualValueBasis   string     `gorm:"type:varchar(40)" json:"newResidualValueBasis"`
	OldUsefulLifeMonths     int        `gorm:"not null" json:"oldUsefulLifeMonths"`
	NewUsefulLifeMonths     int        `gorm:"not null" json:"newUsefulLifeMonths"`
	OldDepreciationMethod   string     `gorm:"type:varchar(30)" json:"oldDepreciationMethod"`
	NewDepreciationMethod   string     `gorm:"type:varchar(30)" json:"newDepreciationMethod"`
	OldDepreciationFrequency string    `gorm:"type:varchar(20)" json:"oldDepreciationFrequency"`
	NewDepreciationFrequency string    `gorm:"type:varchar(20)" json:"newDepreciationFrequency"`
	AccumulatedBefore       float64    `gorm:"type:decimal(15,2);default:0" json:"accumulatedBefore"`
	NBVAtEffectiveDate      float64    `gorm:"type:decimal(15,2);default:0" json:"nbvAtEffectiveDate"`
	OldPeriodicDepreciation float64    `gorm:"type:decimal(15,2);default:0" json:"oldPeriodicDepreciation"`
	NewPeriodicDepreciation float64    `gorm:"type:decimal(15,2);default:0" json:"newPeriodicDepreciation"`
	RemainingMonths         int        `gorm:"default:0" json:"remainingMonths"`
	Reason                  string     `gorm:"type:text;not null" json:"reason"`
	SupportingDocURL        string     `gorm:"type:text" json:"supportingDocUrl,omitempty"`
	SupportingNotes         string     `gorm:"type:text" json:"supportingNotes,omitempty"`
	Status                  string     `gorm:"type:varchar(30);not null;default:'draft';index" json:"status"`
	AutoApproved            bool       `gorm:"not null;default:false" json:"autoApproved"`
	ApprovalRequestID       *uuid.UUID `gorm:"type:uuid" json:"approvalRequestId,omitempty"`
	RequestedByID           *uuid.UUID `gorm:"type:uuid" json:"requestedById,omitempty"`
	RequestedByName         string     `gorm:"type:varchar(150)" json:"requestedByName,omitempty"`
	RequestedByEmail        string     `gorm:"type:varchar(150)" json:"requestedByEmail,omitempty"`
	RequestedAt             *time.Time `json:"requestedAt,omitempty"`
	ApprovedByName          string     `gorm:"type:varchar(150)" json:"approvedByName,omitempty"`
	ApprovedAt              *time.Time `json:"approvedAt,omitempty"`
	ApprovalComments        string     `gorm:"type:text" json:"approvalComments,omitempty"`
	RejectedByName          string     `gorm:"type:varchar(150)" json:"rejectedByName,omitempty"`
	RejectedAt              *time.Time `json:"rejectedAt,omitempty"`
	RejectionReason         string     `gorm:"type:text" json:"rejectionReason,omitempty"`
}

func (AssetReassessment) TableName() string {
	return "assets_reassessments"
}

// AssetAuditLog stores immutable domain-level audit entries for asset lifecycle
// and reassessment parameter changes.
type AssetAuditLog struct {
	types.BaseEntity
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	AssetID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"assetId"`
	BookType       string     `gorm:"type:varchar(20)" json:"bookType,omitempty"`
	Action         string     `gorm:"type:varchar(60);not null;index" json:"action"`
	ReferenceID    *uuid.UUID `gorm:"type:uuid" json:"referenceId,omitempty"`
	ActorID        *uuid.UUID `gorm:"type:uuid" json:"actorId,omitempty"`
	ActorName      string     `gorm:"type:varchar(150)" json:"actorName"`
	ActorEmail     string     `gorm:"type:varchar(150)" json:"actorEmail,omitempty"`
	EffectiveDate  string     `gorm:"type:varchar(20)" json:"effectiveDate,omitempty"`
	Reason         string     `gorm:"type:text" json:"reason,omitempty"`
	BeforeSnapshot string     `gorm:"type:text" json:"beforeSnapshot,omitempty"`
	AfterSnapshot  string     `gorm:"type:text" json:"afterSnapshot,omitempty"`
}

func (AssetAuditLog) TableName() string {
	return "assets_audit_logs"
}

type AssetsRepository interface {
	CreateDepreciationPosting(ctx context.Context, p *DepreciationPosting) error
	// ListDepreciationPostings returns commercial postings for one period, or all when period is empty.
	ListDepreciationPostings(ctx context.Context, period string) ([]DepreciationPosting, error)
	ListDepreciationPostingsByBook(ctx context.Context, assetID *uuid.UUID, bookType string, period string) ([]DepreciationPosting, error)

	CreateAsset(ctx context.Context, a *FixedAsset) error
	GetAssetByID(ctx context.Context, id uuid.UUID) (*FixedAsset, error)
	ListAssets(ctx context.Context, query types.PaginationQuery) ([]FixedAsset, int64, error)
	ListAllAssets(ctx context.Context) ([]FixedAsset, error)
	UpdateAsset(ctx context.Context, a *FixedAsset) error
	CountAssets(ctx context.Context) (int64, error)

	CreateBook(ctx context.Context, b *AssetDepreciationBook) error
	GetBook(ctx context.Context, assetID uuid.UUID, bookType string) (*AssetDepreciationBook, error)
	ListBooksByAsset(ctx context.Context, assetID uuid.UUID) ([]AssetDepreciationBook, error)
	ListAllBooks(ctx context.Context) ([]AssetDepreciationBook, error)
	UpdateBook(ctx context.Context, b *AssetDepreciationBook) error

	CreateReassessment(ctx context.Context, r *AssetReassessment) error
	GetReassessmentByID(ctx context.Context, id uuid.UUID) (*AssetReassessment, error)
	ListReassessments(ctx context.Context, assetID *uuid.UUID, bookType string, status string) ([]AssetReassessment, error)
	ListApprovedReassessments(ctx context.Context, assetID *uuid.UUID, bookType string) ([]AssetReassessment, error)
	UpdateReassessment(ctx context.Context, r *AssetReassessment) error

	CreateAuditLog(ctx context.Context, log *AssetAuditLog) error
	ListAuditLogsByAsset(ctx context.Context, assetID uuid.UUID) ([]AssetAuditLog, error)

	ListCategories(ctx context.Context) ([]AssetCategory, error)
	GetCategoryByID(ctx context.Context, id uuid.UUID) (*AssetCategory, error)
	GetCategoryByValue(ctx context.Context, value string) (*AssetCategory, error)
	CreateCategory(ctx context.Context, c *AssetCategory) error
	UpdateCategory(ctx context.Context, c *AssetCategory) error
	DeleteCategory(ctx context.Context, id uuid.UUID) error
	CountAssetsByCategory(ctx context.Context, value string) (int64, error)
	ListAssetsByCategory(ctx context.Context, value string) ([]FixedAsset, error)

	RunInTx(ctx context.Context, fn func(txRepo AssetsRepository) error) error
}
