package types

import (
	"math"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	DocStatusDraft  = "draft"
	DocStatusPosted = "posted"
)

// DocumentLockFields tracks Draft -> Posted finalization state on operational documents.
type DocumentLockFields struct {
	DocumentStatus string     `gorm:"type:varchar(20);not null;default:'draft';index" json:"documentStatus"`
	PostedAt       *time.Time `json:"postedAt,omitempty"`
	PostedBy       string     `gorm:"type:varchar(255);default:''" json:"postedBy,omitempty"`
}

func (d *DocumentLockFields) IsPosted() bool {
	return strings.EqualFold(strings.TrimSpace(d.DocumentStatus), DocStatusPosted)
}

func (d *DocumentLockFields) MarkPosted(actorName string) {
	now := time.Now().UTC()
	d.DocumentStatus = DocStatusPosted
	d.PostedAt = &now
	if name := strings.TrimSpace(actorName); name != "" {
		d.PostedBy = name
	}
}

// BaseEntity contains standard audit fields for all domain models
type BaseEntity struct {
	ID        uuid.UUID      `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CreatedAt time.Time      `gorm:"not null" json:"createdAt"`
	CreatedBy string         `gorm:"type:varchar(255);default:''" json:"createdBy,omitempty"`
	UpdatedAt time.Time      `gorm:"not null" json:"updatedAt"`
	UpdatedBy string         `gorm:"type:varchar(255);default:''" json:"updatedBy,omitempty"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deletedAt,omitempty"`
}

// BeforeCreate hook generates a UUID if not provided and records CreatedBy from the request actor.
// UpdatedBy is intentionally left empty on initial creation so the UI can distinguish unedited records.
func (b *BaseEntity) BeforeCreate(tx *gorm.DB) error {
	if b.ID == uuid.Nil {
		b.ID = uuid.New()
	}
	if b.CreatedBy == "" && tx != nil && tx.Statement != nil && tx.Statement.Context != nil {
		if name := actor.DisplayNameFrom(tx.Statement.Context); name != "" {
			b.CreatedBy = name
		}
	}
	return nil
}

// BeforeUpdate hook records UpdatedBy from the request actor without overwriting CreatedBy.
func (b *BaseEntity) BeforeUpdate(tx *gorm.DB) error {
	if tx != nil && tx.Statement != nil && tx.Statement.Context != nil {
		if name := actor.DisplayNameFrom(tx.Statement.Context); name != "" {
			b.UpdatedBy = name
			if tx.Statement.Schema != nil {
				tx.Statement.SetColumn("updated_by", name)
			}
		}
	}
	return nil
}

// PaginationQuery represents standard query params for pagination
type PaginationQuery struct {
	Page    int    `query:"page"`
	PerPage int    `query:"perPage"`
	SortBy  string `query:"sortBy"`
	SortDir string `query:"sortDir"`
	Search  string `query:"search"`
}

func (p *PaginationQuery) SetDefaults() {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PerPage <= 0 {
		p.PerPage = 10
	}
	if p.PerPage > 100 {
		p.PerPage = 100
	}
	if p.SortDir != "asc" && p.SortDir != "desc" {
		p.SortDir = "desc"
	}
}

func (p *PaginationQuery) Offset() int {
	return (p.Page - 1) * p.PerPage
}

// PaginationMeta represents pagination metadata in API responses
type PaginationMeta struct {
	CurrentPage int   `json:"currentPage"`
	PerPage     int   `json:"perPage"`
	TotalItems  int64 `json:"totalItems"`
	TotalPages  int   `json:"totalPages"`
}

func NewPaginationMeta(totalItems int64, page, perPage int) PaginationMeta {
	totalPages := 0
	if perPage > 0 {
		totalPages = int(math.Ceil(float64(totalItems) / float64(perPage)))
	}
	return PaginationMeta{
		CurrentPage: page,
		PerPage:     perPage,
		TotalItems:  totalItems,
		TotalPages:  totalPages,
	}
}
