package application

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

var defaultCategories = []domain.AssetCategory{
	{Value: "Machinery & Equipment", Label: "Mesin & Peralatan Produksi"},
	{Value: "Vehicles", Label: "Kendaraan"},
	{Value: "IT & Computers", Label: "Perangkat IT & Komputer"},
	{Value: "Furniture & Office", Label: "Furnitur & Peralatan Kantor"},
	{Value: "Buildings", Label: "Bangunan & Properti"},
	{Value: intangibleCategoryValue, Label: "Aset Tidak Berwujud (Software, Lisensi, Merek)"},
}

// intangibleCategoryValue keeps intangible fixed assets apart from tangible ones.
const intangibleCategoryValue = "Intangible Assets"

var validStatuses = map[string]bool{
	"In Use":      true,
	"Maintenance": true,
	"Disposed":    true,
}

type AssetsUseCase interface {
	CreateAsset(ctx context.Context, dto CreateAssetDTO) (*AssetResponseDTO, error)
	GetAssetByID(ctx context.Context, id uuid.UUID) (*AssetResponseDTO, error)
	ListAssets(ctx context.Context, query types.PaginationQuery) ([]AssetResponseDTO, types.PaginationMeta, error)
	UpdateAsset(ctx context.Context, id uuid.UUID, dto UpdateAssetDTO) (*AssetResponseDTO, error)
	UpdateAssetStatus(ctx context.Context, id uuid.UUID, dto UpdateAssetStatusDTO) (*AssetResponseDTO, error)
	PostAcquisition(ctx context.Context, id uuid.UUID, dto PostAcquisitionDTO) (*AssetResponseDTO, error)
	DisposeAsset(ctx context.Context, id uuid.UUID, dto DisposeAssetDTO) (*AssetResponseDTO, error)
	RecalculateDepreciation(ctx context.Context, id uuid.UUID) (*AssetResponseDTO, error)
	RecalculateAllDepreciation(ctx context.Context) ([]AssetResponseDTO, error)
	PostDepreciation(ctx context.Context, period string, catchUp bool) (*DepreciationPostResultDTO, error)
	PostDepreciationForBook(ctx context.Context, bookType string, period string, catchUp bool) (*DepreciationPostResultDTO, error)
	DepreciationReport(ctx context.Context, period string) (*DepreciationReportDTO, error)
	DepreciationReportForBook(ctx context.Context, bookType string, period string) (*DepreciationReportDTO, error)
	DepreciationComparisonReport(ctx context.Context, period string) (*DepreciationComparisonReportDTO, error)
	GetDepreciationSchedule(ctx context.Context, assetID uuid.UUID, bookType string) ([]DepreciationScheduleItemDTO, error)

	SimulateReassessment(ctx context.Context, assetID uuid.UUID, dto CreateReassessmentDTO) (*ReassessmentSimulationDTO, error)
	CreateReassessment(ctx context.Context, assetID uuid.UUID, dto CreateReassessmentDTO) (*ReassessmentResponseDTO, error)
	UpdateReassessment(ctx context.Context, reassessmentID uuid.UUID, dto CreateReassessmentDTO) (*ReassessmentResponseDTO, error)
	SubmitReassessment(ctx context.Context, reassessmentID uuid.UUID) (*ReassessmentResponseDTO, error)
	ApproveReassessment(ctx context.Context, reassessmentID uuid.UUID, comments string) (*ReassessmentResponseDTO, error)
	RejectReassessment(ctx context.Context, reassessmentID uuid.UUID, reason string) (*ReassessmentResponseDTO, error)
	CancelReassessment(ctx context.Context, reassessmentID uuid.UUID) (*ReassessmentResponseDTO, error)
	ListReassessments(ctx context.Context, assetID *uuid.UUID, bookType string, status string) ([]ReassessmentResponseDTO, error)
	GetReassessmentByID(ctx context.Context, id uuid.UUID) (*ReassessmentResponseDTO, error)
	ListAssetAuditLogs(ctx context.Context, assetID uuid.UUID) ([]AssetAuditLogDTO, error)

	FinalizeReassessmentApproved(ctx context.Context, reassessmentID uuid.UUID, approverName string, comments string, autoApproved bool) error
	FinalizeReassessmentRejected(ctx context.Context, reassessmentID uuid.UUID, reason string, actorName string) error

	ListCategories(ctx context.Context) ([]CategoryDTO, error)
	CreateCategory(ctx context.Context, dto CategoryInputDTO) (*CategoryDTO, error)
	UpdateCategory(ctx context.Context, id uuid.UUID, dto CategoryInputDTO) (*CategoryDTO, error)
	DeleteCategory(ctx context.Context, id uuid.UUID) error
	ListCategoryAssets(ctx context.Context, id uuid.UUID) ([]CategoryAssetDTO, error)

	SeedInitialData(ctx context.Context) error
}

