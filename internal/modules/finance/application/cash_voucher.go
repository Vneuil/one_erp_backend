package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

const CashVoucherSourcePrefix = "cash-voucher:"

type CashVoucherLineInput struct {
	AccountCode string     `json:"accountCode"`
	Description string     `json:"description"`
	Amount      float64    `json:"amount"`
	PartyType   string     `json:"partyType,omitempty"`
	PartyID     *uuid.UUID `json:"partyId,omitempty"`
	PartyName   string     `json:"partyName,omitempty"`
}

type CashVoucherInput struct {
	Type              string                 `json:"type"` // receipt | payment
	Date              string                 `json:"date"`
	CashBankAccountID *uuid.UUID             `json:"cashBankAccountId,omitempty"`
	CashAccountCode   string                 `json:"cashAccountCode"`
	Counterparty      string                 `json:"counterparty"`
	PartyType         string                 `json:"partyType,omitempty"`
	PartyID           *uuid.UUID             `json:"partyId,omitempty"`
	PartyName         string                 `json:"partyName,omitempty"`
	Description       string                 `json:"description"`
	ExchangeRate      float64                `json:"exchangeRate,omitempty"`
	PaymentMethod     string                 `json:"paymentMethod,omitempty"`
	ReferenceNo       string                 `json:"referenceNo,omitempty"`
	SaveAsDraft       bool                   `json:"saveAsDraft,omitempty"`
	Lines             []CashVoucherLineInput `json:"lines"`
}

// CashVoucherLedgerEntry: a receipt is Dr cash-or-bank / Cr each counter
// account; a payment is Dr each counter account / Cr cash-or-bank.
func CashVoucherLedgerEntry(v *domain.CashVoucher) LedgerEntry {
	de := CashVoucherDetailedLedgerEntry(v, "")
	return LedgerEntry{SourceDoc: de.SourceDoc, Memo: de.Memo, Lines: de.Lines}
}

func CashVoucherDetailedLedgerEntry(v *domain.CashVoucher, journalType string) DetailedLedgerEntry {
	who := v.PartyName
	if who == "" {
		who = v.Counterparty
	}
	if who == "" {
		who = v.Description
	}
	memo := "Cash/bank receipt " + v.Number
	if v.Type == "payment" {
		memo = "Cash/bank payment " + v.Number
	}
	if who != "" {
		memo += " - " + who
	}
	curr := v.Currency
	if curr == "" {
		curr = "IDR"
	}
	rate := v.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	totalFC := v.TotalFC
	if totalFC == 0 {
		totalFC = v.Total
	}
	lines := make([]LedgerLine, 0, len(v.Lines)+1)
	if v.Type == "receipt" {
		lines = append(lines, LedgerLine{
			AccountCode:  v.CashAccountCode,
			Debit:        v.Total,
			Currency:     curr,
			ExchangeRate: rate,
			DebitFC:      totalFC,
			Description:  v.Number,
		})
		for _, l := range v.Lines {
			lFC := l.AmountFC
			if lFC == 0 {
				lFC = l.Amount
			}
			pt, pid, pn := l.PartyType, l.PartyID, l.PartyName
			if pt == "" && v.PartyType != "" {
				pt, pid, pn = v.PartyType, v.PartyID, v.PartyName
			}
			lines = append(lines, LedgerLine{
				AccountCode:  l.AccountCode,
				Credit:       l.Amount,
				Currency:     curr,
				ExchangeRate: rate,
				CreditFC:     lFC,
				PartyType:    pt,
				PartyID:      pid,
				PartyName:    pn,
				Description:  l.Description,
			})
		}
	} else {
		for _, l := range v.Lines {
			lFC := l.AmountFC
			if lFC == 0 {
				lFC = l.Amount
			}
			pt, pid, pn := l.PartyType, l.PartyID, l.PartyName
			if pt == "" && v.PartyType != "" {
				pt, pid, pn = v.PartyType, v.PartyID, v.PartyName
			}
			lines = append(lines, LedgerLine{
				AccountCode:  l.AccountCode,
				Debit:        l.Amount,
				Currency:     curr,
				ExchangeRate: rate,
				DebitFC:      lFC,
				PartyType:    pt,
				PartyID:      pid,
				PartyName:    pn,
				Description:  l.Description,
			})
		}
		lines = append(lines, LedgerLine{
			AccountCode:  v.CashAccountCode,
			Credit:       v.Total,
			Currency:     curr,
			ExchangeRate: rate,
			CreditFC:     totalFC,
			Description:  v.Number,
		})
	}
	srcID := v.ID
	srcType := v.SourceType
	if srcType == "" {
		srcType = "manual"
	}
	return DetailedLedgerEntry{
		Date:        v.Date,
		EntryNumber: v.Number,
		JournalType: journalType,
		SourceDoc:   CashVoucherSourcePrefix + v.ID.String(),
		SourceType:  srcType,
		SourceID:    &srcID,
		Memo:        memo,
		Lines:       lines,
	}
}

