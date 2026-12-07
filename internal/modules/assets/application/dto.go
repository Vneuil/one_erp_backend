package application

import (
	"math"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	"github.com/google/uuid"
)

type DepreciationBookInputDTO struct {
	DepreciationMethod    string   `json:"depreciationMethod"`
	UsefulLifeYears       int      `json:"usefulLifeYears"`
	UsefulLifeMonths      int      `json:"usefulLifeMonths"`
	ResidualValue         *float64 `json:"residualValue,omitempty"`
	ResidualValueBasis    string   `json:"residualValueBasis"`
	ResidualValueNotes    string   `json:"residualValueNotes"`
	DepreciationStartDate string   `json:"depreciationStartDate"`
	DepreciationFrequency string   `json:"depreciationFrequency"`
	FiscalGroup           string   `json:"fiscalGroup,omitempty"`
}

type DepreciationBookResponseDTO struct {
	ID                      uuid.UUID  `json:"id"`
	AssetID                 uuid.UUID  `json:"assetId"`
	BookType                string     `json:"bookType"`
	DepreciationMethod      string     `json:"depreciationMethod"`
	UsefulLifeYears         float64    `json:"usefulLifeYears"`
	UsefulLifeMonths        int        `json:"usefulLifeMonths"`
	ResidualValue           float64    `json:"residualValue"`
	ResidualValueBasis      string     `json:"residualValueBasis"`
	ResidualValueNotes      string     `json:"residualValueNotes,omitempty"`
	DepreciationStartDate   string     `json:"depreciationStartDate"`
	DepreciationFrequency   string     `json:"depreciationFrequency"`
	FiscalGroup             string     `json:"fiscalGroup,omitempty"`
	PostToGL                bool       `json:"postToGl"`
	DepreciableBase         float64    `json:"depreciableBase"`
	MonthlyDepreciation     float64    `json:"monthlyDepreciation"`
	PeriodicDepreciation    float64    `json:"periodicDepreciation"`
	AccumulatedDepreciation float64    `json:"accumulatedDepreciation"`
	CurrentBookValue        float64    `json:"currentBookValue"`
	HasPostings             bool       `json:"hasPostings"`
	LastPostedPeriod        string     `json:"lastPostedPeriod,omitempty"`
	ActiveReassessmentID    *uuid.UUID `json:"activeReassessmentId,omitempty"`
	LastReassessedAt        *time.Time `json:"lastReassessedAt,omitempty"`
}

type CreateAssetDTO struct {
	AssetCode       string     `json:"assetCode"`
	Name            string     `json:"name"`
	Category        string     `json:"category"`
	Location        string     `json:"location"`
	PurchaseDate    string     `json:"purchaseDate"`
	PurchasePrice   float64    `json:"purchasePrice"`
	UsefulLifeYears int        `json:"usefulLifeYears"`
	CompanyID       *uuid.UUID `json:"companyId,omitempty"`
	// FundingSource (cash | payable | equity) posts the acquisition journal
	// right away; empty records the asset without a journal.
	FundingSource string `json:"fundingSource"`

	// Shorthand Commercial Book fields (also supported via CommercialBook)
	ResidualValue         float64 `json:"residualValue"`
	ResidualValueBasis    string  `json:"residualValueBasis"`
	ResidualValueNotes    string  `json:"residualValueNotes"`
	DepreciationMethod    string  `json:"depreciationMethod"`
	DepreciationStartDate string  `json:"depreciationStartDate"`
	DepreciationFrequency string  `json:"depreciationFrequency"`

	CommercialBook *DepreciationBookInputDTO `json:"commercialBook,omitempty"`
	FiscalBook     *DepreciationBookInputDTO `json:"fiscalBook,omitempty"`
}

// PostAcquisitionDTO posts the acquisition journal of an asset recorded
// without one. "equity" books it against owner's equity (opening balance).
type PostAcquisitionDTO struct {
	FundingSource string `json:"fundingSource"`
	Date          string `json:"date"`
}

// DisposeAssetDTO sells or writes off an asset. Proceeds are received in
// cash/bank by default; ReceivedIn "receivable" books them as an amount the
// buyer (BuyerName, required) still owes, due on DueDate.
type DisposeAssetDTO struct {
	Date       string  `json:"date"`
	Proceeds   float64 `json:"proceeds"`
	Notes      string  `json:"notes"`
	ReceivedIn string  `json:"receivedIn"`
	BuyerName  string  `json:"buyerName"`
	DueDate    string  `json:"dueDate"`
}

