package application

import (
	"context"
	"sort"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type OtherPartyInput struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Category string `json:"category"` // internal | pemegang_saham | vendor_jasa | lainnya
	Phone    string `json:"phone,omitempty"`
	Notes    string `json:"notes,omitempty"`
	IsActive *bool  `json:"isActive,omitempty"`
}

type PartyLedgerLineDTO struct {
	Date           string  `json:"date"`
	EntryNumber    string  `json:"entryNumber"`
	JournalType    string  `json:"journalType"`
	AccountCode    string  `json:"accountCode"`
	AccountName    string  `json:"accountName"`
	Memo           string  `json:"memo"`
	Description    string  `json:"description"`
	SourceDoc      string  `json:"sourceDoc"`
	Debit          float64 `json:"debit"`
	Credit         float64 `json:"credit"`
	RunningBalance float64 `json:"runningBalance"`
}

type PartyLedgerDTO struct {
	PartyType      string               `json:"partyType"`
	PartyID        *uuid.UUID           `json:"partyId,omitempty"`
	PartyName      string               `json:"partyName"`
	From           string               `json:"from"`
	To             string               `json:"to"`
	OpeningBalance float64              `json:"openingBalance"`
	TotalDebit     float64              `json:"totalDebit"`
	TotalCredit    float64              `json:"totalCredit"`
	ClosingBalance float64              `json:"closingBalance"`
	Lines          []PartyLedgerLineDTO `json:"lines"`
}

func (uc *financeUseCase) CreateOtherParty(ctx context.Context, in OtherPartyInput) (*domain.OtherParty, error) {
	op, ok := uc.repo.(domain.OtherPartyRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "OtherPartyRepository tidak tersedia")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, apperrors.NewBadRequest("Nama pihak lain wajib diisi")
	}
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	if code == "" {
		code = "OTH-" + strings.ToUpper(uuid.New().String()[:6])
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		cat = "lainnya"
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	p := &domain.OtherParty{
		Code:     code,
		Name:     name,
		Category: cat,
		Phone:    strings.TrimSpace(in.Phone),
		Notes:    strings.TrimSpace(in.Notes),
		IsActive: isActive,
	}
	if err := op.CreateOtherParty(ctx, p); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan pihak lain")
	}
	return p, nil
}

func (uc *financeUseCase) UpdateOtherParty(ctx context.Context, id uuid.UUID, in OtherPartyInput) (*domain.OtherParty, error) {
	op, ok := uc.repo.(domain.OtherPartyRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "OtherPartyRepository tidak tersedia")
	}
	p, err := op.GetOtherPartyByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat pihak lain")
	}
	if p == nil {
		return nil, apperrors.NewNotFound("Pihak lain tidak ditemukan")
	}
	if strings.TrimSpace(in.Name) != "" {
		p.Name = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.Code) != "" {
		p.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	}
	if strings.TrimSpace(in.Category) != "" {
		p.Category = strings.TrimSpace(in.Category)
	}
	p.Phone = strings.TrimSpace(in.Phone)
	p.Notes = strings.TrimSpace(in.Notes)
	if in.IsActive != nil {
		p.IsActive = *in.IsActive
	}
	if err := op.UpdateOtherParty(ctx, p); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui pihak lain")
	}
	return p, nil
}

func (uc *financeUseCase) ListOtherParties(ctx context.Context, search, category string) ([]domain.OtherParty, error) {
	op, ok := uc.repo.(domain.OtherPartyRepository)
	if !ok {
		return []domain.OtherParty{}, nil
	}
	items, err := op.ListOtherParties(ctx, strings.TrimSpace(search), strings.TrimSpace(category))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar pihak lain")
	}
	return items, nil
}

func (uc *financeUseCase) DeleteOtherParty(ctx context.Context, id uuid.UUID) error {
	op, ok := uc.repo.(domain.OtherPartyRepository)
	if !ok {
		return apperrors.NewInternal(nil, "OtherPartyRepository tidak tersedia")
	}
	if err := op.DeleteOtherParty(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus pihak lain")
	}
	return nil
}

// GetPartyLedger returns a party's ledger across receivables/payables/loans/advances
// (e.g. Bu Ela dana talangan on 2600, employee kasbon on 1400, customer/supplier on 1100/2000).
func (uc *financeUseCase) GetPartyLedger(ctx context.Context, partyType string, partyID *uuid.UUID, partyName, from, to string) (*PartyLedgerDTO, error) {
	if err := checkDateRange(from, to); err != nil {
		return nil, err
	}
	partyType = strings.TrimSpace(partyType)
	partyName = strings.TrimSpace(partyName)
	if partyID == nil && partyName == "" && partyType == "" {
		return nil, apperrors.NewBadRequest("Pilih pihak atau masukkan nama pihak")
	}

	er, ok := uc.repo.(domain.ExtendedJournalRepository)
	if !ok {
		return &PartyLedgerDTO{PartyType: partyType, PartyID: partyID, PartyName: partyName, From: from, To: to, Lines: []PartyLedgerLineDTO{}}, nil
	}

	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar akun")
	}
	byID := make(map[uuid.UUID]domain.Account, len(accounts))
	var controlIDs []uuid.UUID
	for _, a := range accounts {
		byID[a.ID] = a
		if a.Type == "asset" || a.Type == "liability" {
			controlIDs = append(controlIDs, a.ID)
		}
	}

	var opening float64
	if from != "" {
		prior := prevDateString(from)
		priorLines, err := er.ListPostedLinesFiltered(ctx, "", prior, controlIDs, partyType, partyID, partyName)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menghitung saldo awal pihak")
		}
		for _, l := range priorLines {
			opening += l.Debit - l.Credit
		}
	}

	raw, err := er.ListPostedLinesFiltered(ctx, from, to, controlIDs, partyType, partyID, partyName)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat mutasi pihak")
	}

	running := round2(opening)
	var totDr, totCr float64
	lines := make([]PartyLedgerLineDTO, 0, len(raw))
	resolvedName := partyName
	for _, l := range raw {
		if resolvedName == "" && l.PartyName != "" {
			resolvedName = l.PartyName
		}
		acc := byID[l.AccountID]
		running = round2(running + l.Debit - l.Credit)
		totDr = round2(totDr + l.Debit)
		totCr = round2(totCr + l.Credit)
		lines = append(lines, PartyLedgerLineDTO{
			Date:           l.Date,
			EntryNumber:    l.EntryNumber,
			JournalType:    l.JournalType,
			AccountCode:    acc.Code,
			AccountName:    acc.Name,
			Memo:           l.Memo,
			Description:    l.Description,
			SourceDoc:      l.SourceDoc,
			Debit:          l.Debit,
			Credit:         l.Credit,
			RunningBalance: running,
		})
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].Date < lines[j].Date })

	return &PartyLedgerDTO{
		PartyType:      partyType,
		PartyID:        partyID,
		PartyName:      resolvedName,
		From:           from,
		To:             to,
		OpeningBalance: round2(opening),
		TotalDebit:     totDr,
		TotalCredit:    totCr,
		ClosingBalance: running,
		Lines:          lines,
	}, nil
}
