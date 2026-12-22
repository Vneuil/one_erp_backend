package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/doclock"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type COARepository interface {
	Create(ctx context.Context, coa *domain.CertificateOfAnalysis) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.CertificateOfAnalysis, error)
	List(ctx context.Context, search string) ([]domain.CertificateOfAnalysis, error)
	Update(ctx context.Context, coa *domain.CertificateOfAnalysis) error
	Delete(ctx context.Context, id uuid.UUID) error
	CountBySuffix(ctx context.Context, suffix string) (int64, error)
}

type COAParameterInputDTO struct {
	SortOrder        int    `json:"sortOrder"`
	Item             string `json:"item"`
	UOM              string `json:"uom"`
	Result           string `json:"result"`
	Standard         string `json:"standard"`
	MethodOfAnalysis string `json:"methodOfAnalysis"`
}

type CreateCOADTO struct {
	DocumentNo        string                 `json:"documentNo,omitempty"`
	IssueDate         string                 `json:"issueDate"`
	ProductName       string                 `json:"productName"`
	GenericName       string                 `json:"genericName,omitempty"`
	Producer          string                 `json:"producer,omitempty"`
	Consignee         string                 `json:"consignee,omitempty"`
	LotNumber         string                 `json:"lotNumber,omitempty"`
	ManufacturingDate string                 `json:"manufacturingDate,omitempty"`
	BestBeforeDate    string                 `json:"bestBeforeDate,omitempty"`
	PreparedByName    string                 `json:"preparedByName,omitempty"`
	PreparedByTitle   string                 `json:"preparedByTitle,omitempty"`
	Notes             string                 `json:"notes,omitempty"`
	Parameters        []COAParameterInputDTO `json:"parameters,omitempty"`
}

type UpdateCOADTO struct {
	DocumentNo        *string                `json:"documentNo,omitempty"`
	IssueDate         *string                `json:"issueDate,omitempty"`
	ProductName       *string                `json:"productName,omitempty"`
	GenericName       *string                `json:"genericName,omitempty"`
	Producer          *string                `json:"producer,omitempty"`
	Consignee         *string                `json:"consignee,omitempty"`
	LotNumber         *string                `json:"lotNumber,omitempty"`
	ManufacturingDate *string                `json:"manufacturingDate,omitempty"`
	BestBeforeDate    *string                `json:"bestBeforeDate,omitempty"`
	PreparedByName    *string                `json:"preparedByName,omitempty"`
	PreparedByTitle   *string                `json:"preparedByTitle,omitempty"`
	Notes             *string                `json:"notes,omitempty"`
	Parameters        []COAParameterInputDTO `json:"parameters,omitempty"`
}

var romanMonths = [13]string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII"}

func FormatCOADocumentNumber(seq int64, issueDate string) string {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(issueDate))
	if err != nil {
		t = time.Now()
	}
	return fmt.Sprintf("%03d/COA-M/%s/%d", seq, romanMonths[int(t.Month())], t.Year())
}

func defaultCOAParameters() []domain.COAParameterLine {
	items := []string{
		"Appearance", "Color", "Odor", "Taste",
		"Moisture Content", "Ash", "Sucrose",
		"TPC", "Yeast", "Mold", "Salmonella spp.", "pH",
	}
	out := make([]domain.COAParameterLine, len(items))
	for i, name := range items {
		out[i] = domain.COAParameterLine{
			BaseEntity: types.BaseEntity{ID: uuid.New()},
			SortOrder:  i + 1,
			Item:       name,
		}
	}
	return out
}

type COAUseCase struct {
	repo COARepository
}

func NewCOAUseCase(repo COARepository) *COAUseCase {
	return &COAUseCase{repo: repo}
}

func (uc *COAUseCase) Create(ctx context.Context, dto CreateCOADTO) (*domain.CertificateOfAnalysis, error) {
	productName := strings.TrimSpace(dto.ProductName)
	if productName == "" {
		return nil, apperrors.NewBadRequest("Nama produk wajib diisi")
	}
	issueDate := strings.TrimSpace(dto.IssueDate)
	if issueDate == "" {
		issueDate = time.Now().Format("2006-01-02")
	}
	docNo := strings.TrimSpace(dto.DocumentNo)
	if docNo == "" {
		t, err := time.Parse("2006-01-02", issueDate)
		if err != nil {
			t = time.Now()
		}
		suffix := fmt.Sprintf("/COA-M/%s/%d", romanMonths[int(t.Month())], t.Year())
		n, _ := uc.repo.CountBySuffix(ctx, suffix)
		docNo = FormatCOADocumentNumber(n+1, issueDate)
	}
	producer := strings.TrimSpace(dto.Producer)
	if producer == "" {
		producer = "CV. Manna Anugerah Sejahtera"
	}
	preparedBy := strings.TrimSpace(dto.PreparedByName)
	if preparedBy == "" {
		preparedBy = "Yoshua Mario Sumbodo"
	}
	preparedTitle := strings.TrimSpace(dto.PreparedByTitle)
	if preparedTitle == "" {
		preparedTitle = "Quality Assurance"
	}
	var params []domain.COAParameterLine
	if len(dto.Parameters) > 0 {
		params = make([]domain.COAParameterLine, 0, len(dto.Parameters))
		for i, p := range dto.Parameters {
			if strings.TrimSpace(p.Item) == "" {
				continue
			}
			order := p.SortOrder
			if order <= 0 {
				order = i + 1
			}
			params = append(params, domain.COAParameterLine{
				BaseEntity:       types.BaseEntity{ID: uuid.New()},
				SortOrder:        order,
				Item:             strings.TrimSpace(p.Item),
				UOM:              strings.TrimSpace(p.UOM),
				Result:           strings.TrimSpace(p.Result),
				Standard:         strings.TrimSpace(p.Standard),
				MethodOfAnalysis: strings.TrimSpace(p.MethodOfAnalysis),
			})
		}
	} else {
		params = defaultCOAParameters()
	}

	coa := &domain.CertificateOfAnalysis{
		BaseEntity:         types.BaseEntity{ID: uuid.New()},
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		DocumentNo:         docNo,
		IssueDate:          issueDate,
		ProductName:        productName,
		GenericName:        strings.TrimSpace(dto.GenericName),
		Producer:           producer,
		Consignee:          strings.TrimSpace(dto.Consignee),
		LotNumber:          strings.TrimSpace(dto.LotNumber),
		ManufacturingDate:  strings.TrimSpace(dto.ManufacturingDate),
		BestBeforeDate:     strings.TrimSpace(dto.BestBeforeDate),
		PreparedByName:     preparedBy,
		PreparedByTitle:    preparedTitle,
		Notes:              strings.TrimSpace(dto.Notes),
		Parameters:         params,
	}
	coa.CreatedBy = actor.DisplayNameFrom(ctx)
	if err := uc.repo.Create(ctx, coa); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan COA")
	}
	return coa, nil
}