type assetsUseCase struct {
	repo     domain.AssetsRepository
	ledger   financeApp.LedgerPoster
	approval approvalApp.ApprovalUseCase
}

// Option configures optional collaborators of the assets use case.
type Option func(*assetsUseCase)

// WithLedger enables posting depreciation and asset lifecycle entries to the general ledger.
func WithLedger(l financeApp.LedgerPoster) Option {
	return func(uc *assetsUseCase) { uc.ledger = l }
}

// WithApproval enables multi-level approval routing for Asset Reassessments.
func WithApproval(a approvalApp.ApprovalUseCase) Option {
	return func(uc *assetsUseCase) { uc.approval = a }
}

func NewAssetsUseCase(repo domain.AssetsRepository, opts ...Option) AssetsUseCase {
	uc := &assetsUseCase{repo: repo}
	for _, o := range opts {
		o(uc)
	}
	return uc
}

func (uc *assetsUseCase) validateAssetInput(price float64, usefulLifeMonths int) error {
	if usefulLifeMonths <= 0 {
		return apperrors.NewBadRequest("Useful life must be positive")
	}
	if price < 0 {
		return apperrors.NewBadRequest("Purchase price cannot be negative")
	}
	return nil
}

func buildValidatedBook(
	assetID uuid.UUID,
	tenantID *uuid.UUID,
	bookType string,
	purchasePrice float64,
	purchaseDate string,
	in DepreciationBookInputDTO,
	accumulated float64,
) (*domain.AssetDepreciationBook, error) {
	method := strings.TrimSpace(in.DepreciationMethod)
	if method == "" {
		method = domain.MethodStraightLine
	}
	if method != domain.MethodStraightLine {
		return nil, apperrors.NewBadRequest("Only straight_line depreciation method is supported")
	}

	lifeMonths := in.UsefulLifeMonths
	if lifeMonths <= 0 && in.UsefulLifeYears > 0 {
		lifeMonths = in.UsefulLifeYears * 12
	}
	if lifeMonths <= 0 {
		return nil, apperrors.NewBadRequest("Useful life must be positive for " + bookType + " book")
	}

	residual := 0.0
	if in.ResidualValue != nil {
		residual = round2(*in.ResidualValue)
	}
	if residual < 0 {
		return nil, apperrors.NewBadRequest("Residual value cannot be negative")
	}
	if purchasePrice > 0 && residual >= purchasePrice {
		return nil, apperrors.NewBadRequest("Residual value must be less than acquisition cost")
	}

	basis := strings.TrimSpace(in.ResidualValueBasis)
	if basis == "" {
		if residual == 0 {
			basis = domain.ResidualBasisZeroValue
		} else {
			basis = domain.ResidualBasisEstimatedResale
		}
	}
	if !validResidualBases[basis] {
		return nil, apperrors.NewBadRequest("Invalid residualValueBasis")
	}

	startDate := strings.TrimSpace(in.DepreciationStartDate)
	if startDate == "" {
		startDate = purchaseDate
	}
	if _, err := time.Parse("2006-01-02", startDate); err != nil {
		return nil, apperrors.NewBadRequest("depreciationStartDate must be in YYYY-MM-DD format")
	}
	if startDate < purchaseDate {
		return nil, apperrors.NewBadRequest("depreciationStartDate cannot be earlier than purchaseDate")
	}

	freq := strings.TrimSpace(in.DepreciationFrequency)
	if freq == "" {
		freq = domain.FrequencyMonthly
	}
	if !validFrequencies[freq] {
		return nil, apperrors.NewBadRequest("depreciationFrequency must be monthly, quarterly, or annually")
	}

	return &domain.AssetDepreciationBook{
		TenantID:                tenantID,
		AssetID:                 assetID,
		BookType:                bookType,
		DepreciationMethod:      method,
		UsefulLifeMonths:        lifeMonths,
		ResidualValue:           residual,
		ResidualValueBasis:      basis,
		ResidualValueNotes:      strings.TrimSpace(in.ResidualValueNotes),
		DepreciationStartDate:   startDate,
		DepreciationFrequency:   freq,
		FiscalGroup:             strings.TrimSpace(in.FiscalGroup),
		PostToGL:                bookType == domain.BookTypeCommercial,
		AccumulatedDepreciation: round2(accumulated),
		CurrentBookValue:        round2(math.Max(0, purchasePrice-accumulated)),
	}, nil
}

