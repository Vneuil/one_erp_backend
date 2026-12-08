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

type cityRepository struct{ db *gorm.DB }

func NewCityRepository(db *gorm.DB) domain.CityRepository { return &cityRepository{db: db} }

func (r *cityRepository) Create(ctx context.Context, c *domain.City) error {
	tenantctx.SetTenantID(ctx, &c.TenantID)
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *cityRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.City, error) {
	var c domain.City
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *cityRepository) GetByName(ctx context.Context, countryID uuid.UUID, name string) (*domain.City, error) {
	var c domain.City
	err := r.db.WithContext(ctx).Where("country_id = ? AND LOWER(name) = LOWER(?)", countryID, strings.TrimSpace(name)).First(&c).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *cityRepository) List(ctx context.Context, countryID *uuid.UUID) ([]domain.City, error) {
	var items []domain.City
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.City{}))
	if countryID != nil {
		db = db.Where("country_id = ?", *countryID)
	}
	err := db.Order("name asc").Find(&items).Error
	return items, err
}

func (r *cityRepository) Update(ctx context.Context, c *domain.City) error {
	return r.db.WithContext(ctx).Save(c).Error
}

func (r *cityRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.City{}, id).Error
}

func (r *cityRepository) CustomersUsing(ctx context.Context, id uuid.UUID) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.Customer{}).Where("city_id = ?", id).Count(&n).Error
	return n, err
}

func (r *cityRepository) RenameInCustomers(ctx context.Context, id uuid.UUID, name string) error {
	return r.db.WithContext(ctx).Model(&domain.Customer{}).Where("city_id = ?", id).Update("city", name).Error
}
