package application

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

const DefaultCutoffPeriod = "2026-12"

// PeriodGuard prevents posting or mutating financial transactions in a closed
// accounting period or before an active cut-off period.
type PeriodGuard interface {
	EnsureOpen(ctx context.Context, date string) error
}

// ReconciliationChecker queries banking statement reconciliation status for the
// Tutup Buku checklist without creating an import cycle from finance to banking.
type ReconciliationChecker interface {
	UnreconciledAccountsAsOf(ctx context.Context, periodEnd string) ([]UnreconciledBankAccountDTO, error)
}

type UnreconciledBankAccountDTO struct {
	BankAccountID     uuid.UUID `json:"bankAccountId"`
	Name              string    `json:"name"`
	AccountNumber     string    `json:"accountNumber"`
	UnreconciledCount int64     `json:"unreconciledCount"`
}

type PeriodSummaryDTO struct {
	ID               uuid.UUID  `json:"id,omitempty"`
	Period           string     `json:"period"`
	FiscalYear       int        `json:"fiscalYear"`
	Status           string     `json:"status"`
	IsCutoffStart    bool       `json:"isCutoffStart"`
	ClosedAt         *time.Time `json:"closedAt,omitempty"`
	ClosedBy         string     `json:"closedBy,omitempty"`
	ReopenedAt       *time.Time `json:"reopenedAt,omitempty"`
	ReopenedBy       string     `json:"reopenedBy,omitempty"`
	ReopenReason     string     `json:"reopenReason,omitempty"`
	ClosingJournalID *uuid.UUID `json:"closingJournalId,omitempty"`
}

type PeriodWarningDTO struct {
	Code    string `json:"code"`
	Level   string `json:"level"` // warning
	Message string `json:"message"`
	Count   int64  `json:"count,omitempty"`
}

type PeriodChecklistDTO struct {
	Period               string                       `json:"period"`
	Status               string                       `json:"status"`
	IsDecember           bool                         `json:"isDecember"`
	DraftVouchers        int64                        `json:"draftVouchers"`
	DraftNotes           int64                        `json:"draftNotes"`
	DraftTransfers       int64                        `json:"draftTransfers"`
	DraftMemorials       int64                        `json:"draftMemorials"`
	UnreconciledAccounts []UnreconciledBankAccountDTO `json:"unreconciledAccounts"`
	IsTrialBalanced      bool                         `json:"isTrialBalanced"`
	HasUnclosedPrior     bool                         `json:"hasUnclosedPrior"`
	Warnings             []PeriodWarningDTO           `json:"warnings"`
	CanClose             bool                         `json:"canClose"` // Always true since checklist items are non-blocking warnings
}

var periodManageRoles = []string{
	"owner", "admin", "superadmin", "super_admin",
	"accounting", "akuntan", "accountant", "finance",
}

// CanManagePeriods reports whether the caller may manage accounting periods.
// When dynamic RBAC is active, this checks the "finance" module's CanApprove
// (or CanManage) permission instead of hardcoded role names.
func CanManagePeriods(ctx context.Context) bool {
	if actor.IsRBACActive(ctx) {
		return actor.CanApproveModule(ctx, "finance")
	}
	if len(actor.RolesFrom(ctx)) == 0 {
		return true
	}
	return actor.HasAnyRole(ctx, periodManageRoles...)
}

func normalizePeriodString(p string) (string, int, error) {
	p = strings.TrimSpace(p)
	if !ValidBudgetPeriod(p) {
		return "", 0, apperrors.NewBadRequest("Format periode harus YYYY-MM")
	}
	yr, err := strconv.Atoi(p[:4])
	if err != nil {
		return "", 0, apperrors.NewBadRequest("Tahun periode tidak valid")
	}
	return p, yr, nil
}

func formatPeriodMMYYYY(period string) string {
	if len(period) == 7 && period[4] == '-' {
		return period[5:7] + "/" + period[:4]
	}
	return period
}