func (uc *assetsUseCase) hydrateAssetResponse(ctx context.Context, a *domain.FixedAsset) *AssetResponseDTO {
	if a == nil {
		return nil
	}
	books, err := uc.repo.ListBooksByAsset(ctx, a.ID)
	if err != nil || len(books) == 0 {
		return ToAssetResponse(a)
	}
	postingsByBook := map[string][]domain.DepreciationPosting{}
	reassByBook := map[string][]domain.AssetReassessment{}
	for _, b := range books {
		ps, _ := uc.repo.ListDepreciationPostingsByBook(ctx, &a.ID, b.BookType, "")
		postingsByBook[b.BookType] = ps
		rs, _ := uc.repo.ListApprovedReassessments(ctx, &a.ID, b.BookType)
		reassByBook[b.BookType] = rs
	}
	return ToAssetResponseWithBooks(a, books, postingsByBook, reassByBook)
}

func assetCategoryPrefix(category string) string {
	c := strings.ToLower(strings.TrimSpace(category))
	switch {
	case strings.Contains(c, "machin") || strings.Contains(c, "mesin") || strings.Contains(c, "peralatan"):
		return "MCH"
	case strings.Contains(c, "vehicle") || strings.Contains(c, "kendaraan"):
		return "VHC"
	case strings.Contains(c, "building") || strings.Contains(c, "bangunan") || strings.Contains(c, "gedung"):
		return "BLD"
	case strings.Contains(c, "office") || strings.Contains(c, "furniture") || strings.Contains(c, "kantor"):
		return "OFF"
	case strings.Contains(c, "it") || strings.Contains(c, "computer") || strings.Contains(c, "komputer"):
		return "IT"
	case strings.Contains(c, "intangible") || strings.Contains(c, "tidak berwujud"):
		return "INT"
	case strings.Contains(c, "tool") || strings.Contains(c, "alat"):
		return "TLS"
	default:
		var letters strings.Builder
		for _, r := range strings.ToUpper(c) {
			if r >= 'A' && r <= 'Z' {
				letters.WriteRune(r)
				if letters.Len() == 3 {
					break
				}
			}
		}
		if letters.Len() > 0 {
			return letters.String()
		}
		return "GEN"
	}
}

func (uc *assetsUseCase) generateAssetCode(ctx context.Context, category string) string {
	prefix := "AST-" + assetCategoryPrefix(category) + "-"
	maxSeq := 0
	if assets, err := uc.repo.ListAllAssets(ctx); err == nil {
		for _, a := range assets {
			code := strings.ToUpper(strings.TrimSpace(a.AssetCode))
			if strings.HasPrefix(code, prefix) {
				tail := strings.TrimPrefix(code, prefix)
				if n, err := strconv.Atoi(tail); err == nil && n > maxSeq {
					maxSeq = n
				}
			}
		}
	}
	return fmt.Sprintf("%s%03d", prefix, maxSeq+1)
}