func (uc *COAUseCase) GetByID(ctx context.Context, id uuid.UUID) (*domain.CertificateOfAnalysis, error) {
	coa, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("COA tidak ditemukan")
	}
	return coa, nil
}

func (uc *COAUseCase) List(ctx context.Context, search string) ([]domain.CertificateOfAnalysis, error) {
	items, err := uc.repo.List(ctx, search)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar COA")
	}
	return items, nil
}

func (uc *COAUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateCOADTO) (*domain.CertificateOfAnalysis, error) {
	coa, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("COA tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, coa.DocumentStatus); err != nil {
		return nil, err
	}
	if dto.DocumentNo != nil && strings.TrimSpace(*dto.DocumentNo) != "" {
		coa.DocumentNo = strings.TrimSpace(*dto.DocumentNo)
	}
	if dto.IssueDate != nil && strings.TrimSpace(*dto.IssueDate) != "" {
		coa.IssueDate = strings.TrimSpace(*dto.IssueDate)
	}
	if dto.ProductName != nil && strings.TrimSpace(*dto.ProductName) != "" {
		coa.ProductName = strings.TrimSpace(*dto.ProductName)
	}
	if dto.GenericName != nil {
		coa.GenericName = strings.TrimSpace(*dto.GenericName)
	}
	if dto.Producer != nil {
		coa.Producer = strings.TrimSpace(*dto.Producer)
	}
	if dto.Consignee != nil {
		coa.Consignee = strings.TrimSpace(*dto.Consignee)
	}
	if dto.LotNumber != nil {
		coa.LotNumber = strings.TrimSpace(*dto.LotNumber)
	}
	if dto.ManufacturingDate != nil {
		coa.ManufacturingDate = strings.TrimSpace(*dto.ManufacturingDate)
	}
	if dto.BestBeforeDate != nil {
		coa.BestBeforeDate = strings.TrimSpace(*dto.BestBeforeDate)
	}
	if dto.PreparedByName != nil {
		coa.PreparedByName = strings.TrimSpace(*dto.PreparedByName)
	}
	if dto.PreparedByTitle != nil {
		coa.PreparedByTitle = strings.TrimSpace(*dto.PreparedByTitle)
	}
	if dto.Notes != nil {
		coa.Notes = strings.TrimSpace(*dto.Notes)
	}
	if dto.Parameters != nil {
		params := make([]domain.COAParameterLine, 0, len(dto.Parameters))
		for i, p := range dto.Parameters {
			if strings.TrimSpace(p.Item) == "" {
				continue
			}
			order := p.SortOrder
			if order <= 0 {
				order = i + 1
			}
			params = append(params, domain.COAParameterLine{
				BaseEntity:       types.BaseEntity{ID: uuid.New()},
				COAID:            coa.ID,
				SortOrder:        order,
				Item:             strings.TrimSpace(p.Item),
				UOM:              strings.TrimSpace(p.UOM),
				Result:           strings.TrimSpace(p.Result),
				Standard:         strings.TrimSpace(p.Standard),
				MethodOfAnalysis: strings.TrimSpace(p.MethodOfAnalysis),
			})
		}
		coa.Parameters = params
	}
	coa.UpdatedBy = actor.DisplayNameFrom(ctx)
	if err := uc.repo.Update(ctx, coa); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui COA")
	}
	return coa, nil
}

func (uc *COAUseCase) Post(ctx context.Context, id uuid.UUID) (*domain.CertificateOfAnalysis, error) {
	coa, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("COA tidak ditemukan")
	}
	if coa.IsPosted() {
		return nil, apperrors.NewConflict("COA sudah diposting (final)")
	}
	coa.MarkPosted(actor.DisplayNameFrom(ctx))
	if err := uc.repo.Update(ctx, coa); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memposting COA")
	}
	return coa, nil
}

func (uc *COAUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	coa, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewNotFound("COA tidak ditemukan")
	}
	if err := doclock.CheckModificationCtx(ctx, coa.DocumentStatus); err != nil {
		return err
	}
	return uc.repo.Delete(ctx, id)
}
