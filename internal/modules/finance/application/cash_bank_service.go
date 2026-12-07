package application

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// ResolvedCashBankAccount is a lightweight view of banking.BankAccount resolved
// in the HTTP/wiring layer so finance has no direct import dependency on banking.
type ResolvedCashBankAccount struct {
	ID            uuid.UUID
	Type          string // cash | bank | credit_card
	BankName      string
	Name          string
	Currency      string
	VoucherPrefix string
	GLAccountID   *uuid.UUID
	GLAccountCode string
	IsActive      bool
}

type CashBankAccountResolver interface {
	ResolveAccount(ctx context.Context, id uuid.UUID) (*ResolvedCashBankAccount, error)
}

type ExchangeRateProvider interface {
	GetLatestRate(ctx context.Context, currencyCode, asOfDate string) (float64, error)
}

type SourceCashBankInput struct {
	Type              string // receipt | payment
	Date              string // YYYY-MM-DD
	CashBankAccountID uuid.UUID
	SourceDoc         string // idempotency key (e.g. sales-invoice-payment:<id>:<cum>)
	SourceType        string // sales_invoice | purchase_invoice | sales_dp | purchase_dp | payable | receivable
	SourceID          uuid.UUID
	SourceNo          string
	PartyType         string
	PartyID           *uuid.UUID
	PartyName         string
	CounterAccount    string // e.g. 1100 (AR), 2000 (AP), 2150 (Sales DP), 1300 (Supplier DP)
	Description       string
	PaymentMethod     string
	ReferenceNo       string
	AmountFC          float64 // amount in voucher/bank currency
	AmountIDR         float64 // cash/bank IDR amount (= round2(AmountFC * ExchangeRate))
	ExchangeRate      float64
	CounterAmountIDR  float64 // AR/AP IDR amount at invoice rate; if differs from AmountIDR, posts FX gain/loss
	CounterAmountFC   float64 // optional FC amount on AR/AP line (defaults to AmountFC)
	CounterCurrency   string  // optional currency of AR/AP line
	CounterRate       float64 // optional rate of AR/AP line
}

type CashBankService interface {
	RecordFromSource(ctx context.Context, in SourceCashBankInput) (*domain.CashVoucher, error)
	CancelFromSource(ctx context.Context, sourceType string, sourceID, voucherID uuid.UUID, reason string) (*domain.CashVoucher, error)
	ListBySource(ctx context.Context, sourceType string, sourceID uuid.UUID) ([]domain.CashVoucher, error)
}

type cashBankService struct {
	repo         domain.FinanceRepository
	acctResolver CashBankAccountResolver
	rateProvider ExchangeRateProvider
}

func NewCashBankService(repo domain.FinanceRepository, resolver CashBankAccountResolver, rates ExchangeRateProvider) CashBankService {
	return &cashBankService{
		repo:         repo,
		acctResolver: resolver,
		rateProvider: rates,
	}
}

func voucherKindAndCode(acctType, direction string) (kind string, shortCode string) {
	isCash := acctType == "cash"
	if direction == "receipt" {
		if isCash {
			return "cash_in", "KM"
		}
		return "bank_in", "BM"
	}
	if isCash {
		return "cash_out", "KK"
	}
	return "bank_out", "BK"
}