func (uc *assetsUseCase) CreateAsset(ctx context.Context, dto CreateAssetDTO) (*AssetResponseDTO, error) {
	if strings.TrimSpace(dto.Name) == "" {
		return nil, apperrors.NewBadRequest("Asset name is required")
	}
	if err := uc.requireCategory(ctx, dto.Category); err != nil {
		return nil, err
	}
	if dto.PurchasePrice < 0 {
		return nil, apperrors.NewBadRequest("Purchase price cannot be negative")
	}

	purchaseDate := dto.PurchaseDate
	if purchaseDate == "" {
		purchaseDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", purchaseDate); err != nil {
		return nil, apperrors.NewBadRequest("Purchase date must be in YYYY-MM-DD format")
	}

	commInput := DepreciationBookInputDTO{
		DepreciationMethod:    dto.DepreciationMethod,
		UsefulLifeYears:       dto.UsefulLifeYears,
		ResidualValue:         &dto.ResidualValue,
		ResidualValueBasis:    dto.ResidualValueBasis,
		ResidualValueNotes:    dto.ResidualValueNotes,
		DepreciationStartDate: dto.DepreciationStartDate,
		DepreciationFrequency: dto.DepreciationFrequency,
	}
	if dto.CommercialBook != nil {
		commInput = *dto.CommercialBook
		if commInput.UsefulLifeYears <= 0 && commInput.UsefulLifeMonths <= 0 {
			commInput.UsefulLifeYears = dto.UsefulLifeYears
		}
		if commInput.ResidualValue == nil && dto.ResidualValue > 0 {
			rv := dto.ResidualValue
			commInput.ResidualValue = &rv
		}
	}

	assetID := uuid.New()
	commBook, err := buildValidatedBook(assetID, nil, domain.BookTypeCommercial, dto.PurchasePrice, purchaseDate, commInput, 0)
	if err != nil {
		return nil, err
	}

	var fiscalBook *domain.AssetDepreciationBook
	if dto.FiscalBook != nil {
		fiscalBook, err = buildValidatedBook(assetID, nil, domain.BookTypeFiscal, dto.PurchasePrice, purchaseDate, *dto.FiscalBook, 0)
		if err != nil {
			return nil, err
		}
	}

	if dto.FundingSource != "" {
		if _, ok := fundingAccounts[dto.FundingSource]; !ok {
			return nil, apperrors.NewBadRequest("Funding source must be one of cash, payable, equity")
		}
		if dto.PurchasePrice <= 0 {
			return nil, apperrors.NewBadRequest("Purchase price must be positive to post an acquisition")
		}
	}

	assetCode := strings.TrimSpace(dto.AssetCode)
	if assetCode == "" {
		assetCode = uc.generateAssetCode(ctx, dto.Category)
	}

	a := &domain.FixedAsset{
		BaseEntity:              types.BaseEntity{ID: assetID},
		CompanyID:               dto.CompanyID,
		AssetCode:               assetCode,
		Name:                    strings.TrimSpace(dto.Name),
		Category:                dto.Category,
		Location:                strings.TrimSpace(dto.Location),
		PurchaseDate:            purchaseDate,
		PurchasePrice:           round2(dto.PurchasePrice),
		UsefulLifeYears:         int(math.Max(1, math.Round(float64(commBook.UsefulLifeMonths)/12.0))),
		AccumulatedDepreciation: 0,
		CurrentBookValue:        round2(dto.PurchasePrice),
		Status:                  "In Use",
	}

	if err := uc.repo.CreateAsset(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create asset")
	}
	commBook.TenantID = a.TenantID
	if err := uc.repo.CreateBook(ctx, commBook); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create commercial depreciation book")
	}
	if fiscalBook != nil {
		fiscalBook.TenantID = a.TenantID
		if err := uc.repo.CreateBook(ctx, fiscalBook); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to create fiscal depreciation book")
		}
	}

	writeAssetAuditLog(ctx, uc.repo, a.ID, domain.BookTypeCommercial, "asset_created", &a.ID, commBook.DepreciationStartDate, "Pencatatan master aktiva tetap baru", nil, map[string]any{
		"asset":      a,
		"commercial": commBook,
		"fiscal":     fiscalBook,
	})

	if dto.FundingSource != "" {
		if err := uc.postAcquisition(ctx, a, dto.FundingSource, purchaseDate); err != nil {
			return nil, apperrors.NewInternal(err, "Asset saved but its acquisition journal failed; retry with post-acquisition")
		}
	}
	return uc.hydrateAssetResponse(ctx, a), nil
}

func (uc *assetsUseCase) GetAssetByID(ctx context.Context, id uuid.UUID) (*AssetResponseDTO, error) {
	a, err := uc.repo.GetAssetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get asset")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Asset not found")
	}
	return uc.hydrateAssetResponse(ctx, a), nil
}

func (uc *assetsUseCase) ListAssets(ctx context.Context, query types.PaginationQuery) ([]AssetResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	assets, total, err := uc.repo.ListAssets(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list assets")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	if len(assets) == 0 {
		return []AssetResponseDTO{}, meta, nil
	}
	books, _ := uc.repo.ListAllBooks(ctx)

	booksByAsset := map[uuid.UUID][]domain.AssetDepreciationBook{}
	for _, b := range books {
		booksByAsset[b.AssetID] = append(booksByAsset[b.AssetID], b)
	}

	out := make([]AssetResponseDTO, len(assets))
	for i := range assets {
		a := &assets[i]
		bs := booksByAsset[a.ID]
		if len(bs) == 0 {
			out[i] = *ToAssetResponse(a)
			continue
		}
		out[i] = *ToAssetResponseWithBooks(a, bs, nil, nil)
	}

	return out, meta, nil
}

