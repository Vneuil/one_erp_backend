package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// CityUseCase manages the City master (one country, many cities).
type CityUseCase interface {
	List(ctx context.Context, countryID *uuid.UUID) ([]CityDTO, error)
	Create(ctx context.Context, dto SaveCityDTO) (*CityDTO, error)
	Update(ctx context.Context, id uuid.UUID, dto SaveCityDTO) (*CityDTO, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type cityUseCase struct {
	repo      domain.CityRepository
	countries domain.CountryRepository
}

func NewCityUseCase(repo domain.CityRepository, countries domain.CountryRepository) CityUseCase {
	return &cityUseCase{repo: repo, countries: countries}
}

func toCityDTO(c *domain.City) *CityDTO { return &CityDTO{ID: c.ID, CountryID: c.CountryID, Name: c.Name} }

func (uc *cityUseCase) List(ctx context.Context, countryID *uuid.UUID) ([]CityDTO, error) {
	items, err := uc.repo.List(ctx, countryID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list cities")
	}
	out := make([]CityDTO, len(items))
	for i := range items {
		out[i] = *toCityDTO(&items[i])
	}
	return out, nil
}

func (uc *cityUseCase) check(ctx context.Context, countryID uuid.UUID, name string, selfID *uuid.UUID) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apperrors.NewBadRequest("City name is required")
	}
	country, err := uc.countries.GetByID(ctx, countryID)
	if err != nil {
		return "", apperrors.NewInternal(err, "Failed to get country")
	}
	if country == nil {
		return "", apperrors.NewBadRequest("Country not found")
	}
	existing, err := uc.repo.GetByName(ctx, countryID, name)
	if err != nil {
		return "", apperrors.NewInternal(err, "Failed to check existing city")
	}
	if existing != nil && (selfID == nil || existing.ID != *selfID) {
		return "", apperrors.NewConflict("City already exists in this country")
	}
	return name, nil
}

func (uc *cityUseCase) Create(ctx context.Context, dto SaveCityDTO) (*CityDTO, error) {
	name, err := uc.check(ctx, dto.CountryID, dto.Name, nil)
	if err != nil {
		return nil, err
	}
	c := &domain.City{CountryID: dto.CountryID, Name: name}
	if err := uc.repo.Create(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create city")
	}
	return toCityDTO(c), nil
}

// Update renames a city; its country cannot change (customers are tied to both).
func (uc *cityUseCase) Update(ctx context.Context, id uuid.UUID, dto SaveCityDTO) (*CityDTO, error) {
	c, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get city")
	}
	if c == nil {
		return nil, apperrors.NewNotFound("City not found")
	}
	name, err := uc.check(ctx, c.CountryID, dto.Name, &id)
	if err != nil {
		return nil, err
	}
	c.Name = name
	if err := uc.repo.Update(ctx, c); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update city")
	}
	if err := uc.repo.RenameInCustomers(ctx, id, name); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to sync customers")
	}
	return toCityDTO(c), nil
}

func (uc *cityUseCase) Delete(ctx context.Context, id uuid.UUID) error {
	c, err := uc.repo.GetByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get city")
	}
	if c == nil {
		return apperrors.NewNotFound("City not found")
	}
	n, err := uc.repo.CustomersUsing(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to check city usage")
	}
	if n > 0 {
		return apperrors.NewConflict("Cannot delete city: it is still used by customers")
	}
	if err := uc.repo.Delete(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete city")
	}
	return nil
}

// SeedCities gives a fresh tenant a starter set of Indonesian cities.
func SeedCities(ctx context.Context, cities domain.CityRepository, countries domain.CountryRepository) error {
	id, err := countries.GetByName(ctx, "Indonesia")
	if err != nil || id == nil {
		return err
	}
	existing, err := cities.List(ctx, &id.ID)
	if err != nil || len(existing) > 0 {
		return err
	}
	for _, n := range []string{"Semarang", "Jakarta", "Surabaya", "Bandung", "Yogyakarta", "Medan", "Denpasar"} {
		if err := cities.Create(ctx, &domain.City{CountryID: id.ID, Name: n}); err != nil {
			return err
		}
	}
	return nil
}