func periodDateBounds(period string) (string, string, error) {
	p, yr, err := normalizePeriodString(period)
	if err != nil {
		return "", "", err
	}
	mo, err := strconv.Atoi(p[5:7])
	if err != nil {
		return "", "", apperrors.NewBadRequest("Bulan periode tidak valid")
	}
	start := time.Date(yr, time.Month(mo), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	return start.Format("2006-01-02"), end.Format("2006-01-02"), nil
}

func priorPeriodString(period string) string {
	yr, _ := strconv.Atoi(period[:4])
	mo, _ := strconv.Atoi(period[5:7])
	t := time.Date(yr, time.Month(mo), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	return t.Format("2006-01")
}

// EnsurePeriodOpen validates that date (YYYY-MM-DD, or today when empty) is not
// before an active cut-off and not inside a closed accounting period.
func EnsurePeriodOpen(ctx context.Context, repo any, date string) error {
	pr, ok := repo.(domain.PeriodRepository)
	if !ok || pr == nil {
		return nil
	}
	d := strings.TrimSpace(date)
	if d == "" {
		d = time.Now().Format("2006-01-02")
	}
	if len(d) < 7 {
		return apperrors.NewBadRequest("Format tanggal harus YYYY-MM-DD")
	}
	period := d[:7]

	cutoff, err := pr.GetCutoffPeriod(ctx)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memeriksa periode cut-off")
	}
	if cutoff != nil && cutoff.IsCutoffStart && period < cutoff.Period {
		return apperrors.NewBadRequest(fmt.Sprintf("Tanggal %s berada sebelum periode cut-off (%s)", d, formatPeriodMMYYYY(cutoff.Period)))
	}

	p, err := pr.GetAccountingPeriod(ctx, period)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memeriksa status periode")
	}
	if p != nil && p.Status == "closed" {
		return apperrors.NewConflict(fmt.Sprintf("Periode %s sudah ditutup (Tutup Buku). Buka kembali periode untuk mencatat transaksi.", formatPeriodMMYYYY(period)))
	}
	return nil
}

func (uc *financeUseCase) ListPeriods(ctx context.Context, year int) ([]PeriodSummaryDTO, error) {
	pr, ok := uc.repo.(domain.PeriodRepository)
	if !ok {
		return []PeriodSummaryDTO{}, nil
	}
	if year == 0 {
		year = time.Now().Year()
		if year < 2026 {
			year = 2026
		}
	}
	existing, err := pr.ListAccountingPeriods(ctx, year)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar periode")
	}
	byPeriod := make(map[string]domain.AccountingPeriod, len(existing))
	for _, p := range existing {
		byPeriod[p.Period] = p
	}

	cutoff, _ := pr.GetCutoffPeriod(ctx)
	startMonth := 1
	if year == 2026 {
		startMonth = 12
	}
	if cutoff != nil && cutoff.FiscalYear == year {
		if m, err := strconv.Atoi(cutoff.Period[5:7]); err == nil && m >= 1 && m <= 12 {
			startMonth = m
		}
	}

	out := make([]PeriodSummaryDTO, 0, 12)
	for m := startMonth; m <= 12; m++ {
		key := fmt.Sprintf("%04d-%02d", year, m)
		if row, exists := byPeriod[key]; exists {
			out = append(out, toPeriodSummaryDTO(row))
			delete(byPeriod, key)
		} else {
			out = append(out, PeriodSummaryDTO{
				Period:     key,
				FiscalYear: year,
				Status:     "open",
			})
		}
	}
	for _, row := range byPeriod {
		out = append(out, toPeriodSummaryDTO(row))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Period < out[j].Period })
	return out, nil
}

func toPeriodSummaryDTO(p domain.AccountingPeriod) PeriodSummaryDTO {
	return PeriodSummaryDTO{
		ID:               p.ID,
		Period:           p.Period,
		FiscalYear:       p.FiscalYear,
		Status:           p.Status,
		IsCutoffStart:    p.IsCutoffStart,
		ClosedAt:         p.ClosedAt,
		ClosedBy:         p.ClosedBy,
		ReopenedAt:       p.ReopenedAt,
		ReopenedBy:       p.ReopenedBy,
		ReopenReason:     p.ReopenReason,
		ClosingJournalID: p.ClosingJournalID,
	}
}

