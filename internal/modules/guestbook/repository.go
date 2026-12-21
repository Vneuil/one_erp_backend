package guestbook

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

func (r *repository) createBook(ctx context.Context, v *Book) error {
	tenantctx.SetTenantID(ctx, &v.TenantID)
	return r.db.WithContext(ctx).Create(v).Error
}

func (r *repository) getBook(ctx context.Context, id uuid.UUID) (*Book, error) {
	var v Book
	err := r.q(ctx, &v).Where("id = ?", id).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (r *repository) getBookByKey(ctx context.Context, key string) (*Book, error) {
	var v Book
	err := r.db.WithContext(ctx).Where("key = ?", key).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (r *repository) saveBook(ctx context.Context, v *Book) error {
	return r.db.WithContext(ctx).Save(v).Error
}

func (r *repository) deleteBook(ctx context.Context, id uuid.UUID) error {
	return r.q(ctx, &Book{}).Where("id = ?", id).Delete(&Book{}).Error
}

func (r *repository) listBooks(ctx context.Context) ([]Book, error) {
	var out []Book
	return out, r.q(ctx, &Book{}).Order("created_at desc").Find(&out).Error
}

// createEntry assigns the next running number for the book and stores the entry
// in one transaction, so numbers stay unique even under concurrent check-ins.
func (r *repository) createEntry(ctx context.Context, v *Entry) error {
	tenantctx.SetTenantID(ctx, &v.TenantID)
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var n int
		if err := tx.Raw("UPDATE guestbook_books SET entries = entries + 1 WHERE id = ? RETURNING entries", v.BookID).Scan(&n).Error; err != nil {
			return err
		}
		v.Number = n
		return tx.Create(v).Error
	})
}

type entryFilter struct {
	BookID   *uuid.UUID
	From, To string // YYYY-MM-DD, inclusive
	Search   string
	Limit    int
	Offset   int
}

func (r *repository) listEntries(ctx context.Context, f entryFilter) ([]Entry, int64, error) {
	q := r.q(ctx, &Entry{})
	if f.BookID != nil {
		q = q.Where("book_id = ?", *f.BookID)
	}
	if f.From != "" {
		q = q.Where("visited_at >= ?", f.From)
	}
	if f.To != "" {
		q = q.Where("visited_at < (?::date + 1)", f.To)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("LOWER(name) LIKE ? OR LOWER(company) LIKE ? OR LOWER(meet_who) LIKE ? OR id_number LIKE ? OR phone LIKE ?", like, like, like, "%"+s+"%", "%"+s+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []Entry
	err := q.Order("visited_at desc").Limit(f.Limit).Offset(f.Offset).Find(&out).Error
	return out, total, err
}

func (r *repository) getEntry(ctx context.Context, id uuid.UUID) (*Entry, error) {
	var v Entry
	err := r.q(ctx, &v).Where("id = ?", id).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (r *repository) getEntryByToken(ctx context.Context, bookID uuid.UUID, token string) (*Entry, error) {
	var v Entry
	err := r.db.WithContext(ctx).Where("book_id = ? AND checkout_token = ?", bookID, token).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (r *repository) deleteEntry(ctx context.Context, id uuid.UUID) (bool, error) {
	res := r.q(ctx, &Entry{}).Where("id = ?", id).Delete(&Entry{})
	return res.RowsAffected > 0, res.Error
}

// --- control-plane registry

type registry struct{ db *gorm.DB }

func (g *registry) upsert(ctx context.Context, key string, companyID uuid.UUID, tenantID *uuid.UUID) error {
	var existing BookIndex
	err := g.db.WithContext(ctx).Where("book_key = ?", key).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return g.db.WithContext(ctx).Create(&BookIndex{BookKey: key, CompanyID: companyID, TenantID: tenantID}).Error
	}
	if err != nil {
		return err
	}
	return g.db.WithContext(ctx).Model(&BookIndex{}).Where("id = ?", existing.ID).Updates(map[string]any{"company_id": companyID, "tenant_id": tenantID}).Error
}

func (g *registry) lookup(ctx context.Context, key string) (*BookIndex, error) {
	var v BookIndex
	err := g.db.WithContext(ctx).Where("book_key = ?", key).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &v, err
}

func (g *registry) delete(ctx context.Context, key string) error {
	return g.db.WithContext(ctx).Where("book_key = ?", key).Delete(&BookIndex{}).Error
}
