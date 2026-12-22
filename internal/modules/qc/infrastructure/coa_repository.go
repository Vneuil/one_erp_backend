package infrastructure

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type COARepository struct {
	db *gorm.DB
}

func NewCOARepository(db *gorm.DB) *COARepository {
	return &COARepository{db: db}
}

func (r *COARepository) Create(ctx context.Context, coa *domain.CertificateOfAnalysis) error {
	tenantctx.SetTenantID(ctx, &coa.TenantID)
	return r.db.WithContext(ctx).Create(coa).Error
}

func (r *COARepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.CertificateOfAnalysis, error) {
	var coa domain.CertificateOfAnalysis
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).
		Preload("Parameters", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order asc, created_at asc") }).
		Where("id = ?", id).
		First(&coa).Error
	if err != nil {
		return nil, err
	}
	return &coa, nil
}

func (r *COARepository) List(ctx context.Context, search string) ([]domain.CertificateOfAnalysis, error) {
	var items []domain.CertificateOfAnalysis
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CertificateOfAnalysis{})).
		Preload("Parameters", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order asc, created_at asc") })
	if s := strings.TrimSpace(search); s != "" {
		like := "%" + s + "%"
		db = db.Where("document_no ILIKE ? OR product_name ILIKE ? OR lot_number ILIKE ? OR consignee ILIKE ?", like, like, like, like)
	}
	err := db.Order("issue_date desc, created_at desc").Find(&items).Error
	return items, err
}

func (r *COARepository) Update(ctx context.Context, coa *domain.CertificateOfAnalysis) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("coa_id = ?", coa.ID).Delete(&domain.COAParameterLine{}).Error; err != nil {
			return err
		}
		if err := tx.Omit("Parameters").Save(coa).Error; err != nil {
			return err
		}
		if len(coa.Parameters) > 0 {
			for i := range coa.Parameters {
				coa.Parameters[i].COAID = coa.ID
				if coa.Parameters[i].ID == uuid.Nil {
					coa.Parameters[i].ID = uuid.New()
				}
			}
			if err := tx.Create(&coa.Parameters).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *COARepository) Delete(ctx context.Context, id uuid.UUID) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).Delete(&domain.CertificateOfAnalysis{}).Error
}

func (r *COARepository) CountBySuffix(ctx context.Context, suffix string) (int64, error) {
	var n int64
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CertificateOfAnalysis{})).
		Where("document_no LIKE ?", "%"+suffix).
		Count(&n).Error
	return n, err
}