func (uc *financeUseCase) prepareCashVoucher(ctx context.Context, in CashVoucherInput) (*domain.CashVoucher, string, error) {
	if in.Type != "receipt" && in.Type != "payment" {
		return nil, "", apperrors.NewBadRequest("type must be receipt or payment")
	}
	if len(in.Lines) == 0 {
		return nil, "", apperrors.NewBadRequest("At least one line is required")
	}
	date, err := resolveDate(in.Date)
	if err != nil {
		return nil, "", err
	}
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, "", apperrors.NewInternal(err, "Failed to load accounts")
	}
	byCode := make(map[string]domain.Account, len(accounts))
	for _, a := range accounts {
		byCode[a.Code] = a
	}

	cashCode := strings.TrimSpace(in.CashAccountCode)
	currency := "IDR"
	rate := in.ExchangeRate
	kind := ""
	shortCode := "BKM"
	if in.Type == "payment" {
		shortCode = "BKK"
	}
	docPrefix := shortCode

	if in.CashBankAccountID != nil && *in.CashBankAccountID != uuid.Nil {
		if uc.acctResolver == nil {
			return nil, "", apperrors.NewInternal(nil, "CashBankAccountResolver tidak tersedia")
		}
		acct, err := uc.acctResolver.ResolveAccount(ctx, *in.CashBankAccountID)
		if err != nil {
			return nil, "", apperrors.NewInternal(err, "Gagal memuat rekening Kas/Bank")
		}
		if acct == nil {
			return nil, "", apperrors.NewNotFound("Rekening Kas/Bank tidak ditemukan")
		}
		if !acct.IsActive {
			return nil, "", apperrors.NewBadRequest("Rekening Kas/Bank sedang nonaktif")
		}
		if acct.GLAccountCode == "" {
			return nil, "", apperrors.NewBadRequest("Rekening belum terhubung ke akun GL")
		}
		cashCode = acct.GLAccountCode
		if acct.Currency != "" {
			currency = acct.Currency
		}
		kind, shortCode = voucherKindAndCode(acct.Type, in.Type)
		if strings.TrimSpace(acct.VoucherPrefix) != "" {
			docPrefix = strings.TrimSpace(acct.VoucherPrefix) + "-" + shortCode
		} else {
			docPrefix = shortCode
		}
	} else {
		if cashCode == "" {
			cashCode = AccountCash
		}
		if a, ok := byCode[cashCode]; ok {
			if !isCashAccount(a) || !a.IsActive {
				return nil, "", apperrors.NewBadRequest("The cash/bank account must be an active cash or bank account")
			}
			if a.Currency != "" {
				currency = a.Currency
			}
		} else if cashCode != AccountCash {
			return nil, "", apperrors.NewBadRequest("Cash/bank account " + cashCode + " does not exist")
		}
		if in.Type == "receipt" {
			kind = "cash_in"
		} else {
			kind = "cash_out"
		}
	}

	if currency == "IDR" {
		rate = 1
	} else if rate <= 0 {
		if uc.rateProvider != nil {
			rate, _ = uc.rateProvider.GetLatestRate(ctx, currency, date)
		}
		if rate <= 0 {
			return nil, "", apperrors.NewBadRequest("Kurs " + currency + " wajib diisi")
		}
	}

	var totalFC, totalIDR float64
	lines := make([]domain.CashVoucherLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		code := strings.TrimSpace(l.AccountCode)
		acc, ok := byCode[code]
		if !ok || !acc.IsActive {
			return nil, "", apperrors.NewBadRequest(fmt.Sprintf("Line %d: account %q does not exist or is inactive", i+1, code))
		}
		if acc.IsHeader {
			return nil, "", apperrors.NewBadRequest(fmt.Sprintf("Line %d: header account %q cannot be posted", i+1, code))
		}
		if code == cashCode {
			return nil, "", apperrors.NewBadRequest(fmt.Sprintf("Line %d: the counter account cannot be the cash/bank account itself", i+1))
		}
		if l.Amount <= 0 {
			return nil, "", apperrors.NewBadRequest(fmt.Sprintf("Line %d: amount must be positive", i+1))
		}
		amtFC := round2(l.Amount)
		amtIDR := amtFC
		if currency != "IDR" {
			amtIDR = round2(amtFC * rate)
		}
		totalFC += amtFC
		totalIDR += amtIDR
		line := domain.CashVoucherLine{
			AccountCode: code,
			Description: strings.TrimSpace(l.Description),
			AmountFC:    amtFC,
			Amount:      amtIDR,
			PartyType:   l.PartyType,
			PartyID:     l.PartyID,
			PartyName:   strings.TrimSpace(l.PartyName),
		}
		line.ID = uuid.New()
		lines = append(lines, line)
	}

	partyName := strings.TrimSpace(in.PartyName)
	counterparty := strings.TrimSpace(in.Counterparty)
	if partyName == "" {
		partyName = counterparty
	}
	if counterparty == "" {
		counterparty = partyName
	}

	v := &domain.CashVoucher{
		Type:              in.Type,
		Kind:              kind,
		Date:              date,
		CashBankAccountID: in.CashBankAccountID,
		CashAccountCode:   cashCode,
		Counterparty:      counterparty,
		PartyType:         in.PartyType,
		PartyID:           in.PartyID,
		PartyName:         partyName,
		Description:       strings.TrimSpace(in.Description),
		Currency:          currency,
		ExchangeRate:      rate,
		TotalFC:           round2(totalFC),
		Total:             round2(totalIDR),
		SourceType:        "manual",
		PaymentMethod:     strings.TrimSpace(in.PaymentMethod),
		ReferenceNo:       strings.TrimSpace(in.ReferenceNo),
		CreatedByEmail:    actor.EmailFrom(ctx),
		Lines:             lines,
	}
	return v, docPrefix, nil
}

