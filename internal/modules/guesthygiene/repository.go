package guesthygiene

import (
	"context"
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type repository struct{ db *gorm.DB }

func newRepository(db *gorm.DB) *repository { return &repository{db: db} }

func (r *repository) q(ctx context.Context, model any) *gorm.DB {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(model))
}

func (r *repository) createForm(ctx context.Context, v *Form) error {
	tenantctx.SetTenantID(ctx, &v.TenantID)
	return r.db.WithContext(ctx).Create(v).Error
}

func (r *repository) getForm(ctx context.Context, id uuid.UUID) (*Form, error) {
	var v Form
	err := r.q(ctx, &v).Where("id = ?", id).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (r *repository) getFormByKey(ctx context.Context, key string) (*Form, error) {
	var v Form
	err := r.db.WithContext(ctx).Where("key = ?", key).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (r *repository) saveForm(ctx context.Context, v *Form) error {
	return r.db.WithContext(ctx).Save(v).Error
}

func (r *repository) deleteForm(ctx context.Context, id uuid.UUID) error {
	return r.q(ctx, &Form{}).Where("id = ?", id).Delete(&Form{}).Error
}

func (r *repository) listForms(ctx context.Context) ([]Form, error) {
	var out []Form
	return out, r.q(ctx, &Form{}).Order("created_at desc").Find(&out).Error
}

// createEntry assigns the next running number for the form and stores the
// entry in one transaction, so numbers stay unique under concurrent check-ins.
func (r *repository) createEntry(ctx context.Context, v *Entry) error {
	tenantctx.SetTenantID(ctx, &v.TenantID)
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n int
		if err := tx.Raw("UPDATE guesthygiene_forms SET entries = entries + 1 WHERE id = ? RETURNING entries", v.FormID).Scan(&n).Error; err != nil {
			return err
		}
		v.Number = n
		return tx.Create(v).Error
	})
}

func (r *repository) getEntry(ctx context.Context, id uuid.UUID) (*Entry, error) {
	var v Entry
	err := r.q(ctx, &v).Where("id = ?", id).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

type entryFilter struct {
	FormID   *uuid.UUID
	From, To string // YYYY-MM-DD, inclusive
	Search   string
	RiskOnly bool
	Limit    int
	Offset   int
}

func (r *repository) listEntries(ctx context.Context, f entryFilter) ([]Entry, int64, error) {
	q := r.q(ctx, &Entry{})
	if f.FormID != nil {
		q = q.Where("form_id = ?", *f.FormID)
	}
	if f.From != "" {
		q = q.Where("visited_at >= ?", f.From)
	}
	if f.To != "" {
		q = q.Where("visited_at < (?::date + 1)", f.To)
	}
	if f.RiskOnly {
		q = q.Where("has_risk = true")
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(company) LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []Entry
	err := q.Order("visited_at desc").Limit(f.Limit).Offset(f.Offset).Find(&out).Error
	return out, total, err
}

func (r *repository) deleteEntry(ctx context.Context, id uuid.UUID) (bool, error) {
	res := r.q(ctx, &Entry{}).Where("id = ?", id).Delete(&Entry{})
	return res.RowsAffected > 0, res.Error
}

// --- control-plane registry

type registry struct{ db *gorm.DB }

func (g *registry) upsert(ctx context.Context, key string, companyID uuid.UUID, tenantID *uuid.UUID) error {
	var existing FormIndex
	err := g.db.WithContext(ctx).Where("form_key = ?", key).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return g.db.WithContext(ctx).Create(&FormIndex{FormKey: key, CompanyID: companyID, TenantID: tenantID}).Error
	}
	if err != nil {
		return err
	}
	return g.db.WithContext(ctx).Model(&FormIndex{}).Where("id = ?", existing.ID).Updates(map[string]any{"company_id": companyID, "tenant_id": tenantID}).Error
}

func (g *registry) lookup(ctx context.Context, key string) (*FormIndex, error) {
	var v FormIndex
	err := g.db.WithContext(ctx).Where("form_key = ?", key).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (g *registry) delete(ctx context.Context, key string) error {
	return g.db.WithContext(ctx).Where("form_key = ?", key).Delete(&FormIndex{}).Error
}
