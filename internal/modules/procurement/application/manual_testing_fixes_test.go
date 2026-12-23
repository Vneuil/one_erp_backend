package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	productDomain "github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type fakeProductRepoForReturn struct {
	productDomain.ProductRepository
	products map[uuid.UUID]*productDomain.Product
}

func (f *fakeProductRepoForReturn) GetByID(_ context.Context, id uuid.UUID) (*productDomain.Product, error) {
	return f.products[id], nil
}

type fakeDPRepo struct {
	domain.ProcurementRepository
	po  *domain.PurchaseOrder
	dps []domain.PurchaseDownPayment
	seq int
}

func (f *fakeDPRepo) GetPurchaseOrderByID(_ context.Context, id uuid.UUID) (*domain.PurchaseOrder, error) {
	if f.po != nil && f.po.ID == id {
		return f.po, nil
	}
	return nil, nil
}

func (f *fakeDPRepo) ListDownPaymentsByOrder(_ context.Context, poID uuid.UUID) ([]domain.PurchaseDownPayment, error) {
	var out []domain.PurchaseDownPayment
	for _, dp := range f.dps {
		if dp.PurchaseOrderID == poID {
			out = append(out, dp)
		}
	}
	return out, nil
}

func (f *fakeDPRepo) CreateDownPayment(_ context.Context, dp *domain.PurchaseDownPayment) error {
	if dp.ID == uuid.Nil {
		dp.ID = uuid.New()
	}
	f.dps = append(f.dps, *dp)
	return nil
}

func (f *fakeDPRepo) NextDocNumber(_ context.Context, _ string, _ int) (int, error) {
	f.seq++
	return f.seq, nil
}

func TestPurchaseOrderLocoAdditionalCostAndMasking(t *testing.T) {
	poRepo := newFakePORepo()
	uc := NewProcurementUseCase(poRepo, nil, nil, nil)
	ctx := context.Background()
	supID := uuid.New()
	prodID := uuid.New()

	created, err := uc.CreatePurchaseOrder(ctx, CreatePurchaseOrderDTO{
		SupplierID:     supID,
		SupplierName:   "PT Sati",
		OrderDate:      "2026-12-20",
		FreightScheme:  "loco",
		FreightCost:    50000,
		AdditionalCost: 25000,
		VATRate:        11,
		VATAmount:      22000, // ignored: the server computes PPN itself
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 2, UnitPrice: 100000},
		},
	})
	if err != nil {
		t.Fatalf("CreatePurchaseOrder failed: %v", err)
	}
	if created.TotalAmount != 305250 || created.BaseAmount != 305250 {
		t.Fatalf("expected total/base 305250 (incl. 11%% PPN on 275000), got total=%v base=%v", created.TotalAmount, created.BaseAmount)
	}
	if created.FreightCost != 50000 || created.AdditionalCost != 25000 {
		t.Fatalf("expected freight=50000 additional=25000, got freight=%v additional=%v", created.FreightCost, created.AdditionalCost)
	}
	if created.VATAmount != 30250 {
		t.Fatalf("expected VATAmount 30250, got %v", created.VATAmount)
	}

	// Price masking must zero AdditionalCost too.
	restrictedCtx := actor.WithCanViewPrices(ctx, false)
	masked, err := uc.GetPurchaseOrderByID(restrictedCtx, created.ID)
	if err != nil {
		t.Fatalf("GetPurchaseOrderByID failed: %v", err)
	}
	if masked.AdditionalCost != 0 || masked.FreightCost != 0 || masked.TotalAmount != 0 {
		t.Fatalf("expected masked costs to be 0, got %+v", masked)
	}

	// Switching from loco to franco zeroes FreightCost and excludes it from TotalAmount.
	updated, err := uc.UpdatePurchaseOrder(ctx, created.ID, UpdatePurchaseOrderDTO{
		SupplierID:     supID,
		SupplierName:   "PT Sati",
		FreightScheme:  "franco",
		FreightCost:    99999,
		AdditionalCost: 25000,
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 2, UnitPrice: 100000},
		},
	})
	if err != nil {
		t.Fatalf("UpdatePurchaseOrder failed: %v", err)
	}
	if updated.FreightCost != 0 || updated.TotalAmount != 249750 || updated.BaseAmount != 249750 {
		t.Fatalf("expected franco freight=0 total=249750, got freight=%v total=%v base=%v", updated.FreightCost, updated.TotalAmount, updated.BaseAmount)
	}
}