func (uc *financeUseCase) voucherPrefixFor(ctx context.Context, v *domain.CashVoucher) string {
	shortCode := "BKM"
	if v.Type == "payment" {
		shortCode = "BKK"
	}
	if v.CashBankAccountID != nil && *v.CashBankAccountID != uuid.Nil && uc.acctResolver != nil {
		if acct, err := uc.acctResolver.ResolveAccount(ctx, *v.CashBankAccountID); err == nil && acct != nil {
			_, sc := voucherKindAndCode(acct.Type, v.Type)
			shortCode = sc
			if strings.TrimSpace(acct.VoucherPrefix) != "" {
				return strings.TrimSpace(acct.VoucherPrefix) + "-" + sc
			}
		}
	}
	return shortCode
}

func shortJournalCodeForKind(kind, typ string) string {
	switch kind {
	case "cash_in":
		return "KM"
	case "cash_out":
		return "KK"
	case "bank_in":
		return "BM"
	case "bank_out":
		return "BK"
	default:
		if typ == "payment" {
			return "BKK"
		}
		return "BKM"
	}
}

func (uc *financeUseCase) postVoucherToLedger(ctx context.Context, v *domain.CashVoucher, docPrefix string) error {
	if err := EnsurePeriodOpen(ctx, uc.repo, v.Date); err != nil {
		return err
	}
	if docPrefix == "" {
		docPrefix = uc.voucherPrefixFor(ctx, v)
	}
	if v.Number == "" || strings.HasPrefix(v.Number, "DRAFT-") {
		docNo, err := docseq.Next(ctx, uc.repo, docPrefix, v.Date)
		if err != nil {
			return apperrors.NewInternal(err, "Failed to number the voucher")
		}
		v.Number = docNo
	}
	jType := shortJournalCodeForKind(v.Kind, v.Type)
	de := CashVoucherDetailedLedgerEntry(v, jType)
	je, err := newLedgerPosterInternal(uc.repo).PostDetailedEntry(ctx, de)
	if err != nil {
		return apperrors.NewInternal(err, "Voucher saved but could not be posted to the ledger")
	}
	now := time.Now()
	v.Status = "posted"
	v.Posted = true
	v.PostedAt = &now
	v.PostedBy = actor.EmailFrom(ctx)
	if je != nil {
		v.JournalEntryID = &je.ID
	}
	return nil
}

