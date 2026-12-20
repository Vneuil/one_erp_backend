package application

import (
	"context"
	"strings"
	"testing"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeDomain "github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type fxSalesRepo struct {
	domain.SalesRepository
	invoices map[uuid.UUID]*domain.Invoice
}

func newFXSalesRepo() *fxSalesRepo {
	return &fxSalesRepo{invoices: map[uuid.UUID]*domain.Invoice{}}
}
func (r *fxSalesRepo) CreateInvoice(_ context.Context, inv *domain.Invoice) error {
	if inv.ID == uuid.Nil {
		inv.ID = uuid.New()
	}
	cp := *inv
	r.invoices[inv.ID] = &cp
	return nil
}
func (r *fxSalesRepo) GetInvoiceByID(_ context.Context, id uuid.UUID) (*domain.Invoice, error) {
	inv, ok := r.invoices[id]
	if !ok {
		return nil, nil
	}
	cp := *inv
	return &cp, nil
}
func (r *fxSalesRepo) UpdateInvoice(_ context.Context, inv *domain.Invoice) error {
	cp := *inv
	r.invoices[inv.ID] = &cp
	return nil
}

type fxFinRepo struct {
	financeDomain.FinanceRepository
	accounts    []financeDomain.Account
	entries     []*financeDomain.JournalEntry
	vouchers    []*financeDomain.CashVoucher
	receivables map[string]*financeDomain.Receivable
}

func newFXFinRepo() *fxFinRepo {
	r := &fxFinRepo{receivables: map[string]*financeDomain.Receivable{}}
	for _, a := range []financeDomain.Account{
		{Code: "1000", Name: "Cash", Type: "asset", IsActive: true, IsCashBank: true, Currency: "IDR"},
		{Code: "1030", Name: "BCA IDR", Type: "asset", IsActive: true, IsCashBank: true, Currency: "IDR"},
		{Code: "1070", Name: "Mandiri USD", Type: "asset", IsActive: true, IsCashBank: true, Currency: "USD"},
		{Code: "1100", Name: "AR", Type: "asset", IsActive: true, Currency: "IDR"},
		{Code: "4000", Name: "Sales", Type: "revenue", IsActive: true, Currency: "IDR"},
		{Code: "4310", Name: "FX Gain", Type: "revenue", IsActive: true, Currency: "IDR"},
		{Code: "5910", Name: "FX Loss", Type: "expense", IsActive: true, Currency: "IDR"},
	} {
		a.ID = uuid.New()
		r.accounts = append(r.accounts, a)
	}
	return r
}

