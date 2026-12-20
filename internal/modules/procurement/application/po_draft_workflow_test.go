package application

import (
	"context"
	"testing"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/google/uuid"
)

type fakePOApprovalUC struct {
	approvalApp.ApprovalUseCase
	requiresApproval bool
	submitCalls      int
	lastSubmitDTO    approvalApp.SubmitDocumentDTO
}

func (f *fakePOApprovalUC) SubmitDocument(_ context.Context, dto approvalApp.SubmitDocumentDTO) (*approvalApp.SubmitResultDTO, error) {
	f.submitCalls++
	f.lastSubmitDTO = dto
	return &approvalApp.SubmitResultDTO{RequiresApproval: f.requiresApproval}, nil
}

func (f *fakePOApprovalUC) GetActiveRequestForDocument(_ context.Context, _ string, _ uuid.UUID) (*approvalApp.RequestResponseDTO, error) {
	return nil, nil
}

func TestPurchaseOrderDraftEditAndSubmitWorkflow(t *testing.T) {
	ctx := context.Background()
	poRepo := newFakePORepo()
	approvalUC := &fakePOApprovalUC{requiresApproval: true}
	uc := NewProcurementUseCase(poRepo, approvalUC, nil, nil)

	supID := uuid.New()
	prodID := uuid.New()

	// 1. CreatePurchaseOrder must remain in draft status without calling SubmitDocument.
	created, err := uc.CreatePurchaseOrder(ctx, CreatePurchaseOrderDTO{
		SupplierID:   supID,
		SupplierName: "PT Vendor Uji",
		OrderDate:    "2026-12-20",
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 10, UnitPrice: 10000},
		},
	})
	if err != nil {
		t.Fatalf("CreatePurchaseOrder failed: %v", err)
	}
	if created.Status != "draft" {
		t.Fatalf("expected status 'draft', got %q", created.Status)
	}
	if approvalUC.submitCalls != 0 {
		t.Fatalf("expected 0 SubmitDocument calls on create, got %d", approvalUC.submitCalls)
	}

	// 2. UpdatePurchaseOrder succeeds on draft PO and updates lines/TotalAmount.
	updated, err := uc.UpdatePurchaseOrder(ctx, created.ID, UpdatePurchaseOrderDTO{
		SupplierID:   supID,
		SupplierName: "PT Vendor Uji",
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 25, UnitPrice: 12000},
		},
	})
	if err != nil {
		t.Fatalf("UpdatePurchaseOrder on draft failed: %v", err)
	}
	if updated.Status != "draft" {
		t.Fatalf("expected status 'draft' after update, got %q", updated.Status)
	}
	if updated.TotalAmount != 300000 || len(updated.Lines) != 1 || updated.Lines[0].Quantity != 25 || updated.Lines[0].UnitPrice != 12000 {
		t.Fatalf("unexpected updated PO: %+v", updated)
	}

	// 3. SubmitPurchaseOrder calls SubmitDocument once and transitions draft -> pending_approval.
	submitted, err := uc.SubmitPurchaseOrder(ctx, created.ID)
	if err != nil {
		t.Fatalf("SubmitPurchaseOrder failed: %v", err)
	}
	if approvalUC.submitCalls != 1 {
		t.Fatalf("expected 1 SubmitDocument call on submit, got %d", approvalUC.submitCalls)
	}
	if approvalUC.lastSubmitDTO.DocumentType != purchaseOrderDocumentType || approvalUC.lastSubmitDTO.DocumentID != created.ID || approvalUC.lastSubmitDTO.Amount != 300000 {
		t.Fatalf("unexpected SubmitDocumentDTO: %+v", approvalUC.lastSubmitDTO)
	}
	if submitted.Status != "pending_approval" {
		t.Fatalf("expected status 'pending_approval', got %q", submitted.Status)
	}

	// 4. UpdatePurchaseOrder after submission must fail.
	if _, err := uc.UpdatePurchaseOrder(ctx, created.ID, UpdatePurchaseOrderDTO{
		SupplierID:   supID,
		SupplierName: "PT Vendor Uji",
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 30, UnitPrice: 12000},
		},
	}); err == nil {
		t.Fatal("expected error when updating PO in pending_approval status, got nil")
	}

	// 4b. Reject -> cannot resubmit directly -> edit & save moves to revised -> edit again stays revised -> resubmit to pending_approval.
	if err := uc.FinalizePurchaseOrderRejected(ctx, created.ID); err != nil {
		t.Fatalf("FinalizePurchaseOrderRejected failed: %v", err)
	}
	if _, err := uc.SubmitPurchaseOrder(ctx, created.ID); err == nil {
		t.Fatal("expected error when submitting rejected PO before revising")
	}
	revised, err := uc.UpdatePurchaseOrder(ctx, created.ID, UpdatePurchaseOrderDTO{
		SupplierID:   supID,
		SupplierName: "PT Vendor Uji",
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 20, UnitPrice: 11000},
		},
	})
	if err != nil {
		t.Fatalf("UpdatePurchaseOrder on rejected PO failed: %v", err)
	}
	if revised.Status != "revised" {
		t.Fatalf("expected status 'revised' after editing rejected PO, got %q", revised.Status)
	}
	revisedAgain, err := uc.UpdatePurchaseOrder(ctx, created.ID, UpdatePurchaseOrderDTO{
		SupplierID:   supID,
		SupplierName: "PT Vendor Uji",
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 22, UnitPrice: 11000},
		},
	})
	if err != nil || revisedAgain.Status != "revised" {
		t.Fatalf("expected editing revised PO to keep status 'revised', got status=%v err=%v", revisedAgain, err)
	}
	resubmitted, err := uc.SubmitPurchaseOrder(ctx, created.ID)
	if err != nil || resubmitted.Status != "pending_approval" {
		t.Fatalf("expected resubmitted PO in pending_approval, got %v err=%v", resubmitted, err)
	}
	if err := uc.FinalizePurchaseOrderApproved(ctx, created.ID); err != nil {
		t.Fatalf("FinalizePurchaseOrderApproved failed: %v", err)
	}
	if _, err := uc.UpdatePurchaseOrder(ctx, created.ID, UpdatePurchaseOrderDTO{
		SupplierID:   supID,
		SupplierName: "PT Vendor Uji",
		Lines:        []PurchaseOrderLineDTO{{ProductID: prodID, Quantity: 1, UnitPrice: 1000}},
	}); err == nil {
		t.Fatal("expected error when editing approved PO")
	}

	// 5. Creating a second PO and submitting when RequiresApproval is false transitions draft -> approved.
	approvalUC.requiresApproval = false
	approvalUC.submitCalls = 0
	created2, err := uc.CreatePurchaseOrder(ctx, CreatePurchaseOrderDTO{
		SupplierID:   supID,
		SupplierName: "PT Vendor Uji",
		OrderDate:    "2026-12-20",
		Lines: []PurchaseOrderLineDTO{
			{ProductID: prodID, Quantity: 5, UnitPrice: 10000},
		},
	})
	if err != nil {
		t.Fatalf("second CreatePurchaseOrder failed: %v", err)
	}
	if created2.Status != "draft" || approvalUC.submitCalls != 0 {
		t.Fatalf("expected second PO in draft with 0 submit calls, got status=%q calls=%d", created2.Status, approvalUC.submitCalls)
	}
	submitted2, err := uc.SubmitPurchaseOrder(ctx, created2.ID)
	if err != nil {
		t.Fatalf("second SubmitPurchaseOrder failed: %v", err)
	}
	if approvalUC.submitCalls != 1 {
		t.Fatalf("expected 1 SubmitDocument call on second submit, got %d", approvalUC.submitCalls)
	}
	if submitted2.Status != "approved" {
		t.Fatalf("expected status 'approved', got %q", submitted2.Status)
	}
}