func (uc *financeUseCase) ActivateCutoff(ctx context.Context, period string) (*domain.AccountingPeriod, error) {
	if !CanManagePeriods(ctx) {
		return nil, apperrors.NewForbidden("Hanya Owner, Admin, Accounting, atau Finance yang dapat mengatur periode cut-off")
	}
	if strings.TrimSpace(period) == "" {
		period = DefaultCutoffPeriod
	}
	pStr, yr, err := normalizePeriodString(period)
	if err != nil {
		return nil, err
	}
	pr, ok := uc.repo.(domain.PeriodRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "Period repository tidak tersedia")
	}

	existing, err := pr.GetAccountingPeriod(ctx, pStr)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa periode")
	}
	if existing == nil {
		existing = &domain.AccountingPeriod{
			Period:        pStr,
			FiscalYear:    yr,
			Status:        "open",
			IsCutoffStart: true,
		}
	} else {
		existing.IsCutoffStart = true
	}
	if err := pr.UpsertAccountingPeriod(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mengaktifkan periode cut-off")
	}
	_ = pr.CreateAccountingPeriodLog(ctx, &domain.AccountingPeriodLog{
		Period: pStr,
		Action: "set_cutoff",
		Actor:  actorEmailOrRole(ctx),
		Reason: "Cut-off tanggal 1 bulan " + formatPeriodMMYYYY(pStr),
	})
	return existing, nil
}

func actorEmailOrRole(ctx context.Context) string {
	if em := actor.EmailFrom(ctx); em != "" {
		return em
	}
	if roles := actor.RolesFrom(ctx); len(roles) > 0 {
		return strings.Join(roles, ",")
	}
	return "system"
}