func (r *fxFinRepo) ListAllAccounts(context.Context) ([]financeDomain.Account, error) {
	return r.accounts, nil
}
func (r *fxFinRepo) CreateAccount(_ context.Context, a *financeDomain.Account) error {
	a.ID = uuid.New()
	r.accounts = append(r.accounts, *a)
	return nil
}
func (r *fxFinRepo) GetJournalEntryBySourceDoc(_ context.Context, src string) (*financeDomain.JournalEntry, error) {
	for _, e := range r.entries {
		if e.SourceDoc == src {
			return e, nil
		}
	}
	return nil, nil
}
func (r *fxFinRepo) GetJournalEntryByID(_ context.Context, id uuid.UUID) (*financeDomain.JournalEntry, error) {
	for _, e := range r.entries {
		if e.ID == id {
			return e, nil
		}
	}
	return nil, nil
}
func (r *fxFinRepo) CreateJournalEntry(_ context.Context, je *financeDomain.JournalEntry) error {
	if je.ID == uuid.Nil {
		je.ID = uuid.New()
	}
	r.entries = append(r.entries, je)
	return nil
}
func (r *fxFinRepo) CreateCashVoucher(_ context.Context, v *financeDomain.CashVoucher) error {
	r.vouchers = append(r.vouchers, v)
	return nil
}
func (r *fxFinRepo) GetCashVoucherByID(_ context.Context, id uuid.UUID) (*financeDomain.CashVoucher, error) {
	for _, v := range r.vouchers {
		if v.ID == id {
			return v, nil
		}
	}
	return nil, nil
}
func (r *fxFinRepo) VoidCashVoucher(context.Context, *financeDomain.CashVoucher) error { return nil }
func (r *fxFinRepo) GetCashVoucherBySourceDoc(_ context.Context, sd string) (*financeDomain.CashVoucher, error) {
	for _, v := range r.vouchers {
		if v.SourceDoc == sd {
			return v, nil
		}
	}
	return nil, nil
}
func (r *fxFinRepo) ListCashVouchersBySource(_ context.Context, st string, sid uuid.UUID) ([]financeDomain.CashVoucher, error) {
	var out []financeDomain.CashVoucher
	for _, v := range r.vouchers {
		if v.SourceType == st && v.SourceID != nil && *v.SourceID == sid {
			out = append(out, *v)
		}
	}
	return out, nil
}
func (r *fxFinRepo) SaveCashVoucherFull(context.Context, *financeDomain.CashVoucher) error { return nil }
func (r *fxFinRepo) DeleteCashVoucher(context.Context, uuid.UUID) error                  { return nil }
func (r *fxFinRepo) ListCashVouchersFiltered(context.Context, financeDomain.CashVoucherFilter) ([]financeDomain.CashVoucher, error) {
	return nil, nil
}
func (r *fxFinRepo) GetReceivableBySourceDoc(_ context.Context, sd string) (*financeDomain.Receivable, error) {
	return r.receivables[sd], nil
}
func (r *fxFinRepo) CreateReceivable(_ context.Context, rec *financeDomain.Receivable) error {
	rec.ID = uuid.New()
	r.receivables[rec.SourceDoc] = rec
	return nil
}
func (r *fxFinRepo) UpdateReceivable(_ context.Context, rec *financeDomain.Receivable) error {
	r.receivables[rec.SourceDoc] = rec
	return nil
}
func (r *fxFinRepo) SumPostedByAccount(context.Context, string, string) ([]financeDomain.JournalActualByAccount, error) {
	return nil, nil
}
func (r *fxFinRepo) ListAccounts(context.Context, types.PaginationQuery) ([]financeDomain.Account, int64, error) {
	return r.accounts, int64(len(r.accounts)), nil
}

type fxResolver struct {
	accts map[uuid.UUID]financeApp.ResolvedCashBankAccount
}

func (f *fxResolver) ResolveAccount(_ context.Context, id uuid.UUID) (*financeApp.ResolvedCashBankAccount, error) {
	a, ok := f.accts[id]
	if !ok {
		return nil, nil
	}
	return &a, nil
}

type fxRateProv struct{}

func (fxRateProv) GetLatestRate(_ context.Context, code, _ string) (float64, error) {
	if code == "USD" {
		return 16000, nil
	}
	return 1, nil
}

