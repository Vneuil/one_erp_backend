package application

import (
	"context"
	"testing"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type fakePINVLedger struct {
	financeApp.LedgerPoster
	posts int
}

func (l *fakePINVLedger) PostEntry(_ context.Context, _, _ string, _ []financeApp.LedgerLine) error {
	l.posts++
	return nil
}

func (l *fakePINVLedger) UpsertPayable(_ context.Context, _ financeApp.SubledgerDoc) error {
	return nil
}

type fakePINVRepo struct {
	domain.ProcurementRepository
	inv *domain.PurchaseInvoice
}

func (r *fakePINVRepo) CreatePurchaseInvoice(_ context.Context, inv *domain.PurchaseInvoice) error {
	inv.ID = uuid.New()
	r.inv = inv
	return nil
}

func (r *fakePINVRepo) GetPurchaseInvoiceByID(_ context.Context, id uuid.UUID) (*domain.PurchaseInvoice, error) {
	if r.inv != nil && r.inv.ID == id {
		return r.inv, nil
	}
	return nil, nil
}

func (r *fakePINVRepo) UpdatePurchaseInvoice(_ context.Context, inv *domain.PurchaseInvoice) error {
	r.inv = inv
	return nil
}

func TestPurchaseInvoiceFiveStatusApprovalFlow(t *testing.T) {
	ctx := actor.WithEmail(context.Background(), "ap@example.com")
	repo := &fakePINVRepo{}
	ledger := &fakePINVLedger{}
	appr := &fakePOApprovalUC{requiresApproval: true}
	uc := NewProcurementUseCase(repo, appr, nil, nil, WithLedger(ledger))
	supID := uuid.New()

	// 1. Create -> draft, no SubmitDocument, no GL posting.
	inv, err := uc.CreatePurchaseInvoice(ctx, CreatePurchaseInvoiceDTO{
		SupplierID:    supID,
		SupplierName:  "PT Supplier",
		InvoiceNumber: "PINV-WF-001",
		TotalAmount:   2_000_000,
	})
	if err != nil {
		t.Fatalf("CreatePurchaseInvoice failed: %v", err)
	}
	if inv.Status != "draft" || appr.submitCalls != 0 || ledger.posts != 0 {
		t.Fatalf("expected draft with 0 submit & 0 posts, got status=%q submit=%d posts=%d", inv.Status, appr.submitCalls, ledger.posts)
	}

	// 2. Payment while draft must fail.
	if _, err := uc.RecordInvoicePayment(ctx, inv.ID, RecordInvoicePaymentDTO{Amount: 100_000}); err == nil {
		t.Fatal("expected payment on draft purchase invoice to fail")
	}

	// 3. Edit draft succeeds & stays draft.
	edited, err := uc.UpdatePurchaseInvoice(ctx, inv.ID, UpdatePurchaseInvoiceDTO{
		SupplierID:   supID,
		SupplierName: "PT Supplier",
		TotalAmount:  2_500_000,
	})
	if err != nil || edited.Status != "draft" || edited.TotalAmount != 2_500_000 {
		t.Fatalf("unexpected draft update: %+v err=%v", edited, err)
	}

	// 4. Submit -> pending_approval (locked from edit & payment, no GL post yet).
	sub, err := uc.SubmitPurchaseInvoice(ctx, inv.ID)
	if err != nil || sub.Status != "pending_approval" || ledger.posts != 0 {
		t.Fatalf("expected pending_approval with 0 posts, got %+v posts=%d err=%v", sub, ledger.posts, err)
	}
	if _, err := uc.UpdatePurchaseInvoice(ctx, inv.ID, UpdatePurchaseInvoiceDTO{SupplierID: supID, TotalAmount: 100}); err == nil {
		t.Fatal("expected edit on pending_approval purchase invoice to fail")
	}

	// 5. Reject -> direct submit blocked -> edit & save -> revised -> resubmit -> approved + GL posted.
	if err := uc.FinalizePurchaseInvoiceRejected(ctx, inv.ID, "lampiran kurang"); err != nil {
		t.Fatalf("FinalizePurchaseInvoiceRejected failed: %v", err)
	}
	if _, err := uc.SubmitPurchaseInvoice(ctx, inv.ID); err == nil {
		t.Fatal("expected direct submit from rejected purchase invoice to fail")
	}
	rev, err := uc.UpdatePurchaseInvoice(ctx, inv.ID, UpdatePurchaseInvoiceDTO{
		SupplierID:   supID,
		SupplierName: "PT Supplier",
		TotalAmount:  2_200_000,
	})
	if err != nil || rev.Status != "revised" || rev.RejectionReason != "" {
		t.Fatalf("expected revised with cleared reason, got %+v err=%v", rev, err)
	}
	if _, err := uc.SubmitPurchaseInvoice(ctx, inv.ID); err != nil {
		t.Fatalf("resubmit from revised failed: %v", err)
	}
	if err := uc.FinalizePurchaseInvoiceApproved(ctx, inv.ID); err != nil {
		t.Fatalf("FinalizePurchaseInvoiceApproved failed: %v", err)
	}
	if repo.inv.Status != "approved" || ledger.posts != 1 {
		t.Fatalf("expected approved with 1 GL post, got status=%q posts=%d", repo.inv.Status, ledger.posts)
	}

	// 6. Approved invoice is locked from edit & idempotent finalize doesn't double-post.
	if err := uc.FinalizePurchaseInvoiceApproved(ctx, inv.ID); err != nil {
		t.Fatalf("idempotent finalize failed: %v", err)
	}
	if ledger.posts != 1 {
		t.Fatalf("expected idempotent finalize not to double-post GL, got %d", ledger.posts)
	}
	if _, err := uc.UpdatePurchaseInvoice(ctx, inv.ID, UpdatePurchaseInvoiceDTO{SupplierID: supID, TotalAmount: 1}); err == nil {
		t.Fatal("expected edit on approved purchase invoice to fail")
	}
}