func (uc *financeUseCase) GetPeriodChecklist(ctx context.Context, period string) (*PeriodChecklistDTO, error) {
	pStr, yr, err := normalizePeriodString(period)
	if err != nil {
		return nil, err
	}
	from, to, err := periodDateBounds(pStr)
	if err != nil {
		return nil, err
	}
	pr, ok := uc.repo.(domain.PeriodRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "Period repository tidak tersedia")
	}

	row, err := pr.GetAccountingPeriod(ctx, pStr)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat periode")
	}
	status := "open"
	if row != nil {
		status = row.Status
	}

	draftVouchers, draftNotes, draftTransfers, draftMemorials, err := pr.CountDraftDocsInPeriod(ctx, pStr)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa dokumen draft")
	}

	var unreconciled []UnreconciledBankAccountDTO
	if uc.reconChecker != nil {
		unreconciled, err = uc.reconChecker.UnreconciledAccountsAsOf(ctx, to)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memeriksa status rekonsiliasi bank")
		}
	}

	tb, err := uc.TrialBalancePeriod(ctx, from, to, false)
	if err != nil {
		return nil, err
	}

	hasUnclosedPrior := false
	cutoff, _ := pr.GetCutoffPeriod(ctx)
	prior := priorPeriodString(pStr)
	if cutoff == nil || !cutoff.IsCutoffStart || prior >= cutoff.Period {
		if yr > 2026 || (yr == 2026 && pStr > DefaultCutoffPeriod) {
			priorRow, _ := pr.GetAccountingPeriod(ctx, prior)
			if priorRow == nil || priorRow.Status != "closed" {
				hasUnclosedPrior = true
			}
		}
	}

	var warnings []PeriodWarningDTO
	if draftVouchers > 0 {
		warnings = append(warnings, PeriodWarningDTO{Code: "DRAFT_VOUCHERS", Level: "warning", Count: draftVouchers,
			Message: fmt.Sprintf("Masih ada %d voucher Kas/Bank berstatus Draft pada periode ini.", draftVouchers)})
	}
	if draftNotes > 0 {
		warnings = append(warnings, PeriodWarningDTO{Code: "DRAFT_NOTES", Level: "warning", Count: draftNotes,
			Message: fmt.Sprintf("Masih ada %d Nota Debit/Kredit berstatus Draft pada periode ini.", draftNotes)})
	}
	if draftTransfers > 0 {
		warnings = append(warnings, PeriodWarningDTO{Code: "DRAFT_TRANSFERS", Level: "warning", Count: draftTransfers,
			Message: fmt.Sprintf("Masih ada %d transfer antar rekening berstatus Draft pada periode ini.", draftTransfers)})
	}
	if draftMemorials > 0 {
		warnings = append(warnings, PeriodWarningDTO{Code: "DRAFT_MEMORIALS", Level: "warning", Count: draftMemorials,
			Message: fmt.Sprintf("Masih ada %d Jurnal Memorial berstatus Draft pada periode ini.", draftMemorials)})
	}
	if len(unreconciled) > 0 {
		var totalLines int64
		for _, u := range unreconciled {
			totalLines += u.UnreconciledCount
		}
		warnings = append(warnings, PeriodWarningDTO{Code: "UNRECONCILED_BANK", Level: "warning", Count: totalLines,
			Message: fmt.Sprintf("Ada %d rekening bank dengan %d mutasi rekening koran yang belum direkonsiliasi s/d %s.", len(unreconciled), totalLines, to)})
	}
	if !tb.IsBalanced {
		warnings = append(warnings, PeriodWarningDTO{Code: "TRIAL_BALANCE_UNBALANCED", Level: "warning",
			Message: fmt.Sprintf("Neraca Saldo periode ini belum balance (Debit %.2f vs Kredit %.2f).", tb.TotalDebit, tb.TotalCredit)})
	}
	if hasUnclosedPrior {
		warnings = append(warnings, PeriodWarningDTO{Code: "PRIOR_PERIOD_OPEN", Level: "warning",
			Message: fmt.Sprintf("Periode sebelumnya (%s) belum ditutup.", formatPeriodMMYYYY(prior))})
	}
	if warnings == nil {
		warnings = []PeriodWarningDTO{}
	}
	if unreconciled == nil {
		unreconciled = []UnreconciledBankAccountDTO{}
	}

	return &PeriodChecklistDTO{
		Period:               pStr,
		Status:               status,
		IsDecember:           strings.HasSuffix(pStr, "-12"),
		DraftVouchers:        draftVouchers,
		DraftNotes:           draftNotes,
		DraftTransfers:       draftTransfers,
		DraftMemorials:       draftMemorials,
		UnreconciledAccounts: unreconciled,
		IsTrialBalanced:      tb.IsBalanced,
		HasUnclosedPrior:     hasUnclosedPrior,
		Warnings:             warnings,
		CanClose:             true,
	}, nil
}

func (uc *financeUseCase) ClosePeriod(ctx context.Context, period string, closeFiscalYear bool) (*domain.AccountingPeriod, error) {
	if !CanManagePeriods(ctx) {
		return nil, apperrors.NewForbidden("Hanya Owner, Admin, Accounting, atau Finance yang dapat menutup buku periode")
	}
	pStr, yr, err := normalizePeriodString(period)
	if err != nil {
		return nil, err
	}
	pr, ok := uc.repo.(domain.PeriodRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "Period repository tidak tersedia")
	}

	existing, err := pr.GetAccountingPeriod(ctx, pStr)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa periode")
	}
	if existing != nil && existing.Status == "closed" {
		return nil, apperrors.NewConflict("Periode " + formatPeriodMMYYYY(pStr) + " sudah ditutup")
	}

	checklist, err := uc.GetPeriodChecklist(ctx, pStr)
	if err != nil {
		return nil, err
	}
	snapBytes, _ := json.Marshal(checklist)
	snap := string(snapBytes)

	var closingJournalID *uuid.UUID
	if strings.HasSuffix(pStr, "-12") && closeFiscalYear {
		jeID, err := uc.postYearEndClosingEntry(ctx, yr)
		if err != nil {
			return nil, err
		}
		closingJournalID = jeID
	}

	now := time.Now()
	actorName := actorEmailOrRole(ctx)
	if existing == nil {
		existing = &domain.AccountingPeriod{
			Period:     pStr,
			FiscalYear: yr,
		}
	}
	existing.Status = "closed"
	existing.ClosedAt = &now
	existing.ClosedBy = actorName
	existing.ChecklistSnapshot = snap
	if closingJournalID != nil {
		existing.ClosingJournalID = closingJournalID
	}

	if err := pr.UpsertAccountingPeriod(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan status tutup buku")
	}
	_ = pr.CreateAccountingPeriodLog(ctx, &domain.AccountingPeriodLog{
		Period:   pStr,
		Action:   "close",
		Actor:    actorName,
		Snapshot: snap,
	})
	return existing, nil
}

