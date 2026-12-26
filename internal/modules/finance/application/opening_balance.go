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

type OpeningBalanceLineDTO struct {
	AccountID   uuid.UUID `json:"accountId"`
	AccountCode string    `json:"accountCode"`
	AccountName string    `json:"accountName"`
	AccountType string    `json:"accountType"`
	Currency    string    `json:"currency"`
	Debit       float64   `json:"debit"`
	Credit      float64   `json:"credit"`
	Notes       string    `json:"notes,omitempty"`
}

type OpeningBalancesResponseDTO struct {
	FiscalYear      int                     `json:"fiscalYear"`
	EffectiveDate   string                  `json:"effectiveDate"`
	JournalEntryID  *uuid.UUID              `json:"journalEntryId,omitempty"`
	JournalNumber   string                  `json:"journalNumber,omitempty"`
	TotalDebit      float64                 `json:"totalDebit"`
	TotalCredit     float64                 `json:"totalCredit"`
	EquityBalancing float64                 `json:"equityBalancing"` // positive = credit to 3050, negative = debit to 3050
	PeriodLocked    bool                    `json:"periodLocked"`
	Lines           []OpeningBalanceLineDTO `json:"lines"`
}

type SaveOpeningBalanceLineDTO struct {
	AccountID uuid.UUID `json:"accountId"`
	Debit     float64   `json:"debit"`
	Credit    float64   `json:"credit"`
	Notes     string    `json:"notes,omitempty"`
}

type SaveOpeningBalancesDTO struct {
	FiscalYear int                         `json:"fiscalYear"`
	Lines      []SaveOpeningBalanceLineDTO `json:"lines"`
}

func openingBalanceSourceDoc(fiscalYear int) string {
	return fmt.Sprintf("opening-balance:%d", fiscalYear)
}

func (uc *financeUseCase) GetOpeningBalances(ctx context.Context, fiscalYear int) (*OpeningBalancesResponseDTO, error) {
	if fiscalYear < 2000 || fiscalYear > 2100 {
		fiscalYear = 2027
	}
	ext, ok := uc.repo.(domain.ExtendedJournalVoucherRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "Opening balance repository unavailable")
	}

	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list accounts")
	}
	saved, err := ext.ListOpeningBalances(ctx, fiscalYear)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load opening balances")
	}
	savedByAcc := make(map[uuid.UUID]domain.OpeningBalance, len(saved))
	for _, s := range saved {
		savedByAcc[s.AccountID] = s
	}

	var totalDebit, totalCredit float64
	lines := make([]OpeningBalanceLineDTO, 0, len(accounts))
	for _, a := range accounts {
		if a.IsHeader || !a.IsActive {
			continue
		}
		var d, c float64
		var notes string
		if s, found := savedByAcc[a.ID]; found {
			d = s.Debit
			c = s.Credit
			notes = s.Notes
		}
		totalDebit = round2(totalDebit + d)
		totalCredit = round2(totalCredit + c)
		curr := a.Currency
		if curr == "" {
			curr = "IDR"
		}
		lines = append(lines, OpeningBalanceLineDTO{
			AccountID:   a.ID,
			AccountCode: a.Code,
			AccountName: a.Name,
			AccountType: a.Type,
			Currency:    curr,
			Debit:       d,
			Credit:      c,
			Notes:       notes,
		})
	}

	effDate := fmt.Sprintf("%04d-01-01", fiscalYear)
	locked := false
	if pr, ok := uc.repo.(domain.PeriodRepository); ok {
		p, err := pr.GetAccountingPeriod(ctx, effDate[:7])
		if err == nil && p != nil && p.Status == "closed" {
			locked = true
		}
	}

	var jeID *uuid.UUID
	var jeNo string
	if je, err := uc.repo.GetJournalEntryBySourceDoc(ctx, openingBalanceSourceDoc(fiscalYear)); err == nil && je != nil {
		id := je.ID
		jeID = &id
		jeNo = je.EntryNumber
	}

	return &OpeningBalancesResponseDTO{
		FiscalYear:      fiscalYear,
		EffectiveDate:   effDate,
		JournalEntryID:  jeID,
		JournalNumber:   jeNo,
		TotalDebit:      totalDebit,
		TotalCredit:     totalCredit,
		EquityBalancing: round2(totalDebit - totalCredit),
		PeriodLocked:    locked,
		Lines:           lines,
	}, nil
}

