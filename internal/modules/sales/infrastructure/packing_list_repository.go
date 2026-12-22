package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type packingListRepository struct {
	db *gorm.DB
}

func NewPackingListRepository(db *gorm.DB) domain.PackingListRepository {
	return &packingListRepository{db: db}
}

func (r *packingListRepository) Create(ctx context.Context, pl *domain.PackingList) error {
	tenantctx.SetTenantID(ctx, &pl.TenantID)
	return r.db.WithContext(ctx).Create(pl).Error
}

func (r *packingListRepository) Update(ctx context.Context, pl *domain.PackingList) error {
	return r.db.WithContext(ctx).Omit("Lines").Save(pl).Error
}

func (r *packingListRepository) ReplaceLines(ctx context.Context, packingListID uuid.UUID, lines []domain.PackingListLine) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("packing_list_id = ?", packingListID).Delete(&domain.PackingListLine{}).Error; err != nil {
			return err
		}
		if len(lines) == 0 {
			return nil
		}
		for i := range lines {
			lines[i].PackingListID = packingListID
		}
		return tx.Create(&lines).Error
	})
}

func (r *packingListRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.PackingList, error) {
	var pl domain.PackingList
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).
		Preload("Lines", func(db *gorm.DB) *gorm.DB {
			return db.Order("sort_order asc, created_at asc")
		}).
		Where("id = ?", id).
		First(&pl).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &pl, nil
}

func (r *packingListRepository) GetByNumber(ctx context.Context, number string) (*domain.PackingList, error) {
	var pl domain.PackingList
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).
		Where("LOWER(number) = LOWER(?)", strings.TrimSpace(number)).
		First(&pl).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &pl, nil
}

func (r *packingListRepository) List(ctx context.Context, filter domain.PackingListFilter) ([]domain.PackingList, int64, error) {
	var out []domain.PackingList
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PackingList{}))
	if st := strings.TrimSpace(filter.Status); st != "" {
		db = db.Where("status = ?", st)
	}
	if filter.CustomerID != nil {
		db = db.Where("customer_id = ?", *filter.CustomerID)
	}
	if filter.TradeInvoiceID != nil {
		db = db.Where("trade_invoice_id = ?", *filter.TradeInvoiceID)
	}
	if q := strings.TrimSpace(filter.Search); q != "" {
		p := fmt.Sprintf("%%%s%%", q)
		db = db.Where(
			"number ILIKE ? OR customer_name ILIKE ? OR trade_invoice_number ILIKE ? OR ref_number ILIKE ? OR container_number ILIKE ?",
			p, p, p, p, p,
		)
	}
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := db.Preload("Lines", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort_order asc, created_at asc")
	}).
		Order("issue_date desc, created_at desc").
		Offset((filter.Page - 1) * filter.PerPage).
		Limit(filter.PerPage).
		Find(&out).Error
	return out, total, err
}

func (r *packingListRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("packing_list_id = ?", id).Delete(&domain.PackingListLine{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&domain.PackingList{}).Error
	})
}
