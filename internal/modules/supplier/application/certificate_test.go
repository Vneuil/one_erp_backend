package application

import (
	"context"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	"github.com/google/uuid"
)

type fakeCertRepo struct {
	items          map[uuid.UUID]*domain.SupplierCertificate
	supplierExists bool
}

func newFakeCertRepo() *fakeCertRepo {
	return &fakeCertRepo{items: map[uuid.UUID]*domain.SupplierCertificate{}, supplierExists: true}
}

func (f *fakeCertRepo) Create(_ context.Context, c *domain.SupplierCertificate) error {
	c.ID = uuid.New()
	f.items[c.ID] = c
	return nil
}
func (f *fakeCertRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.SupplierCertificate, error) {
	return f.items[id], nil
}
func (f *fakeCertRepo) List(_ context.Context, _ *uuid.UUID) ([]domain.SupplierCertificate, error) {
	var out []domain.SupplierCertificate
	for _, c := range f.items {
		out = append(out, *c)
	}
	return out, nil
}
func (f *fakeCertRepo) Update(_ context.Context, c *domain.SupplierCertificate) error {
	f.items[c.ID] = c
	return nil
}
func (f *fakeCertRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(f.items, id)
	return nil
}
func (f *fakeCertRepo) SupplierExists(context.Context, uuid.UUID) (bool, error) {
	return f.supplierExists, nil
}

func TestCertificateEffectiveStatus(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name, status, from, until, want string
	}{
		{"open ended", "active", "", "", CertEffActive},
		{"valid far", "active", "2026-01-01", "2027-12-31", CertEffActive},
		{"expiring in 30d", "active", "2026-01-01", "2027-01-17", CertEffExpiringSoon},
		{"expiring at exact 1-month boundary", "active", "2026-01-01", "2027-01-18", CertEffExpiringSoon},
		{"active 1 day after 1-month boundary", "active", "2026-01-01", "2027-01-19", CertEffActive},
		{"expires today still valid", "active", "", "2026-12-18", CertEffExpiringSoon},
		{"expired yesterday", "active", "", "2026-12-17", CertEffExpired},
		{"not yet valid", "active", "2027-01-01", "2028-01-01", CertEffNotYetValid},
		{"suspended beats dates", "suspended", "", "2030-01-01", CertEffSuspended},
		{"revoked beats dates", "revoked", "", "2030-01-01", CertEffRevoked},
	}
	for _, tc := range cases {
		if got := CertificateEffectiveStatus(tc.status, tc.from, tc.until, now); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.name, got, tc.want)
		}
	}
}

func TestCertificateCreateValidation(t *testing.T) {
	repo := newFakeCertRepo()
	uc := NewCertificateUseCase(repo)
	ctx := context.Background()
	sid := uuid.New()

	if _, err := uc.Create(ctx, CreateCertificateDTO{SupplierID: sid, Scheme: "Halal"}); err == nil {
		t.Fatal("number should be required")
	}
	if _, err := uc.Create(ctx, CreateCertificateDTO{SupplierID: sid, Scheme: "Halal", Number: "H-1", ValidFrom: "2026-02-01", ValidUntil: "2026-01-01"}); err == nil {
		t.Fatal("until before from should fail")
	}
	repo.supplierExists = false
	if _, err := uc.Create(ctx, CreateCertificateDTO{SupplierID: sid, Scheme: "Halal", Number: "H-1"}); err == nil {
		t.Fatal("unknown supplier should fail")
	}
	repo.supplierExists = true
	got, err := uc.Create(ctx, CreateCertificateDTO{SupplierID: sid, Scheme: " Halal ", Number: "H-1", ValidUntil: "2099-01-01"})
	if err != nil || got.Scheme != "Halal" || got.Status != "active" {
		t.Fatalf("create failed: %+v %v", got, err)
	}
}

func TestCertificateStatusTransitions(t *testing.T) {
	repo := newFakeCertRepo()
	uc := NewCertificateUseCase(repo)
	ctx := context.Background()
	c, _ := uc.Create(ctx, CreateCertificateDTO{SupplierID: uuid.New(), Scheme: "FSSC", Number: "F-1", ValidUntil: "2099-01-01"})

	if _, err := uc.SetStatus(ctx, c.ID, SetCertificateStatusDTO{Action: "suspend"}); err == nil {
		t.Fatal("suspend without reason must fail")
	}
	s, err := uc.SetStatus(ctx, c.ID, SetCertificateStatusDTO{Action: "suspend", Reason: "audit"})
	if err != nil || s.EffectiveStatus != CertEffSuspended {
		t.Fatalf("suspend: %+v %v", s, err)
	}
	r, err := uc.SetStatus(ctx, c.ID, SetCertificateStatusDTO{Action: "resume"})
	if err != nil || r.EffectiveStatus != CertEffActive || r.StatusReason != "" {
		t.Fatalf("resume: %+v %v", r, err)
	}
	if _, err := uc.SetStatus(ctx, c.ID, SetCertificateStatusDTO{Action: "revoke", Reason: "fraud"}); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.SetStatus(ctx, c.ID, SetCertificateStatusDTO{Action: "resume"}); err == nil {
		t.Fatal("revoked cannot be resumed")
	}
	if _, err := uc.SetStatus(ctx, c.ID, SetCertificateStatusDTO{Action: "bogus"}); err == nil {
		t.Fatal("unknown action must fail")
	}
}

func TestCertificateGetByIDAndAttachmentUpdate(t *testing.T) {
	repo := newFakeCertRepo()
	uc := NewCertificateUseCase(repo)
	ctx := context.Background()

	if _, err := uc.GetByID(ctx, uuid.New()); err == nil {
		t.Fatal("expected not found error for unknown ID")
	}

	created, err := uc.Create(ctx, CreateCertificateDTO{
		SupplierID: uuid.New(),
		Scheme:     "Organic EU",
		Number:     "CU-820674",
		ValidUntil: "2099-01-01",
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}

	key := "tenants/t1/supplier-certificates/cert.pdf"
	name := "cert.pdf"
	updated, err := uc.Update(ctx, created.ID, UpdateCertificateDTO{
		Attachment:     &key,
		AttachmentName: &name,
	})
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if updated.Attachment != key || updated.AttachmentName != name {
		t.Fatalf("unexpected attachment fields: %+v", updated)
	}

	got, err := uc.GetByID(ctx, created.ID)
	if err != nil || got.Attachment != key || got.AttachmentName != name {
		t.Fatalf("GetByID mismatch: got=%+v err=%v", got, err)
	}
}