func mergeBookInputFromUpdate(cur domain.AssetDepreciationBook, dto UpdateAssetDTO, explicit *DepreciationBookInputDTO) DepreciationBookInputDTO {
	rv := cur.ResidualValue
	in := DepreciationBookInputDTO{
		DepreciationMethod:    cur.DepreciationMethod,
		UsefulLifeMonths:      cur.UsefulLifeMonths,
		ResidualValue:         &rv,
		ResidualValueBasis:    cur.ResidualValueBasis,
		ResidualValueNotes:    cur.ResidualValueNotes,
		DepreciationStartDate: cur.DepreciationStartDate,
		DepreciationFrequency: cur.DepreciationFrequency,
		FiscalGroup:           cur.FiscalGroup,
	}
	if cur.BookType == domain.BookTypeCommercial {
		if dto.UsefulLifeYears != nil {
			in.UsefulLifeYears = *dto.UsefulLifeYears
			in.UsefulLifeMonths = *dto.UsefulLifeYears * 12
		}
		if dto.ResidualValue != nil {
			v := *dto.ResidualValue
			in.ResidualValue = &v
		}
		if dto.ResidualValueBasis != "" {
			in.ResidualValueBasis = dto.ResidualValueBasis
		}
		if dto.ResidualValueNotes != "" {
			in.ResidualValueNotes = dto.ResidualValueNotes
		}
		if dto.DepreciationMethod != "" {
			in.DepreciationMethod = dto.DepreciationMethod
		}
		if dto.DepreciationStartDate != "" {
			in.DepreciationStartDate = dto.DepreciationStartDate
		}
		if dto.DepreciationFrequency != "" {
			in.DepreciationFrequency = dto.DepreciationFrequency
		}
	}
	if explicit != nil {
		if explicit.DepreciationMethod != "" {
			in.DepreciationMethod = explicit.DepreciationMethod
		}
		if explicit.UsefulLifeMonths > 0 {
			in.UsefulLifeMonths = explicit.UsefulLifeMonths
		} else if explicit.UsefulLifeYears > 0 {
			in.UsefulLifeYears = explicit.UsefulLifeYears
			in.UsefulLifeMonths = explicit.UsefulLifeYears * 12
		}
		if explicit.ResidualValue != nil {
			v := *explicit.ResidualValue
			in.ResidualValue = &v
		}
		if explicit.ResidualValueBasis != "" {
			in.ResidualValueBasis = explicit.ResidualValueBasis
		}
		if explicit.ResidualValueNotes != "" {
			in.ResidualValueNotes = explicit.ResidualValueNotes
		}
		if explicit.DepreciationStartDate != "" {
			in.DepreciationStartDate = explicit.DepreciationStartDate
		}
		if explicit.DepreciationFrequency != "" {
			in.DepreciationFrequency = explicit.DepreciationFrequency
		}
		if explicit.FiscalGroup != "" {
			in.FiscalGroup = explicit.FiscalGroup
		}
	}
	return in
}

func bookEstimateChanged(cur domain.AssetDepreciationBook, next domain.AssetDepreciationBook) bool {
	return cur.UsefulLifeMonths != next.UsefulLifeMonths ||
		round2(cur.ResidualValue) != round2(next.ResidualValue) ||
		cur.ResidualValueBasis != next.ResidualValueBasis ||
		cur.DepreciationMethod != next.DepreciationMethod ||
		cur.DepreciationStartDate != next.DepreciationStartDate ||
		cur.DepreciationFrequency != next.DepreciationFrequency
}

