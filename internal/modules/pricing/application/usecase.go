package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/pricing/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type PricingUseCase interface {
	CreatePaymentTerm(ctx context.Context, dto CreatePaymentTermDTO) (*PaymentTermResponseDTO, error)
	ListPaymentTerms(ctx context.Context) ([]PaymentTermResponseDTO, error)
	UpdatePaymentTerm(ctx context.Context, id uuid.UUID, dto UpdatePaymentTermDTO) (*PaymentTermResponseDTO, error)
	DeletePaymentTerm(ctx context.Context, id uuid.UUID) error
	SeedReferenceData(ctx context.Context) error

	CreateCustomerType(ctx context.Context, dto CreateCustomerTypeDTO) (*CustomerTypeResponseDTO, error)
	ListCustomerTypes(ctx context.Context) ([]CustomerTypeResponseDTO, error)
	UpdateCustomerType(ctx context.Context, id uuid.UUID, dto UpdateCustomerTypeDTO) (*CustomerTypeResponseDTO, error)
	DeleteCustomerType(ctx context.Context, id uuid.UUID) error

	CreateTaxRate(ctx context.Context, dto CreateTaxRateDTO) (*TaxRateResponseDTO, error)
	ListTaxRates(ctx context.Context) ([]TaxRateResponseDTO, error)
	UpdateTaxRate(ctx context.Context, id uuid.UUID, dto UpdateTaxRateDTO) (*TaxRateResponseDTO, error)
	DeleteTaxRate(ctx context.Context, id uuid.UUID) error
}

type pricingUseCase struct {
	repo domain.PricingRepository
}

func NewPricingUseCase(repo domain.PricingRepository) PricingUseCase {
	return &pricingUseCase{repo: repo}
}

func (uc *pricingUseCase) CreatePaymentTerm(ctx context.Context, dto CreatePaymentTermDTO) (*PaymentTermResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Payment term name is required")
	}
	if dto.Days < 0 {
		return nil, apperrors.NewBadRequest("Days cannot be negative")
	}
	p := &domain.PaymentTerm{Name: name, Days: dto.Days}
	if err := uc.repo.CreatePaymentTerm(ctx, p); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create payment term")
	}
	return &PaymentTermResponseDTO{ID: p.ID, Name: p.Name, Days: p.Days}, nil
}

var defaultPaymentTerms = []CreatePaymentTermDTO{
	{Name: "COD", Days: 0},
	{Name: "Net 7", Days: 7},
	{Name: "Net 14", Days: 14},
	{Name: "Net 30", Days: 30},
	{Name: "Net 45", Days: 45},
	{Name: "Net 60", Days: 60},
	{Name: "CAD (Cash Against Documents)", Days: 0},
	{Name: "LC at Sight", Days: 0},
	{Name: "TT in Advance", Days: 0},
}

// defaultTaxRates are seeded when a tenant has none, so the Tarif Pajak
// dropdown on PO/Invoice is never empty. PPN is 12% (client request); "Non-PPN"
// covers export and exempt transactions.
var defaultTaxRates = []CreateTaxRateDTO{
	{Name: "PPN 12%", Rate: 12, IsDefault: true},
	{Name: "Non-PPN (0%)", Rate: 0},
}

func (uc *pricingUseCase) seedTaxRates(ctx context.Context) error {
	items, err := uc.repo.ListTaxRates(ctx)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		return nil
	}
	for _, dt := range defaultTaxRates {
		if _, err := uc.CreateTaxRate(ctx, dt); err != nil {
			return err
		}
	}
	return nil
}

func (uc *pricingUseCase) SeedReferenceData(ctx context.Context) error {
	if err := uc.seedTaxRates(ctx); err != nil {
		return err
	}
	items, err := uc.repo.ListPaymentTerms(ctx)
	if err != nil {
		return err
	}
	if len(items) > 0 {
		return nil
	}
	for _, dt := range defaultPaymentTerms {
		if _, err := uc.CreatePaymentTerm(ctx, dt); err != nil {
			return err
		}
	}
	return nil
}

func (uc *pricingUseCase) ListPaymentTerms(ctx context.Context) ([]PaymentTermResponseDTO, error) {
	items, err := uc.repo.ListPaymentTerms(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list payment terms")
	}
	if len(items) == 0 {
		if err := uc.SeedReferenceData(ctx); err == nil {
			if seeded, err := uc.repo.ListPaymentTerms(ctx); err == nil {
				items = seeded
			}
		}
	}
	// Existing companies were seeded before the export terms existed: make sure
	// they are always selectable (idempotent, matched by name).
	missing := false
	for _, dt := range defaultPaymentTerms[6:] {
		found := false
		for _, it := range items {
			if strings.EqualFold(strings.TrimSpace(it.Name), dt.Name) {
				found = true
				break
			}
		}
		if !found {
			if _, err := uc.CreatePaymentTerm(ctx, dt); err == nil {
				missing = true
			}
		}
	}
	if missing {
		if refreshed, err := uc.repo.ListPaymentTerms(ctx); err == nil {
			items = refreshed
		}
	}
	return ToPaymentTermResponseList(items), nil
}