func (uc *financeUseCase) postYearEndClosingEntry(ctx context.Context, fiscalYear int) (*uuid.UUID, error) {
	from := fmt.Sprintf("%04d-01-01", fiscalYear)
	to := fmt.Sprintf("%04d-12-31", fiscalYear)
	sourceDoc := fmt.Sprintf("year-end-close:%04d", fiscalYear)

	existing, err := uc.repo.GetJournalEntryBySourceDoc(ctx, sourceDoc)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa jurnal penutup")
	}
	if existing != nil {
		return &existing.ID, nil
	}

	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar akun")
	}
	var sums []domain.JournalActualByAccount
	if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
		sums, err = er.SumPostedByAccountExcludingType(ctx, from, to, "CL")
	} else {
		sums, err = uc.repo.SumPostedByAccount(ctx, from, to)
	}
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menghitung saldo laba rugi tahunan")
	}
	sumByID := make(map[uuid.UUID]domain.JournalActualByAccount, len(sums))
	for _, s := range sums {
		sumByID[s.AccountID] = s
	}

	var lines []LedgerLine
	var netProfit float64
	for _, a := range accounts {
		if a.Type != "revenue" && a.Type != "expense" {
			continue
		}
		s, ok := sumByID[a.ID]
		if !ok {
			continue
		}
		if a.Type == "revenue" {
			bal := round2(s.TotalCredit - s.TotalDebit)
			if math.Abs(bal) < 0.005 {
				continue
			}
			if bal > 0 {
				lines = append(lines, LedgerLine{AccountCode: a.Code, Debit: bal, Description: "Penutup pendapatan " + a.Name})
			} else {
				lines = append(lines, LedgerLine{AccountCode: a.Code, Credit: -bal, Description: "Penutup pendapatan " + a.Name})
			}
			netProfit += bal
		} else {
			bal := round2(s.TotalDebit - s.TotalCredit)
			if math.Abs(bal) < 0.005 {
				continue
			}
			if bal > 0 {
				lines = append(lines, LedgerLine{AccountCode: a.Code, Credit: bal, Description: "Penutup beban " + a.Name})
			} else {
				lines = append(lines, LedgerLine{AccountCode: a.Code, Debit: -bal, Description: "Penutup beban " + a.Name})
			}
			netProfit -= bal
		}
	}
	if len(lines) == 0 {
		return nil, nil
	}
	netProfit = round2(netProfit)
	if netProfit > 0 {
		lines = append(lines, LedgerLine{AccountCode: AccountRetainedEarnings, Credit: netProfit, Description: fmt.Sprintf("Laba ditahan tahun %04d", fiscalYear)})
	} else if netProfit < 0 {
		lines = append(lines, LedgerLine{AccountCode: AccountRetainedEarnings, Debit: -netProfit, Description: fmt.Sprintf("Rugi ditahan tahun %04d", fiscalYear)})
	}

	poster := newLedgerPosterInternal(uc.repo)
	je, err := poster.PostDetailedEntry(ctx, DetailedLedgerEntry{
		Date:        to,
		EntryPrefix: "CL",
		JournalType: "CL",
		SourceDoc:   sourceDoc,
		SourceType:  "year_end_close",
		Memo:        fmt.Sprintf("Jurnal Penutup Akhir Tahun %04d", fiscalYear),
		Lines:       lines,
	})
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memposting jurnal penutup akhir tahun")
	}
	if je == nil {
		return nil, nil
	}
	return &je.ID, nil
}

