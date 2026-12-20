package application

import (
	"context"
	"testing"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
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
	requires bool
	got      string
}

func (f *fakeSubmitApproval) SubmitDocument(ctx context.Context, dto approvalApp.SubmitDocumentDTO) (*approvalApp.SubmitResultDTO, error) {
	f.got = dto.DocumentType
	return &approvalApp.SubmitResultDTO{RequiresApproval: f.requires}, nil
}

func newDraftCustomerPO(t *testing.T, requires bool) (SalesUseCase, *fakeCustomerPORepo, *fakeSubmitApproval, uuid.UUID) {
	t.Helper()
	repo := &fakeCustomerPORepo{}
	appr := &fakeSubmitApproval{requires: requires}
	uc := NewSalesUseCase(repo, nil, nil, appr)
	created, err := uc.CreateCustomerPO(context.Background(), CreateCustomerPODTO{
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
}
