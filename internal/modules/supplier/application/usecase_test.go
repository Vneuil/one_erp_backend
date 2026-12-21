package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type memSupplierRepo struct {
	items map[uuid.UUID]*domain.Supplier
}

func newMemSupplierRepo() *memSupplierRepo {
	return &memSupplierRepo{items: make(map[uuid.UUID]*domain.Supplier)}
}

func (m *memSupplierRepo) Create(_ context.Context, s *domain.Supplier) error {
	if s.ID == uuid.Nil {
		s.ID = uuid.New()
	}
	cp := *s
	m.items[cp.ID] = &cp
	return nil
}

func (m *memSupplierRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Supplier, error) {
	s, ok := m.items[id]
	if !ok {
		return nil, nil
	}
	cp := *s
	return &cp, nil
}

func (m *memSupplierRepo) GetByCode(_ context.Context, code string) (*domain.Supplier, error) {
	for _, s := range m.items {
		if strings.EqualFold(s.Code, code) {
			cp := *s
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *memSupplierRepo) List(_ context.Context, _ types.PaginationQuery) ([]domain.Supplier, int64, error) {
	out := make([]domain.Supplier, 0, len(m.items))
	for _, s := range m.items {
		out = append(out, *s)
	}
	return out, int64(len(out)), nil
}

func (m *memSupplierRepo) Update(_ context.Context, s *domain.Supplier) error {
	cp := *s
	m.items[cp.ID] = &cp
	return nil
}

func (m *memSupplierRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(m.items, id)
	return nil
}

func (m *memSupplierRepo) Count(_ context.Context) (int64, error) {
	return int64(len(m.items)), nil
}

func (m *memSupplierRepo) CodesWithPrefix(_ context.Context, prefix string) ([]string, error) {
	var codes []string
	for _, s := range m.items {
		if strings.HasPrefix(strings.ToUpper(s.Code), strings.ToUpper(prefix)) {
			codes = append(codes, s.Code)
		}
	}
	return codes, nil
}

func (m *memSupplierRepo) HasReferences(_ context.Context, _ uuid.UUID) (bool, error) {
	return false, nil
}

func (m *memSupplierRepo) CreateCode(_ context.Context, _ *domain.SupplierCode) error { return nil }
func (m *memSupplierRepo) GetCodeByID(_ context.Context, _ uuid.UUID) (*domain.SupplierCode, error) { return nil, nil }
func (m *memSupplierRepo) GetCodeByCode(_ context.Context, _ string) (*domain.SupplierCode, error) { return nil, nil }
func (m *memSupplierRepo) ListCodes(_ context.Context, _ *uuid.UUID, _ string) ([]domain.SupplierCode, error) { return nil, nil }
func (m *memSupplierRepo) UpdateCode(_ context.Context, _ *domain.SupplierCode) error { return nil }
func (m *memSupplierRepo) DeleteCode(_ context.Context, _ uuid.UUID) error { return nil }

func TestVendorCodeIsGeneratedAndNeverEdited(t *testing.T) {
	repo := newMemSupplierRepo()
	uc := NewSupplierUseCase(repo)
	ctx := context.Background()

	legacy := &domain.Supplier{Code: "VD-PCK-003", VendorType: "PCK", Name: "PT Kemas Jaya", City: "Semarang", Status: "Active"}
	if err := repo.Create(ctx, legacy); err != nil {
		t.Fatal(err)
	}

	// A client-supplied code is ignored on create; the next number follows the legacy code.
	created, err := uc.Create(ctx, CreateSupplierDTO{VendorType: "PCK", Code: "HACK-999", Name: "CV Kardus"})
	if err != nil {
		t.Fatal(err)
	}
	if created.Code != "PCK-00004" {
		t.Fatalf("code = %q, want PCK-00004", created.Code)
	}
	if created.VendorGroup != "baru" || created.JoinedSystemDate == "" || created.FirstPurchaseDate != "" {
		t.Fatalf("defaults: group=%q joined=%q first=%q", created.VendorGroup, created.JoinedSystemDate, created.FirstPurchaseDate)
	}

	atk, err := uc.Create(ctx, CreateSupplierDTO{VendorType: "ATK", Name: "Toko ATK", FirstPurchaseDate: "2026-12-01", VendorGroup: "lama"})
	if err != nil {
		t.Fatal(err)
	}
	if atk.Code != "ATK-00001" || atk.VendorGroup != "lama" || atk.FirstPurchaseDate != "2026-12-01" {
		t.Fatalf("atk = %+v", atk)
	}

	// Update never changes the code.
	newCode := "ATK-00099"
	updated, err := uc.Update(ctx, atk.ID, UpdateSupplierDTO{Code: &newCode})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Code != "ATK-00001" {
		t.Fatalf("code changed to %q", updated.Code)
	}

	group, joined := "baru", "2026-01-15"
	updated, err = uc.Update(ctx, atk.ID, UpdateSupplierDTO{VendorGroup: &group, JoinedSystemDate: &joined})
	if err != nil || updated.VendorGroup != "baru" || updated.JoinedSystemDate != "2026-01-15" {
		t.Fatalf("update group/joined: %+v %v", updated, err)
	}
	bad := "15/01/2026"
	if _, err := uc.Update(ctx, atk.ID, UpdateSupplierDTO{FirstPurchaseDate: &bad}); err == nil {
		t.Fatal("bad date format must fail")
	}
}

func TestCreateDefaultsCityToSemarangAndGeneratesCodeFromType(t *testing.T) {
	repo := newMemSupplierRepo()
	uc := NewSupplierUseCase(repo)
	ctx := context.Background()

	created, err := uc.Create(ctx, CreateSupplierDTO{
		VendorType:  "PRD",
		Name:        "CV Kertas Makmur",
		PaymentTerm: "Net 30",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.City != "Semarang" {
		t.Fatalf("city = %q, want Semarang", created.City)
	}
	if created.VendorType != "PRD" || created.Code != "PRD-00001" {
		t.Fatalf("vendorType/code = %q/%q, want PRD / PRD-00001", created.VendorType, created.Code)
	}
	if created.PaymentTerm != "Net 30" {
		t.Fatalf("paymentTerm = %q, want Net 30", created.PaymentTerm)
	}
}

func TestUpdateBlocksStaffFromChangingStatus(t *testing.T) {
	repo := newMemSupplierRepo()
	uc := NewSupplierUseCase(repo)
	ctx := context.Background()

	created, err := uc.Create(ctx, CreateSupplierDTO{
		VendorType: "PRD",
		Name:       "PT Sumber Bahan",
	})
	if err != nil {
		t.Fatal(err)
	}

	inactive := "Inactive"
	staffCtx := actor.WithRoles(ctx, []string{"staff"})
	if _, err := uc.Update(staffCtx, created.ID, UpdateSupplierDTO{Status: &inactive}); err == nil {
		t.Fatal("expected staff status change via Update to be forbidden")
	}

	managerCtx := actor.WithRoles(ctx, []string{"staff", "Manager"})
	updated, err := uc.Update(managerCtx, created.ID, UpdateSupplierDTO{Status: &inactive})
	if err != nil {
		t.Fatalf("manager status change failed: %v", err)
	}
	if updated.Status != "Inactive" {
		t.Fatalf("status = %q, want Inactive", updated.Status)
	}
}

type memCertSchemeSupplierRepo struct {
	*memSupplierRepo
	lastScheme string
	filteredID uuid.UUID
}

func (m *memCertSchemeSupplierRepo) ListByCertScheme(_ context.Context, _ types.PaginationQuery, certScheme string) ([]domain.Supplier, int64, error) {
	m.lastScheme = certScheme
	if s, ok := m.items[m.filteredID]; ok {
		return []domain.Supplier{*s}, 1, nil
	}
	return nil, 0, nil
}

func TestListByCertSchemeDelegation(t *testing.T) {
	base := newMemSupplierRepo()
	repo := &memCertSchemeSupplierRepo{memSupplierRepo: base}
	uc := NewSupplierUseCase(repo)
	ctx := context.Background()

	s1, err := uc.Create(ctx, CreateSupplierDTO{VendorType: "PRD", Name: "PT Organik Jaya"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Create(ctx, CreateSupplierDTO{VendorType: "PRD", Name: "PT Non Organik"}); err != nil {
		t.Fatal(err)
	}
	repo.filteredID = s1.ID

	res, meta, err := uc.ListByCertScheme(ctx, types.PaginationQuery{}, " Organic EU ")
	if err != nil {
		t.Fatalf("ListByCertScheme failed: %v", err)
	}
	if repo.lastScheme != "Organic EU" {
		t.Fatalf("lastScheme = %q, want Organic EU", repo.lastScheme)
	}
	if len(res) != 1 || res[0].ID != s1.ID || meta.TotalItems != 1 {
		t.Fatalf("unexpected filtered result: len=%d total=%d", len(res), meta.TotalItems)
	}
}