// CreateCashVoucher validates, numbers and saves a voucher, then posts it (unless SaveAsDraft is true).
func (uc *financeUseCase) CreateCashVoucher(ctx context.Context, in CashVoucherInput) (*domain.CashVoucher, error) {
	v, docPrefix, err := uc.prepareCashVoucher(ctx, in)
	if err != nil {
		return nil, err
	}
	v.ID = uuid.New()
	for i := range v.Lines {
		v.Lines[i].VoucherID = v.ID
	}

	if in.SaveAsDraft {
		v.Status = "draft"
		v.Posted = false
		v.Number = "DRAFT-" + strings.ToUpper(v.ID.String()[:8])
		if err := uc.repo.CreateCashVoucher(ctx, v); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to save draft cash voucher")
		}
		return v, nil
	}

	if err := EnsurePeriodOpen(ctx, uc.repo, v.Date); err != nil {
		return nil, err
	}
	docNo, err := docseq.Next(ctx, uc.repo, docPrefix, v.Date)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to number the voucher")
	}
	v.Number = docNo
	v.Status = "draft"
	if err := uc.repo.CreateCashVoucher(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save cash voucher")
	}
	if err := uc.postVoucherToLedger(ctx, v, docPrefix); err != nil {
		return v, err
	}
	if err := uc.repo.UpdateCashVoucher(ctx, v); err != nil {
		return v, apperrors.NewInternal(err, "Posted to the ledger but the voucher could not be marked as posted")
	}
	return v, nil
}

func (uc *financeUseCase) UpdateCashVoucher(ctx context.Context, id uuid.UUID, in CashVoucherInput) (*domain.CashVoucher, error) {
	existing, err := uc.GetCashVoucher(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing.Posted || existing.Status == "posted" || existing.Voided {
		return nil, apperrors.NewConflict("Hanya voucher berstatus Draft yang dapat diubah")
	}
	prepared, docPrefix, err := uc.prepareCashVoucher(ctx, in)
	if err != nil {
		return nil, err
	}
	prepared.ID = existing.ID
	prepared.CreatedAt = existing.CreatedAt
	prepared.Number = existing.Number
	prepared.Status = "draft"
	prepared.Posted = false
	for i := range prepared.Lines {
		prepared.Lines[i].VoucherID = existing.ID
	}

	if !in.SaveAsDraft {
		if err := uc.postVoucherToLedger(ctx, prepared, docPrefix); err != nil {
			return nil, err
		}
	}
	if ext, ok := uc.repo.(domain.ExtendedCashVoucherRepository); ok {
		if err := ext.SaveCashVoucherFull(ctx, prepared); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memperbarui voucher kas/bank")
		}
	} else if err := uc.repo.UpdateCashVoucher(ctx, prepared); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui voucher kas/bank")
	}
	return prepared, nil
}

