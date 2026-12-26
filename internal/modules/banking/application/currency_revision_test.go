package application

import (
	"context"
	"errors"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type fakeCurrencyRevRepo struct {
	scan          *domain.CurrencyImpactScan
	appliedCmd    *domain.CurrencyRevisionCommand
	applyErr      error
	replaceOld    *domain.BankAccount
	replaceNew    *domain.BankAccount
	replaceErr    error
	lastOldID     uuid.UUID
	lastDeactRsn  string
	lastNewAcct   *domain.BankAccount
}

func (f *fakeCurrencyRevRepo) ScanImpact(_ context.Context, _ *domain.BankAccount, _ string) (*domain.CurrencyImpactScan, error) {
	return f.scan, nil
}

func (f *fakeCurrencyRevRepo) ApplyRevisionTx(_ context.Context, cmd domain.CurrencyRevisionCommand) (*domain.CurrencyRevisionApplyResult, error) {
	if f.applyErr != nil {
		return nil, f.applyErr
	}
	f.appliedCmd = &cmd
	acct := &domain.BankAccount{Currency: cmd.TargetCurrency, Name: "Test Account", VoucherPrefix: "TEST", IsActive: true, Status: "active"}
	acct.ID = cmd.AccountID
	return &domain.CurrencyRevisionApplyResult{
		Account:         acct,
		RevisedCount:    len(cmd.Items),
		ConvertedCount:  1,
		ReassignedCount: len(cmd.Items) - 1,
	}, nil
}

func (f *fakeCurrencyRevRepo) ReplaceAccountWithNewCurrencyTx(_ context.Context, oldID uuid.UUID, reason string, newAcct *domain.BankAccount) (*domain.BankAccount, *domain.BankAccount, error) {
	if f.replaceErr != nil {
		return nil, nil, f.replaceErr
	}
	f.lastOldID = oldID
	f.lastDeactRsn = reason
	f.lastNewAcct = newAcct
	oldA := &domain.BankAccount{Name: "Old IDR", Currency: "IDR", IsActive: false, Status: "inactive"}
	oldA.ID = oldID
	if newAcct.ID == uuid.Nil {
		newAcct.ID = uuid.New()
	}
	f.replaceOld = oldA
	f.replaceNew = newAcct
	return oldA, newAcct, nil
}

func TestCurrencyChangeImpact_ClosedPeriodBlocked(t *testing.T) {
	ctx := context.Background()
	repo := newMemBankingRepo()
	revRepo := &fakeCurrencyRevRepo{}
	uc := NewBankingUseCase(repo, WithGLProvisioner(&fakeGLProvisioner{repo: repo}), WithCurrencyValidator(fakeCurrVal{}), WithCurrencyRevisionRepo(revRepo))

	acc, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type:          "bank",
		BankName:      "BCA",
		AccountNumber: "12345",
		Name:          "BCA IDR",
		VoucherPrefix: "BCAIDR",
		Currency:      "IDR",
	})
	if err != nil {
		t.Fatal(err)
	}

	txID := uuid.New()
	revRepo.scan = &domain.CurrencyImpactScan{
		AccountID:           acc.ID,
		GLAccountCode:       "1030",
		TotalCount:          1,
		ClosedPeriods:       []string{"2026-11"},
		ClosedPeriodTxCount: 1,
		SnapshotHash:        "hash-closed",
		Items: []domain.CurrencyImpactItem{
			{
				Category:             domain.RevCatCashVoucher,
				EntityID:             txID,
				DocumentNo:           "BCAIDR-BK-001",
				Date:                 "2026-11-15",
				Period:               "2026-11",
				Status:               "posted",
				Title:                "Pembelian ATK",
				CurrentCurrency:      "IDR",
				AmountFC:             100000,
				AmountIDR:            100000,
				IsClosedPeriod:       true,
				CompatibleForConvert: true,
				AllowedActions:       []string{domain.RevActionConvert, domain.RevActionReassign, domain.RevActionVoid},
				RecommendedAction:    domain.RevActionConvert,
			},
		},
	}

	impact, err := uc.GetCurrencyChangeImpact(ctx, acc.ID, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if impact.CanRevise || impact.BlockReason != "CLOSED_PERIOD_TRANSACTIONS" {
		t.Fatalf("expected CanRevise=false & CLOSED_PERIOD_TRANSACTIONS, got %+v", impact)
	}
	if impact.ClosedPeriodTxCount != 1 || len(impact.ClosedPeriods) != 1 || impact.ClosedPeriods[0] != "2026-11" {
		t.Fatalf("unexpected closed period info: %+v", impact)
	}

	// UpdateBankAccount must reject direct currency change with 409 CLOSED_PERIOD_LOCKED
	_, err = uc.UpdateBankAccount(ctx, acc.ID, CreateBankAccountDTO{Currency: "USD"})
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.StatusCode != 409 || appErr.ErrorCode != "CLOSED_PERIOD_LOCKED" {
		t.Fatalf("expected 409 CLOSED_PERIOD_LOCKED, got %v", err)
	}
}

