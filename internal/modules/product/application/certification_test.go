package application

import (
	"context"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/google/uuid"
)

type certRepoStub struct {
	domain.ProductRepository
	certs map[uuid.UUID]*domain.Certification
	byCode map[string]*domain.Certification
}

func newCertRepoStub() *certRepoStub {
	return &certRepoStub{
		certs:  make(map[uuid.UUID]*domain.Certification),
		byCode: make(map[string]*domain.Certification),
	}
}

func (r *certRepoStub) CreateCertification(ctx context.Context, c *domain.Certification) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	r.certs[c.ID] = c
	r.byCode[c.Code] = c
	return nil
}

func (r *certRepoStub) GetCertificationByID(ctx context.Context, id uuid.UUID) (*domain.Certification, error) {
	return r.certs[id], nil
}

func (r *certRepoStub) GetCertificationByCode(ctx context.Context, code string) (*domain.Certification, error) {
	return r.byCode[code], nil
}

func (r *certRepoStub) ListCertifications(ctx context.Context) ([]domain.Certification, error) {
	var list []domain.Certification
	for _, c := range r.certs {
		list = append(list, *c)
	}
	return list, nil
}

func (r *certRepoStub) UpdateCertification(ctx context.Context, c *domain.Certification) error {
	r.certs[c.ID] = c
	r.byCode[c.Code] = c
	return nil
}

func (r *certRepoStub) DeleteCertification(ctx context.Context, id uuid.UUID) error {
	if c, ok := r.certs[id]; ok {
		delete(r.byCode, c.Code)
		delete(r.certs, id)
	}
	return nil
}

func TestCertificationAttachmentCreateAndUpdate(t *testing.T) {
	repo := newCertRepoStub()
	uc := NewProductUseCase(repo)

	// 1. Create certification with attachment
	created, err := uc.CreateCertification(context.Background(), CreateCertificationDTO{
		Code:           "ISO22000",
		Name:           "ISO 22000 Food Safety",
		Description:    "Food safety management standard",
		Attachment:     "product-certifications/abc/iso22000.pdf",
		AttachmentName: "iso22000.pdf",
	})
	if err != nil {
		t.Fatalf("unexpected error creating cert: %v", err)
	}
	if created.Code != "ISO22000" || created.Attachment != "product-certifications/abc/iso22000.pdf" || created.AttachmentName != "iso22000.pdf" {
		t.Fatalf("unexpected created cert: %+v", created)
	}

	// 2. Update certification attachment
	newAttachment := "product-certifications/xyz/iso22000_v2.pdf"
	newName := "iso22000_v2.pdf"
	updated, err := uc.UpdateCertification(context.Background(), created.ID, UpdateCertificationDTO{
		Attachment:     &newAttachment,
		AttachmentName: &newName,
	})
	if err != nil {
		t.Fatalf("unexpected error updating cert: %v", err)
	}
	if updated.Attachment != newAttachment || updated.AttachmentName != newName {
		t.Fatalf("unexpected updated cert: %+v", updated)
	}
}

func TestCertificationStatusAndValidityPeriod(t *testing.T) {
	repo := newCertRepoStub()
	uc := NewProductUseCase(repo)
	ctx := context.Background()

	// 1. Default IsActive = true when omitted
	created, err := uc.CreateCertification(ctx, CreateCertificationDTO{
		Code:       "HALAL",
		Name:       "Halal BPJPH",
		ValidFrom:  "2026-01-01",
		ValidUntil: "2099-12-31",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !created.IsActive || created.EffectiveStatus != "active" {
		t.Fatalf("expected active cert, got isActive=%v status=%s", created.IsActive, created.EffectiveStatus)
	}

	// 2. Reject invalid date order & invalid format
	if _, err := uc.CreateCertification(ctx, CreateCertificationDTO{
		Code:       "BAD1",
		Name:       "Bad Date Order",
		ValidFrom:  "2026-10-10",
		ValidUntil: "2026-10-01",
	}); err == nil {
		t.Fatal("expected error when validUntil < validFrom")
	}
	if _, err := uc.CreateCertification(ctx, CreateCertificationDTO{
		Code:      "BAD2",
		Name:      "Bad Format",
		ValidFrom: "10-10-2026",
	}); err == nil {
		t.Fatal("expected error for non-YYYY-MM-DD date")
	}

	// 3. Toggle inactive -> active, and clear dates
	falseVal := false
	deactivated, err := uc.UpdateCertification(ctx, created.ID, UpdateCertificationDTO{
		IsActive: &falseVal,
	})
	if err != nil {
		t.Fatalf("failed to deactivate: %v", err)
	}
	if deactivated.IsActive || deactivated.EffectiveStatus != "inactive" {
		t.Fatalf("expected inactive status, got isActive=%v status=%s", deactivated.IsActive, deactivated.EffectiveStatus)
	}

	trueVal := true
	empty := ""
	reactivated, err := uc.UpdateCertification(ctx, created.ID, UpdateCertificationDTO{
		IsActive:   &trueVal,
		ValidFrom:  &empty,
		ValidUntil: &empty,
	})
	if err != nil {
		t.Fatalf("failed to reactivate: %v", err)
	}
	if !reactivated.IsActive || reactivated.ValidFrom != "" || reactivated.ValidUntil != "" || reactivated.EffectiveStatus != "active" {
		t.Fatalf("unexpected reactivated state: %+v", reactivated)
	}

	// 4. Effective status computation across boundary dates
	ref := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	if s := ComputeCertificationEffectiveStatus(false, "2026-01-01", "2027-01-01", ref); s != "inactive" {
		t.Fatalf("expected inactive, got %s", s)
	}
	if s := ComputeCertificationEffectiveStatus(true, "2025-01-01", "2026-12-16", ref); s != "expired" {
		t.Fatalf("expected expired, got %s", s)
	}
	if s := ComputeCertificationEffectiveStatus(true, "2027-01-01", "2028-01-01", ref); s != "not_yet_valid" {
		t.Fatalf("expected not_yet_valid, got %s", s)
	}
	if s := ComputeCertificationEffectiveStatus(true, "2026-01-01", "2027-01-17", ref); s != "expiring_soon" {
		t.Fatalf("expected expiring_soon at exact 1-month boundary, got %s", s)
	}
	if s := ComputeCertificationEffectiveStatus(true, "2026-01-01", "2027-01-18", ref); s != "active" {
		t.Fatalf("expected active 1 day after 1-month boundary, got %s", s)
	}
	if s := ComputeCertificationEffectiveStatus(true, "2026-01-01", "2027-06-01", ref); s != "active" {
		t.Fatalf("expected active, got %s", s)
	}
}