func (uc *assetsUseCase) UpdateAsset(ctx context.Context, id uuid.UUID, dto UpdateAssetDTO) (*AssetResponseDTO, error) {
	a, err := uc.repo.GetAssetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get asset")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Asset not found")
	}
	beforeAsset := *a

	if strings.TrimSpace(dto.AssetCode) != "" {
		a.AssetCode = strings.TrimSpace(dto.AssetCode)
	}
	if dto.Name != "" {
		a.Name = strings.TrimSpace(dto.Name)
	}
	if dto.Category != "" {
		if err := uc.requireCategory(ctx, dto.Category); err != nil {
			return nil, err
		}
		a.Category = dto.Category
	}
	if dto.Location != "" {
		a.Location = strings.TrimSpace(dto.Location)
	}
	if dto.PurchaseDate != "" {
		if _, err := time.Parse("2006-01-02", dto.PurchaseDate); err != nil {
			return nil, apperrors.NewBadRequest("Purchase date must be in YYYY-MM-DD format")
		}
		if a.AcquisitionDoc != "" && dto.PurchaseDate != a.PurchaseDate {
			return nil, apperrors.NewBadRequest("Purchase date cannot change after the acquisition is posted to the ledger")
		}
		a.PurchaseDate = dto.PurchaseDate
	}
	if dto.PurchasePrice != nil {
		if a.AcquisitionDoc != "" && *dto.PurchasePrice != a.PurchasePrice {
			return nil, apperrors.NewBadRequest("Purchase price cannot change after the acquisition is posted to the ledger")
		}
		if *dto.PurchasePrice < 0 {
			return nil, apperrors.NewBadRequest("Purchase price cannot be negative")
		}
		a.PurchasePrice = round2(*dto.PurchasePrice)
	}

	commBookPtr, err := uc.repo.GetBook(ctx, a.ID, domain.BookTypeCommercial)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load commercial book")
	}
	curComm := effectiveBookForAsset(*a, commBookPtr)
	nextCommIn := mergeBookInputFromUpdate(curComm, dto, dto.CommercialBook)
	nextComm, err := buildValidatedBook(a.ID, a.TenantID, domain.BookTypeCommercial, a.PurchasePrice, a.PurchaseDate, nextCommIn, curComm.AccumulatedDepreciation)
	if err != nil {
		return nil, err
	}

	if bookEstimateChanged(curComm, *nextComm) {
		postings, err := uc.repo.ListDepreciationPostingsByBook(ctx, &a.ID, domain.BookTypeCommercial, "")
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to check depreciation postings")
		}
		if len(postings) > 0 {
			return nil, apperrors.NewBadRequest("Parameter penyusutan (nilai residu, umur ekonomis, frekuensi, tanggal mulai) tidak dapat diedit langsung setelah penyusutan diposting. Gunakan proses Asset Reassessment.")
		}
	}

	var nextFiscal *domain.AssetDepreciationBook
	if dto.FiscalBook != nil {
		fiscalBookPtr, err := uc.repo.GetBook(ctx, a.ID, domain.BookTypeFiscal)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to load fiscal book")
		}
		if fiscalBookPtr != nil {
			nextFiscalIn := mergeBookInputFromUpdate(*fiscalBookPtr, dto, dto.FiscalBook)
			nextFiscal, err = buildValidatedBook(a.ID, a.TenantID, domain.BookTypeFiscal, a.PurchasePrice, a.PurchaseDate, nextFiscalIn, fiscalBookPtr.AccumulatedDepreciation)
			if err != nil {
				return nil, err
			}
			if bookEstimateChanged(*fiscalBookPtr, *nextFiscal) {
				fPostings, err := uc.repo.ListDepreciationPostingsByBook(ctx, &a.ID, domain.BookTypeFiscal, "")
				if err != nil {
					return nil, apperrors.NewInternal(err, "Failed to check fiscal postings")
				}
				if len(fPostings) > 0 {
					return nil, apperrors.NewBadRequest("Parameter penyusutan buku fiskal tidak dapat diedit langsung setelah penyusutan diposting. Gunakan proses Asset Reassessment.")
				}
			}
			nextFiscal.ID = fiscalBookPtr.ID
			nextFiscal.CreatedAt = fiscalBookPtr.CreatedAt
			nextFiscal.ActiveReassessmentID = fiscalBookPtr.ActiveReassessmentID
			nextFiscal.LastReassessedAt = fiscalBookPtr.LastReassessedAt
		} else {
			nextFiscal, err = buildValidatedBook(a.ID, a.TenantID, domain.BookTypeFiscal, a.PurchasePrice, a.PurchaseDate, *dto.FiscalBook, 0)
			if err != nil {
				return nil, err
			}
		}
	}

	if commBookPtr != nil {
		nextComm.ID = commBookPtr.ID
		nextComm.CreatedAt = commBookPtr.CreatedAt
		nextComm.ActiveReassessmentID = commBookPtr.ActiveReassessmentID
		nextComm.LastReassessedAt = commBookPtr.LastReassessedAt
		if err := uc.repo.UpdateBook(ctx, nextComm); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update commercial book")
		}
	} else {
		if err := uc.repo.CreateBook(ctx, nextComm); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to create commercial book")
		}
	}
	if nextFiscal != nil {
		if nextFiscal.ID == uuid.Nil {
			if err := uc.repo.CreateBook(ctx, nextFiscal); err != nil {
				return nil, apperrors.NewInternal(err, "Failed to create fiscal book")
			}
		} else {
			if err := uc.repo.UpdateBook(ctx, nextFiscal); err != nil {
				return nil, apperrors.NewInternal(err, "Failed to update fiscal book")
			}
		}
	}

	a.UsefulLifeYears = int(math.Max(1, math.Round(float64(nextComm.UsefulLifeMonths)/12.0)))
	a.AccumulatedDepreciation = nextComm.AccumulatedDepreciation
	a.CurrentBookValue = nextComm.CurrentBookValue

	if err := uc.repo.UpdateAsset(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update asset")
	}

	writeAssetAuditLog(ctx, uc.repo, a.ID, domain.BookTypeCommercial, "asset_updated", &a.ID, "", "Pembaruan data master aktiva tetap", beforeAsset, a)
	return uc.hydrateAssetResponse(ctx, a), nil
}