func (uc *financeUseCase) PostCashVoucher(ctx context.Context, id uuid.UUID) (*domain.CashVoucher, error) {
	v, err := uc.GetCashVoucher(ctx, id)
	if err != nil {
		return nil, err
	}
	if v.Voided || v.Status == "void" {
		return nil, apperrors.NewConflict("Voucher sudah dibatalkan")
	}
	if v.Posted || v.Status == "posted" {
		return nil, apperrors.NewConflict("Voucher sudah diposting")
	}
	if err := uc.postVoucherToLedger(ctx, v, ""); err != nil {
		return nil, err
	}
	if err := uc.repo.UpdateCashVoucher(ctx, v); err != nil {
		return v, apperrors.NewInternal(err, "Gagal memperbarui status voucher")
	}
	return v, nil
}

func (uc *financeUseCase) DeleteDraftCashVoucher(ctx context.Context, id uuid.UUID) error {
	v, err := uc.GetCashVoucher(ctx, id)
	if err != nil {
		return err
	}
	if v.Posted || v.Status == "posted" {
		return apperrors.NewConflict("Voucher yang sudah diposting tidak bisa dihapus; gunakan fitur Batalkan (Void)")
	}
	if ext, ok := uc.repo.(domain.ExtendedCashVoucherRepository); ok {
		if err := ext.DeleteCashVoucher(ctx, id); err != nil {
			return apperrors.NewInternal(err, "Gagal menghapus draft voucher")
		}
		return nil
	}
	return apperrors.NewInternal(nil, "DeleteCashVoucher tidak tersedia")
}

func (uc *financeUseCase) GetCashVoucher(ctx context.Context, id uuid.UUID) (*domain.CashVoucher, error) {
	v, err := uc.repo.GetCashVoucherByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get cash voucher")
	}
	if v == nil {
		return nil, apperrors.NewNotFound("Cash voucher not found")
	}
	return v, nil
}

func (uc *financeUseCase) ListCashVouchers(ctx context.Context, typ, from, to string) ([]domain.CashVoucher, error) {
	return uc.ListCashVouchersFiltered(ctx, domain.CashVoucherFilter{Type: typ, From: from, To: to})
}

func (uc *financeUseCase) ListCashVouchersFiltered(ctx context.Context, f domain.CashVoucherFilter) ([]domain.CashVoucher, error) {
	if err := checkDateRange(f.From, f.To); err != nil {
		return nil, err
	}
	if ext, ok := uc.repo.(domain.ExtendedCashVoucherRepository); ok {
		out, err := ext.ListCashVouchersFiltered(ctx, f)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to list cash vouchers")
		}
		return out, nil
	}
	out, err := uc.repo.ListCashVouchers(ctx, f.Type, f.From, f.To)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list cash vouchers")
	}
	return out, nil
}

const CashVoucherVoidSourcePrefix = "cash-voucher-void:"

// CashVoucherVoidEntry is the voucher's journal with debit and credit swapped.
func CashVoucherVoidEntry(v *domain.CashVoucher) LedgerEntry {
	e := CashVoucherLedgerEntry(v)
	lines := make([]LedgerLine, len(e.Lines))
	for i, l := range e.Lines {
		lines[i] = LedgerLine{
			AccountCode:  l.AccountCode,
			Debit:        l.Credit,
			Credit:       l.Debit,
			Currency:     l.Currency,
			ExchangeRate: l.ExchangeRate,
			DebitFC:      l.CreditFC,
			CreditFC:     l.DebitFC,
			PartyType:    l.PartyType,
			PartyID:      l.PartyID,
			PartyName:    l.PartyName,
			Description:  "Batal " + l.Description,
		}
	}
	return LedgerEntry{SourceDoc: CashVoucherVoidSourcePrefix + v.ID.String(), Memo: "Pembatalan " + e.Memo, Lines: lines}
}

