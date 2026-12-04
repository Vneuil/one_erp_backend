package types_test

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"gorm.io/gorm"
)

func TestPaginationQuery_SetDefaults(t *testing.T) {
	q := types.PaginationQuery{}
	q.SetDefaults()

	if q.Page != 1 {
		t.Errorf("expected default page to be 1, got %d", q.Page)
	}
	if q.PerPage != 10 {
		t.Errorf("expected default perPage to be 10, got %d", q.PerPage)
	}
	if q.SortDir != "desc" {
		t.Errorf("expected default sortDir to be desc, got %s", q.SortDir)
	}

	q2 := types.PaginationQuery{Page: 2, PerPage: 150}
	q2.SetDefaults()
	if q2.PerPage != 100 {
		t.Errorf("expected perPage cap at 100, got %d", q2.PerPage)
	}
	if q2.Offset() != 100 {
		t.Errorf("expected offset to be 100, got %d", q2.Offset())
	}
}

func TestNewPaginationMeta(t *testing.T) {
	meta := types.NewPaginationMeta(55, 1, 10)
	if meta.TotalPages != 6 {
		t.Errorf("expected 6 total pages, got %d", meta.TotalPages)
	}
	if meta.TotalItems != 55 {
		t.Errorf("expected 55 total items, got %d", meta.TotalItems)
	}
}

func TestBaseEntity_AuditHooks(t *testing.T) {
	// 1. Name preferred over Email on BeforeCreate; UpdatedBy stays empty
	ctx := actor.WithName(actor.WithEmail(context.Background(), "adi@manna.id"), "Adi Pratama")
	tx := &gorm.DB{Statement: &gorm.Statement{Context: ctx}}

	var e types.BaseEntity
	if err := e.BeforeCreate(tx); err != nil {
		t.Fatalf("BeforeCreate error: %v", err)
	}
	if e.CreatedBy != "Adi Pratama" {
		t.Fatalf("CreatedBy = %q, want Adi Pratama", e.CreatedBy)
	}
	if e.UpdatedBy != "" {
		t.Fatalf("UpdatedBy on create = %q, want empty", e.UpdatedBy)
	}

	// 2. Fallback to Email when Name is empty
	ctxEmail := actor.WithEmail(context.Background(), "qc@manna.id")
	txEmail := &gorm.DB{Statement: &gorm.Statement{Context: ctxEmail}}
	var e2 types.BaseEntity
	if err := e2.BeforeCreate(txEmail); err != nil {
		t.Fatalf("BeforeCreate fallback error: %v", err)
	}
	if e2.CreatedBy != "qc@manna.id" {
		t.Fatalf("CreatedBy fallback = %q, want qc@manna.id", e2.CreatedBy)
	}

	// 3. Explicit CreatedBy is preserved on BeforeCreate
	e3 := types.BaseEntity{CreatedBy: "Preset Author"}
	if err := e3.BeforeCreate(tx); err != nil {
		t.Fatalf("BeforeCreate preset error: %v", err)
	}
	if e3.CreatedBy != "Preset Author" {
		t.Fatalf("CreatedBy preset = %q, want Preset Author", e3.CreatedBy)
	}

	// 4. BeforeUpdate sets UpdatedBy without overwriting CreatedBy
	ctxEditor := actor.WithName(context.Background(), "Mas Mario")
	txEditor := &gorm.DB{Statement: &gorm.Statement{Context: ctxEditor}}
	if err := e.BeforeUpdate(txEditor); err != nil {
		t.Fatalf("BeforeUpdate error: %v", err)
	}
	if e.CreatedBy != "Adi Pratama" {
		t.Fatalf("CreatedBy overwritten on update: %q", e.CreatedBy)
	}
	if e.UpdatedBy != "Mas Mario" {
		t.Fatalf("UpdatedBy = %q, want Mas Mario", e.UpdatedBy)
	}
}