func (uc *financeUseCase) ReopenPeriod(ctx context.Context, period, reason string) (*domain.AccountingPeriod, error) {
	if !CanManagePeriods(ctx) {
		return nil, apperrors.NewForbidden("Hanya Owner, Admin, Accounting, atau Finance yang dapat membuka kembali periode")
	}
	pStr, _, err := normalizePeriodString(period)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperrors.NewBadRequest("Alasan pembukaan kembali periode wajib diisi")
	}
	pr, ok := uc.repo.(domain.PeriodRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "Period repository tidak tersedia")
	}

	existing, err := pr.GetAccountingPeriod(ctx, pStr)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa periode")
	}
	if existing == nil || existing.Status != "closed" {
		return nil, apperrors.NewBadRequest("Periode " + formatPeriodMMYYYY(pStr) + " tidak sedang ditutup")
	}

	now := time.Now()
	actorName := actorEmailOrRole(ctx)
	existing.Status = "open"
	existing.ReopenedAt = &now
	existing.ReopenedBy = actorName
	existing.ReopenReason = reason

	// Unlock period first so reversing an associated year-end closing entry on Dec 31 is permitted.
	var closingID *uuid.UUID
	if existing.ClosingJournalID != nil {
		cid := *existing.ClosingJournalID
		closingID = &cid
		existing.ClosingJournalID = nil
	}
	if err := pr.UpsertAccountingPeriod(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal membuka kembali periode")
	}

	if closingID != nil {
		// Reverse the year-end closing entry as of Dec 31 of that year using a unique reversal sourceDoc.
		orig, err := uc.repo.GetJournalEntryByID(ctx, *closingID)
		if err == nil && orig != nil && orig.ReversedByID == nil {
			revLines := make([]LedgerLine, len(orig.Lines))
			accounts, _ := uc.repo.ListAllAccounts(ctx)
			codeByID := make(map[uuid.UUID]string, len(accounts))
			for _, a := range accounts {
				codeByID[a.ID] = a.Code
			}
			for i, l := range orig.Lines {
				revLines[i] = LedgerLine{
					AccountCode: codeByID[l.AccountID],
					Debit:       l.Credit,
					Credit:      l.Debit,
					Description: "Batal penutup: " + l.Description,
				}
			}
			revSource := fmt.Sprintf("year-end-close-rev:%s:%d", orig.Date[:4], now.UnixNano())
			revJE, err := newLedgerPosterInternal(uc.repo).PostDetailedEntry(ctx, DetailedLedgerEntry{
				Date:        orig.Date,
				EntryPrefix: "CL",
				JournalType: "CL",
				SourceDoc:   revSource,
				SourceType:  "year_end_close_reversal",
				Memo:        "Pembatalan Jurnal Penutup karena periode dibuka kembali: " + reason,
				Lines:       revLines,
			})
			if err == nil && revJE != nil {
				if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
					_ = er.MarkJournalEntryReversed(ctx, orig.ID, revJE.ID)
				}
			}
		}
	}

	_ = pr.CreateAccountingPeriodLog(ctx, &domain.AccountingPeriodLog{
		Period: pStr,
		Action: "reopen",
		Actor:  actorName,
		Reason: reason,
	})
	return existing, nil
}

func (uc *financeUseCase) ListPeriodLogs(ctx context.Context, period string) ([]domain.AccountingPeriodLog, error) {
	pr, ok := uc.repo.(domain.PeriodRepository)
	if !ok {
		return []domain.AccountingPeriodLog{}, nil
	}
	logs, err := pr.ListAccountingPeriodLogs(ctx, strings.TrimSpace(period))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat riwayat periode")
	}
	return logs, nil
}
