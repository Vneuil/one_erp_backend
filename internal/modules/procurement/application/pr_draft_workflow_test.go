package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/google/uuid"
)

type fakePRLifecycleRepo struct {
	domain.ProcurementRepository
	pr      *domain.PurchaseRequest
	deleted bool
}

func (f *fakePRLifecycleRepo) CreatePurchaseRequest(_ context.Context, pr *domain.PurchaseRequest) error {
	pr.ID = uuid.New()
	f.pr = pr
	return nil
}

func (f *fakePRLifecycleRepo) GetPurchaseRequestByID(_ context.Context, id uuid.UUID) (*domain.PurchaseRequest, error) {
	if f.pr != nil && f.pr.ID == id && !f.deleted {
		return f.pr, nil
	}
	return nil, nil
}

func (f *fakePRLifecycleRepo) UpdatePurchaseRequest(_ context.Context, pr *domain.PurchaseRequest) error {
	f.pr = pr
	return nil
}

func (f *fakePRLifecycleRepo) DeletePurchaseRequest(_ context.Context, _ uuid.UUID) error {
	f.deleted = true
	return nil
}

func TestPurchaseRequestFiveStatusWorkflow(t *testing.T) {
	ctx := context.Background()
	repo := &fakePRLifecycleRepo{}
	approvalUC := &fakePOApprovalUC{requiresApproval: true}
	uc := NewProcurementUseCase(repo, approvalUC, nil, nil)

	prodID := uuid.New()

	// 1. Create -> draft, no SubmitDocument call.
	created, err := uc.CreatePurchaseRequest(ctx, CreatePurchaseRequestDTO{
		RequestedBy: "staff@x.com",
		Department:  "Produksi",
		Lines:       []PurchaseRequestLineDTO{{ProductID: prodID, Quantity: 5}},
	})
	if err != nil {
		t.Fatalf("CreatePurchaseRequest failed: %v", err)
	}
	if created.Status != "draft" {
		t.Fatalf("expected 'draft', got %q", created.Status)
	}
	if approvalUC.submitCalls != 0 {
		t.Fatalf("expected 0 SubmitDocument calls on create, got %d", approvalUC.submitCalls)
	}

	// 2. Edit in draft -> succeeds and stays draft.
	edited, err := uc.UpdatePurchaseRequest(ctx, created.ID, UpdatePurchaseRequestDTO{
		Lines: []PurchaseRequestLineDTO{{ProductID: prodID, Quantity: 10}},
	})
	if err != nil || edited.Status != "draft" {
		t.Fatalf("expected draft update to succeed, got %v err=%v", edited, err)
	}

	// 3. Cannot approve/reject while still draft.
	if _, err := uc.ApprovePurchaseRequest(ctx, created.ID, ApprovalActionDTO{}); err == nil {
		t.Fatal("expected error approving draft PR directly")
	}

	// 4. Submit -> pending_approval (locked from edit and delete).
	submitted, err := uc.SubmitPurchaseRequest(ctx, created.ID)
	if err != nil || submitted.Status != "pending_approval" {
		t.Fatalf("expected pending_approval, got %v err=%v", submitted, err)
	}
	if approvalUC.submitCalls != 1 {
		t.Fatalf("expected 1 SubmitDocument call, got %d", approvalUC.submitCalls)
	}
	if _, err := uc.UpdatePurchaseRequest(ctx, created.ID, UpdatePurchaseRequestDTO{
		Lines: []PurchaseRequestLineDTO{{ProductID: prodID, Quantity: 15}},
	}); err == nil {
		t.Fatal("expected error editing pending_approval PR")
	}
	if err := uc.DeletePurchaseRequest(ctx, created.ID); err == nil {
		t.Fatal("expected error deleting pending_approval PR")
	}

	// 5. Rejected -> cannot submit directly; edit & save moves to revised.
	if err := uc.FinalizePurchaseRequestRejected(ctx, created.ID); err != nil {
		t.Fatalf("FinalizePurchaseRequestRejected failed: %v", err)
	}
	if _, err := uc.SubmitPurchaseRequest(ctx, created.ID); err == nil {
		t.Fatal("expected error submitting rejected PR before revising")
	}
	revised, err := uc.UpdatePurchaseRequest(ctx, created.ID, UpdatePurchaseRequestDTO{
		Lines: []PurchaseRequestLineDTO{{ProductID: prodID, Quantity: 8}},
	})
	if err != nil || revised.Status != "revised" {
		t.Fatalf("expected 'revised' after editing rejected PR, got %v err=%v", revised, err)
	}

	// 6. Resubmit from revised -> pending_approval -> approved (locked).
	resubmitted, err := uc.SubmitPurchaseRequest(ctx, created.ID)
	if err != nil || resubmitted.Status != "pending_approval" {
		t.Fatalf("expected pending_approval on resubmit, got %v err=%v", resubmitted, err)
	}
	if err := uc.FinalizePurchaseRequestApproved(ctx, created.ID); err != nil {
		t.Fatalf("FinalizePurchaseRequestApproved failed: %v", err)
	}
	if _, err := uc.UpdatePurchaseRequest(ctx, created.ID, UpdatePurchaseRequestDTO{
		Lines: []PurchaseRequestLineDTO{{ProductID: prodID, Quantity: 1}},
	}); err == nil {
		t.Fatal("expected error editing approved PR")
	}
	if err := uc.DeletePurchaseRequest(ctx, created.ID); err == nil {
		t.Fatal("expected error deleting approved PR")
	}
}