type UpdateAssetDTO struct {
	AssetCode       string   `json:"assetCode"`
	Name            string   `json:"name"`
	Category        string   `json:"category"`
	Location        string   `json:"location"`
	PurchaseDate    string   `json:"purchaseDate"`
	PurchasePrice   *float64 `json:"purchasePrice,omitempty"`
	UsefulLifeYears *int     `json:"usefulLifeYears,omitempty"`

	ResidualValue         *float64 `json:"residualValue,omitempty"`
	ResidualValueBasis    string   `json:"residualValueBasis"`
	ResidualValueNotes    string   `json:"residualValueNotes"`
	DepreciationMethod    string   `json:"depreciationMethod"`
	DepreciationStartDate string   `json:"depreciationStartDate"`
	DepreciationFrequency string   `json:"depreciationFrequency"`

	CommercialBook *DepreciationBookInputDTO `json:"commercialBook,omitempty"`
	FiscalBook     *DepreciationBookInputDTO `json:"fiscalBook,omitempty"`
}

type UpdateAssetStatusDTO struct {
	Status string `json:"status"`
}

type AssetResponseDTO struct {
	ID                      uuid.UUID                              `json:"id"`
	CompanyID               *uuid.UUID                             `json:"companyId,omitempty"`
	AssetCode               string                                 `json:"assetCode"`
	Name                    string                                 `json:"name"`
	Category                string                                 `json:"category"`
	Location                string                                 `json:"location"`
	PurchaseDate            string                                 `json:"purchaseDate"`
	PurchasePrice           float64                                `json:"purchasePrice"`
	UsefulLifeYears         int                                    `json:"usefulLifeYears"`
	ResidualValue           float64                                `json:"residualValue"`
	ResidualValueBasis      string                                 `json:"residualValueBasis,omitempty"`
	DepreciationMethod      string                                 `json:"depreciationMethod"`
	DepreciationStartDate   string                                 `json:"depreciationStartDate"`
	DepreciationFrequency   string                                 `json:"depreciationFrequency"`
	AccumulatedDepreciation float64                                `json:"accumulatedDepreciation"`
	CurrentBookValue        float64                                `json:"currentBookValue"`
	Status                  string                                 `json:"status"`
	CreatedAt               time.Time                              `json:"createdAt"`
	AcquisitionPosted       bool                                   `json:"acquisitionPosted"`
	DisposedAt              string                                 `json:"disposedAt,omitempty"`
	DisposalProceeds        float64                                `json:"disposalProceeds"`
	DisposalGainLoss        float64                                `json:"disposalGainLoss"`
	FiscalDisposalGainLoss  float64                                `json:"fiscalDisposalGainLoss"`
	Books                   map[string]DepreciationBookResponseDTO `json:"books,omitempty"`
}

type CreateReassessmentDTO struct {
	BookType                 string   `json:"bookType"`
	EffectiveDate            string   `json:"effectiveDate"`
	NewResidualValue         *float64 `json:"newResidualValue,omitempty"`
	NewResidualValueBasis    string   `json:"newResidualValueBasis"`
	NewUsefulLifeMonths      *int     `json:"newUsefulLifeMonths,omitempty"`
	NewUsefulLifeYears       *int     `json:"newUsefulLifeYears,omitempty"`
	NewDepreciationFrequency string   `json:"newDepreciationFrequency"`
	Reason                   string   `json:"reason"`
	SupportingDocURL         string   `json:"supportingDocUrl"`
	SupportingNotes          string   `json:"supportingNotes"`
	SubmitNow                bool     `json:"submitNow"`
}

type ReassessmentSimulationDTO struct {
	AssetID                 uuid.UUID `json:"assetId"`
	BookType                string    `json:"bookType"`
	EffectiveDate           string    `json:"effectiveDate"`
	AcquisitionCost         float64   `json:"acquisitionCost"`
	AccumulatedBefore       float64   `json:"accumulatedBefore"`
	NBVAtEffectiveDate      float64   `json:"nbvAtEffectiveDate"`
	OldResidualValue        float64   `json:"oldResidualValue"`
	NewResidualValue        float64   `json:"newResidualValue"`
	OldUsefulLifeMonths     int       `json:"oldUsefulLifeMonths"`
	NewUsefulLifeMonths     int       `json:"newUsefulLifeMonths"`
	RemainingMonths         int       `json:"remainingMonths"`
	OldFrequency            string    `json:"oldFrequency"`
	NewFrequency            string    `json:"newFrequency"`
	OldMonthlyDepreciation  float64   `json:"oldMonthlyDepreciation"`
	NewMonthlyDepreciation  float64   `json:"newMonthlyDepreciation"`
	OldPeriodicDepreciation float64   `json:"oldPeriodicDepreciation"`
	NewPeriodicDepreciation float64   `json:"newPeriodicDepreciation"`
	PausedByResidualFloor   bool      `json:"pausedByResidualFloor"`
}