// VoidCashVoucher cancels a manual posted voucher: its journal entry is reversed by an
// entry dated today (closed periods stay untouched) and the voucher stays on record marked void.
func (uc *financeUseCase) VoidCashVoucher(ctx context.Context, id uuid.UUID, reason string) (*domain.CashVoucher, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperrors.NewBadRequest("A reason is required to void a voucher")
	}
	v, err := uc.GetCashVoucher(ctx, id)
	if err != nil {
		return nil, err
	}
	if v.SourceType != "" && v.SourceType != "manual" {
		return nil, apperrors.NewConflict(fmt.Sprintf("Voucher ini dibuat otomatis dari %s (%s). Batalkan pembayaran melalui dokumen sumber tersebut.", v.SourceType, v.SourceNo))
	}
	if !v.Posted && v.Status == "draft" {
		return nil, apperrors.NewBadRequest("Voucher masih berstatus Draft; ubah atau hapus langsung tanpa void")
	}
	if v.Voided {
		return nil, apperrors.NewConflict("This voucher is already voided")
	}
	today := time.Now().Format("2006-01-02")
	if err := EnsurePeriodOpen(ctx, uc.repo, today); err != nil {
		return nil, err
	}
	if v.Posted {
		poster := newLedgerPosterInternal(uc.repo)
		sourceKey := strings.TrimSpace(v.SourceDoc)
		if sourceKey == "" {
			sourceKey = CashVoucherSourcePrefix + v.ID.String()
		}
		revKey := CashVoucherVoidSourcePrefix + v.ID.String()
		e := CashVoucherVoidEntry(v)
		memo := fmt.Sprintf("%s (%s)", e.Memo, reason)

		reversed, revErr := poster.ReverseEntry(ctx, sourceKey, revKey, today, memo)
		if revErr == nil && !reversed && v.JournalEntryID != nil && *v.JournalEntryID != uuid.Nil {
			if origJE, jErr := uc.repo.GetJournalEntryByID(ctx, *v.JournalEntryID); jErr == nil && origJE != nil && strings.TrimSpace(origJE.SourceDoc) != "" {
				reversed, revErr = poster.ReverseEntry(ctx, origJE.SourceDoc, revKey, today, memo)
			}
		}
		if revErr == nil && !reversed {
			if len(v.Lines) == 0 {
				return nil, apperrors.NewConflict("Jurnal asal voucher tidak ditemukan untuk dibatalkan")
			}
			_, revErr = poster.PostDetailedEntry(ctx, DetailedLedgerEntry{
				Date:        today,
				EntryPrefix: "AUTO",
				JournalType: shortJournalCodeForKind(v.Kind, v.Type),
				SourceDoc:   revKey,
				SourceType:  "manual_void",
				SourceID:    &v.ID,
				Memo:        memo,
				Lines:       e.Lines,
			})
		}
		if revErr != nil {
			var appErr *apperrors.AppError
			if errors.As(revErr, &appErr) {
				return nil, appErr
			}
			return nil, apperrors.NewInternal(revErr, "Failed to reverse the voucher in the ledger; nothing was changed")
		}
	}
	now := time.Now()
	v.Status = "void"
	v.Voided, v.VoidedAt, v.VoidedBy, v.VoidReason = true, &now, actor.EmailFrom(ctx), reason
	if err := uc.repo.VoidCashVoucher(ctx, v); err != nil {
		return v, apperrors.NewInternal(err, "The journal was reversed but the voucher could not be marked void; void it again to finish")
	}
	return v, nil
}