func (s *cashBankService) RecordFromSource(ctx context.Context, in SourceCashBankInput) (*domain.CashVoucher, error) {
	if in.Type != "receipt" && in.Type != "payment" {
		return nil, apperrors.NewBadRequest("Tipe kas/bank harus receipt atau payment")
	}
	if in.CashBankAccountID == uuid.Nil {
		return nil, apperrors.NewBadRequest("Rekening Kas/Bank wajib dipilih")
	}
	if s.acctResolver == nil {
		return nil, apperrors.NewInternal(nil, "CashBankAccountResolver tidak tersedia")
	}
	if in.SourceDoc != "" {
		if ext, ok := s.repo.(domain.ExtendedCashVoucherRepository); ok {
			if existing, err := ext.GetCashVoucherBySourceDoc(ctx, in.SourceDoc); err != nil {
				return nil, apperrors.NewInternal(err, "Gagal memeriksa voucher existing")
			} else if existing != nil {
				return existing, nil
			}
		}
	}

	date := strings.TrimSpace(in.Date)
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	if !validDate(date) {
		return nil, apperrors.NewBadRequest("Tanggal pembayaran harus YYYY-MM-DD")
	}
	if err := EnsurePeriodOpen(ctx, s.repo, date); err != nil {
		return nil, err
	}

	acct, err := s.acctResolver.ResolveAccount(ctx, in.CashBankAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening Kas/Bank")
	}
	if acct == nil {
		return nil, apperrors.NewNotFound("Rekening Kas/Bank tidak ditemukan")
	}
	if !acct.IsActive {
		return nil, apperrors.NewBadRequest("Rekening Kas/Bank yang dipilih sedang nonaktif")
	}
	if acct.GLAccountCode == "" {
		return nil, apperrors.NewBadRequest("Rekening belum terhubung ke akun GL")
	}

	acctCurr := strings.ToUpper(strings.TrimSpace(acct.Currency))
	if acctCurr == "" {
		acctCurr = "IDR"
	}
	counterCurr := strings.ToUpper(strings.TrimSpace(in.CounterCurrency))
	if counterCurr == "" {
		counterCurr = acctCurr
	}
	if acctCurr != "IDR" && counterCurr != acctCurr {
		return nil, apperrors.NewBadRequest(fmt.Sprintf("Rekening %s hanya dapat digunakan untuk transaksi %s (transaksi ini %s)", acctCurr, acctCurr, counterCurr))
	}

	counterFC := round2(in.CounterAmountFC)
	if counterFC <= 0 {
		counterFC = round2(in.AmountFC)
	}

	var rate, amtFC, amtIDR float64
	if acctCurr == "IDR" {
		rate = 1
		if counterCurr == "IDR" {
			amtIDR = round2(in.AmountIDR)
			if amtIDR <= 0 {
				amtIDR = counterFC
			}
			amtFC = amtIDR
			if counterFC <= 0 {
				counterFC = amtIDR
			}
		} else {
			// Cross-currency: foreign-currency invoice settled via IDR bank account.
			amtIDR = round2(in.AmountIDR)
			if amtIDR <= 0 {
				r := in.ExchangeRate
				if r <= 0 && s.rateProvider != nil {
					r, _ = s.rateProvider.GetLatestRate(ctx, counterCurr, date)
				}
				if r <= 0 {
					return nil, apperrors.NewBadRequest("Nominal IDR atau kurs " + counterCurr + " wajib diisi untuk pembayaran ke rekening IDR")
				}
				amtIDR = round2(counterFC * r)
			}
			amtFC = amtIDR
		}
	} else {
		// Foreign-currency bank account matching counterCurr (e.g. USD -> USD).
		rate = in.ExchangeRate
		if rate <= 0 && s.rateProvider != nil {
			rate, _ = s.rateProvider.GetLatestRate(ctx, acctCurr, date)
		}
		if rate <= 0 {
			return nil, apperrors.NewBadRequest("Kurs " + acctCurr + " wajib diisi")
		}
		amtFC = round2(in.AmountFC)
		if amtFC <= 0 {
			amtFC = counterFC
		}
		amtIDR = round2(in.AmountIDR)
		if amtIDR <= 0 && amtFC > 0 {
			amtIDR = round2(amtFC * rate)
		}
		if counterFC <= 0 {
			counterFC = amtFC
		}
	}
	if amtIDR <= 0 {
		return nil, apperrors.NewBadRequest("Nominal pembayaran harus positif")
	}

	counterIDR := round2(in.CounterAmountIDR)
	if counterIDR <= 0 {
		counterIDR = amtIDR
	}
	counterRate := in.CounterRate
	if counterRate <= 0 {
		if counterCurr == "IDR" {
			counterRate = 1
		} else if counterFC > 0 {
			counterRate = counterIDR / counterFC
		} else {
			counterRate = rate
		}
	}

	kind, shortCode := voucherKindAndCode(acct.Type, in.Type)
	prefix := strings.TrimSpace(acct.VoucherPrefix)
	if prefix == "" {
		prefix = shortCode
	} else {
		prefix = prefix + "-" + shortCode
	}
	docNo, err := docseq.Next(ctx, s.repo, prefix, date)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuat nomor bukti kas/bank")
	}

	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = in.SourceNo
	}
	curr := acct.Currency
	if curr == "" {
		curr = "IDR"
	}

	voucherID := uuid.New()
	now := time.Now()
	actorEmail := actor.EmailFrom(ctx)
	srcID := in.SourceID

	v := &domain.CashVoucher{
		Number:            docNo,
		Type:              in.Type,
		Kind:              kind,
		Date:              date,
		CashBankAccountID: &acct.ID,
		CashAccountCode:   acct.GLAccountCode,
		Counterparty:      strings.TrimSpace(in.PartyName),
		PartyType:         in.PartyType,
		PartyID:           in.PartyID,
		PartyName:         strings.TrimSpace(in.PartyName),
		Description:       desc,
		Currency:          curr,
		ExchangeRate:      rate,
		TotalFC:           amtFC,
		Total:             amtIDR,
		Status:            "posted",
		Posted:            true,
		PostedAt:          &now,
		PostedBy:          actorEmail,
		SourceDoc:         in.SourceDoc,
		SourceType:        in.SourceType,
		SourceID:          &srcID,
		SourceNo:          in.SourceNo,
		PaymentMethod:     strings.TrimSpace(in.PaymentMethod),
		ReferenceNo:       strings.TrimSpace(in.ReferenceNo),
		CreatedByEmail:    actorEmail,
		Lines: []domain.CashVoucherLine{
			{
				VoucherID:   voucherID,
				AccountCode: in.CounterAccount,
				Description: desc,
				AmountFC:    counterFC,
				Amount:      counterIDR,
				PartyType:   in.PartyType,
				PartyID:     in.PartyID,
				PartyName:   strings.TrimSpace(in.PartyName),
			},
		},
	}
	v.ID = voucherID
	v.Lines[0].ID = uuid.New()

	// Build balanced journal lines (supporting realized FX difference).
	var jl []LedgerLine
	memoPrefix := "Penerimaan "
	if in.Type == "payment" {
		memoPrefix = "Pengeluaran "
	}
	memo := memoPrefix + docNo
	if in.SourceNo != "" {
		memo += " (" + in.SourceNo + ")"
	}
	if in.PartyName != "" {
		memo += " - " + in.PartyName
	}

	if in.Type == "receipt" {
		jl = append(jl, LedgerLine{
			AccountCode:  acct.GLAccountCode,
			Debit:        amtIDR,
			Currency:     curr,
			ExchangeRate: rate,
			DebitFC:      amtFC,
			Description:  docNo + " " + desc,
		})
		jl = append(jl, LedgerLine{
			AccountCode:  in.CounterAccount,
			Credit:       counterIDR,
			Currency:     counterCurr,
			ExchangeRate: counterRate,
			CreditFC:     counterFC,
			PartyType:    in.PartyType,
			PartyID:      in.PartyID,
			PartyName:    in.PartyName,
			Description:  desc,
		})
		diff := round2(amtIDR - counterIDR)
		if diff > 0.005 {
			jl = append(jl, LedgerLine{AccountCode: AccountFXGain, Credit: diff, Currency: "IDR", ExchangeRate: 1, CreditFC: diff, Description: "Selisih kurs " + in.SourceNo})
		} else if diff < -0.005 {
			jl = append(jl, LedgerLine{AccountCode: AccountFXLoss, Debit: -diff, Currency: "IDR", ExchangeRate: 1, DebitFC: -diff, Description: "Selisih kurs " + in.SourceNo})
		}
	} else {
		jl = append(jl, LedgerLine{
			AccountCode:  in.CounterAccount,
			Debit:        counterIDR,
			Currency:     counterCurr,
			ExchangeRate: counterRate,
			DebitFC:      counterFC,
			PartyType:    in.PartyType,
			PartyID:      in.PartyID,
			PartyName:    in.PartyName,
			Description:  desc,
		})
		jl = append(jl, LedgerLine{
			AccountCode:  acct.GLAccountCode,
			Credit:       amtIDR,
			Currency:     curr,
			ExchangeRate: rate,
			CreditFC:     amtFC,
			Description:  docNo + " " + desc,
		})
		diff := round2(amtIDR - counterIDR)
		if diff > 0.005 {
			// Paid more IDR than AP book value -> FX Loss
			jl = append(jl, LedgerLine{AccountCode: AccountFXLoss, Debit: diff, Currency: "IDR", ExchangeRate: 1, DebitFC: diff, Description: "Selisih kurs " + in.SourceNo})
		} else if diff < -0.005 {
			// Paid less IDR than AP book value -> FX Gain
			jl = append(jl, LedgerLine{AccountCode: AccountFXGain, Credit: -diff, Currency: "IDR", ExchangeRate: 1, CreditFC: -diff, Description: "Selisih kurs " + in.SourceNo})
		}
	}

	sourceKey := CashVoucherSourcePrefix + v.ID.String()
	if in.SourceDoc != "" {
		sourceKey = in.SourceDoc
	}
	je, err := newLedgerPosterInternal(s.repo).PostDetailedEntry(ctx, DetailedLedgerEntry{
		Date:        date,
		EntryNumber: docNo,
		JournalType: shortCode,
		SourceDoc:   sourceKey,
		SourceType:  in.SourceType,
		SourceID:    &srcID,
		Memo:        memo,
		Lines:       jl,
	})
	if err != nil {
		return nil, err
	}
	if je != nil {
		v.JournalEntryID = &je.ID
	}

	if err := s.repo.CreateCashVoucher(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan bukti kas/bank")
	}
	return v, nil
}

