package infrastructure

import (
	"context"
	"errors"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type certificateRepository struct {
	db *gorm.DB
}

func NewCertificateRepository(db *gorm.DB) domain.CertificateRepository {
	return &certificateRepository{db: db}
}

func (r *certificateRepository) Create(ctx context.Context, c *domain.SupplierCertificate) error {
	tenantctx.SetTenantID(ctx, &c.TenantID)
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *certificateRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.SupplierCertificate, error) {
	var c domain.SupplierCertificate
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	r.fillSuppliers(ctx, []domain.SupplierCertificate{c}, func(i int, s supplierRef) {
		c.SupplierName, c.SupplierCode = s.Name, s.Code
	})
	return &c, nil
}

type supplierRef struct {
	ID   uuid.UUID
	Name string
	Code string
}

// fillSuppliers looks up vendor names for the given certificates in one query.
func (r *certificateRepository) fillSuppliers(ctx context.Context, items []domain.SupplierCertificate, apply func(i int, s supplierRef)) {
	if len(items) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.SupplierID)
	}
	var refs []supplierRef
	if err := r.db.WithContext(ctx).Table("suppliers").Select("id, name, code").Where("id IN ?", ids).Scan(&refs).Error; err != nil {
		return
	}
	byID := make(map[uuid.UUID]supplierRef, len(refs))
	for _, s := range refs {
		byID[s.ID] = s
	}
	for i, it := range items {
		if s, ok := byID[it.SupplierID]; ok {
			apply(i, s)
		}
	}
}

func (r *certificateRepository) List(ctx context.Context, supplierID *uuid.UUID) ([]domain.SupplierCertificate, error) {
	var items []domain.SupplierCertificate
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.SupplierCertificate{}))
	if supplierID != nil {
		db = db.Where("supplier_id = ?", *supplierID)
	}
	if err := db.Order("valid_until asc, scheme asc").Find(&items).Error; err != nil {
		return nil, err
	}
	r.fillSuppliers(ctx, items, func(i int, s supplierRef) {
		items[i].SupplierName, items[i].SupplierCode = s.Name, s.Code
	})
	return items, nil
}

func (r *certificateRepository) Update(ctx context.Context, c *domain.SupplierCertificate) error {
	return r.db.WithContext(ctx).Save(c).Error
}

func (r *certificateRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.SupplierCertificate{}, "id = ?", id).Error
}

func (r *certificateRepository) SupplierExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var n int64
	err := r.db.WithContext(ctx).Table("suppliers").Where("id = ? AND deleted_at IS NULL", id).Count(&n).Error
	return n > 0, err
}
