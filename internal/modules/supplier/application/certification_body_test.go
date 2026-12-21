package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	"github.com/google/uuid"
)

type fakeBodyRepo struct {
	items map[uuid.UUID]*domain.CertificationBody
	used  int64
}

func newFakeBodyRepo() *fakeBodyRepo {
	return &fakeBodyRepo{items: map[uuid.UUID]*domain.CertificationBody{}}
}

func (f *fakeBodyRepo) Create(_ context.Context, b *domain.CertificationBody) error {
	b.ID = uuid.New()
	f.items[b.ID] = b
	return nil
}
func (f *fakeBodyRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.CertificationBody, error) {
	return f.items[id], nil
}
func (f *fakeBodyRepo) GetByName(_ context.Context, name string) (*domain.CertificationBody, error) {
	for _, b := range f.items {
		if strings.EqualFold(b.Name, name) {
			return b, nil
		}
	}
	return nil, nil
}
func (f *fakeBodyRepo) List(_ context.Context) ([]domain.CertificationBody, error) {
	var out []domain.CertificationBody
	for _, b := range f.items {
		out = append(out, *b)
	}
	return out, nil
}
func (f *fakeBodyRepo) Update(_ context.Context, b *domain.CertificationBody) error {
	f.items[b.ID] = b
	return nil
}
func (f *fakeBodyRepo) Delete(_ context.Context, id uuid.UUID) error { delete(f.items, id); return nil }
func (f *fakeBodyRepo) CertificatesUsing(context.Context, uuid.UUID) (int64, error) {
	return f.used, nil
}
func (f *fakeBodyRepo) RenameInCertificates(context.Context, uuid.UUID, string) error { return nil }

func TestCertificationBodyMasterRules(t *testing.T) {
	ctx := context.Background()
	repo := newFakeBodyRepo()
	uc := NewCertificationBodyUseCase(repo)

	if _, err := uc.Create(ctx, CreateCertificationBodyDTO{}); err == nil {
		t.Fatal("name is required")
	}
	b, err := uc.Create(ctx, CreateCertificationBodyDTO{Name: "  Lembaga Uji  "})
	if err != nil || b.Name != "Lembaga Uji" || !b.IsActive {
		t.Fatalf("create: %+v %v", b, err)
	}
	if _, err := uc.Create(ctx, CreateCertificationBodyDTO{Name: "lembaga uji"}); err == nil {
		t.Fatal("duplicate name (case-insensitive) must be rejected")
	}

	repo.used = 2
	if err := uc.Delete(ctx, b.ID); err == nil {
		t.Fatal("a body used by certificates cannot be deleted")
	}
	repo.used = 0
	if err := uc.Delete(ctx, b.ID); err != nil {
		t.Fatal(err)
	}

	// an empty master is seeded with the common bodies on first list
	items, err := uc.List(ctx)
	if err != nil || len(items) != len(defaultCertificationBodies) {
		t.Fatalf("seed: %d items, err=%v", len(items), err)
	}
}

func TestCertificateBatchCreateWithIssuerFromMaster(t *testing.T) {
	ctx := context.Background()
	certs := newFakeCertRepo()
	bodies := newFakeBodyRepo()
	body := &domain.CertificationBody{Name: "LPPOM MUI", IsActive: true}
	_ = bodies.Create(ctx, body)
	uc := NewCertificateUseCase(certs, bodies)
	sid := uuid.New()

	got, err := uc.CreateBatch(ctx, BatchCreateCertificatesDTO{
		SupplierID: sid,
		IssuerID:   &body.ID,
		Items: []CreateCertificateDTO{
			{Scheme: "Halal", Number: "H-1", ValidFrom: "2026-01-01", ValidUntil: "2027-01-01"},
			{Scheme: "Kosher", Number: "K-1"},
		},
	})
	if err != nil || len(got) != 2 {
		t.Fatalf("batch: %v len=%d", err, len(got))
	}
	for _, c := range got {
		if c.Issuer != "LPPOM MUI" || c.IssuerID == nil || *c.IssuerID != body.ID {
			t.Fatalf("issuer must come from the master: %+v", c)
		}
		if c.SupplierID != sid {
			t.Fatalf("supplier must be applied to every item: %+v", c)
		}
	}

	// atomic: one bad item (missing number) saves nothing
	before := len(certs.items)
	if _, err := uc.CreateBatch(ctx, BatchCreateCertificatesDTO{SupplierID: sid, Items: []CreateCertificateDTO{
		{Scheme: "SNI", Number: "S-1"}, {Scheme: "HACCP"},
	}}); err == nil {
		t.Fatal("an item without a number must fail the whole batch")
	}
	if len(certs.items) != before {
		t.Fatal("a failed batch must not save partial rows")
	}
	if _, err := uc.CreateBatch(ctx, BatchCreateCertificatesDTO{SupplierID: sid, Items: []CreateCertificateDTO{
		{Scheme: "Halal", Number: "1"}, {Scheme: "halal", Number: "2"},
	}}); err == nil {
		t.Fatal("the same Jenis Sertifikat twice in one batch must be rejected")
	}
	if _, err := uc.CreateBatch(ctx, BatchCreateCertificatesDTO{SupplierID: sid}); err == nil {
		t.Fatal("an empty batch must be rejected")
	}
	unknown := uuid.New()
	if _, err := uc.CreateBatch(ctx, BatchCreateCertificatesDTO{SupplierID: sid, IssuerID: &unknown, Items: []CreateCertificateDTO{{Scheme: "A", Number: "1"}}}); err == nil {
		t.Fatal("an unknown issuer must be rejected")
	}
}