// SaveOpeningBalances saves editable per-year COA opening balances (starting
// from 0) even after transactions exist in that fiscal year, syncing them into
// a single system OB journal dated YYYY-01-01 balanced against 3050.
func (uc *financeUseCase) SaveOpeningBalances(ctx context.Context, dto SaveOpeningBalancesDTO) (*OpeningBalancesResponseDTO, error) {
	if dto.FiscalYear < 2000 || dto.FiscalYear > 2100 {
		return nil, apperrors.NewBadRequest("fiscalYear harus di antara 2000 dan 2100")
	}
	ext, ok := uc.repo.(domain.ExtendedJournalVoucherRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "Opening balance repository unavailable")
	}

	effDate := fmt.Sprintf("%04d-01-01", dto.FiscalYear)
	// Allow editing as long as YYYY-01 period is not explicitly closed.
	// Deliberately does NOT block on hasTransactions or cutoff lock so 2027
	// opening balances remain editable after 2026 closes (S3-10).
	if pr, ok := uc.repo.(domain.PeriodRepository); ok {
		p, err := pr.GetAccountingPeriod(ctx, effDate[:7])
		if err == nil && p != nil && p.Status == "closed" {
			return nil, apperrors.NewConflict(fmt.Sprintf("Periode %s sudah ditutup (closed). Buka kembali periode untuk mengubah saldo awal.", effDate[:7]))
		}
	}

	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load accounts")
	}
	byID := make(map[uuid.UUID]domain.Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}

	userEmail := actor.EmailFrom(ctx)
	rows := make([]domain.OpeningBalance, 0, len(dto.Lines))
	jLines := make([]domain.JournalLine, 0, len(dto.Lines)+1)
	var totalDebit, totalCredit float64

	for _, l := range dto.Lines {
		if l.AccountID == uuid.Nil {
			continue
		}
		acc, found := byID[l.AccountID]
		if !found {
			return nil, apperrors.NewBadRequest("Akun COA tidak ditemukan: " + l.AccountID.String())
		}
		if acc.IsHeader {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Akun %s (%s) adalah header dan tidak memiliki saldo awal langsung", acc.Code, acc.Name))
		}
		d := round2(l.Debit)
		c := round2(l.Credit)
		if d < 0 || c < 0 {
			return nil, apperrors.NewBadRequest("Debit/kredit saldo awal tidak boleh negatif")
		}
		if d > 0 && c > 0 {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Akun %s tidak boleh memiliki debit dan kredit sekaligus", acc.Code))
		}
		if d == 0 && c == 0 && strings.TrimSpace(l.Notes) == "" {
			continue
		}
		rows = append(rows, domain.OpeningBalance{
			FiscalYear: dto.FiscalYear,
			AccountID:  l.AccountID,
			Debit:      d,
			Credit:     c,
			Notes:      strings.TrimSpace(l.Notes),
			UpdatedBy:  userEmail,
		})
		if d > 0 || c > 0 {
			totalDebit = round2(totalDebit + d)
			totalCredit = round2(totalCredit + c)
			curr := acc.Currency
			if curr == "" {
				curr = "IDR"
			}
			jLines = append(jLines, domain.JournalLine{
				AccountID:    acc.ID,
				Debit:        d,
				Credit:       c,
				Currency:     curr,
				ExchangeRate: 1,
				DebitFC:      d,
				CreditFC:     c,
				Description:  fmt.Sprintf("Saldo Awal %d - %s", dto.FiscalYear, acc.Name),
			})
		}
	}

	if err := ext.ReplaceOpeningBalances(ctx, dto.FiscalYear, rows); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to save opening balances")
	}

	// Balance difference automatically against 3050 Ekuitas Saldo Awal.
	diff := round2(totalDebit - totalCredit)
	if math.Abs(diff) > 0.005 {
		equityAcc, err := uc.ensureOpeningEquityAccount(ctx)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to resolve opening equity account (3050)")
		}
		line := domain.JournalLine{
			AccountID:    equityAcc.ID,
			Currency:     "IDR",
			ExchangeRate: 1,
			Description:  fmt.Sprintf("Penyeimbang Saldo Awal %d", dto.FiscalYear),
		}
		if diff > 0 {
			line.Credit = diff
			line.CreditFC = diff
		} else {
			line.Debit = -diff
			line.DebitFC = -diff
		}
		jLines = append(jLines, line)
	}

	srcDoc := openingBalanceSourceDoc(dto.FiscalYear)
	existingJE, err := uc.repo.GetJournalEntryBySourceDoc(ctx, srcDoc)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing opening balance journal")
	}
	now := time.Now()
	if len(jLines) == 0 {
		if existingJE != nil {
			existingJE.Status = "draft"
			existingJE.Lines = nil
			existingJE.Memo = fmt.Sprintf("Saldo Awal Tahun Fiskal %d (dikosongkan)", dto.FiscalYear)
			_ = ext.ReplaceJournalEntryLines(ctx, existingJE)
		}
		return uc.GetOpeningBalances(ctx, dto.FiscalYear)
	}

	if existingJE != nil {
		existingJE.Date = effDate
		existingJE.Period = effDate[:7]
		existingJE.JournalType = "OB"
		existingJE.Status = "posted"
		existingJE.Memo = fmt.Sprintf("Saldo Awal Tahun Fiskal %d (diperbarui)", dto.FiscalYear)
		existingJE.PostedAt = &now
		existingJE.PostedBy = userEmail
		existingJE.Lines = jLines
		if err := ext.ReplaceJournalEntryLines(ctx, existingJE); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update opening balance journal")
		}
	} else {
		entryNo, err := docseq.Next(ctx, uc.repo, "OB", effDate)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate OB entry number")
		}
		je := &domain.JournalEntry{
			EntryNumber:    entryNo,
			Date:           effDate,
			Period:         effDate[:7],
			JournalType:    "OB",
			Memo:           fmt.Sprintf("Saldo Awal Tahun Fiskal %d", dto.FiscalYear),
			SourceDoc:      srcDoc,
			SourceType:     "opening_balance",
			Status:         "posted",
			PostedAt:       &now,
			PostedBy:       userEmail,
			CreatedByEmail: userEmail,
			Lines:          jLines,
		}
		if err := uc.repo.CreateJournalEntry(ctx, je); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to create opening balance journal")
		}
	}

	return uc.GetOpeningBalances(ctx, dto.FiscalYear)
}

func (uc *financeUseCase) ensureOpeningEquityAccount(ctx context.Context) (*domain.Account, error) {
	if lr, ok := uc.repo.(domain.AccountLookupRepository); ok {
		acc, err := lr.GetAccountByCode(ctx, AccountOpeningEquity)
		if err != nil {
			return nil, err
		}
		if acc != nil {
			return acc, nil
		}
	}
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		if strings.TrimSpace(accounts[i].Code) == AccountOpeningEquity {
			return &accounts[i], nil
		}
	}
	acc := &domain.Account{
		Code:     AccountOpeningEquity,
		Name:     defaultAccounts[AccountOpeningEquity].Name,
		Type:     defaultAccounts[AccountOpeningEquity].Type,
		Currency: "IDR",
		IsActive: true,
	}
	if err := uc.repo.CreateAccount(ctx, acc); err != nil {
		return nil, err
	}
	return acc, nil
}
