package application

import (
	"context"
	"testing"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type fakeSOApprovalUC struct {
	approvalApp.ApprovalUseCase
	requiresApproval bool
	submitCalls      int
	activeReq        *approvalApp.RequestResponseDTO
}

func (f *fakeSOApprovalUC) SubmitDocument(_ context.Context, _ approvalApp.SubmitDocumentDTO) (*approvalApp.SubmitResultDTO, error) {
	f.submitCalls++
	return &approvalApp.SubmitResultDTO{RequiresApproval: f.requiresApproval, Request: f.activeReq}, nil
}

func (f *fakeSOApprovalUC) GetActiveRequestForDocument(_ context.Context, _ string, _ uuid.UUID) (*approvalApp.RequestResponseDTO, error) {
	return f.activeReq, nil
}

func (f *fakeSOApprovalUC) ApproveStep(_ context.Context, _ uuid.UUID, _ approvalApp.ActOnStepDTO) (*approvalApp.RequestResponseDTO, error) {
	if f.activeReq != nil {
		f.activeReq.Status = "approved"
	}
	return f.activeReq, nil
}

type fakeSOWorkflowRepo struct {
	domain.SalesRepository
	order *domain.SalesOrder
}

func (f *fakeSOWorkflowRepo) CreateOrder(_ context.Context, o *domain.SalesOrder) error {
	o.ID = uuid.New()
	f.order = o
	return nil
}

func (f *fakeSOWorkflowRepo) GetOrderByID(_ context.Context, id uuid.UUID) (*domain.SalesOrder, error) {
	if f.order != nil && f.order.ID == id {
		return f.order, nil
	}
	return nil, nil
}

func (f *fakeSOWorkflowRepo) UpdateOrder(_ context.Context, o *domain.SalesOrder) error {
	f.order = o
	return nil
}

func (f *fakeSOWorkflowRepo) UpdateOrderWithLines(_ context.Context, o *domain.SalesOrder) error {
	f.order = o
	return nil
}

func (f *fakeSOWorkflowRepo) CreateOrderRevision(_ context.Context, _ *domain.SalesOrderRevision) error {
	return nil
}

func TestSalesOrderFiveStatusAndOwnerLock(t *testing.T) {
	ctx := actor.WithRoles(context.Background(), []string{"sales"})
	ownerCtx := actor.WithRoles(context.Background(), []string{"owner"})
	adminCtx := actor.WithRoles(context.Background(), []string{"admin"})
	prodID := uuid.New()

	repo := &fakeSOWorkflowRepo{}
	approvalUC := &fakeSOApprovalUC{requiresApproval: true}
	uc := NewSalesUseCase(repo, nil, nil, approvalUC)

	// 1. Create -> draft without calling SubmitDocument.
	created, err := uc.CreateOrder(ctx, CreateSalesOrderDTO{
		OrderNumber:  "SO-WF-001",
		CustomerName: "PT Uji",
		TotalAmount:  1_000_000,
		DPPaid:       true,
		Lines:        []SalesOrderLineDTO{{ProductID: prodID, Quantity: 1, UnitPrice: 1_000_000}},
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	if created.Status != "draft" || approvalUC.submitCalls != 0 {
		t.Fatalf("expected draft with 0 submit calls, got status=%q calls=%d", created.Status, approvalUC.submitCalls)
	}

	// 2. Edit while draft succeeds and stays draft.
	updated, err := uc.UpdateOrder(ctx, created.ID, UpdateSalesOrderDTO{
		CustomerName: "PT Uji Revisi Draft",
		Lines:        []SalesOrderLineDTO{{ProductID: prodID, Quantity: 2, UnitPrice: 1_000_000}},
	})
	if err != nil || updated.Status != "draft" {
		t.Fatalf("expected draft edit to succeed, got %v err=%v", updated, err)
	}

	// 3. Submit -> pending_approval (locked for core edits).
	submitted, err := uc.SubmitOrder(ctx, created.ID)
	if err != nil || submitted.Status != "pending_approval" {
		t.Fatalf("expected pending_approval, got %v err=%v", submitted, err)
	}
	if _, err := uc.UpdateOrder(ownerCtx, created.ID, UpdateSalesOrderDTO{
		CustomerName: "PT Berubah Saat Pending",
		Lines:        []SalesOrderLineDTO{{ProductID: prodID, Quantity: 3, UnitPrice: 1_000_000}},
	}); err == nil {
		t.Fatal("expected edit to fail while pending_approval")
	}

	// 4. Reject -> direct submit blocked -> edit & save -> revised -> resubmit -> approved.
	if err := uc.FinalizeOrderRejected(ctx, created.ID); err != nil {
		t.Fatalf("FinalizeOrderRejected failed: %v", err)
	}
	if _, err := uc.SubmitOrder(ctx, created.ID); err == nil {
		t.Fatal("expected direct resubmit from rejected to fail")
	}
	revised, err := uc.UpdateOrder(ctx, created.ID, UpdateSalesOrderDTO{
		CustomerName:   "PT Uji Revisi Pasca Reject",
		RevisionReason: "Menyesuaikan jumlah pesanan sesuai arahan approver",
		Lines:          []SalesOrderLineDTO{{ProductID: prodID, Quantity: 4, UnitPrice: 1_000_000}},
	})
	if err != nil || revised.Status != "revised" {
		t.Fatalf("expected status 'revised', got %v err=%v", revised, err)
	}
	resubmitted, err := uc.SubmitOrder(ctx, created.ID)
	if err != nil || resubmitted.Status != "pending_approval" {
		t.Fatalf("expected pending_approval on resubmit, got %v err=%v", resubmitted, err)
	}
	if err := uc.FinalizeOrderApproved(ctx, created.ID); err != nil {
		t.Fatalf("FinalizeOrderApproved failed: %v", err)
	}
	if repo.order.Status != "approved" {
		t.Fatalf("expected final status 'approved', got %q", repo.order.Status)
	}

	// 5. Approved SO is locked for staff & admin, allowed ONLY for Owner.
	if _, err := uc.UpdateOrder(ctx, created.ID, UpdateSalesOrderDTO{
		CustomerName: "PT Staff Edit",
		Lines:        []SalesOrderLineDTO{{ProductID: prodID, Quantity: 5, UnitPrice: 1_000_000}},
	}); err == nil {
		t.Fatal("expected staff edit on approved SO to fail")
	}
	if _, err := uc.UpdateOrder(adminCtx, created.ID, UpdateSalesOrderDTO{
		CustomerName: "PT Admin Edit",
		Lines:        []SalesOrderLineDTO{{ProductID: prodID, Quantity: 5, UnitPrice: 1_000_000}},
	}); err == nil {
		t.Fatal("expected admin (non-owner) edit on approved SO to fail")
	}
	ownerEdited, err := uc.UpdateOrder(ownerCtx, created.ID, UpdateSalesOrderDTO{
		CustomerName:   "PT Owner Override",
		RevisionReason: "Koreksi owner",
		Lines:          []SalesOrderLineDTO{{ProductID: prodID, Quantity: 5, UnitPrice: 1_000_000}},
	})
	if err != nil || ownerEdited.CustomerName != "PT Owner Override" {
		t.Fatalf("expected owner edit on approved SO to succeed, got %v err=%v", ownerEdited, err)
	}

	// 6. Marketplace automated order bypasses draft.
	mpOrder, err := uc.CreateOrder(ctx, CreateSalesOrderDTO{
		OrderNumber:         "SO-MP-001",
		CustomerName:        "Shopee Buyer",
		MarketplacePlatform: "shopee",
		TotalAmount:         50_000,
		Lines:               []SalesOrderLineDTO{{ProductID: prodID, Quantity: 1, UnitPrice: 50_000}},
	})
	if err != nil || mpOrder.Status != "Confirmed" {
		t.Fatalf("expected marketplace order to remain Confirmed, got %v err=%v", mpOrder, err)
	}
}

func TestApproveOrderDoesNotStampRejectionAndRejectStampsReason(t *testing.T) {
	ctx := actor.WithEmail(actor.WithRoles(context.Background(), []string{"manager"}), "approver@example.com")
	orderID := uuid.New()
	reqID := uuid.New()
	repo := &fakeSOWorkflowRepo{
		order: &domain.SalesOrder{
			OrderNumber:    "SO-APPR-001",
			Status:         "pending_approval",
			DPPaid:         true,
			CreatedByEmail: "creator@example.com",
		},
	}
	repo.order.ID = orderID
	approvalUC := &fakeSOApprovalUC{
		activeReq: &approvalApp.RequestResponseDTO{
			ID:           reqID,
			DocumentType: salesOrderDocumentType,
			DocumentID:   orderID,
			Status:       "pending",
		},
	}
	uc := NewSalesUseCase(repo, nil, nil, approvalUC)

	if _, err := uc.ApproveOrder(ctx, orderID, SalesApprovalActionDTO{
		ActorName: "Approver",
		ActorRole: "manager",
		Comments:  "Disetujui",
	}); err != nil {
		t.Fatalf("ApproveOrder failed: %v", err)
	}
	if repo.order.RejectedBy != "" || repo.order.RejectionReason != "" || repo.order.RejectedAt != nil {
		t.Fatalf("ApproveOrder must NOT stamp rejection fields: by=%q reason=%q at=%v",
			repo.order.RejectedBy, repo.order.RejectionReason, repo.order.RejectedAt)
	}

	if err := uc.FinalizeOrderRejectedWithReason(ctx, orderID, "Harga kurang sesuai", "Ibu Mimin"); err != nil {
		t.Fatalf("FinalizeOrderRejectedWithReason failed: %v", err)
	}
	if repo.order.Status != "rejected" || repo.order.RejectedBy != "Ibu Mimin" || repo.order.RejectionReason != "Harga kurang sesuai" {
		t.Fatalf("expected rejection metadata stamped, got status=%q by=%q reason=%q",
			repo.order.Status, repo.order.RejectedBy, repo.order.RejectionReason)
	}
}