type ReassessmentResponseDTO struct {
	ID                       uuid.UUID  `json:"id"`
	ReassessmentNumber       string     `json:"reassessmentNumber"`
	AssetID                  uuid.UUID  `json:"assetId"`
	AssetCode                string     `json:"assetCode,omitempty"`
	AssetName                string     `json:"assetName,omitempty"`
	BookType                 string     `json:"bookType"`
	EffectiveDate            string     `json:"effectiveDate"`
	OldResidualValue         float64    `json:"oldResidualValue"`
	NewResidualValue         float64    `json:"newResidualValue"`
	OldResidualValueBasis    string     `json:"oldResidualValueBasis"`
	NewResidualValueBasis    string     `json:"newResidualValueBasis"`
	OldUsefulLifeMonths      int        `json:"oldUsefulLifeMonths"`
	NewUsefulLifeMonths      int        `json:"newUsefulLifeMonths"`
	OldDepreciationMethod    string     `json:"oldDepreciationMethod"`
	NewDepreciationMethod    string     `json:"newDepreciationMethod"`
	OldDepreciationFrequency string     `json:"oldDepreciationFrequency"`
	NewDepreciationFrequency string     `json:"newDepreciationFrequency"`
	AccumulatedBefore        float64    `json:"accumulatedBefore"`
	NBVAtEffectiveDate       float64    `json:"nbvAtEffectiveDate"`
	OldPeriodicDepreciation  float64    `json:"oldPeriodicDepreciation"`
	NewPeriodicDepreciation  float64    `json:"newPeriodicDepreciation"`
	RemainingMonths          int        `json:"remainingMonths"`
	Reason                   string     `json:"reason"`
	SupportingDocURL         string     `json:"supportingDocUrl,omitempty"`
	SupportingNotes          string     `json:"supportingNotes,omitempty"`
	Status                   string     `json:"status"`
	AutoApproved             bool       `json:"autoApproved"`
	ApprovalRequestID        *uuid.UUID `json:"approvalRequestId,omitempty"`
	RequestedByName          string     `json:"requestedByName,omitempty"`
	RequestedAt              *time.Time `json:"requestedAt,omitempty"`
	ApprovedByName           string     `json:"approvedByName,omitempty"`
	ApprovedAt               *time.Time `json:"approvedAt,omitempty"`
	ApprovalComments         string     `json:"approvalComments,omitempty"`
	RejectedByName           string     `json:"rejectedByName,omitempty"`
	RejectedAt               *time.Time `json:"rejectedAt,omitempty"`
	RejectionReason          string     `json:"rejectionReason,omitempty"`
	CreatedAt                time.Time  `json:"createdAt"`
}

type DepreciationScheduleItemDTO struct {
	Period           string     `json:"period"`
	Status           string     `json:"status"` // posted | scheduled | paused
	Amount           float64    `json:"amount"`
	Accumulated      float64    `json:"accumulated"`
	BookValue        float64    `json:"bookValue"`
	ResidualValue    float64    `json:"residualValue"`
	UsefulLifeMonths int        `json:"usefulLifeMonths"`
	Frequency        string     `json:"frequency"`
	ReassessmentID   *uuid.UUID `json:"reassessmentId,omitempty"`
	JournalSourceDoc string     `json:"journalSourceDoc,omitempty"`
}

type DepreciationComparisonLineDTO struct {
	AssetID               uuid.UUID `json:"assetId"`
	AssetCode             string    `json:"assetCode"`
	Name                  string    `json:"name"`
	Category              string    `json:"category"`
	PurchaseDate          string    `json:"purchaseDate"`
	Status                string    `json:"status"`
	Cost                  float64   `json:"cost"`
	HasFiscalBook         bool      `json:"hasFiscalBook"`
	CommercialPeriod      float64   `json:"commercialPeriod"`
	FiscalPeriod          float64   `json:"fiscalPeriod"`
	PeriodDifference      float64   `json:"periodDifference"`
	CommercialAccumulated float64   `json:"commercialAccumulated"`
	FiscalAccumulated     float64   `json:"fiscalAccumulated"`
	CommercialBookValue   float64   `json:"commercialBookValue"`
	FiscalBookValue       float64   `json:"fiscalBookValue"`
	BookValueDifference   float64   `json:"bookValueDifference"`
}