func TestCurrencyChangeImpact_OpenPeriodAndApply(t *testing.T) {
	ctx := context.Background()
	repo := newMemBankingRepo()
	revRepo := &fakeCurrencyRevRepo{}
	uc := NewBankingUseCase(repo, WithGLProvisioner(&fakeGLProvisioner{repo: repo}), WithCurrencyValidator(fakeCurrVal{}), WithCurrencyRevisionRepo(revRepo))

	acc, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type:          "bank",
		BankName:      "BCA",
		AccountNumber: "12345",
		Name:          "BCA IDR",
		VoucherPrefix: "BCAIDR",
		Currency:      "IDR",
	})
	if err != nil {
		t.Fatal(err)
	}
	repl, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type:          "cash",
		Name:          "Kas Operasional IDR",
		VoucherPrefix: "KASOPS",
		Currency:      "IDR",
	})
	if err != nil {
		t.Fatal(err)
	}

	voucherID := uuid.New()
	invPayID := uuid.New()
	revRepo.scan = &domain.CurrencyImpactScan{
		AccountID:           acc.ID,
		GLAccountCode:       "1030",
		TotalCount:          2,
		ClosedPeriodTxCount: 0,
		SnapshotHash:        "hash-open",
		Items: []domain.CurrencyImpactItem{
			{
				Category:             domain.RevCatCashVoucher,
				EntityID:             voucherID,
				DocumentNo:           "BCAIDR-BK-001",
				Date:                 "2026-12-10",
				Period:               "2026-12",
				Status:               "posted",
				Title:                "Pembelian ATK",
				CurrentCurrency:      "IDR",
				AmountFC:             100000,
				AmountIDR:            100000,
				CompatibleForConvert: true,
				AllowedActions:       []string{domain.RevActionConvert, domain.RevActionReassign, domain.RevActionVoid},
				RecommendedAction:    domain.RevActionConvert,
			},
			{
				Category:              domain.RevCatInvoicePayment,
				EntityID:              invPayID,
				DocumentNo:            "BCAIDR-BM-001",
				Date:                  "2026-12-12",
				Period:                "2026-12",
				Status:                "posted",
				Title:                 "Bayar Invoice IDR",
				CurrentCurrency:       "IDR",
				CounterCurrency:       "IDR",
				AmountFC:              500000,
				AmountIDR:             500000,
				CompatibleForConvert:  false,
				IncompatibilityReason: "Dokumen sumber bermata uang IDR tidak kompatibel dengan rekening USD",
				AllowedActions:        []string{domain.RevActionReassign, domain.RevActionVoid},
				RecommendedAction:     domain.RevActionReassign,
			},
		},
	}

	// UpdateBankAccount must reject direct change with 409 CURRENCY_IN_USE
	_, err = uc.UpdateBankAccount(ctx, acc.ID, CreateBankAccountDTO{Currency: "USD"})
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.StatusCode != 409 || appErr.ErrorCode != "CURRENCY_IN_USE" {
		t.Fatalf("expected 409 CURRENCY_IN_USE, got %v", err)
	}

	// Validate fails when missing reason or missing item
	_, err = uc.ApplyCurrencyRevision(ctx, acc.ID, ApplyCurrencyRevisionDTO{
		TargetCurrency: "USD",
		Reason:         "",
		SnapshotHash:   "hash-open",
	})
	if err == nil {
		t.Fatal("expected error when reason is empty")
	}

	// Validate fails when stale snapshot
	val, err := uc.ValidateCurrencyRevision(ctx, acc.ID, ApplyCurrencyRevisionDTO{
		TargetCurrency: "USD",
		SnapshotHash:   "stale-hash",
		Items: []CurrencyItemRevisionDTO{
			{Category: domain.RevCatCashVoucher, EntityID: voucherID, Action: domain.RevActionConvert, ExchangeRate: 16000, AmountFC: 6.25},
			{Category: domain.RevCatInvoicePayment, EntityID: invPayID, Action: domain.RevActionReassign, TargetBankAccountID: &repl.ID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !val.SnapshotStale || val.CanApply {
		t.Fatalf("expected SnapshotStale=true & CanApply=false, got %+v", val)
	}

	// Apply succeeds with valid items
	res, err := uc.ApplyCurrencyRevision(ctx, acc.ID, ApplyCurrencyRevisionDTO{
		TargetCurrency: "USD",
		Reason:         "Koreksi mata uang rekening",
		SnapshotHash:   "hash-open",
		Items: []CurrencyItemRevisionDTO{
			{Category: domain.RevCatCashVoucher, EntityID: voucherID, Action: domain.RevActionConvert, ExchangeRate: 16000, AmountFC: 6.25},
			{Category: domain.RevCatInvoicePayment, EntityID: invPayID, Action: domain.RevActionReassign, TargetBankAccountID: &repl.ID},
		},
	})
	if err != nil {
		t.Fatalf("expected apply to succeed, got %v", err)
	}
	if res.RevisedCount != 2 || res.Account.Currency != "USD" {
		t.Fatalf("unexpected apply result: %+v", res)
	}
}

func TestReplaceAccountWithNewCurrency_Option2(t *testing.T) {
	ctx := context.Background()
	repo := newMemBankingRepo()
	revRepo := &fakeCurrencyRevRepo{}
	uc := NewBankingUseCase(repo, WithGLProvisioner(&fakeGLProvisioner{repo: repo}), WithCurrencyValidator(fakeCurrVal{}), WithCurrencyRevisionRepo(revRepo))

	oldAcc, err := uc.CreateBankAccount(ctx, CreateBankAccountDTO{
		Type:          "bank",
		BankName:      "BCA",
		AccountNumber: "12345",
		Name:          "BCA IDR",
		VoucherPrefix: "BCAIDR",
		Currency:      "IDR",
	})
	if err != nil {
		t.Fatal(err)
	}

	res, err := uc.ReplaceAccountWithNewCurrency(ctx, oldAcc.ID, ReplaceCurrencyAccountDTO{
		CreateBankAccountDTO: CreateBankAccountDTO{
			Currency:         "USD",
			VoucherPrefix:    "BCAUSD",
			Name:             "BCA USD",
			OpeningBalanceFC: 1000,
			OpeningRate:      16000,
			OpeningDate:      "2026-12-26",
		},
		DeactivateReason: "Tutup buku historis dikunci",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.OldAccount.IsActive || res.NewAccount.Currency != "USD" || res.NewAccount.AccountNumber != "12345" || res.NewAccount.VoucherPrefix != "BCAUSD" {
		t.Fatalf("unexpected replacement result: old=%+v new=%+v", res.OldAccount, res.NewAccount)
	}
}
