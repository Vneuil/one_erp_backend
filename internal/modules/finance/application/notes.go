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

type InvoiceNoteRef struct {
	InvoiceID     uuid.UUID
	InvoiceNumber string
	PartyID       *uuid.UUID
	PartyName     string
	Currency      string
	ExchangeRate  float64
	Outstanding   float64
}

// InvoiceAdjuster links Nota Kredit (customer) / Nota Debit (supplier) with an
// existing sales or purchase invoice so its CreditedAmount is updated cleanly
// without finance importing sales or procurement directly.
type InvoiceAdjuster interface {
	GetInvoiceForNote(ctx context.Context, invType string, invoiceID uuid.UUID) (*InvoiceNoteRef, error)
	ApplyNoteCredit(ctx context.Context, invType string, invoiceID uuid.UUID, amount float64) error
	RevertNoteCredit(ctx context.Context, invType string, invoiceID uuid.UUID, amount float64) error
}

type NoteLineInput struct {
	AccountCode string  `json:"accountCode"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
}

type DebitCreditNoteInput struct {
	Type               string          `json:"type"` // debit | credit
	Date               string          `json:"date"`
	DueDate            string          `json:"dueDate,omitempty"`
	PartyType          string          `json:"partyType"` // customer | supplier | employee | other
	PartyID            *uuid.UUID      `json:"partyId,omitempty"`
	PartyName          string          `json:"partyName"`
	ControlAccountCode string          `json:"controlAccountCode,omitempty"`
	RefInvoiceType     string          `json:"refInvoiceType,omitempty"` // sales_invoice | purchase_invoice
	RefInvoiceID       *uuid.UUID      `json:"refInvoiceId,omitempty"`
	Currency           string          `json:"currency,omitempty"`
	ExchangeRate       float64         `json:"exchangeRate,omitempty"`
	Description        string          `json:"description,omitempty"`
	ReferenceNo        string          `json:"referenceNo,omitempty"`
	SaveAsDraft        bool            `json:"saveAsDraft,omitempty"`
	Lines              []NoteLineInput `json:"lines"`
}

const (
	DebitNoteSourcePrefix  = "debit-note:"
	CreditNoteSourcePrefix = "credit-note:"
	NoteVoidSourcePrefix   = "note-void:"
)

func defaultControlAccountForParty(partyType string) string {
	switch partyType {
	case "customer":
		return AccountReceivble
	case "supplier":
		return AccountPayable
	case "employee":
		return AccountEmployeeAdvance
	default:
		return AccountRelatedPartyPayable
	}
}

func noteSourcePrefix(typ string) string {
	if typ == "debit" {
		return DebitNoteSourcePrefix
	}
	return CreditNoteSourcePrefix
}

func (uc *financeUseCase) prepareNote(ctx context.Context, in DebitCreditNoteInput) (*domain.DebitCreditNote, error) {
	typ := strings.ToLower(strings.TrimSpace(in.Type))
	if typ != "debit" && typ != "credit" {
		return nil, apperrors.NewBadRequest("Tipe nota harus debit atau credit")
	}
	partyType := strings.ToLower(strings.TrimSpace(in.PartyType))
	if partyType != "customer" && partyType != "supplier" && partyType != "employee" && partyType != "other" {
		return nil, apperrors.NewBadRequest("Tipe pihak harus customer, supplier, employee, atau other")
	}
	partyName := strings.TrimSpace(in.PartyName)
	if partyName == "" {
		return nil, apperrors.NewBadRequest("Nama pihak wajib diisi")
	}
	if len(in.Lines) == 0 {
		return nil, apperrors.NewBadRequest("Minimal 1 baris akun lawan wajib diisi")
	}
	date, err := resolveDate(in.Date)
	if err != nil {
		return nil, err
	}
	if in.DueDate != "" && !validDate(in.DueDate) {
		return nil, apperrors.NewBadRequest("Format jatuh tempo harus YYYY-MM-DD")
	}

	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar akun")
	}
	byCode := make(map[string]domain.Account, len(accounts))
	for _, a := range accounts {
		byCode[a.Code] = a
	}

	ctrlCode := strings.TrimSpace(in.ControlAccountCode)
	if ctrlCode == "" {
		ctrlCode = defaultControlAccountForParty(partyType)
	}
	if acc, ok := byCode[ctrlCode]; ok {
		if acc.IsHeader {
			return nil, apperrors.NewBadRequest("Akun kontrol tidak boleh akun header")
		}
		if acc.Name != "" && !acc.IsActive {
			return nil, apperrors.NewBadRequest("Akun kontrol " + ctrlCode + " sedang nonaktif")
		}
	} else if _, known := defaultAccounts[ctrlCode]; !known {
		return nil, apperrors.NewBadRequest("Akun kontrol " + ctrlCode + " tidak ditemukan di Daftar Akun")
	}

	curr := strings.ToUpper(strings.TrimSpace(in.Currency))
	if curr == "" {
		curr = "IDR"
	}
	rate := in.ExchangeRate

	var refNo string
	refType := strings.TrimSpace(in.RefInvoiceType)
	if in.RefInvoiceID != nil && *in.RefInvoiceID != uuid.Nil {
		if refType == "" {
			if partyType == "customer" {
				refType = "sales_invoice"
			} else if partyType == "supplier" {
				refType = "purchase_invoice"
			}
		}
		if refType != "sales_invoice" && refType != "purchase_invoice" {
			return nil, apperrors.NewBadRequest("Referensi invoice hanya tersedia untuk sales_invoice atau purchase_invoice")
		}
		if refType == "sales_invoice" && partyType != "customer" {
			return nil, apperrors.NewBadRequest("Invoice penjualan hanya dapat direferensikan untuk pihak Customer")
		}
		if refType == "purchase_invoice" && partyType != "supplier" {
			return nil, apperrors.NewBadRequest("Invoice pembelian hanya dapat direferensikan untuk pihak Supplier")
		}
		if uc.invoiceAdj == nil {
			return nil, apperrors.NewInternal(nil, "InvoiceAdjuster tidak tersedia")
		}
		invRef, err := uc.invoiceAdj.GetInvoiceForNote(ctx, refType, *in.RefInvoiceID)
		if err != nil {
			return nil, err
		}
		if invRef == nil {
			return nil, apperrors.NewNotFound("Invoice referensi tidak ditemukan")
		}
		if !strings.EqualFold(strings.TrimSpace(invRef.PartyName), partyName) {
			return nil, apperrors.NewBadRequest("Pihak pada nota harus sama dengan pihak pada invoice referensi")
		}
		if invRef.Currency != "" {
			if in.Currency != "" && !strings.EqualFold(in.Currency, invRef.Currency) {
				return nil, apperrors.NewBadRequest("Mata uang nota harus sama dengan mata uang invoice (" + invRef.Currency + ")")
			}
			curr = invRef.Currency
		}
		if rate <= 0 && invRef.ExchangeRate > 0 {
			rate = invRef.ExchangeRate
		}
		refNo = invRef.InvoiceNumber
	} else {
		refType = ""
	}

	if curr == "IDR" {
		rate = 1
	} else if rate <= 0 {
		if uc.rateProvider != nil {
			rate, _ = uc.rateProvider.GetLatestRate(ctx, curr, date)
		}
		if rate <= 0 {
			return nil, apperrors.NewBadRequest("Kurs " + curr + " wajib diisi")
		}
	}

	var totalFC, totalIDR float64
	lines := make([]domain.DebitCreditNoteLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		code := strings.TrimSpace(l.AccountCode)
		acc, ok := byCode[code]
		if !ok {
			if _, known := defaultAccounts[code]; !known {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Baris %d: akun %q tidak ditemukan", i+1, code))
			}
		} else {
			if acc.IsHeader {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Baris %d: akun %q adalah akun header", i+1, code))
			}
			if acc.Name != "" && !acc.IsActive {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Baris %d: akun %q nonaktif", i+1, code))
			}
		}
		if code == ctrlCode {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Baris %d: akun lawan tidak boleh sama dengan akun kontrol (%s)", i+1, ctrlCode))
		}
		if l.Amount <= 0 {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Baris %d: nominal harus positif", i+1))
		}
		amtFC := round2(l.Amount)
		amtIDR := amtFC
		if curr != "IDR" {
			amtIDR = round2(amtFC * rate)
		}
		totalFC += amtFC
		totalIDR += amtIDR
		line := domain.DebitCreditNoteLine{
			AccountCode: code,
			Description: strings.TrimSpace(l.Description),
			AmountFC:    amtFC,
			Amount:      amtIDR,
		}
		line.ID = uuid.New()
		lines = append(lines, line)
	}

	return &domain.DebitCreditNote{
		Type:               typ,
		Date:               date,
		DueDate:            strings.TrimSpace(in.DueDate),
		PartyType:          partyType,
		PartyID:            in.PartyID,
		PartyName:          partyName,
		ControlAccountCode: ctrlCode,
		RefInvoiceType:     refType,
		RefInvoiceID:       in.RefInvoiceID,
		RefInvoiceNo:       refNo,
		Currency:           curr,
		ExchangeRate:       rate,
		TotalFC:            round2(totalFC),
		Total:              round2(totalIDR),
		Description:        strings.TrimSpace(in.Description),
		ReferenceNo:        strings.TrimSpace(in.ReferenceNo),
		Status:             "draft",
		CreatedByEmail:     actor.EmailFrom(ctx),
		Lines:              lines,
	}, nil
}

// NoteReducesRefInvoice returns true when the note reduces an existing invoice's
// outstanding balance: Credit Note on sales_invoice, or Debit Note on purchase_invoice.
func noteReducesRefInvoice(n *domain.DebitCreditNote) bool {
	if n.RefInvoiceID == nil || *n.RefInvoiceID == uuid.Nil {
		return false
	}
	return (n.Type == "credit" && n.RefInvoiceType == "sales_invoice") ||
		(n.Type == "debit" && n.RefInvoiceType == "purchase_invoice")
}

func (uc *financeUseCase) postNoteInternal(ctx context.Context, n *domain.DebitCreditNote) error {
	if err := EnsurePeriodOpen(ctx, uc.repo, n.Date); err != nil {
		return err
	}

	if noteReducesRefInvoice(n) {
		if uc.invoiceAdj == nil {
			return apperrors.NewInternal(nil, "InvoiceAdjuster tidak tersedia")
		}
		invRef, err := uc.invoiceAdj.GetInvoiceForNote(ctx, n.RefInvoiceType, *n.RefInvoiceID)
		if err != nil {
			return err
		}
		if invRef == nil {
			return apperrors.NewNotFound("Invoice referensi tidak ditemukan")
		}
		checkAmt := n.TotalFC
		if n.Currency == "IDR" {
			checkAmt = n.Total
		}
		if checkAmt > invRef.Outstanding+0.005 {
			return apperrors.NewBadRequest(fmt.Sprintf("Nominal nota (%.2f) melebihi sisa tagihan invoice %s (%.2f)", checkAmt, invRef.InvoiceNumber, invRef.Outstanding))
		}
		if err := uc.invoiceAdj.ApplyNoteCredit(ctx, n.RefInvoiceType, *n.RefInvoiceID, checkAmt); err != nil {
			return err
		}
	}

	prefix := "NK"
	jType := "NK"
	if n.Type == "debit" {
		prefix = "ND"
		jType = "ND"
	}
	if n.Number == "" || strings.HasPrefix(n.Number, "DRAFT-") {
		docNo, err := docseq.Next(ctx, uc.repo, prefix, n.Date)
		if err != nil {
			if noteReducesRefInvoice(n) && uc.invoiceAdj != nil {
				amt := n.TotalFC
				if n.Currency == "IDR" {
					amt = n.Total
				}
				_ = uc.invoiceAdj.RevertNoteCredit(ctx, n.RefInvoiceType, *n.RefInvoiceID, amt)
			}
			return apperrors.NewInternal(err, "Gagal membuat nomor nota")
		}
		n.Number = docNo
	}

	// Debit Note = Debit party control account, Credit counter lines.
	// Credit Note = Debit counter lines, Credit party control account.
	lines := make([]LedgerLine, 0, len(n.Lines)+1)
	if n.Type == "debit" {
		lines = append(lines, LedgerLine{
			AccountCode:  n.ControlAccountCode,
			Debit:        n.Total,
			Currency:     n.Currency,
			ExchangeRate: n.ExchangeRate,
			DebitFC:      n.TotalFC,
			PartyType:    n.PartyType,
			PartyID:      n.PartyID,
			PartyName:    n.PartyName,
			Description:  n.Number + " " + n.Description,
		})
		for _, l := range n.Lines {
			lines = append(lines, LedgerLine{
				AccountCode:  l.AccountCode,
				Credit:       l.Amount,
				Currency:     n.Currency,
				ExchangeRate: n.ExchangeRate,
				CreditFC:     l.AmountFC,
				Description:  l.Description,
			})
		}
	} else {
		for _, l := range n.Lines {
			lines = append(lines, LedgerLine{
				AccountCode:  l.AccountCode,
				Debit:        l.Amount,
				Currency:     n.Currency,
				ExchangeRate: n.ExchangeRate,
				DebitFC:      l.AmountFC,
				Description:  l.Description,
			})
		}
		lines = append(lines, LedgerLine{
			AccountCode:  n.ControlAccountCode,
			Credit:       n.Total,
			Currency:     n.Currency,
			ExchangeRate: n.ExchangeRate,
			CreditFC:     n.TotalFC,
			PartyType:    n.PartyType,
			PartyID:      n.PartyID,
			PartyName:    n.PartyName,
			Description:  n.Number + " " + n.Description,
		})
	}

	memo := fmt.Sprintf("Nota %s %s - %s", strings.ToUpper(n.Type), n.Number, n.PartyName)
	if n.RefInvoiceNo != "" {
		memo += " (Ref: " + n.RefInvoiceNo + ")"
	}
	srcID := n.ID
	je, err := newLedgerPosterInternal(uc.repo).PostDetailedEntry(ctx, DetailedLedgerEntry{
		Date:        n.Date,
		EntryNumber: n.Number,
		JournalType: jType,
		SourceDoc:   noteSourcePrefix(n.Type) + n.ID.String(),
		SourceType:  n.Type + "_note",
		SourceID:    &srcID,
		Memo:        memo,
		Lines:       lines,
	})
	if err != nil {
		if noteReducesRefInvoice(n) && uc.invoiceAdj != nil {
			amt := n.TotalFC
			if n.Currency == "IDR" {
				amt = n.Total
			}
			_ = uc.invoiceAdj.RevertNoteCredit(ctx, n.RefInvoiceType, *n.RefInvoiceID, amt)
		}
		return err
	}

	// Mirror standalone AR/AP increase into subledger so it shows on aging & receivables/payables.
	due := n.DueDate
	if due == "" {
		due = n.Date
	}
	poster := NewLedgerPoster(uc.repo)
	if n.Type == "debit" && n.PartyType == "customer" {
		_ = poster.UpsertReceivable(ctx, SubledgerDoc{
			SourceDoc: DebitNoteSourcePrefix + n.ID.String(),
			PartyID:   n.PartyID,
			PartyName: n.PartyName,
			DocNo:     n.Number,
			IssueDate: n.Date,
			DueDate:   due,
			Total:     n.Total,
			Paid:      n.PaidAmount,
		})
	} else if n.Type == "credit" && n.PartyType == "supplier" {
		_ = poster.UpsertPayable(ctx, SubledgerDoc{
			SourceDoc: CreditNoteSourcePrefix + n.ID.String(),
			PartyID:   n.PartyID,
			PartyName: n.PartyName,
			DocNo:     n.Number,
			IssueDate: n.Date,
			DueDate:   due,
			Total:     n.Total,
			Paid:      n.PaidAmount,
		})
	}

	now := time.Now()
	n.Status = "posted"
	n.PostedAt = &now
	n.PostedBy = actor.EmailFrom(ctx)
	if je != nil {
		n.JournalEntryID = &je.ID
	}
	return nil
}

func (uc *financeUseCase) CreateNote(ctx context.Context, in DebitCreditNoteInput) (*domain.DebitCreditNote, error) {
	nr, ok := uc.repo.(domain.NoteRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "NoteRepository tidak tersedia")
	}
	n, err := uc.prepareNote(ctx, in)
	if err != nil {
		return nil, err
	}
	n.ID = uuid.New()
	n.Number = "DRAFT-" + strings.ToUpper(n.ID.String()[:8])
	for i := range n.Lines {
		n.Lines[i].NoteID = n.ID
	}
	if !in.SaveAsDraft {
		if err := uc.postNoteInternal(ctx, n); err != nil {
			return nil, err
		}
	}
	if err := nr.CreateNote(ctx, n); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan nota")
	}
	return n, nil
}

func (uc *financeUseCase) UpdateNote(ctx context.Context, id uuid.UUID, in DebitCreditNoteInput) (*domain.DebitCreditNote, error) {
	nr, ok := uc.repo.(domain.NoteRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "NoteRepository tidak tersedia")
	}
	existing, err := nr.GetNoteByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat nota")
	}
	if existing == nil {
		return nil, apperrors.NewNotFound("Nota tidak ditemukan")
	}
	if existing.Status != "draft" {
		return nil, apperrors.NewConflict("Hanya nota berstatus Draft yang dapat diubah")
	}
	prepared, err := uc.prepareNote(ctx, in)
	if err != nil {
		return nil, err
	}
	prepared.ID = existing.ID
	prepared.CreatedAt = existing.CreatedAt
	prepared.Number = existing.Number
	for i := range prepared.Lines {
		prepared.Lines[i].NoteID = existing.ID
	}
	if !in.SaveAsDraft {
		if err := uc.postNoteInternal(ctx, prepared); err != nil {
			return nil, err
		}
	}
	if err := nr.UpdateNote(ctx, prepared); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui nota")
	}
	return prepared, nil
}

func (uc *financeUseCase) PostNote(ctx context.Context, id uuid.UUID) (*domain.DebitCreditNote, error) {
	nr, ok := uc.repo.(domain.NoteRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "NoteRepository tidak tersedia")
	}
	n, err := nr.GetNoteByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat nota")
	}
	if n == nil {
		return nil, apperrors.NewNotFound("Nota tidak ditemukan")
	}
	if n.Status != "draft" {
		return nil, apperrors.NewConflict("Nota sudah diposting atau dibatalkan")
	}
	if err := uc.postNoteInternal(ctx, n); err != nil {
		return nil, err
	}
	if err := nr.UpdateNote(ctx, n); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan status posted nota")
	}
	return n, nil
}

func (uc *financeUseCase) VoidNote(ctx context.Context, id uuid.UUID, reason string) (*domain.DebitCreditNote, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperrors.NewBadRequest("Alasan pembatalan nota wajib diisi")
	}
	nr, ok := uc.repo.(domain.NoteRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "NoteRepository tidak tersedia")
	}
	n, err := nr.GetNoteByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat nota")
	}
	if n == nil {
		return nil, apperrors.NewNotFound("Nota tidak ditemukan")
	}
	if n.Status != "posted" {
		return nil, apperrors.NewConflict("Hanya nota yang sudah diposting yang dapat dibatalkan")
	}

	today := time.Now().Format("2006-01-02")
	if _, err := newLedgerPosterInternal(uc.repo).ReverseEntry(ctx, noteSourcePrefix(n.Type)+n.ID.String(), NoteVoidSourcePrefix+n.ID.String(), today, "Batal "+n.Number+": "+reason); err != nil {
		return nil, err
	}

	if noteReducesRefInvoice(n) && uc.invoiceAdj != nil {
		amt := n.TotalFC
		if n.Currency == "IDR" {
			amt = n.Total
		}
		_ = uc.invoiceAdj.RevertNoteCredit(ctx, n.RefInvoiceType, *n.RefInvoiceID, amt)
	}

	// Clear standalone AR/AP mirror if created.
	if n.Type == "debit" && n.PartyType == "customer" {
		if rec, err := uc.repo.GetReceivableBySourceDoc(ctx, DebitNoteSourcePrefix+n.ID.String()); err == nil && rec != nil {
			rec.TotalInvoice = 0
			rec.Status = "paid"
			_ = uc.repo.UpdateReceivable(ctx, rec)
		}
	} else if n.Type == "credit" && n.PartyType == "supplier" {
		if pay, err := uc.repo.GetPayableBySourceDoc(ctx, CreditNoteSourcePrefix+n.ID.String()); err == nil && pay != nil {
			pay.TotalInvoice = 0
			pay.Status = "paid"
			_ = uc.repo.UpdatePayable(ctx, pay)
		}
	}

	now := time.Now()
	n.Status = "void"
	n.VoidedAt = &now
	n.VoidedBy = actor.EmailFrom(ctx)
	n.VoidReason = reason
	if err := nr.UpdateNote(ctx, n); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui status batal nota")
	}
	return n, nil
}

// DeleteDraftNote removes a debit/credit note that has not been posted yet.
func (uc *financeUseCase) DeleteDraftNote(ctx context.Context, id uuid.UUID) error {
	n, err := uc.GetNote(ctx, id)
	if err != nil {
		return err
	}
	if strings.ToLower(strings.TrimSpace(n.Status)) != "draft" {
		return apperrors.NewConflict("Nota yang sudah diposting tidak bisa dihapus; gunakan fitur Batalkan (Void)")
	}
	ext, ok := uc.repo.(domain.ExtendedJournalVoucherRepository)
	if !ok {
		return apperrors.NewInternal(nil, "DeleteNote tidak tersedia")
	}
	if err := ext.DeleteNote(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus draft nota")
	}
	return nil
}

func (uc *financeUseCase) GetNote(ctx context.Context, id uuid.UUID) (*domain.DebitCreditNote, error) {
	nr, ok := uc.repo.(domain.NoteRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "NoteRepository tidak tersedia")
	}
	n, err := nr.GetNoteByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat nota")
	}
	if n == nil {
		return nil, apperrors.NewNotFound("Nota tidak ditemukan")
	}
	return n, nil
}

func (uc *financeUseCase) ListNotes(ctx context.Context, f domain.NoteFilter) ([]domain.DebitCreditNote, error) {
	if err := checkDateRange(f.From, f.To); err != nil {
		return nil, err
	}
	nr, ok := uc.repo.(domain.NoteRepository)
	if !ok {
		return []domain.DebitCreditNote{}, nil
	}
	items, err := nr.ListNotes(ctx, f)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar nota")
	}
	return items, nil
}

var _ = math.Abs