type DepreciationComparisonReportDTO struct {
	Period                   string                          `json:"period"`
	Lines                    []DepreciationComparisonLineDTO `json:"lines"`
	TotalCost                float64                         `json:"totalCost"`
	TotalCommercialPeriod    float64                         `json:"totalCommercialPeriod"`
	TotalFiscalPeriod        float64                         `json:"totalFiscalPeriod"`
	TotalPeriodDifference    float64                         `json:"totalPeriodDifference"`
	TotalCommercialAccum     float64                         `json:"totalCommercialAccumulated"`
	TotalFiscalAccum         float64                         `json:"totalFiscalAccumulated"`
	TotalCommercialBookValue float64                         `json:"totalCommercialBookValue"`
	TotalFiscalBookValue     float64                         `json:"totalFiscalBookValue"`
	TotalBookValueDifference float64                         `json:"totalBookValueDifference"`
}

type AssetAuditLogDTO struct {
	ID             uuid.UUID  `json:"id"`
	AssetID        uuid.UUID  `json:"assetId"`
	BookType       string     `json:"bookType,omitempty"`
	Action         string     `json:"action"`
	ReferenceID    *uuid.UUID `json:"referenceId,omitempty"`
	ActorID        *uuid.UUID `json:"actorId,omitempty"`
	ActorName      string     `json:"actorName"`
	ActorEmail     string     `json:"actorEmail,omitempty"`
	EffectiveDate  string     `json:"effectiveDate,omitempty"`
	Reason         string     `json:"reason,omitempty"`
	BeforeSnapshot string     `json:"beforeSnapshot,omitempty"`
	AfterSnapshot  string     `json:"afterSnapshot,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

func ToAssetResponse(a *domain.FixedAsset) *AssetResponseDTO {
	if a == nil {
		return nil
	}
	return &AssetResponseDTO{
		ID:                      a.ID,
		CompanyID:               a.CompanyID,
		AssetCode:               a.AssetCode,
		Name:                    a.Name,
		Category:                a.Category,
		Location:                a.Location,
		PurchaseDate:            a.PurchaseDate,
		PurchasePrice:           a.PurchasePrice,
		UsefulLifeYears:         a.UsefulLifeYears,
		ResidualValue:           0,
		ResidualValueBasis:      domain.ResidualBasisZeroValue,
		DepreciationMethod:      domain.MethodStraightLine,
		DepreciationStartDate:   a.PurchaseDate,
		DepreciationFrequency:   domain.FrequencyMonthly,
		AccumulatedDepreciation: a.AccumulatedDepreciation,
		CurrentBookValue:        a.CurrentBookValue,
		Status:                  a.Status,
		CreatedAt:               a.CreatedAt,
		AcquisitionPosted:       a.AcquisitionDoc != "",
		DisposedAt:              a.DisposedAt,
		DisposalProceeds:        a.DisposalProceeds,
		DisposalGainLoss:        a.DisposalGainLoss,
		FiscalDisposalGainLoss:  a.FiscalDisposalGainLoss,
	}
}

func ToAssetResponseWithBooks(a *domain.FixedAsset, books []domain.AssetDepreciationBook, postingsByBook map[string][]domain.DepreciationPosting, reassessmentsByBook map[string][]domain.AssetReassessment) *AssetResponseDTO {
	res := ToAssetResponse(a)
	if res == nil {
		return nil
	}
	if len(books) > 0 {
		res.Books = make(map[string]DepreciationBookResponseDTO, len(books))
		for _, b := range books {
			ps := postingsByBook[b.BookType]
			rs := reassessmentsByBook[b.BookType]
			bDTO := ToBookResponse(*a, b, ps, rs)
			res.Books[b.BookType] = bDTO
			if b.BookType == domain.BookTypeCommercial {
				res.ResidualValue = b.ResidualValue
				res.ResidualValueBasis = b.ResidualValueBasis
				res.DepreciationMethod = b.DepreciationMethod
				res.DepreciationStartDate = b.DepreciationStartDate
				res.DepreciationFrequency = b.DepreciationFrequency
				res.UsefulLifeYears = int(math.Max(1, math.Round(float64(b.UsefulLifeMonths)/12.0)))
				res.AccumulatedDepreciation = b.AccumulatedDepreciation
				res.CurrentBookValue = b.CurrentBookValue
			}
		}
	}
	return res
}

func ToBookResponse(a domain.FixedAsset, b domain.AssetDepreciationBook, postings []domain.DepreciationPosting, approvedReassessments []domain.AssetReassessment) DepreciationBookResponseDTO {
	var lastPeriod string
	if len(postings) > 0 {
		lastPeriod = postings[len(postings)-1].Period
	}
	monthly, periodic := currentRatesForBook(a, b, postings, approvedReassessments)
	return DepreciationBookResponseDTO{
		ID:                      b.ID,
		AssetID:                 b.AssetID,
		BookType:                b.BookType,
		DepreciationMethod:      b.DepreciationMethod,
		UsefulLifeYears:         round2(float64(b.UsefulLifeMonths) / 12.0),
		UsefulLifeMonths:        b.UsefulLifeMonths,
		ResidualValue:           b.ResidualValue,
		ResidualValueBasis:      b.ResidualValueBasis,
		ResidualValueNotes:      b.ResidualValueNotes,
		DepreciationStartDate:   b.DepreciationStartDate,
		DepreciationFrequency:   b.DepreciationFrequency,
		FiscalGroup:             b.FiscalGroup,
		PostToGL:                b.PostToGL,
		DepreciableBase:         round2(math.Max(0, a.PurchasePrice-b.ResidualValue)),
		MonthlyDepreciation:     monthly,
		PeriodicDepreciation:    periodic,
		AccumulatedDepreciation: b.AccumulatedDepreciation,
		CurrentBookValue:        b.CurrentBookValue,
		HasPostings:             len(postings) > 0,
		LastPostedPeriod:        lastPeriod,
		ActiveReassessmentID:    b.ActiveReassessmentID,
		LastReassessedAt:        b.LastReassessedAt,
	}
}

func ToReassessmentResponse(re *domain.AssetReassessment, asset *domain.FixedAsset) *ReassessmentResponseDTO {
	if re == nil {
		return nil
	}
	dto := &ReassessmentResponseDTO{
		ID:                       re.ID,
		ReassessmentNumber:       re.ReassessmentNumber,
		AssetID:                  re.AssetID,
		BookType:                 re.BookType,
		EffectiveDate:            re.EffectiveDate,
		OldResidualValue:         re.OldResidualValue,
		NewResidualValue:         re.NewResidualValue,
		OldResidualValueBasis:    re.OldResidualValueBasis,
		NewResidualValueBasis:    re.NewResidualValueBasis,
		OldUsefulLifeMonths:      re.OldUsefulLifeMonths,
		NewUsefulLifeMonths:      re.NewUsefulLifeMonths,
		OldDepreciationMethod:    re.OldDepreciationMethod,
		NewDepreciationMethod:    re.NewDepreciationMethod,
		OldDepreciationFrequency: re.OldDepreciationFrequency,
		NewDepreciationFrequency: re.NewDepreciationFrequency,
		AccumulatedBefore:        re.AccumulatedBefore,
		NBVAtEffectiveDate:       re.NBVAtEffectiveDate,
		OldPeriodicDepreciation:  re.OldPeriodicDepreciation,
		NewPeriodicDepreciation:  re.NewPeriodicDepreciation,
		RemainingMonths:          re.RemainingMonths,
		Reason:                   re.Reason,
		SupportingDocURL:         re.SupportingDocURL,
		SupportingNotes:          re.SupportingNotes,
		Status:                   re.Status,
		AutoApproved:             re.AutoApproved,
		ApprovalRequestID:        re.ApprovalRequestID,
		RequestedByName:          re.RequestedByName,
		RequestedAt:              re.RequestedAt,
		ApprovedByName:           re.ApprovedByName,
		ApprovedAt:               re.ApprovedAt,
		ApprovalComments:         re.ApprovalComments,
		RejectedByName:           re.RejectedByName,
		RejectedAt:               re.RejectedAt,
		RejectionReason:          re.RejectionReason,
		CreatedAt:                re.CreatedAt,
	}
	if asset != nil {
		dto.AssetCode = asset.AssetCode
		dto.AssetName = asset.Name
	}
	return dto
}

func ToAuditLogDTO(l domain.AssetAuditLog) AssetAuditLogDTO {
	return AssetAuditLogDTO{
		ID:             l.ID,
		AssetID:        l.AssetID,
		BookType:       l.BookType,
		Action:         l.Action,
		ReferenceID:    l.ReferenceID,
		ActorID:        l.ActorID,
		ActorName:      l.ActorName,
		ActorEmail:     l.ActorEmail,
		EffectiveDate:  l.EffectiveDate,
		Reason:         l.Reason,
		BeforeSnapshot: l.BeforeSnapshot,
		AfterSnapshot:  l.AfterSnapshot,
		CreatedAt:      l.CreatedAt,
	}
}

func ToAssetResponseList(assets []domain.FixedAsset) []AssetResponseDTO {
	result := make([]AssetResponseDTO, len(assets))
	for i, a := range assets {
		result[i] = *ToAssetResponse(&a)
	}
	return result
}
