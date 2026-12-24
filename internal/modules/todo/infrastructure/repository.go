package infrastructure

import (
	"context"
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/todo/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) domain.Repository { return &repository{db: db} }

func (r *repository) Transaction(ctx context.Context, fn func(domain.Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(&repository{db: tx}) })
}

func first[T any](db *gorm.DB) (*T, error) {
	var out T
	if err := db.First(&out).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &out, nil
}

func (r *repository) Create(ctx context.Context, t *domain.Todo) error {
	return r.db.WithContext(ctx).Create(t).Error
}

func (r *repository) Get(ctx context.Context, companyID, id uuid.UUID) (*domain.Todo, error) {
	return first[domain.Todo](r.db.WithContext(ctx).Where("company_id = ? AND id = ?", companyID, id))
}

func (r *repository) Save(ctx context.Context, t *domain.Todo) error {
	return r.db.WithContext(ctx).Save(t).Error
}

func (r *repository) Delete(ctx context.Context, t *domain.Todo) error {
	return r.db.WithContext(ctx).Delete(t).Error
}

func (r *repository) List(ctx context.Context, f domain.Filter) ([]domain.Todo, int64, error) {
	q := r.db.WithContext(ctx).Model(&domain.Todo{}).Where("company_id = ?", f.CompanyID)
	switch f.Scope {
	case domain.ScopeAssigned:
		q = q.Where("assigned_by = ?", f.Viewer.ID)
	case domain.ScopeTeam:
		q = q.Where("user_id <> ?", f.Viewer.ID)
		if !f.Viewer.IsOwner {
			q = q.Where("visibility = ? AND deleted_by_owner_at IS NULL", domain.VisibilityPublic)
		}
		if f.UserID != uuid.Nil {
			q = q.Where("user_id = ?", f.UserID)
		}
	default:
		q = q.Where("user_id = ?", f.Viewer.ID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Priority != "" {
		q = q.Where("priority = ?", f.Priority)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s) + "%"
		q = q.Where("(title ILIKE ? OR description ILIKE ?)", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var out []domain.Todo
	// Open work first, nearest deadline first.
	err := q.Order("CASE WHEN status = 'done' THEN 1 ELSE 0 END, NULLIF(due_date, '') ASC NULLS LAST, created_at DESC").
		Offset(f.Offset).Limit(f.Limit).Find(&out).Error
	return out, total, err
}

func (r *repository) Summaries(ctx context.Context, companyID uuid.UUID, today string) ([]domain.Summary, error) {
	var out []domain.Summary
	err := r.db.WithContext(ctx).Model(&domain.Todo{}).
		Select(`user_id,
			COUNT(*) FILTER (WHERE status = 'todo') AS todo,
			COUNT(*) FILTER (WHERE status = 'in_progress') AS in_progress,
			COUNT(*) FILTER (WHERE status = 'done') AS done,
			COUNT(*) FILTER (WHERE status <> 'done' AND due_date <> '' AND due_date < ?) AS overdue`, today).
		Where("company_id = ? AND deleted_by_owner_at IS NULL", companyID).
		Group("user_id").Scan(&out).Error
	return out, err
}

func (r *repository) CommentCounts(ctx context.Context, todoIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	out := map[uuid.UUID]int64{}
	if len(todoIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		TodoID uuid.UUID
		N      int64
	}
	err := r.db.WithContext(ctx).Model(&domain.Comment{}).Select("todo_id, COUNT(*) AS n").
		Where("todo_id IN ? AND deleted_by_owner_at IS NULL", todoIDs).Group("todo_id").Scan(&rows).Error
	for _, row := range rows {
		out[row.TodoID] = row.N
	}
	return out, err
}

func (r *repository) CreateComment(ctx context.Context, c *domain.Comment) error {
	return r.db.WithContext(ctx).Create(c).Error
}

func (r *repository) GetComment(ctx context.Context, id uuid.UUID) (*domain.Comment, error) {
	return first[domain.Comment](r.db.WithContext(ctx).Preload("Attachments").Where("id = ?", id))
}

func (r *repository) ListComments(ctx context.Context, todoID uuid.UUID) ([]domain.Comment, error) {
	var out []domain.Comment
	err := r.db.WithContext(ctx).Preload("Attachments").Where("todo_id = ?", todoID).Order("created_at asc").Find(&out).Error
	return out, err
}

func (r *repository) SaveComment(ctx context.Context, c *domain.Comment) error {
	return r.db.WithContext(ctx).Omit(clause.Associations).Save(c).Error
}

func (r *repository) DeleteComment(ctx context.Context, c *domain.Comment) error {
	return r.db.WithContext(ctx).Omit(clause.Associations).Delete(c).Error
}

func (r *repository) GetAttachment(ctx context.Context, id uuid.UUID) (*domain.Attachment, error) {
	return first[domain.Attachment](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *repository) CreateRevisions(ctx context.Context, revs []domain.Revision) error {
	if len(revs) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&revs).Error
}

func (r *repository) ListRevisions(ctx context.Context, todoID uuid.UUID) ([]domain.Revision, error) {
	var out []domain.Revision
	err := r.db.WithContext(ctx).Where("todo_id = ?", todoID).Order("created_at desc").Find(&out).Error
	return out, err
}