func (uc *assetsUseCase) UpdateAssetStatus(ctx context.Context, id uuid.UUID, dto UpdateAssetStatusDTO) (*AssetResponseDTO, error) {
	if !validStatuses[dto.Status] {
		return nil, apperrors.NewBadRequest("Status must be one of In Use, Maintenance, Disposed")
	}
	a, err := uc.repo.GetAssetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get asset")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Asset not found")
	}
	if dto.Status == "Disposed" && a.Status != "Disposed" {
		return nil, apperrors.NewBadRequest("Use the dispose action to sell or write off an asset so it is journalled")
	}
	prev := a.Status
	a.Status = dto.Status
	if err := uc.repo.UpdateAsset(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update asset status")
	}
	writeAssetAuditLog(ctx, uc.repo, a.ID, "", "status_updated", &a.ID, "", "Perubahan status aktiva", map[string]string{"status": prev}, map[string]string{"status": dto.Status})
	return uc.hydrateAssetResponse(ctx, a), nil
}

func (uc *assetsUseCase) syncAssetFromPostings(ctx context.Context, a *domain.FixedAsset) error {
	books, err := uc.repo.ListBooksByAsset(ctx, a.ID)
	if err != nil {
		return err
	}
	for i := range books {
		b := &books[i]
		ps, err := uc.repo.ListDepreciationPostingsByBook(ctx, &a.ID, b.BookType, "")
		if err != nil {
			return err
		}
		var accum float64
		for _, p := range ps {
			accum += p.Amount
		}
		accum = round2(accum)
		b.AccumulatedDepreciation = accum
		if a.Status == "Disposed" {
			b.CurrentBookValue = 0
		} else {
			b.CurrentBookValue = round2(math.Max(0, a.PurchasePrice-accum))
		}
		if err := uc.repo.UpdateBook(ctx, b); err != nil {
			return err
		}
		if b.BookType == domain.BookTypeCommercial {
			a.AccumulatedDepreciation = b.AccumulatedDepreciation
			a.CurrentBookValue = b.CurrentBookValue
		}
	}
	if len(books) == 0 {
		ps, err := uc.repo.ListDepreciationPostingsByBook(ctx, &a.ID, domain.BookTypeCommercial, "")
		if err != nil {
			return err
		}
		var accum float64
		for _, p := range ps {
			accum += p.Amount
		}
		a.AccumulatedDepreciation = round2(accum)
		if a.Status == "Disposed" {
			a.CurrentBookValue = 0
		} else {
			a.CurrentBookValue = round2(math.Max(0, a.PurchasePrice-a.AccumulatedDepreciation))
		}
	}
	return uc.repo.UpdateAsset(ctx, a)
}

func (uc *assetsUseCase) RecalculateDepreciation(ctx context.Context, id uuid.UUID) (*AssetResponseDTO, error) {
	a, err := uc.repo.GetAssetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get asset")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Asset not found")
	}
	if err := uc.syncAssetFromPostings(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to recalculate depreciation")
	}
	return uc.hydrateAssetResponse(ctx, a), nil
}

