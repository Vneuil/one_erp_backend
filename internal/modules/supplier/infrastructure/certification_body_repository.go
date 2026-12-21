package infrastructure

import (
	"context"
	"errors"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type certificationBodyRepository struct {
	db *gorm.DB
}

func NewCertificationBodyRepository(db *gorm.DB) domain.CertificationBodyRepository {
	return &certificationBodyRepository{db: db}
}

func (r *certificationBodyRepository) Create(ctx context.Context, b *domain.CertificationBody) error {
	tenantctx.SetTenantID(ctx, &b.TenantID)
	return r.db.WithContext(ctx).Create(b).Error
}

func (r *certificationBodyRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.CertificationBody, error) {
	var b domain.CertificationBody
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *certificationBodyRepository) GetByName(ctx context.Context, name string) (*domain.CertificationBody, error) {
	var b domain.CertificationBody
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("LOWER(name) = LOWER(?)", name).First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *certificationBodyRepository) List(ctx context.Context) ([]domain.CertificationBody, error) {
	var items []domain.CertificationBody
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CertificationBody{})).Order("name asc").Find(&items).Error
	return items, err
}

func (r *certificationBodyRepository) Update(ctx context.Context, b *domain.CertificationBody) error {
	return r.db.WithContext(ctx).Save(b).Error
}

func (r *certificationBodyRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.CertificationBody{}, "id = ?", id).Error
}

func (r *certificationBodyRepository) CertificatesUsing(ctx context.Context, id uuid.UUID) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.SupplierCertificate{}).Where("issuer_id = ?", id).Count(&n).Error
	return n, err
}

func (r *certificationBodyRepository) RenameInCertificates(ctx context.Context, id uuid.UUID, name string) error {
	return r.db.WithContext(ctx).Model(&domain.SupplierCertificate{}).Where("issuer_id = ?", id).Update("issuer", name).Error
}