func (s *cashBankService) CancelFromSource(ctx context.Context, sourceType string, sourceID, voucherID uuid.UUID, reason string) (*domain.CashVoucher, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperrors.NewBadRequest("Alasan pembatalan wajib diisi")
	}
	v, err := s.repo.GetCashVoucherByID(ctx, voucherID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat voucher kas/bank")
	}
	if v == nil {
		return nil, apperrors.NewNotFound("Voucher pembayaran tidak ditemukan")
	}
	if v.SourceType != sourceType || v.SourceID == nil || *v.SourceID != sourceID {
		return nil, apperrors.NewBadRequest("Voucher bukan milik dokumen ini")
	}
	if v.Voided || v.Status == "void" {
		return nil, apperrors.NewConflict("Pembayaran ini sudah dibatalkan")
	}

	revDate := time.Now().Format("2006-01-02")
	if err := EnsurePeriodOpen(ctx, s.repo, revDate); err != nil {
		return nil, err
	}

	sourceKey := v.SourceDoc
	if sourceKey == "" {
		sourceKey = CashVoucherSourcePrefix + v.ID.String()
	}
	revKey := CashVoucherVoidSourcePrefix + v.ID.String()
	_, err = newLedgerPosterInternal(s.repo).ReverseEntry(ctx, sourceKey, revKey, revDate, fmt.Sprintf("Batal %s: %s", v.Number, reason))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membalik jurnal pembayaran")
	}

	now := time.Now()
	v.Voided = true
	v.Status = "void"
	v.VoidedAt = &now
	v.VoidedBy = actor.EmailFrom(ctx)
	v.VoidReason = reason
	if err := s.repo.VoidCashVoucher(ctx, v); err != nil {
		return nil, apperrors.NewInternal(err, "Jurnal dibalik tetapi gagal menandai voucher batal")
	}
	// Ensure status column is updated as well as voided fields.
	if ext, ok := s.repo.(domain.ExtendedCashVoucherRepository); ok {
		_ = ext.SaveCashVoucherFull(ctx, v)
	}
	return v, nil
}

func (s *cashBankService) ListBySource(ctx context.Context, sourceType string, sourceID uuid.UUID) ([]domain.CashVoucher, error) {
	if ext, ok := s.repo.(domain.ExtendedCashVoucherRepository); ok {
		return ext.ListCashVouchersBySource(ctx, sourceType, sourceID)
	}
	return []domain.CashVoucher{}, nil
}

func absFloat(v float64) float64 {
	return math.Abs(v)
}
