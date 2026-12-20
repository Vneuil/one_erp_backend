package application

import (
	"context"
	"testing"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type fakeCustomerPORepo struct {
	domain.SalesRepository
	po *domain.CustomerPO
}

func (f *fakeCustomerPORepo) CreateCustomerPO(ctx context.Context, po *domain.CustomerPO) error {
	po.ID = uuid.New()
	f.po = po
	return nil
}

func (f *fakeCustomerPORepo) GetCustomerPOByID(ctx context.Context, id uuid.UUID) (*domain.CustomerPO, error) {
	if f.po != nil && f.po.ID == id {
		return f.po, nil
	}
	return nil, nil
}

func (f *fakeCustomerPORepo) UpdateCustomerPO(ctx context.Context, po *domain.CustomerPO) error {
	f.po = po
	return nil
}

type fakeSubmitApproval struct {
	approvalApp.ApprovalUseCase
	requires      bool
	got           string
	activeReq     *approvalApp.RequestResponseDTO
	approveCalled int
	rejectCalled  int
	onApproved    func(ctx context.Context, documentID uuid.UUID) error
	onRejected    func(ctx context.Context, documentID uuid.UUID) error
}

func (f *fakeSubmitApproval) SubmitDocument(ctx context.Context, dto approvalApp.SubmitDocumentDTO) (*approvalApp.SubmitResultDTO, error) {
	f.got = dto.DocumentType
	if f.requires {
		req := approvalApp.RequestResponseDTO{
			ID:             uuid.New(),
			DocumentType:   dto.DocumentType,
			DocumentID:     dto.DocumentID,
			DocumentNumber: dto.DocumentNumber,
			Status:         "pending",
			CurrentLevel:   1,
		}
		f.activeReq = &req
		return &approvalApp.SubmitResultDTO{RequiresApproval: true, Request: &req}, nil
	}
	return &approvalApp.SubmitResultDTO{RequiresApproval: false}, nil
}

func (f *fakeSubmitApproval) GetActiveRequestForDocument(ctx context.Context, documentType string, documentID uuid.UUID) (*approvalApp.RequestResponseDTO, error) {
	if f.activeReq != nil && f.activeReq.DocumentType == documentType && f.activeReq.DocumentID == documentID {
		return f.activeReq, nil
	}
	return nil, nil
}

func (f *fakeSubmitApproval) ApproveStep(ctx context.Context, requestID uuid.UUID, dto approvalApp.ActOnStepDTO) (*approvalApp.RequestResponseDTO, error) {
	f.approveCalled++
	if f.activeReq != nil && f.activeReq.ID == requestID {
		f.activeReq.Status = "approved"
		if f.onApproved != nil {
			if err := f.onApproved(ctx, f.activeReq.DocumentID); err != nil {
				return nil, err
			}
		}
		return f.activeReq, nil
	}
	return nil, nil
}

func (f *fakeSubmitApproval) RejectStep(ctx context.Context, requestID uuid.UUID, dto approvalApp.ActOnStepDTO) (*approvalApp.RequestResponseDTO, error) {
	f.rejectCalled++
	if f.activeReq != nil && f.activeReq.ID == requestID {
		f.activeReq.Status = "rejected"
		if f.onRejected != nil {
			if err := f.onRejected(ctx, f.activeReq.DocumentID); err != nil {
				return nil, err
			}
		}
		return f.activeReq, nil
	}
	return nil, nil
}

func newDraftCustomerPO(t *testing.T, requires bool) (SalesUseCase, *fakeCustomerPORepo, *fakeSubmitApproval, uuid.UUID) {
	return newDraftCustomerPOBy(t, requires, "")
}

func newDraftCustomerPOBy(t *testing.T, requires bool, creatorEmail string) (SalesUseCase, *fakeCustomerPORepo, *fakeSubmitApproval, uuid.UUID) {
	t.Helper()
	repo := &fakeCustomerPORepo{}
	appr := &fakeSubmitApproval{requires: requires}
	uc := NewSalesUseCase(repo, nil, nil, appr)
	appr.onApproved = uc.FinalizeCustomerPOApproved
	appr.onRejected = uc.FinalizeCustomerPORejected
	ctx := context.Background()
	if creatorEmail != "" {
		ctx = actor.WithEmail(ctx, creatorEmail)
	}
	created, err := uc.CreateCustomerPO(ctx, CreateCustomerPODTO{
		PoNumber:     "PO-1",
		CustomerName: "Davis",
		Lines:        []CustomerPOLineDTO{{ProductName: "Gula", Unit: "kg", Quantity: 10, UnitPrice: 5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return uc, repo, appr, created.ID
}

func TestCustomerPO_ApprovalFlow(t *testing.T) {
	ctx := context.Background()

	t.Run("new PO starts as Draft and cannot be decided", func(t *testing.T) {
		uc, repo, _, id := newDraftCustomerPO(t, true)
		if repo.po.Status != "Draft" {
			t.Fatalf("status = %q, want Draft", repo.po.Status)
		}
		if _, err := uc.MarkCustomerPOStatus(ctx, id, "Agreed"); err == nil {
			t.Fatal("Agree on a Draft PO must be rejected")
		}
	})

	t.Run("submit with workflow goes to PendingApproval then approved to Pending", func(t *testing.T) {
		uc, repo, appr, id := newDraftCustomerPO(t, true)
		if _, err := uc.SubmitCustomerPO(ctx, id); err != nil {
			t.Fatal(err)
		}
		if appr.got != "customer_po" {
			t.Fatalf("document type = %q", appr.got)
		}
		if repo.po.Status != "PendingApproval" {
			t.Fatalf("status = %q, want PendingApproval", repo.po.Status)
		}
		if _, err := uc.UpdateCustomerPO(ctx, id, UpdateCustomerPODTO{Notes: "x"}); err == nil {
			t.Fatal("edit after submit must be rejected")
		}
		if err := uc.FinalizeCustomerPOApproved(ctx, id); err != nil {
			t.Fatal(err)
		}
		if repo.po.Status != "Pending" {
			t.Fatalf("status = %q, want Pending", repo.po.Status)
		}
		if _, err := uc.MarkCustomerPOStatus(ctx, id, "Agreed"); err != nil {
			t.Fatalf("Agree after approval: %v", err)
		}
	})

	t.Run("rejected PO ends as Rejected, then edit moves to Revised and can resubmit", func(t *testing.T) {
		uc, repo, _, id := newDraftCustomerPO(t, true)
		_, _ = uc.SubmitCustomerPO(ctx, id)
		if err := uc.FinalizeCustomerPORejected(ctx, id); err != nil {
			t.Fatal(err)
		}
		if repo.po.Status != "Rejected" {
			t.Fatalf("status = %q, want Rejected", repo.po.Status)
		}
		if _, err := uc.SubmitCustomerPO(ctx, id); err == nil {
			t.Fatal("direct resubmit from Rejected must fail")
		}
		if _, err := uc.UpdateCustomerPO(ctx, id, UpdateCustomerPODTO{Notes: "revisi harga", Status: "Agreed"}); err != nil {
			t.Fatalf("UpdateCustomerPO on Rejected failed: %v", err)
		}
		if repo.po.Status != "Revised" {
			t.Fatalf("status = %q, want Revised (and ignore dto.Status bypass)", repo.po.Status)
		}
		if err := uc.DeleteCustomerPO(ctx, id); err == nil {
			t.Fatal("delete on Revised must be rejected")
		}
		if _, err := uc.SubmitCustomerPO(ctx, id); err != nil {
			t.Fatalf("SubmitCustomerPO on Revised failed: %v", err)
		}
		if repo.po.Status != "PendingApproval" {
			t.Fatalf("status = %q, want PendingApproval", repo.po.Status)
		}
	})

	t.Run("submit without workflow goes straight to Pending", func(t *testing.T) {
		uc, repo, _, id := newDraftCustomerPO(t, false)
		if _, err := uc.SubmitCustomerPO(ctx, id); err != nil {
			t.Fatal(err)
		}
		if repo.po.Status != "Pending" {
			t.Fatalf("status = %q, want Pending", repo.po.Status)
		}
	})

	t.Run("only Draft can be submitted or edited", func(t *testing.T) {
		uc, _, _, id := newDraftCustomerPO(t, false)
		_, _ = uc.SubmitCustomerPO(ctx, id)
		if _, err := uc.SubmitCustomerPO(ctx, id); err == nil {
			t.Fatal("second submit must be rejected")
		}
	})

	t.Run("ApproveCustomerPO delegates to approvalUC and blocks self-approval", func(t *testing.T) {
		uc, repo, appr, id := newDraftCustomerPOBy(t, true, "creator@x.com")
		if _, err := uc.SubmitCustomerPO(ctx, id); err != nil {
			t.Fatal(err)
		}
		if repo.po.CreatedByEmail != "creator@x.com" {
			t.Fatalf("createdByEmail = %q, want creator@x.com", repo.po.CreatedByEmail)
		}
		ownCtx := actor.WithEmail(ctx, "Creator@x.com")
		if _, err := uc.ApproveCustomerPO(ownCtx, id, SalesApprovalActionDTO{ActorName: "Creator@x.com", ActorRole: "manager"}); err == nil {
			t.Fatal("creator must not approve their own Customer PO")
		}
		if appr.approveCalled != 0 || repo.po.Status != "PendingApproval" {
			t.Fatalf("blocked self-approval mutated state: calls=%d status=%q", appr.approveCalled, repo.po.Status)
		}
		bossCtx := actor.WithEmail(ctx, "boss@x.com")
		res, err := uc.ApproveCustomerPO(bossCtx, id, SalesApprovalActionDTO{ActorName: "boss@x.com", ActorRole: "manager"})
		if err != nil {
			t.Fatalf("ApproveCustomerPO failed: %v", err)
		}
		if appr.approveCalled != 1 {
			t.Fatalf("approveCalled = %d, want 1", appr.approveCalled)
		}
		if res.Status != "Pending" || repo.po.Status != "Pending" {
			t.Fatalf("status = %q, want Pending", res.Status)
		}
	})

	t.Run("RejectCustomerPO delegates to approvalUC and transitions to Rejected", func(t *testing.T) {
		uc, repo, appr, id := newDraftCustomerPOBy(t, true, "creator@x.com")
		if _, err := uc.SubmitCustomerPO(ctx, id); err != nil {
			t.Fatal(err)
		}
		bossCtx := actor.WithEmail(ctx, "boss@x.com")
		res, err := uc.RejectCustomerPO(bossCtx, id, SalesApprovalActionDTO{ActorName: "boss@x.com", ActorRole: "manager", Comments: "harga kurang cocok"})
		if err != nil {
			t.Fatalf("RejectCustomerPO failed: %v", err)
		}
		if appr.rejectCalled != 1 {
			t.Fatalf("rejectCalled = %d, want 1", appr.rejectCalled)
		}
		if res.Status != "Rejected" || repo.po.Status != "Rejected" {
			t.Fatalf("status = %q, want Rejected", res.Status)
		}
	})

	t.Run("Approve and Reject reject non-PendingApproval PO", func(t *testing.T) {
		uc, _, _, id := newDraftCustomerPO(t, true)
		if _, err := uc.ApproveCustomerPO(ctx, id, SalesApprovalActionDTO{}); err == nil {
			t.Fatal("ApproveCustomerPO on Draft must fail")
		}
		if _, err := uc.RejectCustomerPO(ctx, id, SalesApprovalActionDTO{}); err == nil {
			t.Fatal("RejectCustomerPO on Draft must fail")
		}
	})
}