func TestPurchaseReturnRejectsInvalidStatusAndUsesProductName(t *testing.T) {
	uc, repo, _, _, prodID := setupPurchaseReturn(10)
	uc.productRepo = &fakeProductRepoForReturn{
		products: map[uuid.UUID]*productDomain.Product{
			prodID: {Name: "Gula Rafinasi"},
		},
	}
	ctx := context.Background()

	for _, status := range []string{"draft", "cancelled", "rejected"} {
		repo.gr.Status = status
		_, err := uc.CreatePurchaseReturn(ctx, CreatePurchaseReturnDTO{
			GoodsReceiptID: repo.gr.ID,
			Lines:          []PurchaseReturnLineDTO{{ProductID: prodID, Quantity: 1}},
		})
		if err == nil || !strings.Contains(err.Error(), status) {
			t.Fatalf("expected error rejecting GR status %q, got %v", status, err)
		}
	}

	repo.gr.Status = "completed"
	_, err := uc.CreatePurchaseReturn(ctx, CreatePurchaseReturnDTO{
		GoodsReceiptID: repo.gr.ID,
		Lines:          []PurchaseReturnLineDTO{{ProductID: prodID, Quantity: 15}},
	})
	if err == nil || !strings.Contains(err.Error(), "Gula Rafinasi") || strings.Contains(err.Error(), prodID.String()) {
		t.Fatalf("expected product name without UUID in over-return error, got %v", err)
	}
}

func TestDownPaymentStatusWhitelistAndPOCap(t *testing.T) {
	poID := uuid.New()
	supID := uuid.New()
	repo := &fakeDPRepo{
		po: &domain.PurchaseOrder{
			SupplierID:   supID,
			SupplierName: "PT Sati",
			OrderNo:      "PO-010-1226",
			TotalAmount:  8000,
			BaseAmount:   8000,
			Currency:     "IDR",
			Status:       "draft",
		},
	}
	repo.po.ID = poID
	uc := NewProcurementUseCase(repo, nil, nil, nil)
	ctx := context.Background()

	for _, status := range []string{"draft", "pending_approval", "revised", "rejected", "cancelled"} {
		repo.po.Status = status
		_, err := uc.CreateDownPayment(ctx, CreateDownPaymentDTO{
			PurchaseOrderID: poID,
			SupplierID:      supID,
			SupplierName:    "PT Sati",
			Amount:          1000,
		})
		if err == nil {
			t.Fatalf("expected DP rejected for PO status %q", status)
		}
	}

	repo.po.Status = "approved"
	// Single DP > Total PO must fail.
	if _, err := uc.CreateDownPayment(ctx, CreateDownPaymentDTO{
		PurchaseOrderID: poID,
		SupplierID:      supID,
		SupplierName:    "PT Sati",
		Amount:          9000,
	}); err == nil {
		t.Fatal("expected DP 9000 > PO 8000 to be rejected")
	}

	// Voided DP must be ignored when checking remaining PO capacity.
	repo.dps = append(repo.dps, domain.PurchaseDownPayment{
		PurchaseOrderID: poID,
		Amount:          9000,
		BaseAmount:      9000,
		Currency:        "IDR",
		Status:          "voided",
	})

	// First valid DP of 5000 succeeds.
	if _, err := uc.CreateDownPayment(ctx, CreateDownPaymentDTO{
		PurchaseOrderID: poID,
		SupplierID:      supID,
		SupplierName:    "PT Sati",
		Amount:          5000,
	}); err != nil {
		t.Fatalf("expected DP 5000 to succeed, got %v", err)
	}

	// Second DP of 4000 (5000 + 4000 > 8000) must fail.
	if _, err := uc.CreateDownPayment(ctx, CreateDownPaymentDTO{
		PurchaseOrderID: poID,
		SupplierID:      supID,
		SupplierName:    "PT Sati",
		Amount:          4000,
	}); err == nil {
		t.Fatal("expected cumulative DP 9000 > PO 8000 to be rejected")
	}

	// Second DP of 3000 (exact remaining) succeeds.
	if _, err := uc.CreateDownPayment(ctx, CreateDownPaymentDTO{
		PurchaseOrderID: poID,
		SupplierID:      supID,
		SupplierName:    "PT Sati",
		Amount:          3000,
	}); err != nil {
		t.Fatalf("expected DP 3000 (exact remaining) to succeed, got %v", err)
	}
}