func TestUSDInvoiceSettlementWithFXGainLossAndCancellation(t *testing.T) {
	ctx := context.Background()
	sRepo := newFXSalesRepo()
	fRepo := newFXFinRepo()
	usdBankID := uuid.New()
	idrBankID := uuid.New()

	resolver := &fxResolver{accts: map[uuid.UUID]financeApp.ResolvedCashBankAccount{
		usdBankID: {ID: usdBankID, Type: "bank", Name: "Mandiri USD", Currency: "USD", VoucherPrefix: "MDRUSD", GLAccountCode: "1070", IsActive: true},
		idrBankID: {ID: idrBankID, Type: "bank", Name: "BCA IDR", Currency: "IDR", VoucherPrefix: "BCAIDR", GLAccountCode: "1030", IsActive: true},
	}}

	ledger := financeApp.NewLedgerPoster(fRepo)
	cashBank := financeApp.NewCashBankService(fRepo, resolver, fxRateProv{})
	uc := NewSalesUseCase(sRepo, nil, nil, nil, WithLedger(ledger), WithCashBank(cashBank))

	// Create USD 10,000 export invoice @ 15,800 -> BaseTotal = 158,000,000 IDR
	inv, err := uc.CreateInvoice(ctx, CreateInvoiceDTO{
		InvoiceNumber: "INV-EXP-001",
		CustomerName:  "Global Export Buyer",
		InvoiceDate:   "2026-12-02",
		DueDate:       "2026-12-30",
		TotalAmount:   10_000,
		Currency:      "USD",
		ExchangeRate:  15_800,
	})
	if err != nil {
		t.Fatal(err)
	}
	if inv.BaseTotal != 158_000_000 || inv.Currency != "USD" {
		t.Fatalf("unexpected USD invoice: %+v", inv)
	}
	if inv.Status != "draft" {
		t.Fatalf("expected newly created invoice in draft, got %q", inv.Status)
	}
	// Submit without workflow -> auto-approved & posts GL/AR.
	inv, err = uc.SubmitInvoice(ctx, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Status != "approved" {
		t.Fatalf("expected submitted invoice approved, got %q", inv.Status)
	}

	// Partial settlement 1: USD 6,000 @ 16,000 -> Bank IDR 96,000,000 vs AR 94,800,000 -> FX Gain 1,200,000
	inv1, err := uc.RecordInvoicePayment(ctx, inv.ID, RecordSalesPaymentDTO{
		Amount:            6_000,
		CashBankAccountID: &usdBankID,
		Date:              "2026-12-10",
		ExchangeRate:      16_000,
		PaymentMethod:     "transfer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if inv1.PaidAmount != 6_000 || inv1.Status != "partial" {
		t.Fatalf("expected paid 6000 partial, got %+v", inv1)
	}

	// Check FX Gain account 4310 credited 1,200,000
	var fxGainID uuid.UUID
	for _, a := range fRepo.accounts {
		if a.Code == "4310" {
			fxGainID = a.ID
		}
	}
	var gainCredited float64
	for _, e := range fRepo.entries {
		for _, l := range e.Lines {
			if l.AccountID == fxGainID {
				gainCredited += l.Credit
			}
		}
	}
	if gainCredited != 1_200_000 {
		t.Fatalf("expected FX Gain 1,200,000, got %v", gainCredited)
	}

	// Partial settlement 2: remaining USD 4,000 settled into IDR bank for actual Rp 62,000,000 (< AR 63,200,000 -> FX Loss 1,200,000)
	inv2, err := uc.RecordInvoicePayment(ctx, inv.ID, RecordSalesPaymentDTO{
		Amount:            4_000,
		CashBankAccountID: &idrBankID,
		Date:              "2026-12-15",
		AmountIDR:         62_000_000,
		PaymentMethod:     "transfer",
	})
	if err != nil {
		t.Fatal(err)
	}
	if inv2.PaidAmount != 10_000 || inv2.Status != "paid" {
		t.Fatalf("expected paid 10000 paid, got %+v", inv2)
	}

	// List payments & verify voucher numbers
	pays, err := uc.ListInvoicePayments(ctx, inv.ID)
	if err != nil || len(pays) != 2 {
		t.Fatalf("expected 2 payments, got %d err=%v", len(pays), err)
	}
	if !strings.HasPrefix(pays[0].Number, "MDRUSD-BM-") || !strings.HasPrefix(pays[1].Number, "BCAIDR-BM-") {
		t.Fatalf("unexpected voucher numbers: %+v", pays)
	}

	// Cancel payment 2 -> PaidAmount goes back from 10,000 to 6,000
	invAfterCancel, err := uc.CancelInvoicePayment(ctx, inv.ID, pays[1].ID, "Transfer retur")
	if err != nil {
		t.Fatal(err)
	}
	if invAfterCancel.PaidAmount != 6_000 || invAfterCancel.Status != "partial" {
		t.Fatalf("expected PaidAmount restored to 6000 partial, got %+v", invAfterCancel)
	}
}
