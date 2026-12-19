package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/company/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/taxid"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type CompanyUseCase interface {
	Create(ctx context.Context, dto CreateCompanyDTO) (*domain.Company, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Company, error)
	List(ctx context.Context, query types.PaginationQuery) ([]domain.Company, types.PaginationMeta, error)
	Update(ctx context.Context, id uuid.UUID, dto UpdateCompanyDTO) (*domain.Company, error)
	SetLogoKey(ctx context.Context, id uuid.UUID, key string) (*domain.Company, error)
	SetSignatureKey(ctx context.Context, id uuid.UUID, key string) (*domain.Company, error)
	SetProfileSyncer(fn func(ctx context.Context, c *domain.Company))
	Delete(ctx context.Context, id uuid.UUID) error
}

type companyUseCase struct {
	repo   domain.CompanyRepository
	onSync func(ctx context.Context, c *domain.Company)
}

func NewCompanyUseCase(repo domain.CompanyRepository) CompanyUseCase {
	return &companyUseCase{repo: repo}
}

func (uc *companyUseCase) SetProfileSyncer(fn func(ctx context.Context, c *domain.Company)) {
	uc.onSync = fn
}

func parseOptionalUUID(raw *string) (*uuid.UUID, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, nil
	}
	id, err := uuid.Parse(trimmed)
	if err != nil {
		return nil, apperrors.NewBadRequest("Format ID rekening bank tidak valid")
	}
	return &id, nil
}

func (uc *companyUseCase) Create(ctx context.Context, dto CreateCompanyDTO) (*domain.Company, error) {
	code := strings.TrimSpace(strings.ToUpper(dto.Code))
	name := strings.TrimSpace(dto.Name)

	validationErrors := make(map[string]string)
	if code == "" {
		validationErrors["code"] = "Company code is required"
	}
	if name == "" {
		validationErrors["name"] = "Company name is required"
	}
	var normalizedTaxID string
	if trimmedTax := strings.TrimSpace(dto.TaxID); trimmedTax != "" {
		d, err := taxid.NPWP(trimmedTax)
		if err != nil {
			validationErrors["taxId"] = err.Error()
		} else {
			normalizedTaxID = d
		}
	}
	if len(validationErrors) > 0 {
		return nil, apperrors.NewValidation(validationErrors)
	}

	defaultBankID, err := parseOptionalUUID(dto.DefaultBankAccountID)
	if err != nil {
		return nil, err
	}

	// Check if company code already exists
	existing, err := uc.repo.GetByCode(ctx, code)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing company code")
	}
	if existing != nil {
		return nil, apperrors.NewConflict("Company with this code already exists")
	}

	currency := strings.TrimSpace(strings.ToUpper(dto.Currency))
	if currency == "" {
		currency = "IDR"
	}

	company := &domain.Company{
		Code:                 code,
		Name:                 name,
		Email:                strings.TrimSpace(dto.Email),
		Phone:                strings.TrimSpace(dto.Phone),
		Fax:                  strings.TrimSpace(dto.Fax),
		Address:              strings.TrimSpace(dto.Address),
		City:                 strings.TrimSpace(dto.City),
		Province:             strings.TrimSpace(dto.Province),
		Country:              strings.TrimSpace(dto.Country),
		PostalCode:           strings.TrimSpace(dto.PostalCode),
		TaxID:                normalizedTaxID,
		CertificationCodes:   strings.TrimSpace(dto.CertificationCodes),
		Currency:             currency,
		SignerName:           strings.TrimSpace(dto.SignerName),
		SignerTitle:          strings.TrimSpace(dto.SignerTitle),
		DefaultBankAccountID: defaultBankID,
		DefaultInvoiceNote:   strings.TrimSpace(dto.DefaultInvoiceNote),
		IsActive:             true,
	}

	if err := uc.repo.Create(ctx, company); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create company")
	}

	return company, nil
}

func (uc *companyUseCase) GetByID(ctx context.Context, id uuid.UUID) (*domain.Company, error) {
	company, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve company")
	}
	if company == nil {
		return nil, apperrors.NewNotFound("Company not found")
	}
	return company, nil
}

