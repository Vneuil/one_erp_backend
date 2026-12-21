package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// CountryUseCase manages the Country master used by the customer form.
type CountryUseCase interface {
	List(ctx context.Context) ([]CountryDTO, error)
	Create(ctx context.Context, dto SaveCountryDTO) (*CountryDTO, error)
	Update(ctx context.Context, id uuid.UUID, dto SaveCountryDTO) (*CountryDTO, error)
	Delete(ctx context.Context, id uuid.UUID) error
	SeedInitialData(ctx context.Context) error
}

type countryUseCase struct{ repo domain.CountryRepository }

func NewCountryUseCase(repo domain.CountryRepository) CountryUseCase {
	return &countryUseCase{repo: repo}
}

func toCountryDTO(c *domain.Country) *CountryDTO {
	return &CountryDTO{ID: c.ID, Name: c.Name, CurrencyID: c.CurrencyID, CurrencyCode: c.CurrencyCode}
}

func sameUUIDPtr(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func (uc *countryUseCase) resolveCurrency(ctx context.Context, currencyID *uuid.UUID, currencyCode string) (*uuid.UUID, string, error) {
	if currencyID != nil {
		if *currencyID == uuid.Nil {
			return nil, "", nil
		}
		ref, err := uc.repo.FindCurrencyByID(ctx, *currencyID)
		if err != nil {
			return nil, "", apperrors.NewInternal(err, "Failed to verify currency")
		}
		if ref == nil {
			return nil, "", apperrors.NewBadRequest("Currency not found")
		}
		id := ref.ID
		return &id, strings.ToUpper(strings.TrimSpace(ref.Code)), nil
	}
	if code := strings.ToUpper(strings.TrimSpace(currencyCode)); code != "" {
		ref, err := uc.repo.FindCurrencyByCode(ctx, code)
		if err != nil {
			return nil, "", apperrors.NewInternal(err, "Failed to verify currency")
		}
		if ref == nil {
			return nil, "", apperrors.NewBadRequest("Currency not found")
		}
		id := ref.ID
		return &id, strings.ToUpper(strings.TrimSpace(ref.Code)), nil
	}
	return nil, "", nil
}

func (uc *countryUseCase) List(ctx context.Context) ([]CountryDTO, error) {
	items, err := uc.repo.List(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list countries")
	}
	out := make([]CountryDTO, len(items))
	for i := range items {
		out[i] = *toCountryDTO(&items[i])
	}
	return out, nil
}

func (uc *countryUseCase) validName(ctx context.Context, name string, selfID *uuid.UUID) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apperrors.NewBadRequest("Country name is required")
	}
	existing, err := uc.repo.GetByName(ctx, name)
	if err != nil {
		return "", apperrors.NewInternal(err, "Failed to check existing country")
	}
	if existing != nil && (selfID == nil || existing.ID != *selfID) {
		return "", apperrors.NewConflict("Country already exists")
	}
	return name, nil
}

func (uc *countryUseCase) Create(ctx context.Context, dto SaveCountryDTO) (*CountryDTO, error) {
	name, err := uc.validName(ctx, dto.Name, nil)
	if err != nil {
		return nil, err
	}
	currID, currCode, err := uc.resolveCurrency(ctx, dto.CurrencyID, dto.CurrencyCode)
	if err != nil {
		return nil, err
	}
	c := &domain.Country{Name: name, CurrencyID: currID, CurrencyCode: currCode}
	if err := uc.repo.Create(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create country")
	}
	return toCountryDTO(c), nil
}

func (uc *countryUseCase) Update(ctx context.Context, id uuid.UUID, dto SaveCountryDTO) (*CountryDTO, error) {
	c, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get country")
	}
	if c == nil {
		return nil, apperrors.NewNotFound("Country not found")
	}
	name, err := uc.validName(ctx, dto.Name, &id)
	if err != nil {
		return nil, err
	}
	prevCurrencyID := c.CurrencyID
	prevCurrencyCode := c.CurrencyCode
	c.Name = name
	if dto.CurrencyID != nil || strings.TrimSpace(dto.CurrencyCode) != "" {
		currID, currCode, err := uc.resolveCurrency(ctx, dto.CurrencyID, dto.CurrencyCode)
		if err != nil {
			return nil, err
		}
		c.CurrencyID = currID
		c.CurrencyCode = currCode
	}
	if err := uc.repo.Update(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update country")
	}
	if err := uc.repo.RenameInCustomers(ctx, id, name); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to sync customers")
	}
	if !sameUUIDPtr(prevCurrencyID, c.CurrencyID) || !strings.EqualFold(prevCurrencyCode, c.CurrencyCode) {
		if err := uc.repo.SyncCurrencyInCustomers(ctx, id, prevCurrencyID, c.CurrencyID, c.CurrencyCode); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to sync customer currencies")
		}
	}
	return toCountryDTO(c), nil
}

func (uc *countryUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	c, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get country")
	}
	if c == nil {
		return apperrors.NewNotFound("Country not found")
	}
	cities, err := uc.repo.CitiesIn(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to check country cities")
	}
	if cities > 0 {
		return apperrors.NewConflict("Cannot delete country: it still has cities. Delete its cities first")
	}
	n, err := uc.repo.CustomersUsing(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to check country usage")
	}
	if n > 0 {
		return apperrors.NewConflict("Cannot delete country: it is still used by customers")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete country")
	}
	return nil
}

var starterCountryCurrency = map[string]string{
	"Indonesia":       "IDR",
	"Singapura":       "SGD",
	"Malaysia":        "MYR",
	"Tiongkok":        "CNY",
	"Jepang":          "JPY",
	"Korea Selatan":   "KRW",
	"India":           "INR",
	"Amerika Serikat": "USD",
	"Belanda":         "EUR",
	"Jerman":          "EUR",
	"Australia":       "AUD",
}

// SeedInitialData inserts a starter list on a fresh tenant.
func (uc *countryUseCase) SeedInitialData(ctx context.Context) error {
	n, err := uc.repo.Count(ctx)
	if err != nil || n > 0 {
		return err
	}
	for _, name := range []string{"Indonesia", "Singapura", "Malaysia", "Tiongkok", "Jepang", "Korea Selatan", "India", "Amerika Serikat", "Belanda", "Jerman", "Australia"} {
		c := &domain.Country{Name: name}
		if code, ok := starterCountryCurrency[name]; ok {
			if ref, err := uc.repo.FindCurrencyByCode(ctx, code); err == nil && ref != nil {
				id := ref.ID
				c.CurrencyID = &id
				c.CurrencyCode = strings.ToUpper(strings.TrimSpace(ref.Code))
			}
		}
		if err := uc.repo.Create(ctx, c); err != nil {
			return err
		}
	}
	return nil
}