func (uc *assetsUseCase) RecalculateAllDepreciation(ctx context.Context) ([]AssetResponseDTO, error) {
	assets, err := uc.repo.ListAllAssets(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list assets")
	}
	out := make([]AssetResponseDTO, 0, len(assets))
	for i := range assets {
		a := &assets[i]
		if err := uc.syncAssetFromPostings(ctx, a); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to recalculate depreciation")
		}
		out = append(out, *uc.hydrateAssetResponse(ctx, a))
	}
	return out, nil
}

// SeedInitialData populates sample fixed assets (with commercial & fiscal books) on first boot.
func (uc *assetsUseCase) SeedInitialData(ctx context.Context) error {
	count, err := uc.repo.CountAssets(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	rv1, rv2, rv3 := 45000000.0, 64000000.0, 5000000.0
	rvZero := 0.0
	assets := []CreateAssetDTO{
		{
			AssetCode:     "AST-MCH-001",
			Name:          "CNC Milling Machine",
			Category:      "Machinery & Equipment",
			Location:      "Main Factory - Line A",
			PurchaseDate:  "2022-03-15",
			PurchasePrice: 450000000,
			CommercialBook: &DepreciationBookInputDTO{
				DepreciationMethod:    domain.MethodStraightLine,
				UsefulLifeYears:       10,
				ResidualValue:         &rv1,
				ResidualValueBasis:    domain.ResidualBasisTechnicalEstimation,
				ResidualValueNotes:    "Estimasi nilai jual bekas & scrap tim engineering setelah 10 tahun",
				DepreciationStartDate: "2022-03-15",
				DepreciationFrequency: domain.FrequencyMonthly,
			},
			FiscalBook: &DepreciationBookInputDTO{
				DepreciationMethod:    domain.MethodStraightLine,
				UsefulLifeYears:       8,
				ResidualValue:         &rvZero,
				ResidualValueBasis:    domain.ResidualBasisZeroValue,
				DepreciationStartDate: "2022-03-15",
				DepreciationFrequency: domain.FrequencyMonthly,
				FiscalGroup:           "kel_2",
			},
		},
		{
			AssetCode:     "AST-VHC-001",
			Name:          "Toyota Hilux Pickup",
			Category:      "Vehicles",
			Location:      "Logistics Depot",
			PurchaseDate:  "2023-07-01",
			PurchasePrice: 320000000,
			CommercialBook: &DepreciationBookInputDTO{
				DepreciationMethod:    domain.MethodStraightLine,
				UsefulLifeYears:       8,
				ResidualValue:         &rv2,
				ResidualValueBasis:    domain.ResidualBasisMarketValue,
				ResidualValueNotes:    "Estimasi harga pasar mobil bekas 20% dari harga perolehan",
				DepreciationStartDate: "2023-07-01",
				DepreciationFrequency: domain.FrequencyMonthly,
			},
			FiscalBook: &DepreciationBookInputDTO{
				DepreciationMethod:    domain.MethodStraightLine,
				UsefulLifeYears:       8,
				ResidualValue:         &rvZero,
				ResidualValueBasis:    domain.ResidualBasisZeroValue,
				DepreciationStartDate: "2023-07-01",
				DepreciationFrequency: domain.FrequencyMonthly,
				FiscalGroup:           "kel_2",
			},
		},
		{
			AssetCode:     "AST-ITC-001",
			Name:          "Dell PowerEdge Server",
			Category:      "IT & Computers",
			Location:      "Head Office - Server Room",
			PurchaseDate:  "2024-01-10",
			PurchasePrice: 85000000,
			CommercialBook: &DepreciationBookInputDTO{
				DepreciationMethod:    domain.MethodStraightLine,
				UsefulLifeYears:       5,
				ResidualValue:         &rv3,
				ResidualValueBasis:    domain.ResidualBasisHistoricalData,
				ResidualValueNotes:    "Rata-rata hasil lelang perangkat server bekas",
				DepreciationStartDate: "2024-01-10",
				DepreciationFrequency: domain.FrequencyMonthly,
			},
			FiscalBook: &DepreciationBookInputDTO{
				DepreciationMethod:    domain.MethodStraightLine,
				UsefulLifeYears:       4,
				ResidualValue:         &rvZero,
				ResidualValueBasis:    domain.ResidualBasisZeroValue,
				DepreciationStartDate: "2024-01-10",
				DepreciationFrequency: domain.FrequencyMonthly,
				FiscalGroup:           "kel_1",
			},
		},
	}
	for _, a := range assets {
		_, _ = uc.CreateAsset(ctx, a)
	}
	return nil
}
