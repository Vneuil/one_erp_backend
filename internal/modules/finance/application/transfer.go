package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type CashBankTransferInput struct {
	Date          string    `json:"date"`
	FromAccountID uuid.UUID `json:"fromAccountId"`
	ToAccountID   uuid.UUID `json:"toAccountId"`
	FromAmountFC  float64   `json:"fromAmountFc"`
	FromRate      float64   `json:"fromRate,omitempty"`
	ToAmountFC    float64   `json:"toAmountFc,omitempty"`
	ToRate        float64   `json:"toRate,omitempty"`
	BankFeeIDR    float64   `json:"bankFeeIdr,omitempty"`
	Description   string    `json:"description"`
	ReferenceNo   string    `json:"referenceNo,omitempty"`
	SaveAsDraft   bool      `json:"saveAsDraft,omitempty"`
}

const (
	TransferSourcePrefix     = "transfer:"
	TransferVoidSourcePrefix = "transfer-void:"
)

func (uc *financeUseCase) CreateTransfer(ctx context.Context, in CashBankTransferInput) (*domain.CashBankTransfer, error) {
	if in.FromAccountID == uuid.Nil || in.ToAccountID == uuid.Nil {
		return nil, apperrors.NewBadRequest("Rekening asal dan rekening tujuan wajib dipilih")
	}
	if in.FromAccountID == in.ToAccountID {
		return nil, apperrors.NewBadRequest("Rekening asal dan tujuan tidak boleh sama")
	}
	if in.FromAmountFC <= 0 {
		return nil, apperrors.NewBadRequest("Nominal transfer harus lebih dari 0")
	}
	if in.BankFeeIDR < 0 {
		return nil, apperrors.NewBadRequest("Biaya admin bank tidak boleh negatif")
	}
	date, err := resolveDate(in.Date)
	if err != nil {
		return nil, err
	}
	if uc.acctResolver == nil {
		return nil, apperrors.NewInternal(nil, "CashBankAccountResolver tidak tersedia")
	}
	tr, ok := uc.repo.(domain.TransferRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "TransferRepository tidak tersedia")
	}

	fromAcct, err := uc.acctResolver.ResolveAccount(ctx, in.FromAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening asal")
	}
	if fromAcct == nil || !fromAcct.IsActive || fromAcct.GLAccountCode == "" {
		return nil, apperrors.NewBadRequest("Rekening asal tidak valid atau nonaktif")
	}
	toAcct, err := uc.acctResolver.ResolveAccount(ctx, in.ToAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening tujuan")
	}
	if toAcct == nil || !toAcct.IsActive || toAcct.GLAccountCode == "" {
		return nil, apperrors.NewBadRequest("Rekening tujuan tidak valid atau nonaktif")
	}

	fromCurr := fromAcct.Currency
	if fromCurr == "" {
		fromCurr = "IDR"
	}
	toCurr := toAcct.Currency
	if toCurr == "" {
		toCurr = "IDR"
	}

	fromRate := in.FromRate
	if fromCurr == "IDR" {
		fromRate = 1
	} else if fromRate <= 0 && uc.rateProvider != nil {
		fromRate, _ = uc.rateProvider.GetLatestRate(ctx, fromCurr, date)
	}
	if fromCurr != "IDR" && fromRate <= 0 {
		return nil, apperrors.NewBadRequest("Kurs rekening asal (" + fromCurr + ") wajib diisi")
	}

	fromFC := round2(in.FromAmountFC)
	fromIDR := round2(fromFC * fromRate)

	toFC := round2(in.ToAmountFC)
	toRate := in.ToRate
	if fromCurr == toCurr {
		if toFC <= 0 {
			toFC = fromFC
		}
		if toRate <= 0 {
			toRate = fromRate
		}
	} else {
		if toCurr == "IDR" {
			toRate = 1
			if toFC <= 0 {
				toFC = fromIDR
			}
		} else {
			if toRate <= 0 && uc.rateProvider != nil {
				toRate, _ = uc.rateProvider.GetLatestRate(ctx, toCurr, date)
			}
			if toRate <= 0 {
				return nil, apperrors.NewBadRequest("Kurs rekening tujuan (" + toCurr + ") wajib diisi")
			}
			if toFC <= 0 {
				toFC = round2(fromIDR / toRate)
			}
		}
	}
	toIDR := round2(toFC * toRate)

	t := &domain.CashBankTransfer{
		Date:            date,
		FromAccountID:   fromAcct.ID,
		FromAccountCode: fromAcct.GLAccountCode,
		FromAccountName: fromAcct.Name,
		FromCurrency:    fromCurr,
		FromAmountFC:    fromFC,
		FromRate:        fromRate,
		FromAmountIDR:   fromIDR,
		ToAccountID:     toAcct.ID,
		ToAccountCode:   toAcct.GLAccountCode,
		ToAccountName:   toAcct.Name,
		ToCurrency:      toCurr,
		ToAmountFC:      toFC,
		ToRate:          toRate,
		ToAmountIDR:     toIDR,
		BankFeeIDR:      round2(in.BankFeeIDR),
		Description:     strings.TrimSpace(in.Description),
		ReferenceNo:     strings.TrimSpace(in.ReferenceNo),
		Status:          "draft",
		CreatedByEmail:  actor.EmailFrom(ctx),
	}
	t.ID = uuid.New()
	t.Number = "DRAFT-" + strings.ToUpper(t.ID.String()[:8])

	if in.SaveAsDraft {
		if err := tr.CreateTransfer(ctx, t); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menyimpan draft transfer")
		}
		return t, nil
	}

	if err := uc.postTransferEntry(ctx, t); err != nil {
		return nil, err
	}
	if err := tr.CreateTransfer(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan transfer")
	}
	return t, nil
}

