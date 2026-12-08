package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type assetsRepository struct {
	db *gorm.DB
}

func NewAssetsRepository(db *gorm.DB) domain.AssetsRepository {
	return &assetsRepository{db: db}
}

func (r *assetsRepository) RunInTx(ctx context.Context, fn func(txRepo domain.AssetsRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&assetsRepository{db: tx})
	})
}

func (r *assetsRepository) CreateAsset(ctx context.Context, a *domain.FixedAsset) error {
	tenantctx.SetTenantID(ctx, &a.TenantID)
	return r.db.WithContext(ctx).Create(a).Error
}

func (r *assetsRepository) GetAssetByID(ctx context.Context, id uuid.UUID) (*domain.FixedAsset, error) {
	var a domain.FixedAsset
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).First(&a).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

func (r *assetsRepository) ListAssets(ctx context.Context, query types.PaginationQuery) ([]domain.FixedAsset, int64, error) {
	var assets []domain.FixedAsset
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.FixedAsset{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("asset_code ILIKE ? OR name ILIKE ? OR location ILIKE ?", pattern, pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&assets).Error
	return assets, total, err
}

func (r *assetsRepository) ListAllAssets(ctx context.Context) ([]domain.FixedAsset, error) {
	var assets []domain.FixedAsset
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Order("created_at desc").Find(&assets).Error
	return assets, err
}

func (r *assetsRepository) UpdateAsset(ctx context.Context, a *domain.FixedAsset) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx)).Save(a).Error
}

// CountAssets intentionally returns a platform-wide count across all tenants.
// It is only called from SeedInitialData (internal/modules/assets/application/usecase.go)
// to decide whether sample data has already been seeded on first boot, and is
// never exposed via a tenant-facing handler or endpoint, so it must remain unscoped.
func (r *assetsRepository) CountAssets(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.FixedAsset{}).Count(&total).Error
	return total, err
}

func (r *assetsRepository) CreateDepreciationPosting(ctx context.Context, p *domain.DepreciationPosting) error {
	tenantctx.SetTenantID(ctx, &p.TenantID)
	if p.BookType == "" {
		p.BookType = domain.BookTypeCommercial
	}
	return r.db.WithContext(ctx).Create(p).Error
}

func (r *assetsRepository) ListDepreciationPostings(ctx context.Context, period string) ([]domain.DepreciationPosting, error) {
	return r.ListDepreciationPostingsByBook(ctx, nil, domain.BookTypeCommercial, period)
}

func (r *assetsRepository) ListDepreciationPostingsByBook(ctx context.Context, assetID *uuid.UUID, bookType string, period string) ([]domain.DepreciationPosting, error) {
	var out []domain.DepreciationPosting
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.DepreciationPosting{}))
	if assetID != nil {
		db = db.Where("asset_id = ?", *assetID)
	}
	if bookType != "" {
		if bookType == domain.BookTypeCommercial {
			db = db.Where("book_type = ? OR book_type = '' OR book_type IS NULL", bookType)
		} else {
			db = db.Where("book_type = ?", bookType)
		}
	}
	if period != "" {
		db = db.Where("period = ?", period)
	}
	err := db.Order("period asc, created_at asc").Find(&out).Error
	return out, err
}

func (r *assetsRepository) CreateBook(ctx context.Context, b *domain.AssetDepreciationBook) error {
	tenantctx.SetTenantID(ctx, &b.TenantID)
	return r.db.WithContext(ctx).Create(b).Error
}

func (r *assetsRepository) GetBook(ctx context.Context, assetID uuid.UUID, bookType string) (*domain.AssetDepreciationBook, error) {
	var b domain.AssetDepreciationBook
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("asset_id = ? AND book_type = ?", assetID, bookType).First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *assetsRepository) ListBooksByAsset(ctx context.Context, assetID uuid.UUID) ([]domain.AssetDepreciationBook, error) {
	var out []domain.AssetDepreciationBook
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("asset_id = ?", assetID).Order("book_type asc").Find(&out).Error
	return out, err
}

