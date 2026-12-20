package application

import (
	"context"
	"testing"

	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type fakeInvLedger struct {
	financeApp.LedgerPoster
	posts int
}

func (l *fakeInvLedger) PostEntry(_ context.Context, _, _ string, _ []financeApp.LedgerLine) error {
	l.posts++
	return nil
}

func (l *fakeInvLedger) UpsertReceivable(_ context.Context, _ financeApp.SubledgerDoc) error {
	return nil
}

type fakeSalesInvRepo struct {
	domain.SalesRepository
	inv *domain.Invoice
}

func (r *fakeSalesInvRepo) CreateInvoice(_ context.Context, inv *domain.Invoice) error {
	inv.ID = uuid.New()
	r.inv = inv
	return nil
}

func (r *fakeSalesInvRepo) GetInvoiceByID(_ context.Context, id uuid.UUID) (*domain.Invoice, error) {
	if r.inv != nil && r.inv.ID == id {
		return r.inv, nil
	}
	return nil, nil
}

func (r *fakeSalesInvRepo) UpdateInvoice(_ context.Context, inv *domain.Invoice) error {
	r.inv = inv
	return nil
}

type fakeInvApprovalUC struct {
	approvalApp.ApprovalUseCase
	requiresApproval bool
	submitCalls      int
}

func (f *fakeInvApprovalUC) SubmitDocument(_ context.Context, _ approvalApp.SubmitDocumentDTO) (*approvalApp.SubmitResultDTO, error) {
	f.submitCalls++
	return &approvalApp.SubmitResultDTO{RequiresApproval: f.requiresApproval}, nil
}

func (f *fakeInvApprovalUC) GetActiveRequestForDocument(_ context.Context, _ string, _ uuid.UUID) (*approvalApp.RequestResponseDTO, error) {
	return nil, nil
}

func TestSalesInvoiceFiveStatusApprovalFlow(t *testing.T) {
	ctx := actor.WithEmail(context.Background(), "ar@example.com")
	repo := &fakeSalesInvRepo{}
	ledger := &fakeInvLedger{}
	appr := &fakeInvApprovalUC{requiresApproval: true}
	uc := NewSalesUseCase(repo, nil, nil, appr, WithLedger(ledger))

	// 1. Create -> draft, no SubmitDocument, no GL posting.
	inv, err := uc.CreateInvoice(ctx, CreateInvoiceDTO{
		InvoiceNumber: "INV-WF-001",
		CustomerName:  "PT Pembeli",
		TotalAmount:   1_000_000,
	})
	if err != nil {
		t.Fatalf("CreateInvoice failed: %v", err)
	}
	if inv.Status != "draft" || appr.submitCalls != 0 || ledger.posts != 0 {
		t.Fatalf("expected draft with 0 submit & 0 ledger posts, got status=%q submit=%d posts=%d", inv.Status, appr.submitCalls, ledger.posts)
	}

	// 2. Payment while draft must fail.
	if _, err := uc.RecordInvoicePayment(ctx, inv.ID, RecordSalesPaymentDTO{Amount: 100_000}); err == nil {
		t.Fatal("expected payment on draft invoice to fail")
	}

	// 3. Edit draft succeeds & stays draft.
	edited, err := uc.UpdateInvoice(ctx, inv.ID, UpdateInvoiceDTO{
		CustomerName: "PT Pembeli Baru",
		TotalAmount:  1_200_000,
	})
	if err != nil || edited.Status != "draft" || edited.TotalAmount != 1_200_000 {
		t.Fatalf("unexpected draft update result: %+v err=%v", edited, err)
	}

	// 4. Submit -> pending_approval (locked from edit & payment, no GL yet).
	sub, err := uc.SubmitInvoice(ctx, inv.ID)
	if err != nil || sub.Status != "pending_approval" || ledger.posts != 0 {
		t.Fatalf("expected pending_approval with 0 posts, got %+v posts=%d err=%v", sub, ledger.posts, err)
	}
	if _, err := uc.UpdateInvoice(ctx, inv.ID, UpdateInvoiceDTO{CustomerName: "X", TotalAmount: 1}); err == nil {
		t.Fatal("expected edit on pending_approval invoice to fail")
	}
	if _, err := uc.RecordInvoicePayment(ctx, inv.ID, RecordSalesPaymentDTO{Amount: 100_000}); err == nil {
		t.Fatal("expected payment on pending_approval invoice to fail")
	}

	// 5. Reject -> direct submit blocked -> edit & save -> revised -> resubmit -> approved + GL posted.
	if err := uc.FinalizeInvoiceRejected(ctx, inv.ID, "nominal salah"); err != nil {
		t.Fatalf("FinalizeInvoiceRejected failed: %v", err)
	}
	if repo.inv.RejectionReason != "nominal salah" {
		t.Fatalf("expected rejection reason saved, got %q", repo.inv.RejectionReason)
	}
	if _, err := uc.SubmitInvoice(ctx, inv.ID); err == nil {
		t.Fatal("expected direct submit from rejected invoice to fail")
	}
	rev, err := uc.UpdateInvoice(ctx, inv.ID, UpdateInvoiceDTO{
		CustomerName: "PT Pembeli Baru",
		TotalAmount:  1_100_000,
	})
	if err != nil || rev.Status != "revised" || rev.RejectionReason != "" {
		t.Fatalf("expected revised with cleared reason, got %+v err=%v", rev, err)
	}
	if _, err := uc.SubmitInvoice(ctx, inv.ID); err != nil {
		t.Fatalf("resubmit from revised failed: %v", err)
	}
	if err := uc.FinalizeInvoiceApproved(ctx, inv.ID); err != nil {
		t.Fatalf("FinalizeInvoiceApproved failed: %v", err)
	}
	if repo.inv.Status != "approved" || ledger.posts != 1 {
		t.Fatalf("expected approved with 1 GL post, got status=%q posts=%d", repo.inv.Status, ledger.posts)
	}

	// 6. Approved invoice is locked from edit, idempotent finalize doesn't double-post.
	if err := uc.FinalizeInvoiceApproved(ctx, inv.ID); err != nil {
		t.Fatalf("idempotent finalize failed: %v", err)
	}
	if ledger.posts != 1 {
		t.Fatalf("expected idempotent finalize not to double-post GL, got %d", ledger.posts)
	}
	if _, err := uc.UpdateInvoice(ctx, inv.ID, UpdateInvoiceDTO{CustomerName: "Y", TotalAmount: 2}); err == nil {
		t.Fatal("expected edit on approved invoice to fail")
	}
}