func (uc *companyUseCase) List(ctx context.Context, query types.PaginationQuery) ([]domain.Company, types.PaginationMeta, error) {
	query.SetDefaults()

	companies, total, err := uc.repo.List(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list companies")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return companies, meta, nil
}

func (uc *companyUseCase) Update(ctx context.Context, id uuid.UUID, dto UpdateCompanyDTO) (*domain.Company, error) {
	company, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve company")
	}
	if company == nil {
		return nil, apperrors.NewNotFound("Company not found")
	}

	if dto.Name != nil {
		name := strings.TrimSpace(*dto.Name)
		if name == "" {
			return nil, apperrors.NewBadRequest("Company name cannot be empty")
		}
		company.Name = name
	}
	if dto.Email != nil {
		company.Email = strings.TrimSpace(*dto.Email)
	}
	if dto.Phone != nil {
		company.Phone = strings.TrimSpace(*dto.Phone)
	}
	if dto.Fax != nil {
		company.Fax = strings.TrimSpace(*dto.Fax)
	}
	if dto.Address != nil {
		company.Address = strings.TrimSpace(*dto.Address)
	}
	if dto.City != nil {
		company.City = strings.TrimSpace(*dto.City)
	}
	if dto.Province != nil {
		company.Province = strings.TrimSpace(*dto.Province)
	}
	if dto.Country != nil {
		company.Country = strings.TrimSpace(*dto.Country)
	}
	if dto.PostalCode != nil {
		company.PostalCode = strings.TrimSpace(*dto.PostalCode)
	}
	if dto.TaxID != nil {
		d, err := taxid.NPWP(*dto.TaxID)
		if err != nil {
			return nil, err
		}
		company.TaxID = d
	}
	if dto.CertificationCodes != nil {
		company.CertificationCodes = strings.TrimSpace(*dto.CertificationCodes)
	}
	if dto.Currency != nil {
		curr := strings.TrimSpace(strings.ToUpper(*dto.Currency))
		if curr != "" {
			company.Currency = curr
		}
	}
	if dto.SignerName != nil {
		company.SignerName = strings.TrimSpace(*dto.SignerName)
	}
	if dto.SignerTitle != nil {
		company.SignerTitle = strings.TrimSpace(*dto.SignerTitle)
	}
	if dto.DefaultBankAccountID != nil {
		bankID, err := parseOptionalUUID(dto.DefaultBankAccountID)
		if err != nil {
			return nil, err
		}
		company.DefaultBankAccountID = bankID
	}
	if dto.DefaultInvoiceNote != nil {
		company.DefaultInvoiceNote = strings.TrimSpace(*dto.DefaultInvoiceNote)
	}
	if dto.IsActive != nil {
		company.IsActive = *dto.IsActive
	}

	if err := uc.repo.Update(ctx, company); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update company")
	}

	if uc.onSync != nil {
		uc.onSync(ctx, company)
	}

	return company, nil
}

func (uc *companyUseCase) SetLogoKey(ctx context.Context, id uuid.UUID, key string) (*domain.Company, error) {
	company, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve company")
	}
	if company == nil {
		return nil, apperrors.NewNotFound("Company not found")
	}
	company.LogoKey = strings.TrimSpace(key)
	if err := uc.repo.Update(ctx, company); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update company logo")
	}
	return company, nil
}

func (uc *companyUseCase) SetSignatureKey(ctx context.Context, id uuid.UUID, key string) (*domain.Company, error) {
	company, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to retrieve company")
	}
	if company == nil {
		return nil, apperrors.NewNotFound("Company not found")
	}
	company.SignatureKey = strings.TrimSpace(key)
	if err := uc.repo.Update(ctx, company); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update company signature")
	}
	return company, nil
}

func (uc *companyUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	company, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to retrieve company")
	}
	if company == nil {
		return apperrors.NewNotFound("Company not found")
	}

	if err := uc.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete company")
	}

	return nil
}