func (r *assetsRepository) ListAllBooks(ctx context.Context) ([]domain.AssetDepreciationBook, error) {
	var out []domain.AssetDepreciationBook
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Order("asset_id asc, book_type asc").Find(&out).Error
	return out, err
}

func (r *assetsRepository) UpdateBook(ctx context.Context, b *domain.AssetDepreciationBook) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx)).Save(b).Error
}

func (r *assetsRepository) CreateReassessment(ctx context.Context, re *domain.AssetReassessment) error {
	tenantctx.SetTenantID(ctx, &re.TenantID)
	return r.db.WithContext(ctx).Create(re).Error
}

func (r *assetsRepository) GetReassessmentByID(ctx context.Context, id uuid.UUID) (*domain.AssetReassessment, error) {
	var re domain.AssetReassessment
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).First(&re).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &re, nil
}

func (r *assetsRepository) ListReassessments(ctx context.Context, assetID *uuid.UUID, bookType string, status string) ([]domain.AssetReassessment, error) {
	var out []domain.AssetReassessment
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.AssetReassessment{}))
	if assetID != nil {
		db = db.Where("asset_id = ?", *assetID)
	}
	if bookType != "" {
		db = db.Where("book_type = ?", bookType)
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	err := db.Order("created_at desc").Find(&out).Error
	return out, err
}

func (r *assetsRepository) ListApprovedReassessments(ctx context.Context, assetID *uuid.UUID, bookType string) ([]domain.AssetReassessment, error) {
	var out []domain.AssetReassessment
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.AssetReassessment{})).
		Where("status = ?", domain.ReassessmentStatusApproved)
	if assetID != nil {
		db = db.Where("asset_id = ?", *assetID)
	}
	if bookType != "" {
		db = db.Where("book_type = ?", bookType)
	}
	err := db.Order("effective_date asc, created_at asc").Find(&out).Error
	return out, err
}

func (r *assetsRepository) UpdateReassessment(ctx context.Context, re *domain.AssetReassessment) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx)).Save(re).Error
}

func (r *assetsRepository) CreateAuditLog(ctx context.Context, log *domain.AssetAuditLog) error {
	tenantctx.SetTenantID(ctx, &log.TenantID)
	return r.db.WithContext(ctx).Create(log).Error
}

func (r *assetsRepository) ListAuditLogsByAsset(ctx context.Context, assetID uuid.UUID) ([]domain.AssetAuditLog, error) {
	var out []domain.AssetAuditLog
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).
		Where("asset_id = ?", assetID).
		Order("created_at desc").
		Find(&out).Error
	return out, err
}

func (r *assetsRepository) ListCategories(ctx context.Context) ([]domain.AssetCategory, error) {
	var out []domain.AssetCategory
	err := r.db.WithContext(ctx).Order("created_at asc, label asc").Find(&out).Error
	return out, err
}

func (r *assetsRepository) GetCategoryByID(ctx context.Context, id uuid.UUID) (*domain.AssetCategory, error) {
	var c domain.AssetCategory
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *assetsRepository) GetCategoryByValue(ctx context.Context, value string) (*domain.AssetCategory, error) {
	var c domain.AssetCategory
	if err := r.db.WithContext(ctx).Where("value = ?", value).First(&c).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func (r *assetsRepository) CreateCategory(ctx context.Context, c *domain.AssetCategory) error {
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *assetsRepository) UpdateCategory(ctx context.Context, c *domain.AssetCategory) error {
	return r.db.WithContext(ctx).Save(c).Error
}

func (r *assetsRepository) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.AssetCategory{}, "id = ?", id).Error
}

// CountAssetsByCategory counts assets across all tenants of the company
// database, so a category in use anywhere cannot be deleted.
func (r *assetsRepository) CountAssetsByCategory(ctx context.Context, value string) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).Model(&domain.FixedAsset{}).Where("category = ?", value).Count(&n).Error
	return n, err
}

func (r *assetsRepository) ListAssetsByCategory(ctx context.Context, value string) ([]domain.FixedAsset, error) {
	var out []domain.FixedAsset
	err := r.db.WithContext(ctx).Where("category = ?", value).Order("asset_code asc").Find(&out).Error
	return out, err
}