func (uc *financeUseCase) postTransferEntry(ctx context.Context, t *domain.CashBankTransfer) error {
	if err := EnsurePeriodOpen(ctx, uc.repo, t.Date); err != nil {
		return err
	}
	if t.Number == "" || strings.HasPrefix(t.Number, "DRAFT-") {
		docNo, err := docseq.Next(ctx, uc.repo, "TRF", t.Date)
		if err != nil {
			return apperrors.NewInternal(err, "Gagal membuat nomor bukti transfer")
		}
		t.Number = docNo
	}

	memo := fmt.Sprintf("Transfer %s: %s -> %s", t.Number, t.FromAccountName, t.ToAccountName)
	if t.Description != "" {
		memo += " (" + t.Description + ")"
	}
	lines := []LedgerLine{
		{
			AccountCode:  t.ToAccountCode,
			Debit:        t.ToAmountIDR,
			Currency:     t.ToCurrency,
			ExchangeRate: t.ToRate,
			DebitFC:      t.ToAmountFC,
			Description:  memo,
		},
		{
			AccountCode:  t.FromAccountCode,
			Credit:       t.FromAmountIDR,
			Currency:     t.FromCurrency,
			ExchangeRate: t.FromRate,
			CreditFC:     t.FromAmountFC,
			Description:  memo,
		},
	}
	diff := round2(t.ToAmountIDR - t.FromAmountIDR)
	if diff > 0.005 {
		lines = append(lines, LedgerLine{AccountCode: AccountFXGain, Credit: diff, Currency: "IDR", ExchangeRate: 1, CreditFC: diff, Description: "Selisih kurs transfer " + t.Number})
	} else if diff < -0.005 {
		lines = append(lines, LedgerLine{AccountCode: AccountFXLoss, Debit: -diff, Currency: "IDR", ExchangeRate: 1, DebitFC: -diff, Description: "Selisih kurs transfer " + t.Number})
	}
	if t.BankFeeIDR > 0 {
		feeFC := t.BankFeeIDR
		if t.FromCurrency != "IDR" && t.FromRate > 0 {
			feeFC = round2(t.BankFeeIDR / t.FromRate)
		}
		lines = append(lines,
			LedgerLine{AccountCode: AccountBankFee, Debit: t.BankFeeIDR, Currency: "IDR", ExchangeRate: 1, DebitFC: t.BankFeeIDR, Description: "Biaya admin transfer " + t.Number},
			LedgerLine{AccountCode: t.FromAccountCode, Credit: t.BankFeeIDR, Currency: t.FromCurrency, ExchangeRate: t.FromRate, CreditFC: feeFC, Description: "Biaya admin transfer " + t.Number},
		)
	}

	srcID := t.ID
	je, err := newLedgerPosterInternal(uc.repo).PostDetailedEntry(ctx, DetailedLedgerEntry{
		Date:        t.Date,
		EntryNumber: t.Number,
		JournalType: "TRF",
		SourceDoc:   TransferSourcePrefix + t.ID.String(),
		SourceType:  "transfer",
		SourceID:    &srcID,
		Memo:        memo,
		Lines:       lines,
	})
	if err != nil {
		return err
	}
	now := time.Now()
	t.Status = "posted"
	t.PostedAt = &now
	t.PostedBy = actor.EmailFrom(ctx)
	if je != nil {
		t.JournalEntryID = &je.ID
	}
	return nil
}