func (uc *pricingUseCase) UpdatePaymentTerm(ctx context.Context, id uuid.UUID, dto UpdatePaymentTermDTO) (*PaymentTermResponseDTO, error) {
	p, err := uc.repo.GetPaymentTermByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get payment term")
	}
	if p == nil {
		return nil, apperrors.NewNotFound("Payment term not found")
	}
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Payment term name is required")
	}
	if dto.Days < 0 {
		return nil, apperrors.NewBadRequest("Days cannot be negative")
	}
	p.Name = name
	p.Days = dto.Days
	if err := uc.repo.UpdatePaymentTerm(ctx, p); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update payment term")
	}
	return &PaymentTermResponseDTO{ID: p.ID, Name: p.Name, Days: p.Days}, nil
}

func (uc *pricingUseCase) DeletePaymentTerm(ctx context.Context, id uuid.UUID) error {
	if err := uc.repo.DeletePaymentTerm(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete payment term")
	}
	return nil
}

func (uc *pricingUseCase) CreateCustomerType(ctx context.Context, dto CreateCustomerTypeDTO) (*CustomerTypeResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Customer type name is required")
	}
	c := &domain.CustomerType{Name: name}
	if err := uc.repo.CreateCustomerType(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create customer type")
	}
	return &CustomerTypeResponseDTO{ID: c.ID, Name: c.Name}, nil
}

func (uc *pricingUseCase) ListCustomerTypes(ctx context.Context) ([]CustomerTypeResponseDTO, error) {
	items, err := uc.repo.ListCustomerTypes(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list customer types")
	}
	return ToCustomerTypeResponseList(items), nil
}

func (uc *pricingUseCase) UpdateCustomerType(ctx context.Context, id uuid.UUID, dto UpdateCustomerTypeDTO) (*CustomerTypeResponseDTO, error) {
	c, err := uc.repo.GetCustomerTypeByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get customer type")
	}
	if c == nil {
		return nil, apperrors.NewNotFound("Customer type not found")
	}
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Customer type name is required")
	}
	c.Name = name
	if err := uc.repo.UpdateCustomerType(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update customer type")
	}
	return &CustomerTypeResponseDTO{ID: c.ID, Name: c.Name}, nil
}

func (uc *pricingUseCase) DeleteCustomerType(ctx context.Context, id uuid.UUID) error {
	if err := uc.repo.DeleteCustomerType(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete customer type")
	}
	return nil
}

func (uc *pricingUseCase) CreateTaxRate(ctx context.Context, dto CreateTaxRateDTO) (*TaxRateResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Tax rate name is required")
	}
	if dto.Rate < 0 {
		return nil, apperrors.NewBadRequest("Rate cannot be negative")
	}
	t := &domain.TaxRate{Name: name, Rate: dto.Rate, IsDefault: dto.IsDefault}
	if err := uc.repo.CreateTaxRate(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create tax rate")
	}
	return &TaxRateResponseDTO{ID: t.ID, Name: t.Name, Rate: t.Rate, IsDefault: t.IsDefault}, nil
}

func (uc *pricingUseCase) ListTaxRates(ctx context.Context) ([]TaxRateResponseDTO, error) {
	items, err := uc.repo.ListTaxRates(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list tax rates")
	}
	if len(items) == 0 {
		// Existing tenants were created before tax rates were seeded.
		if err := uc.seedTaxRates(ctx); err == nil {
			if seeded, err := uc.repo.ListTaxRates(ctx); err == nil {
				items = seeded
			}
		}
	} else if !hasTaxRate(items, 12) {
		// Tenants that only had "PPN 11%" get the current 12% rate as a choice.
		// It is added as a non-default so existing documents/defaults don't shift;
		// admins can mark it default in Master Tarif Pajak.
		makeDefault := true
		for _, it := range items {
			if it.IsDefault {
				makeDefault = false
			}
		}
		if _, err := uc.CreateTaxRate(ctx, CreateTaxRateDTO{Name: "PPN 12%", Rate: 12, IsDefault: makeDefault}); err == nil {
			if refreshed, err := uc.repo.ListTaxRates(ctx); err == nil {
				items = refreshed
			}
		}
	}
	return ToTaxRateResponseList(items), nil
}

func (uc *pricingUseCase) UpdateTaxRate(ctx context.Context, id uuid.UUID, dto UpdateTaxRateDTO) (*TaxRateResponseDTO, error) {
	t, err := uc.repo.GetTaxRateByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get tax rate")
	}
	if t == nil {
		return nil, apperrors.NewNotFound("Tax rate not found")
	}
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Tax rate name is required")
	}
	if dto.Rate < 0 {
		return nil, apperrors.NewBadRequest("Rate cannot be negative")
	}
	t.Name = name
	t.Rate = dto.Rate
	t.IsDefault = dto.IsDefault
	if err := uc.repo.UpdateTaxRate(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update tax rate")
	}
	return &TaxRateResponseDTO{ID: t.ID, Name: t.Name, Rate: t.Rate, IsDefault: t.IsDefault}, nil
}

func (uc *pricingUseCase) DeleteTaxRate(ctx context.Context, id uuid.UUID) error {
	if err := uc.repo.DeleteTaxRate(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete tax rate")
	}
	return nil
}

func hasTaxRate(items []domain.TaxRate, rate float64) bool {
	for _, it := range items {
		if it.Rate == rate {
			return true
		}
	}
	return false
}
