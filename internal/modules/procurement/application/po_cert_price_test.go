package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	supplierDomain "github.com/divinecoid/one-backend/internal/modules/supplier/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type fakeCertMaskPORepo struct {
	domain.ProcurementRepository
	orders map[uuid.UUID]*domain.PurchaseOrder
	seq    int
}

func newFakePORepo() *fakeCertMaskPORepo {
	return &fakeCertMaskPORepo{orders: make(map[uuid.UUID]*domain.PurchaseOrder)}
}

func (f *fakeCertMaskPORepo) NextDocNumber(_ context.Context, prefix string, _ int) (int, error) {
	f.seq++
	return f.seq, nil
}

func (f *fakeCertMaskPORepo) CreatePurchaseOrder(_ context.Context, po *domain.PurchaseOrder) error {
	if po.ID == uuid.Nil {
		po.ID = uuid.New()
	}
	f.orders[po.ID] = po
	return nil
}

func (f *fakeCertMaskPORepo) UpdatePurchaseOrder(_ context.Context, po *domain.PurchaseOrder) error {
	f.orders[po.ID] = po
	return nil
}

func (f *fakeCertMaskPORepo) GetPurchaseOrderByID(_ context.Context, id uuid.UUID) (*domain.PurchaseOrder, error) {
	return f.orders[id], nil
}

func (f *fakeCertMaskPORepo) ListPurchaseOrders(_ context.Context, _ types.PaginationQuery) ([]domain.PurchaseOrder, int64, error) {
	out := make([]domain.PurchaseOrder, 0, len(f.orders))
	for _, po := range f.orders {
		out = append(out, *po)
	}
	return out, int64(len(out)), nil
}

func (f *fakeCertMaskPORepo) GetLastPOPrice(_ context.Context, _, _ uuid.UUID) (float64, error) {
	return 25000, nil
}

type fakeProcurementCertRepo struct {
	supplierDomain.CertificateRepository
	certs []supplierDomain.SupplierCertificate
}

func (f *fakeProcurementCertRepo) List(_ context.Context, supplierID *uuid.UUID) ([]supplierDomain.SupplierCertificate, error) {
	var out []supplierDomain.SupplierCertificate
	for _, c := range f.certs {
		if supplierID == nil || c.SupplierID == *supplierID {
			out = append(out, c)
		}
	}
	return out, nil
}

func TestPurchaseOrderRequiredCertSchemeAndPriceMasking(t *testing.T) {
	supID := uuid.New()
	prodID := uuid.New()
	certRepo := &fakeProcurementCertRepo{}
	poRepo := newFakePORepo()
	uc := NewProcurementUseCase(poRepo, nil, nil, nil, WithCertificateRepo(certRepo))
	ctx := context.Background()

	dto := CreatePurchaseOrderDTO{
		SupplierID:         supID,
		SupplierName:       "PT Sumber Organik",
		OrderDate:          "2026-12-18",
		FreightCost:        150000,
		VATAmount:          22000,
		RequiredCertScheme: "Organic EU",
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 100, UnitPrice: 20000},
		},
	}

	// Missing certificate must block PO creation.
	if _, err := uc.CreatePurchaseOrder(ctx, dto); err == nil || !strings.Contains(err.Error(), "Organic EU") {
		t.Fatalf("expected missing cert error, got %v", err)
	}

	// Expired or suspended certificate must also block PO creation.
	certRepo.certs = []supplierDomain.SupplierCertificate{
		{SupplierID: supID, Scheme: "Organic EU", Status: supplierDomain.CertStatusActive, ValidUntil: "2020-01-01"},
		{SupplierID: supID, Scheme: "Organic EU", Status: supplierDomain.CertStatusSuspended, ValidUntil: "2099-01-01"},
	}
	if _, err := uc.CreatePurchaseOrder(ctx, dto); err == nil {
		t.Fatal("expected suspended/expired cert to be rejected")
	}

	// Valid active certificate allows PO creation.
	certRepo.certs = append(certRepo.certs, supplierDomain.SupplierCertificate{
		SupplierID: supID,
		Scheme:     "organic eu",
		Status:     supplierDomain.CertStatusActive,
		ValidFrom:  "2025-01-01",
		ValidUntil: "2099-12-31",
	})
	created, err := uc.CreatePurchaseOrder(ctx, dto)
	if err != nil {
		t.Fatalf("expected PO creation to succeed with active cert, got %v", err)
	}
	if created.TotalAmount != 2000000 || created.Lines[0].UnitPrice != 20000 {
		t.Fatalf("expected unmasked prices on default context, got %+v", created)
	}

	// Restricted context zeroes out PO prices and GetLastPOPrice.
	restrictedCtx := actor.WithCanViewPrices(ctx, false)
	masked, err := uc.GetPurchaseOrderByID(restrictedCtx, created.ID)
	if err != nil {
		t.Fatalf("GetPurchaseOrderByID failed: %v", err)
	}
	if masked.TotalAmount != 0 || masked.BaseAmount != 0 || masked.VATAmount != 0 || masked.FreightCost != 0 || masked.Lines[0].UnitPrice != 0 || masked.Lines[0].Subtotal != 0 {
		t.Fatalf("expected all PO prices zeroed, got %+v", masked)
	}

	list, _, err := uc.ListPurchaseOrders(restrictedCtx, types.PaginationQuery{})
	if err != nil || len(list) != 1 {
		t.Fatalf("ListPurchaseOrders failed: len=%d err=%v", len(list), err)
	}
	if list[0].TotalAmount != 0 || list[0].Lines[0].UnitPrice != 0 {
		t.Fatalf("expected listed PO prices zeroed, got %+v", list[0])
	}

	lastPrice, err := uc.GetLastPOPrice(restrictedCtx, supID, prodID)
	if err != nil || lastPrice != 0 {
		t.Fatalf("expected masked GetLastPOPrice == 0, got %v (err=%v)", lastPrice, err)
	}
}