func (uc *financeUseCase) PostTransfer(ctx context.Context, id uuid.UUID) (*domain.CashBankTransfer, error) {
	tr, ok := uc.repo.(domain.TransferRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "TransferRepository tidak tersedia")
	}
	t, err := tr.GetTransferByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat transfer")
	}
	if t == nil {
		return nil, apperrors.NewNotFound("Transfer tidak ditemukan")
	}
	if t.Status != "draft" {
		return nil, apperrors.NewConflict("Transfer sudah diposting atau dibatalkan")
	}
	if err := uc.postTransferEntry(ctx, t); err != nil {
		return nil, err
	}
	if err := tr.UpdateTransfer(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui status transfer")
	}
	return t, nil
}

func (uc *financeUseCase) VoidTransfer(ctx context.Context, id uuid.UUID, reason string) (*domain.CashBankTransfer, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperrors.NewBadRequest("Alasan pembatalan wajib diisi")
	}
	tr, ok := uc.repo.(domain.TransferRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "TransferRepository tidak tersedia")
	}
	t, err := tr.GetTransferByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat transfer")
	}
	if t == nil {
		return nil, apperrors.NewNotFound("Transfer tidak ditemukan")
	}
	if t.Status != "posted" {
		return nil, apperrors.NewConflict("Hanya transfer yang sudah diposting yang dapat dibatalkan")
	}
	today := time.Now().Format("2006-01-02")
	if _, err := newLedgerPosterInternal(uc.repo).ReverseEntry(ctx, TransferSourcePrefix+t.ID.String(), TransferVoidSourcePrefix+t.ID.String(), today, "Batal transfer "+t.Number+": "+reason); err != nil {
		return nil, err
	}
	now := time.Now()
	t.Status = "void"
	t.VoidedAt = &now
	t.VoidedBy = actor.EmailFrom(ctx)
	t.VoidReason = reason
	if err := tr.UpdateTransfer(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membatalkan transfer")
	}
	return t, nil
}

func (uc *financeUseCase) GetTransfer(ctx context.Context, id uuid.UUID) (*domain.CashBankTransfer, error) {
	tr, ok := uc.repo.(domain.TransferRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "TransferRepository tidak tersedia")
	}
	t, err := tr.GetTransferByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat transfer")
	}
	if t == nil {
		return nil, apperrors.NewNotFound("Transfer tidak ditemukan")
	}
	return t, nil
}

func (uc *financeUseCase) ListTransfers(ctx context.Context, status, from, to string) ([]domain.CashBankTransfer, error) {
	if err := checkDateRange(from, to); err != nil {
		return nil, err
	}
	tr, ok := uc.repo.(domain.TransferRepository)
	if !ok {
		return []domain.CashBankTransfer{}, nil
	}
	items, err := tr.ListTransfers(ctx, status, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar transfer")
	}
	return items, nil
}
