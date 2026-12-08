package infrastructure

import (
	"context"
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type countryRepository struct{ db *gorm.DB }

func NewCountryRepository(db *gorm.DB) domain.CountryRepository { return &countryRepository{db: db} }

func (r *countryRepository) Create(ctx context.Context, c *domain.Country) error {
	tenantctx.SetTenantID(ctx, &c.TenantID)
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *countryRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Country, error) {
	var c domain.Country
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *countryRepository) GetByName(ctx context.Context, name string) (*domain.Country, error) {
	var c domain.Country
	if err := r.db.WithContext(ctx).Where("LOWER(name) = LOWER(?)", strings.TrimSpace(name)).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *countryRepository) List(ctx context.Context) ([]domain.Country, error) {
	var items []domain.Country
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.Country{}))
	err := db.Order("name asc").Find(&items).Error
	return items, err
}

func (r *countryRepository) Update(ctx context.Context, c *domain.Country) error {
	return r.db.WithContext(ctx).Save(c).Error
}

func (r *countryRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.Country{}, id).Error
}

func (r *countryRepository) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.Country{}).Count(&n).Error
	return n, err
}

func (r *countryRepository) CustomersUsing(ctx context.Context, id uuid.UUID) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.Customer{}).Where("country_id = ?", id).Count(&n).Error
	return n, err
}

func (r *countryRepository) RenameInCustomers(ctx context.Context, id uuid.UUID, name string) error {
	return r.db.WithContext(ctx).Model(&domain.Customer{}).Where("country_id = ?", id).Update("country_name", name).Error
}

func (r *countryRepository) CitiesIn(ctx context.Context, id uuid.UUID) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.City{}).Where("country_id = ?", id).Count(&n).Error
	return n, err
}
