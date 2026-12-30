package application

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/sod"

	"context"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type FinanceUseCase interface {
	// Accounts
	CreateAccount(ctx context.Context, dto CreateAccountDTO) (*AccountResponseDTO, error)
	GetAccountByID(ctx context.Context, id uuid.UUID) (*AccountResponseDTO, error)
	ListAccounts(ctx context.Context, query types.PaginationQuery) ([]AccountResponseDTO, types.PaginationMeta, error)
	UpdateAccount(ctx context.Context, id uuid.UUID, dto CreateAccountDTO) (*AccountResponseDTO, error)
	ImportAccounts(ctx context.Context, dto ImportAccountsDTO) (*ImportAccountsResultDTO, error)
	GetOpeningBalances(ctx context.Context, fiscalYear int) (*OpeningBalancesResponseDTO, error)
	SaveOpeningBalances(ctx context.Context, dto SaveOpeningBalancesDTO) (*OpeningBalancesResponseDTO, error)

	// Journal entries
	CreateJournalEntry(ctx context.Context, dto CreateJournalEntryDTO) (*JournalEntryResponseDTO, error)
	GetJournalEntryByID(ctx context.Context, id uuid.UUID) (*JournalEntryResponseDTO, error)
	ListJournalEntries(ctx context.Context, query types.PaginationQuery) ([]JournalEntryResponseDTO, types.PaginationMeta, error)
	ListJournalEntriesFiltered(ctx context.Context, f domain.JournalFilter) ([]JournalEntryResponseDTO, types.PaginationMeta, error)
	UpdateJournalVoucherNumber(ctx context.Context, id uuid.UUID, voucherNumber string) (*JournalEntryResponseDTO, error)
	PostJournalEntry(ctx context.Context, id uuid.UUID) (*JournalEntryResponseDTO, error)
	SetJournalReferenceNo(ctx context.Context, id uuid.UUID, referenceNo string) (*JournalEntryResponseDTO, error)
	ReverseJournalEntry(ctx context.Context, id uuid.UUID) (*JournalEntryResponseDTO, error)
	DeleteDraftJournalEntry(ctx context.Context, id uuid.UUID) error

	// Payables
	CreatePayable(ctx context.Context, dto CreatePayableDTO) (*PayableResponseDTO, error)
	GetPayableByID(ctx context.Context, id uuid.UUID) (*PayableResponseDTO, error)
	ListPayables(ctx context.Context, query types.PaginationQuery) ([]PayableResponseDTO, types.PaginationMeta, error)
	RecordPayablePayment(ctx context.Context, id uuid.UUID, dto RecordPaymentDTO) (*PayableResponseDTO, error)
	APAgingReport(ctx context.Context) (*AgingReportDTO, error)

	// Receivables
	CreateReceivable(ctx context.Context, dto CreateReceivableDTO) (*ReceivableResponseDTO, error)
	GetReceivableByID(ctx context.Context, id uuid.UUID) (*ReceivableResponseDTO, error)
	ListReceivables(ctx context.Context, query types.PaginationQuery) ([]ReceivableResponseDTO, types.PaginationMeta, error)
	RecordReceivablePayment(ctx context.Context, id uuid.UUID, dto RecordPaymentDTO) (*ReceivableResponseDTO, error)
	ARAgingReport(ctx context.Context) (*AgingReportDTO, error)

	// Petty cash
	CreatePettyCashFund(ctx context.Context, dto CreatePettyCashFundDTO) (*PettyCashFundResponseDTO, error)
	ListPettyCashFunds(ctx context.Context, query types.PaginationQuery) ([]PettyCashFundResponseDTO, types.PaginationMeta, error)
	CreatePettyCashTransaction(ctx context.Context, fundID uuid.UUID, dto PettyCashTransactionDTO) (*PettyCashFundResponseDTO, error)
	ListPettyCashTransactions(ctx context.Context, fundID uuid.UUID) ([]domain.PettyCashTransaction, error)
	ApprovePettyCashTransaction(ctx context.Context, fundID, txID uuid.UUID) (*PettyCashFundResponseDTO, error)
	RejectPettyCashTransaction(ctx context.Context, fundID, txID uuid.UUID) (*PettyCashFundResponseDTO, error)

	// Budgets
	CreateBudget(ctx context.Context, dto CreateBudgetDTO) (*BudgetResponseDTO, error)
	ListBudgets(ctx context.Context, query types.PaginationQuery) ([]BudgetResponseDTO, types.PaginationMeta, error)
	UpdateBudget(ctx context.Context, id uuid.UUID, dto UpdateBudgetDTO) (*BudgetResponseDTO, error)
	DeleteBudget(ctx context.Context, id uuid.UUID) error

	// Cash vouchers (Penerimaan / Pengeluaran Kas dan Bank)
	CreateCashVoucher(ctx context.Context, in CashVoucherInput) (*domain.CashVoucher, error)
	UpdateCashVoucher(ctx context.Context, id uuid.UUID, in CashVoucherInput) (*domain.CashVoucher, error)
	PostCashVoucher(ctx context.Context, id uuid.UUID) (*domain.CashVoucher, error)
	DeleteDraftCashVoucher(ctx context.Context, id uuid.UUID) error
	GetCashVoucher(ctx context.Context, id uuid.UUID) (*domain.CashVoucher, error)
	VoidCashVoucher(ctx context.Context, id uuid.UUID, reason string) (*domain.CashVoucher, error)
	ListCashVouchers(ctx context.Context, typ, from, to string) ([]domain.CashVoucher, error)
	ListCashVouchersFiltered(ctx context.Context, f domain.CashVoucherFilter) ([]domain.CashVoucher, error)

	// Cash & Bank transfers (Transfer Antar Rekening)
	CreateTransfer(ctx context.Context, in CashBankTransferInput) (*domain.CashBankTransfer, error)
	PostTransfer(ctx context.Context, id uuid.UUID) (*domain.CashBankTransfer, error)
	VoidTransfer(ctx context.Context, id uuid.UUID, reason string) (*domain.CashBankTransfer, error)
	GetTransfer(ctx context.Context, id uuid.UUID) (*domain.CashBankTransfer, error)
	ListTransfers(ctx context.Context, status, from, to string) ([]domain.CashBankTransfer, error)

	// Master Pihak Lain & Kartu Pihak
	CreateOtherParty(ctx context.Context, in OtherPartyInput) (*domain.OtherParty, error)
	UpdateOtherParty(ctx context.Context, id uuid.UUID, in OtherPartyInput) (*domain.OtherParty, error)
	ListOtherParties(ctx context.Context, search, category string) ([]domain.OtherParty, error)
	DeleteOtherParty(ctx context.Context, id uuid.UUID) error
	GetPartyLedger(ctx context.Context, partyType string, partyID *uuid.UUID, partyName, from, to string) (*PartyLedgerDTO, error)

	// Nota Debit & Kredit
	CreateNote(ctx context.Context, in DebitCreditNoteInput) (*domain.DebitCreditNote, error)
	UpdateNote(ctx context.Context, id uuid.UUID, in DebitCreditNoteInput) (*domain.DebitCreditNote, error)
	PostNote(ctx context.Context, id uuid.UUID) (*domain.DebitCreditNote, error)
	VoidNote(ctx context.Context, id uuid.UUID, reason string) (*domain.DebitCreditNote, error)
	DeleteDraftNote(ctx context.Context, id uuid.UUID) error
	GetNote(ctx context.Context, id uuid.UUID) (*domain.DebitCreditNote, error)
	ListNotes(ctx context.Context, f domain.NoteFilter) ([]domain.DebitCreditNote, error)

	// Temporary cash advances (Kas Bon Sementara)
	IssueTempAdvance(ctx context.Context, in TempAdvanceInput) (*domain.TempAdvance, error)
	SettleTempAdvance(ctx context.Context, id uuid.UUID, in TempAdvanceSettleInput) (*domain.TempAdvance, error)
	CancelTempAdvance(ctx context.Context, id uuid.UUID) (*domain.TempAdvance, error)
	GetTempAdvance(ctx context.Context, id uuid.UUID) (*domain.TempAdvance, error)
	ListTempAdvances(ctx context.Context, status, from, to string) ([]domain.TempAdvance, error)
	OutstandingTempAdvances(ctx context.Context, asOf string) (*OutstandingTempAdvancesDTO, error)

	// Statutory reports
	GeneralLedger(ctx context.Context, accountID *uuid.UUID, from, to string) (*GeneralLedgerDTO, error)
	GeneralLedgerFiltered(ctx context.Context, f GeneralLedgerFilter) (*GeneralLedgerDTO, error)
	CashBook(ctx context.Context, accountCode, from, to string) (*GeneralLedgerDTO, error)
	ExpenseBreakdown(ctx context.Context, from, to string) (*ExpenseBreakdownDTO, error)
	NonOperating(ctx context.Context, from, to string) (*NonOperatingDTO, error)

	// Reports
	TrialBalance(ctx context.Context, asOf string) (*TrialBalanceDTO, error)
	TrialBalancePeriod(ctx context.Context, from, to string, includeZero bool) (*TrialBalanceDTO, error)
	Insights(ctx context.Context, from string) ([]Insight, error)
	ProfitAndLoss(ctx context.Context, from, to string) (*ProfitLossDTO, error)
	BalanceSheet(ctx context.Context, asOf string) (*BalanceSheetDTO, error)
	CashFlow(ctx context.Context, from, to string) (*CashFlowDTO, error)
	MemorialJournals(ctx context.Context, from, to string) ([]JournalEntryResponseDTO, error)

	// Accounting periods (Tutup Buku)
	ListPeriods(ctx context.Context, year int) ([]PeriodSummaryDTO, error)
	ActivateCutoff(ctx context.Context, period string) (*domain.AccountingPeriod, error)
	GetPeriodChecklist(ctx context.Context, period string) (*PeriodChecklistDTO, error)
	ClosePeriod(ctx context.Context, period string, closeFiscalYear bool) (*domain.AccountingPeriod, error)
	ReopenPeriod(ctx context.Context, period, reason string) (*domain.AccountingPeriod, error)
	ListPeriodLogs(ctx context.Context, period string) ([]domain.AccountingPeriodLog, error)

	RecordCapital(ctx context.Context, typ string, in CapitalInput) (*domain.CapitalTransaction, error)
	ListCapital(ctx context.Context, typ, period string) ([]domain.CapitalTransaction, error)
	RecordOtherIncome(ctx context.Context, in OtherIncomeInput) (*domain.OtherIncome, error)
	ListOtherIncome(ctx context.Context, category, period string) ([]domain.OtherIncome, error)

	// Cash Advances (KBS)
	CreateCashRequest(ctx context.Context, in CashRequestInput) (*domain.CashAdvance, error)
	ApproveCashRequest(ctx context.Context, id uuid.UUID) (*domain.CashAdvance, error)
	RejectCashRequest(ctx context.Context, id uuid.UUID, reason string) (*domain.CashAdvance, error)
	FillCashAdvanceForm(ctx context.Context, id uuid.UUID, in CashAdvanceFormInput) (*domain.CashAdvance, error)
	ApproveCashAdvanceForm(ctx context.Context, id uuid.UUID) (*domain.CashAdvance, error)
	RejectCashAdvanceForm(ctx context.Context, id uuid.UUID, reason string) (*domain.CashAdvance, error)
	DisburseCashAdvance(ctx context.Context, id uuid.UUID, in DisburseCashAdvanceInput) (*domain.CashAdvance, error)
	SubmitSettlement(ctx context.Context, id uuid.UUID, in SubmitSettlementInput) (*domain.CashAdvance, error)
	ApproveSettlement(ctx context.Context, id uuid.UUID) (*domain.CashAdvance, error)
	RejectSettlement(ctx context.Context, id uuid.UUID, reason string) (*domain.CashAdvance, error)
	ListCashAdvances(ctx context.Context, status, from, to string) ([]domain.CashAdvance, error)
	GetCashAdvance(ctx context.Context, id uuid.UUID) (*domain.CashAdvance, error)
	GetOutstandingCashAdvancesReport(ctx context.Context) ([]OutstandingCashAdvanceReportItem, error)
	GetCashAdvanceDifferencesReport(ctx context.Context, from, to string) ([]CashAdvanceDifferenceReportItem, error)

	SeedInitialData(ctx context.Context) error
}

type FinanceOption func(*financeUseCase)

func WithReconciliationChecker(rc ReconciliationChecker) FinanceOption {
	return func(uc *financeUseCase) { uc.reconChecker = rc }
}

func WithAccountResolver(r CashBankAccountResolver) FinanceOption {
	return func(uc *financeUseCase) { uc.acctResolver = r }
}

func WithRateProvider(rp ExchangeRateProvider) FinanceOption {
	return func(uc *financeUseCase) { uc.rateProvider = rp }
}

func WithInvoiceAdjuster(ia InvoiceAdjuster) FinanceOption {
	return func(uc *financeUseCase) { uc.invoiceAdj = ia }
}

type financeUseCase struct {
	repo         domain.FinanceRepository
	reconChecker ReconciliationChecker
	acctResolver CashBankAccountResolver
	rateProvider ExchangeRateProvider
	invoiceAdj   InvoiceAdjuster
}

func NewFinanceUseCase(repo domain.FinanceRepository, opts ...FinanceOption) FinanceUseCase {
	uc := &financeUseCase{repo: repo}
	for _, opt := range opts {
		if opt != nil {
			opt(uc)
		}
	}
	return uc
}

func (uc *financeUseCase) accountBalance(ctx context.Context, accountID uuid.UUID, accountType string) (float64, error) {
	sums, err := uc.repo.SumPostedByAccount(ctx, "", "")
	if err != nil {
		return 0, err
	}
	var debit, credit float64
	for _, s := range sums {
		if s.AccountID == accountID {
			debit = s.TotalDebit
			credit = s.TotalCredit
			break
		}
	}
	switch accountType {
	case "asset", "expense":
		return debit - credit, nil
	default:
		return credit - debit, nil
	}
}

// Accounts

func (uc *financeUseCase) CreateAccount(ctx context.Context, dto CreateAccountDTO) (*AccountResponseDTO, error) {
	if dto.Code == "" || dto.Name == "" {
		return nil, apperrors.NewBadRequest("Account code and name are required")
	}
	validTypes := map[string]bool{"asset": true, "liability": true, "equity": true, "revenue": true, "expense": true}
	if !validTypes[dto.Type] {
		return nil, apperrors.NewBadRequest("Account type must be one of asset, liability, equity, revenue, expense")
	}

	isActive := true
	if dto.IsActive != nil {
		isActive = *dto.IsActive
	}

	category := ""
	if dto.Category != nil {
		c, err := validCategory(*dto.Category)
		if err != nil {
			return nil, err
		}
		category = c
	}

	isCashBank := false
	if dto.IsCashBank != nil {
		isCashBank = *dto.IsCashBank
	} else if dto.Type == "asset" && strings.HasPrefix(dto.Code, "10") && dto.Code != "1000" {
		isCashBank = true
	}
	isHeader := false
	if dto.IsHeader != nil {
		isHeader = *dto.IsHeader
	}
	currency := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if currency == "" {
		currency = "IDR"
	}

	a := &domain.Account{
		Code:       dto.Code,
		Name:       dto.Name,
		Type:       dto.Type,
		ParentID:   dto.ParentID,
		IsActive:   isActive,
		IsCashBank: isCashBank,
		IsHeader:   isHeader,
		Currency:   currency,
		Category:   category,
	}

	if err := uc.repo.CreateAccount(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create account")
	}
	return ToAccountResponse(a, 0), nil
}

func (uc *financeUseCase) GetAccountByID(ctx context.Context, id uuid.UUID) (*AccountResponseDTO, error) {
	a, err := uc.repo.GetAccountByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get account")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Account not found")
	}
	balance, err := uc.accountBalance(ctx, a.ID, a.Type)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute account balance")
	}
	return ToAccountResponse(a, balance), nil
}

func (uc *financeUseCase) ListAccounts(ctx context.Context, query types.PaginationQuery) ([]AccountResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	accounts, total, err := uc.repo.ListAccounts(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list accounts")
	}

	sums, err := uc.repo.SumPostedByAccount(ctx, "", "")
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to compute account balances")
	}
	sumByID := make(map[uuid.UUID]domain.JournalActualByAccount, len(sums))
	for _, s := range sums {
		sumByID[s.AccountID] = s
	}

	result := make([]AccountResponseDTO, len(accounts))
	for i, a := range accounts {
		var balance float64
		if s, ok := sumByID[a.ID]; ok {
			if a.Type == "asset" || a.Type == "expense" {
				balance = s.TotalDebit - s.TotalCredit
			} else {
				balance = s.TotalCredit - s.TotalDebit
			}
		}
		result[i] = *ToAccountResponse(&a, balance)
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return result, meta, nil
}

func (uc *financeUseCase) UpdateAccount(ctx context.Context, id uuid.UUID, dto CreateAccountDTO) (*AccountResponseDTO, error) {
	a, err := uc.repo.GetAccountByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get account")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Account not found")
	}
	if dto.Name != "" {
		a.Name = dto.Name
	}
	if dto.Type != "" {
		a.Type = dto.Type
	}
	if dto.ParentID != nil {
		a.ParentID = dto.ParentID
	}
	if dto.IsActive != nil {
		a.IsActive = *dto.IsActive
	}
	if dto.IsCashBank != nil {
		a.IsCashBank = *dto.IsCashBank
	}
	if dto.IsHeader != nil {
		a.IsHeader = *dto.IsHeader
	}
	if strings.TrimSpace(dto.Currency) != "" {
		a.Currency = strings.ToUpper(strings.TrimSpace(dto.Currency))
	}
	if dto.Category != nil {
		c, err := validCategory(*dto.Category)
		if err != nil {
			return nil, err
		}
		a.Category = c
	}
	if err := uc.repo.UpdateAccount(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update account")
	}
	balance, err := uc.accountBalance(ctx, a.ID, a.Type)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute account balance")
	}
	return ToAccountResponse(a, balance), nil
}

// Journal entries

func (uc *financeUseCase) CreateJournalEntry(ctx context.Context, dto CreateJournalEntryDTO) (*JournalEntryResponseDTO, error) {
	if len(dto.Lines) < 2 {
		return nil, apperrors.NewBadRequest("A journal entry requires at least two lines")
	}

	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load accounts")
	}
	byID := make(map[uuid.UUID]domain.Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}

	var totalDebit, totalCredit float64
	lines := make([]domain.JournalLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.AccountID == uuid.Nil {
			return nil, apperrors.NewBadRequest("Each journal line requires an accountId")
		}
		if acc, ok := byID[l.AccountID]; ok {
			if acc.IsHeader {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Akun %s (%s) adalah akun induk/header dan tidak dapat dijurnal", acc.Code, acc.Name))
			}
			if acc.Name != "" && !acc.IsActive {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Akun %s (%s) sedang nonaktif", acc.Code, acc.Name))
			}
		} else if len(accounts) > 0 {
			return nil, apperrors.NewBadRequest("Akun tidak ditemukan pada Daftar Akun")
		}
		if l.Debit < 0 || l.Credit < 0 {
			return nil, apperrors.NewBadRequest("Debit and credit amounts cannot be negative")
		}
		if l.Debit > 0 && l.Credit > 0 {
			return nil, apperrors.NewBadRequest("A journal line cannot have both debit and credit amounts")
		}
		curr := strings.ToUpper(strings.TrimSpace(l.Currency))
		if curr == "" {
			curr = "IDR"
		}
		rate := l.ExchangeRate
		if rate <= 0 {
			rate = 1
		}
		debitFC := l.DebitFC
		creditFC := l.CreditFC
		if debitFC == 0 && l.Debit > 0 && curr == "IDR" {
			debitFC = l.Debit
		}
		if creditFC == 0 && l.Credit > 0 && curr == "IDR" {
			creditFC = l.Credit
		}
		totalDebit += l.Debit
		totalCredit += l.Credit
		lines[i] = domain.JournalLine{
			AccountID:    l.AccountID,
			Debit:        round2(l.Debit),
			Credit:       round2(l.Credit),
			Currency:     curr,
			ExchangeRate: rate,
			DebitFC:      round2(debitFC),
			CreditFC:     round2(creditFC),
			PartyType:    l.PartyType,
			PartyID:      l.PartyID,
			PartyName:    strings.TrimSpace(l.PartyName),
			Description:  l.Description,
		}
	}

	if math.Abs(totalDebit-totalCredit) > 0.005 {
		return nil, apperrors.NewBadRequest(fmt.Sprintf("Total debit (%.2f) must equal total credit (%.2f)", totalDebit, totalCredit))
	}

	date := strings.TrimSpace(dto.Date)
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	if !validDate(date) {
		return nil, apperrors.NewBadRequest("Tanggal jurnal harus YYYY-MM-DD")
	}

	if dto.AutoPost {
		if err := EnsurePeriodOpen(ctx, uc.repo, date); err != nil {
			return nil, err
		}
	}

	jType := strings.ToUpper(strings.TrimSpace(dto.JournalType))
	if jType == "" {
		jType = "JM"
	}
	entryNumber := strings.TrimSpace(dto.EntryNumber)
	if entryNumber == "" {
		var err error
		entryNumber, err = docseq.Next(ctx, uc.repo, jType, date)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate journal entry number")
		}
	}
	period := ""
	if len(date) >= 7 {
		period = date[:7]
	}

	status := "draft"
	var postedAt *time.Time
	var postedBy string
	actorEmail := actor.EmailFrom(ctx)
	if dto.AutoPost {
		now := time.Now()
		status = "posted"
		postedAt = &now
		postedBy = actorEmail
	}

	je := &domain.JournalEntry{
		EntryNumber:    entryNumber,
		VoucherNumber:  strings.TrimSpace(dto.VoucherNumber),
		Date:           date,
		Period:         period,
		JournalType:    jType,
		Memo:           dto.Memo,
		ReferenceNo:    strings.TrimSpace(dto.ReferenceNo),
		SourceDoc:      dto.SourceDoc,
		SourceType:     "manual",
		Status:         status,
		PostedAt:       postedAt,
		PostedBy:       postedBy,
		CreatedByEmail: actorEmail,
		Lines:          lines,
	}

	if err := uc.repo.CreateJournalEntry(ctx, je); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create journal entry")
	}
	return uc.enrichJournalResponse(ctx, je), nil
}

func (uc *financeUseCase) enrichJournalResponse(ctx context.Context, je *domain.JournalEntry) *JournalEntryResponseDTO {
	dto := ToJournalEntryResponse(je)
	if dto == nil || len(dto.Lines) == 0 {
		return dto
	}
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return dto
	}
	byID := make(map[uuid.UUID]domain.Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	for i := range dto.Lines {
		if a, ok := byID[dto.Lines[i].AccountID]; ok {
			dto.Lines[i].AccountCode = a.Code
			dto.Lines[i].AccountName = a.Name
		}
	}
	return dto
}

func (uc *financeUseCase) GetJournalEntryByID(ctx context.Context, id uuid.UUID) (*JournalEntryResponseDTO, error) {
	je, err := uc.repo.GetJournalEntryByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get journal entry")
	}
	if je == nil {
		return nil, apperrors.NewNotFound("Journal entry not found")
	}
	return uc.enrichJournalResponse(ctx, je), nil
}

func (uc *financeUseCase) ListJournalEntries(ctx context.Context, query types.PaginationQuery) ([]JournalEntryResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	entries, total, err := uc.repo.ListJournalEntries(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list journal entries")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return uc.enrichJournalResponseList(ctx, entries), meta, nil
}

func (uc *financeUseCase) ListJournalEntriesFiltered(ctx context.Context, f domain.JournalFilter) ([]JournalEntryResponseDTO, types.PaginationMeta, error) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.PerPage <= 0 {
		f.PerPage = 20
	}
	if err := checkDateRange(f.From, f.To); err != nil {
		return nil, types.PaginationMeta{}, err
	}
	if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
		entries, total, err := er.ListJournalEntriesFiltered(ctx, f)
		if err != nil {
			return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list journal entries")
		}
		meta := types.NewPaginationMeta(total, f.Page, f.PerPage)
		return uc.enrichJournalResponseList(ctx, entries), meta, nil
	}
	return uc.ListJournalEntries(ctx, types.PaginationQuery{Page: f.Page, PerPage: f.PerPage, Search: f.Search})
}

func (uc *financeUseCase) enrichJournalResponseList(ctx context.Context, entries []domain.JournalEntry) []JournalEntryResponseDTO {
	out := ToJournalEntryResponseList(entries)
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return out
	}
	byID := make(map[uuid.UUID]domain.Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	for i := range out {
		for j := range out[i].Lines {
			if a, ok := byID[out[i].Lines[j].AccountID]; ok {
				out[i].Lines[j].AccountCode = a.Code
				out[i].Lines[j].AccountName = a.Name
			}
		}
	}
	return out
}

func (uc *financeUseCase) UpdateJournalVoucherNumber(ctx context.Context, id uuid.UUID, voucherNumber string) (*JournalEntryResponseDTO, error) {
	je, err := uc.repo.GetJournalEntryByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get journal entry")
	}
	if je == nil {
		return nil, apperrors.NewNotFound("Journal entry not found")
	}
	if err := EnsurePeriodOpen(ctx, uc.repo, je.Date); err != nil {
		return nil, err
	}
	ext, ok := uc.repo.(domain.ExtendedJournalVoucherRepository)
	if !ok {
		return nil, apperrors.NewInternal(nil, "Voucher number update unavailable")
	}
	vn := strings.TrimSpace(voucherNumber)
	if err := ext.UpdateJournalVoucherNumber(ctx, id, vn); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update voucher number")
	}
	je.VoucherNumber = vn
	return uc.enrichJournalResponse(ctx, je), nil
}

// DeleteDraftJournalEntry removes a journal entry that is still in draft status.
func (uc *financeUseCase) DeleteDraftJournalEntry(ctx context.Context, id uuid.UUID) error {
	je, err := uc.repo.GetJournalEntryByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal mengambil data jurnal")
	}
	if je == nil {
		return apperrors.NewNotFound("Jurnal tidak ditemukan")
	}
	if strings.ToLower(strings.TrimSpace(je.Status)) != "draft" {
		return apperrors.NewConflict("Jurnal yang sudah diposting atau dibalik tidak dapat dihapus")
	}
	ext, ok := uc.repo.(domain.ExtendedJournalVoucherRepository)
	if !ok {
		return apperrors.NewInternal(nil, "DeleteJournalEntry tidak tersedia")
	}
	if err := ext.DeleteJournalEntry(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus draft jurnal")
	}
	return nil
}

func (uc *financeUseCase) PostJournalEntry(ctx context.Context, id uuid.UUID) (*JournalEntryResponseDTO, error) {
	je, err := uc.repo.GetJournalEntryByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get journal entry")
	}
	if je == nil {
		return nil, apperrors.NewNotFound("Journal entry not found")
	}
	if je.Status == "posted" {
		return nil, apperrors.NewConflict("Journal entry is already posted")
	}
	if err := EnsurePeriodOpen(ctx, uc.repo, je.Date); err != nil {
		return nil, err
	}

	var totalDebit, totalCredit float64
	for _, l := range je.Lines {
		totalDebit += l.Debit
		totalCredit += l.Credit
	}
	if math.Abs(totalDebit-totalCredit) > 0.005 {
		return nil, apperrors.NewBadRequest("Cannot post an unbalanced journal entry")
	}

	now := time.Now()
	je.Status = "posted"
	je.PostedAt = &now
	je.PostedBy = actor.EmailFrom(ctx)
	if err := uc.repo.UpdateJournalEntry(ctx, je); err != nil {
		if err2 := uc.repo.UpdateJournalEntryStatus(ctx, id, "posted"); err2 != nil {
			return nil, apperrors.NewInternal(err2, "Failed to post journal entry")
		}
	}
	return uc.enrichJournalResponse(ctx, je), nil
}

// SetJournalReferenceNo fills in the "Nomor Bukti" of any journal, posted or
// automatic ones included: it is an annotation and never affects the ledger.
func (uc *financeUseCase) SetJournalReferenceNo(ctx context.Context, id uuid.UUID, referenceNo string) (*JournalEntryResponseDTO, error) {
	referenceNo = strings.TrimSpace(referenceNo)
	if len([]rune(referenceNo)) > 100 {
		return nil, apperrors.NewBadRequest("Nomor bukti maksimal 100 karakter")
	}
	je, err := uc.repo.GetJournalEntryByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get journal entry")
	}
	if je == nil {
		return nil, apperrors.NewNotFound("Journal entry not found")
	}
	je.ReferenceNo = referenceNo
	if err := uc.repo.UpdateJournalEntry(ctx, je); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update journal entry")
	}
	return uc.enrichJournalResponse(ctx, je), nil
}

// ReverseJournalEntry creates a new balancing journal entry that reverses a posted one.
// Posted entries are immutable; reversal is the only supported correction mechanism.
func (uc *financeUseCase) ReverseJournalEntry(ctx context.Context, id uuid.UUID) (*JournalEntryResponseDTO, error) {
	original, err := uc.repo.GetJournalEntryByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get journal entry")
	}
	if original == nil {
		return nil, apperrors.NewNotFound("Journal entry not found")
	}
	if original.Status != "posted" {
		return nil, apperrors.NewBadRequest("Only posted journal entries can be reversed")
	}
	if original.ReversedByID != nil {
		return nil, apperrors.NewConflict("Jurnal ini sudah pernah dibalik sebelumnya")
	}
	if original.ReversalOfID != nil {
		return nil, apperrors.NewBadRequest("Jurnal pembalik tidak dapat dibalik ulang")
	}

	revDate := time.Now().Format("2006-01-02")
	if err := EnsurePeriodOpen(ctx, uc.repo, revDate); err != nil {
		return nil, err
	}

	lines := make([]domain.JournalLine, len(original.Lines))
	for i, l := range original.Lines {
		lines[i] = domain.JournalLine{
			AccountID:    l.AccountID,
			Debit:        l.Credit,
			Credit:       l.Debit,
			Currency:     l.Currency,
			ExchangeRate: l.ExchangeRate,
			DebitFC:      l.CreditFC,
			CreditFC:     l.DebitFC,
			PartyType:    l.PartyType,
			PartyID:      l.PartyID,
			PartyName:    l.PartyName,
			Description:  fmt.Sprintf("Reversal of %s: %s", original.EntryNumber, l.Description),
		}
	}

	now := time.Now()
	revOf := original.ID
	actorEmail := actor.EmailFrom(ctx)
	reversal := &domain.JournalEntry{
		EntryNumber:    fmt.Sprintf("%s-REV", original.EntryNumber),
		Date:           revDate,
		Period:         revDate[:7],
		JournalType:    original.JournalType,
		Memo:           fmt.Sprintf("Reversal of %s", original.EntryNumber),
		SourceDoc:      original.EntryNumber,
		SourceType:     "reversal",
		ReversalOfID:   &revOf,
		Status:         "posted",
		PostedAt:       &now,
		PostedBy:       actorEmail,
		CreatedByEmail: actorEmail,
		Lines:          lines,
	}

	if err := uc.repo.CreateJournalEntry(ctx, reversal); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create reversing journal entry")
	}
	if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
		_ = er.MarkJournalEntryReversed(ctx, original.ID, reversal.ID)
	}
	return uc.enrichJournalResponse(ctx, reversal), nil
}

func (uc *financeUseCase) MemorialJournals(ctx context.Context, from, to string) ([]JournalEntryResponseDTO, error) {
	if err := checkDateRange(from, to); err != nil {
		return nil, err
	}
	entries, err := uc.repo.ListPostedJournalEntries(ctx, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load journal entries")
	}

	var memorials []JournalEntryResponseDTO
	for _, je := range entries {
		if !strings.HasPrefix(je.EntryNumber, "AUTO-") {
			memorials = append(memorials, *ToJournalEntryResponse(&je))
		}
	}
	if memorials == nil {
		memorials = []JournalEntryResponseDTO{}
	}
	return memorials, nil
}

// Payables

func (uc *financeUseCase) CreatePayable(ctx context.Context, dto CreatePayableDTO) (*PayableResponseDTO, error) {
	if dto.VendorName == "" || dto.TotalInvoice <= 0 {
		return nil, apperrors.NewBadRequest("Vendor name and a positive total invoice amount are required")
	}
	invoiceNo := dto.InvoiceNo
	if invoiceNo == "" {
		var err error
		invoiceNo, err = docseq.Next(ctx, uc.repo, "BILL", dto.IssueDate)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate payable invoice number")
		}
	}
	p := &domain.Payable{
		SupplierID:   dto.SupplierID,
		VendorName:   dto.VendorName,
		InvoiceNo:    invoiceNo,
		IssueDate:    dto.IssueDate,
		DueDate:      dto.DueDate,
		TotalInvoice: dto.TotalInvoice,
		PaymentTerms: dto.PaymentTerms,
		Status:       "pending",
	}
	if err := uc.repo.CreatePayable(ctx, p); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create payable")
	}
	return ToPayableResponse(p), nil
}

func (uc *financeUseCase) GetPayableByID(ctx context.Context, id uuid.UUID) (*PayableResponseDTO, error) {
	p, err := uc.repo.GetPayableByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get payable")
	}
	if p == nil {
		return nil, apperrors.NewNotFound("Payable not found")
	}
	return ToPayableResponse(p), nil
}

func (uc *financeUseCase) ListPayables(ctx context.Context, query types.PaginationQuery) ([]PayableResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListPayables(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list payables")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToPayableResponseList(items), meta, nil
}

func (uc *financeUseCase) RecordPayablePayment(ctx context.Context, id uuid.UUID, dto RecordPaymentDTO) (*PayableResponseDTO, error) {
	if dto.Amount <= 0 {
		return nil, apperrors.NewBadRequest("Payment amount must be positive")
	}
	p, err := uc.repo.GetPayableByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get payable")
	}
	if p == nil {
		return nil, apperrors.NewNotFound("Payable not found")
	}
	if p.SourceDoc != "" && !strings.HasPrefix(p.SourceDoc, "credit-note:") {
		return nil, apperrors.NewConflict("This payable comes from a purchase invoice; record the payment on that invoice instead")
	}
	if dto.Amount > p.TotalInvoice-p.PaidAmount+0.005 {
		return nil, apperrors.NewBadRequest("Payment amount exceeds outstanding balance")
	}
	payDate := strings.TrimSpace(dto.Date)
	if payDate == "" {
		payDate = time.Now().Format("2006-01-02")
	}
	if err := EnsurePeriodOpen(ctx, uc.repo, payDate); err != nil {
		return nil, err
	}

	newPaid := round2(p.PaidAmount + dto.Amount)
	sourceDoc := fmt.Sprintf("payable-payment:%s:%.2f", p.ID.String(), newPaid)
	if dto.CashBankAccountID != nil && *dto.CashBankAccountID != uuid.Nil && uc.acctResolver != nil {
		svc := NewCashBankService(uc.repo, uc.acctResolver, uc.rateProvider)
		if _, err := svc.RecordFromSource(ctx, SourceCashBankInput{
			Type:              "payment",
			Date:              payDate,
			CashBankAccountID: *dto.CashBankAccountID,
			SourceDoc:         sourceDoc,
			SourceType:        "payable",
			SourceID:          p.ID,
			SourceNo:          p.InvoiceNo,
			PartyType:         "supplier",
			PartyID:           p.SupplierID,
			PartyName:         p.VendorName,
			CounterAccount:    AccountPayable,
			Description:       "Pelunasan hutang " + p.InvoiceNo,
			PaymentMethod:     dto.PaymentMethod,
			ReferenceNo:       dto.ReferenceNo,
			AmountFC:          dto.Amount,
			AmountIDR:         dto.AmountIDR,
			ExchangeRate:      dto.ExchangeRate,
			CounterAmountIDR:  dto.Amount,
		}); err != nil {
			return nil, err
		}
	} else {
		_ = NewLedgerPoster(uc.repo).PostEntryOn(ctx, payDate, sourceDoc, "Pelunasan hutang "+p.InvoiceNo, []LedgerLine{
			{AccountCode: AccountPayable, Debit: dto.Amount, PartyType: "supplier", PartyID: p.SupplierID, PartyName: p.VendorName, Description: p.InvoiceNo},
			{AccountCode: AccountCash, Credit: dto.Amount, Description: p.VendorName},
		})
	}

	p.PaidAmount = newPaid
	p.Status = paymentStatus(p.TotalInvoice, p.PaidAmount, p.DueDate)
	if err := uc.repo.UpdatePayable(ctx, p); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to record payment")
	}
	return ToPayableResponse(p), nil
}

func (uc *financeUseCase) APAgingReport(ctx context.Context) (*AgingReportDTO, error) {
	items, err := uc.repo.ListAllPayables(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to build AP aging report")
	}
	return buildAgingReport(items, func(p domain.Payable) (string, float64, string) {
		return p.InvoiceNo, p.TotalInvoice - p.PaidAmount, p.DueDate
	}), nil
}

// Receivables

func (uc *financeUseCase) CreateReceivable(ctx context.Context, dto CreateReceivableDTO) (*ReceivableResponseDTO, error) {
	if dto.CustomerName == "" || dto.TotalInvoice <= 0 {
		return nil, apperrors.NewBadRequest("Customer name and a positive total invoice amount are required")
	}
	invoiceNo := dto.InvoiceNo
	if invoiceNo == "" {
		var err error
		invoiceNo, err = docseq.Next(ctx, uc.repo, "INV", dto.IssueDate)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to generate receivable invoice number")
		}
	}
	r := &domain.Receivable{
		CustomerID:   dto.CustomerID,
		CustomerName: dto.CustomerName,
		InvoiceNo:    invoiceNo,
		IssueDate:    dto.IssueDate,
		DueDate:      dto.DueDate,
		TotalInvoice: dto.TotalInvoice,
		Status:       "pending",
	}
	if err := uc.repo.CreateReceivable(ctx, r); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create receivable")
	}
	return ToReceivableResponse(r, time.Now()), nil
}

func (uc *financeUseCase) GetReceivableByID(ctx context.Context, id uuid.UUID) (*ReceivableResponseDTO, error) {
	r, err := uc.repo.GetReceivableByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get receivable")
	}
	if r == nil {
		return nil, apperrors.NewNotFound("Receivable not found")
	}
	return ToReceivableResponse(r, time.Now()), nil
}

func (uc *financeUseCase) ListReceivables(ctx context.Context, query types.PaginationQuery) ([]ReceivableResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListReceivables(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list receivables")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToReceivableResponseList(items, time.Now()), meta, nil
}

func (uc *financeUseCase) RecordReceivablePayment(ctx context.Context, id uuid.UUID, dto RecordPaymentDTO) (*ReceivableResponseDTO, error) {
	if dto.Amount <= 0 {
		return nil, apperrors.NewBadRequest("Payment amount must be positive")
	}
	r, err := uc.repo.GetReceivableByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get receivable")
	}
	if r == nil {
		return nil, apperrors.NewNotFound("Receivable not found")
	}
	if r.SourceDoc != "" && !strings.HasPrefix(r.SourceDoc, "debit-note:") {
		return nil, apperrors.NewConflict("This receivable comes from a sales invoice; record the payment on that invoice instead")
	}
	if dto.Amount > r.TotalInvoice-r.PaidAmount+0.005 {
		return nil, apperrors.NewBadRequest("Payment amount exceeds outstanding balance")
	}
	payDate := strings.TrimSpace(dto.Date)
	if payDate == "" {
		payDate = time.Now().Format("2006-01-02")
	}
	if err := EnsurePeriodOpen(ctx, uc.repo, payDate); err != nil {
		return nil, err
	}

	newPaid := round2(r.PaidAmount + dto.Amount)
	sourceDoc := fmt.Sprintf("receivable-payment:%s:%.2f", r.ID.String(), newPaid)
	if dto.CashBankAccountID != nil && *dto.CashBankAccountID != uuid.Nil && uc.acctResolver != nil {
		svc := NewCashBankService(uc.repo, uc.acctResolver, uc.rateProvider)
		if _, err := svc.RecordFromSource(ctx, SourceCashBankInput{
			Type:              "receipt",
			Date:              payDate,
			CashBankAccountID: *dto.CashBankAccountID,
			SourceDoc:         sourceDoc,
			SourceType:        "receivable",
			SourceID:          r.ID,
			SourceNo:          r.InvoiceNo,
			PartyType:         "customer",
			PartyID:           r.CustomerID,
			PartyName:         r.CustomerName,
			CounterAccount:    AccountReceivble,
			Description:       "Pelunasan piutang " + r.InvoiceNo,
			PaymentMethod:     dto.PaymentMethod,
			ReferenceNo:       dto.ReferenceNo,
			AmountFC:          dto.Amount,
			AmountIDR:         dto.AmountIDR,
			ExchangeRate:      dto.ExchangeRate,
			CounterAmountIDR:  dto.Amount,
		}); err != nil {
			return nil, err
		}
	} else {
		_ = NewLedgerPoster(uc.repo).PostEntryOn(ctx, payDate, sourceDoc, "Pelunasan piutang "+r.InvoiceNo, []LedgerLine{
			{AccountCode: AccountCash, Debit: dto.Amount, Description: r.InvoiceNo},
			{AccountCode: AccountReceivble, Credit: dto.Amount, PartyType: "customer", PartyID: r.CustomerID, PartyName: r.CustomerName, Description: r.CustomerName},
		})
	}

	r.PaidAmount = newPaid
	r.Status = paymentStatus(r.TotalInvoice, r.PaidAmount, r.DueDate)
	if err := uc.repo.UpdateReceivable(ctx, r); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to record payment")
	}
	return ToReceivableResponse(r, time.Now()), nil
}

func (uc *financeUseCase) ARAgingReport(ctx context.Context) (*AgingReportDTO, error) {
	items, err := uc.repo.ListAllReceivables(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to build AR aging report")
	}
	return buildAgingReport(items, func(r domain.Receivable) (string, float64, string) {
		return r.InvoiceNo, r.TotalInvoice - r.PaidAmount, r.DueDate
	}), nil
}

// paymentStatus derives unpaid/partial/paid/overdue from amounts and due date
func paymentStatus(total, paid float64, dueDate string) string {
	if paid >= total {
		return "paid"
	}
	if paid > 0 {
		if due, err := time.Parse("2006-01-02", dueDate); err == nil && time.Now().After(due) {
			return "overdue"
		}
		return "partial"
	}
	if due, err := time.Parse("2006-01-02", dueDate); err == nil && time.Now().After(due) {
		return "overdue"
	}
	return "pending"
}

func buildAgingReport[T any](items []T, extract func(T) (string, float64, string)) *AgingReportDTO {
	buckets := map[string]float64{
		"Current (0-30 days)":   0,
		"Past Due (31-60 days)": 0,
		"Past Due (61-90 days)": 0,
		"Past Due (90+ days)":   0,
	}
	var total float64
	now := time.Now()
	for _, item := range items {
		_, outstanding, dueDate := extract(item)
		if outstanding <= 0 {
			continue
		}
		total += outstanding
		due, err := time.Parse("2006-01-02", dueDate)
		days := 0
		if err == nil {
			days = int(now.Sub(due).Hours() / 24)
		}
		switch {
		case days <= 30:
			buckets["Current (0-30 days)"] += outstanding
		case days <= 60:
			buckets["Past Due (31-60 days)"] += outstanding
		case days <= 90:
			buckets["Past Due (61-90 days)"] += outstanding
		default:
			buckets["Past Due (90+ days)"] += outstanding
		}
	}

	order := []string{"Current (0-30 days)", "Past Due (31-60 days)", "Past Due (61-90 days)", "Past Due (90+ days)"}
	result := make([]AgingBucketDTO, len(order))
	for i, b := range order {
		result[i] = AgingBucketDTO{Bucket: b, Amount: buckets[b]}
	}
	return &AgingReportDTO{AsOf: now.Format("2006-01-02"), Buckets: result, Total: total}
}

// Petty cash

func (uc *financeUseCase) CreatePettyCashFund(ctx context.Context, dto CreatePettyCashFundDTO) (*PettyCashFundResponseDTO, error) {
	if dto.BranchName == "" || dto.MaxFloat <= 0 {
		return nil, apperrors.NewBadRequest("Branch name and a positive max float are required")
	}
	f := &domain.PettyCashFund{
		BranchName:     dto.BranchName,
		Custodian:      dto.Custodian,
		MaxFloat:       dto.MaxFloat,
		CurrentBalance: dto.MaxFloat,
		Status:         "Sufficient",
	}
	if err := uc.repo.CreatePettyCashFund(ctx, f); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create petty cash fund")
	}
	return ToPettyCashFundResponse(f, 0, ""), nil
}

func (uc *financeUseCase) ListPettyCashFunds(ctx context.Context, query types.PaginationQuery) ([]PettyCashFundResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	funds, total, err := uc.repo.ListPettyCashFunds(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list petty cash funds")
	}

	result := make([]PettyCashFundResponseDTO, len(funds))
	for i, f := range funds {
		txs, err := uc.repo.ListPettyCashTransactions(ctx, f.ID)
		if err != nil {
			return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list petty cash transactions")
		}
		spent, lastReplenished := summarizePettyCash(txs)
		result[i] = *ToPettyCashFundResponse(&f, spent, lastReplenished)
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return result, meta, nil
}

// summarizePettyCash only considers approved transactions - pending or
// rejected ones have not affected the fund balance yet (see
// CreatePettyCashTransaction/ApprovePettyCashTransaction) and should not be
// counted as spend or a replenishment.
func summarizePettyCash(txs []domain.PettyCashTransaction) (spentThisMonth float64, lastReplenished string) {
	now := time.Now()
	for _, t := range txs {
		if t.ApprovalStatus != "approved" {
			continue
		}
		txDate, err := time.Parse("2006-01-02", t.Date)
		if t.Type == "out" && err == nil && txDate.Year() == now.Year() && txDate.Month() == now.Month() {
			spentThisMonth += t.Amount
		}
		if t.Type == "in" && (lastReplenished == "" || t.Date > lastReplenished) {
			lastReplenished = t.Date
		}
	}
	return spentThisMonth, lastReplenished
}

// CreatePettyCashTransaction records a petty cash movement as pending -
// mirroring the Purchase Request approve/reject workflow (see
// modules/procurement/application/usecase.go), it does not touch the fund's
// balance until an authorized user explicitly approves it via
// ApprovePettyCashTransaction.
func (uc *financeUseCase) CreatePettyCashTransaction(ctx context.Context, fundID uuid.UUID, dto PettyCashTransactionDTO) (*PettyCashFundResponseDTO, error) {
	if dto.Type != "in" && dto.Type != "out" {
		return nil, apperrors.NewBadRequest("Transaction type must be 'in' or 'out'")
	}
	if dto.Amount <= 0 {
		return nil, apperrors.NewBadRequest("Transaction amount must be positive")
	}

	f, err := uc.repo.GetPettyCashFundByID(ctx, fundID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get petty cash fund")
	}
	if f == nil {
		return nil, apperrors.NewNotFound("Petty cash fund not found")
	}

	if dto.Type == "out" && dto.Amount > f.CurrentBalance {
		return nil, apperrors.NewBadRequest("Transaction amount exceeds current fund balance")
	}

	t := &domain.PettyCashTransaction{
		FundID:         fundID,
		Type:           dto.Type,
		Amount:         dto.Amount,
		Description:    dto.Description,
		Date:           time.Now().Format("2006-01-02"),
		ApprovalStatus: "pending",
		CreatedByEmail: actor.EmailFrom(ctx),
	}
	if err := uc.repo.CreatePettyCashTransaction(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to record petty cash transaction")
	}

	txs, err := uc.repo.ListPettyCashTransactions(ctx, fundID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list petty cash transactions")
	}
	spent, lastReplenished := summarizePettyCash(txs)
	return ToPettyCashFundResponse(f, spent, lastReplenished), nil
}

// transitionPettyCashTransaction loads the fund and its pending transaction,
// applies `apply` (which mutates the fund's balance/status for an approval,
// or does nothing for a rejection), persists both, and returns the refreshed
// fund summary.
func (uc *financeUseCase) transitionPettyCashTransaction(ctx context.Context, fundID, txID uuid.UUID, newStatus string, apply func(f *domain.PettyCashFund, t *domain.PettyCashTransaction)) (*PettyCashFundResponseDTO, error) {
	f, err := uc.repo.GetPettyCashFundByID(ctx, fundID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get petty cash fund")
	}
	if f == nil {
		return nil, apperrors.NewNotFound("Petty cash fund not found")
	}

	t, err := uc.repo.GetPettyCashTransactionByID(ctx, txID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get petty cash transaction")
	}
	if t == nil || t.FundID != fundID {
		return nil, apperrors.NewNotFound("Petty cash transaction not found")
	}
	if t.ApprovalStatus != "pending" {
		return nil, apperrors.NewConflict("Only pending petty cash transactions can be " + newStatus)
	}

	if newStatus == "approved" {
		if err := sod.ForbidSelfApproval(ctx, t.CreatedByEmail); err != nil {
			return nil, err
		}
	}

	apply(f, t)
	t.ApprovalStatus = newStatus

	if err := uc.repo.UpdatePettyCashTransaction(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update petty cash transaction")
	}
	if err := uc.repo.UpdatePettyCashFund(ctx, f); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update petty cash fund balance")
	}

	txs, err := uc.repo.ListPettyCashTransactions(ctx, fundID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list petty cash transactions")
	}
	spent, lastReplenished := summarizePettyCash(txs)
	return ToPettyCashFundResponse(f, spent, lastReplenished), nil
}

// ApprovePettyCashTransaction approves a pending transaction and applies its
// effect on the fund balance for the first time.
func (uc *financeUseCase) ApprovePettyCashTransaction(ctx context.Context, fundID, txID uuid.UUID) (*PettyCashFundResponseDTO, error) {
	return uc.transitionPettyCashTransaction(ctx, fundID, txID, "approved", func(f *domain.PettyCashFund, t *domain.PettyCashTransaction) {
		if t.Type == "in" {
			f.CurrentBalance += t.Amount
		} else {
			f.CurrentBalance -= t.Amount
		}
		f.Status = "Sufficient"
		if f.MaxFloat > 0 && f.CurrentBalance < f.MaxFloat*0.2 {
			f.Status = "Low Balance"
		}
	})
}

// RejectPettyCashTransaction rejects a pending transaction. The fund balance
// was never touched at creation time, so rejecting it is a no-op on the
// fund itself.
func (uc *financeUseCase) RejectPettyCashTransaction(ctx context.Context, fundID, txID uuid.UUID) (*PettyCashFundResponseDTO, error) {
	return uc.transitionPettyCashTransaction(ctx, fundID, txID, "rejected", func(f *domain.PettyCashFund, t *domain.PettyCashTransaction) {})
}

func (uc *financeUseCase) ListPettyCashTransactions(ctx context.Context, fundID uuid.UUID) ([]domain.PettyCashTransaction, error) {
	f, err := uc.repo.GetPettyCashFundByID(ctx, fundID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get petty cash fund")
	}
	if f == nil {
		return nil, apperrors.NewNotFound("Petty cash fund not found")
	}
	txs, err := uc.repo.ListPettyCashTransactions(ctx, fundID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list petty cash transactions")
	}
	return txs, nil
}

// Budgets

func (uc *financeUseCase) CreateBudget(ctx context.Context, dto CreateBudgetDTO) (*BudgetResponseDTO, error) {
	if dto.Department == "" || dto.AccountCategory == "" || dto.Period == "" || dto.AllocatedBudget <= 0 {
		return nil, apperrors.NewBadRequest("Department, account category, period and a positive allocated budget are required")
	}
	if !ValidBudgetPeriod(dto.Period) {
		return nil, apperrors.NewBadRequest("Period must be YYYY-MM")
	}
	b := &domain.Budget{
		Department:      dto.Department,
		AccountCategory: dto.AccountCategory,
		AccountID:       dto.AccountID,
		Period:          dto.Period,
		AllocatedBudget: dto.AllocatedBudget,
	}
	if dup, err := uc.budgetExists(ctx, *b, uuid.Nil); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to check existing budgets")
	} else if dup {
		return nil, apperrors.NewConflict("A budget for this department, account and month already exists")
	}
	if err := uc.repo.CreateBudget(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create budget")
	}
	actual, err := uc.budgetActual(ctx, b)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute budget actuals")
	}
	return ToBudgetResponse(b, actual), nil
}

func (uc *financeUseCase) budgetActual(ctx context.Context, b *domain.Budget) (float64, error) {
	if b.AccountID == nil {
		return 0, nil
	}
	from := b.Period + "-01"
	periodStart, err := time.Parse("2006-01-02", from)
	if err != nil {
		return 0, nil
	}
	to := periodStart.AddDate(0, 1, -1).Format("2006-01-02")

	var sums []domain.JournalActualByAccount
	if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
		sums, err = er.SumPostedByAccountExcludingType(ctx, from, to, "CL")
	} else {
		sums, err = uc.repo.SumPostedByAccount(ctx, from, to)
	}
	if err != nil {
		return 0, err
	}
	for _, s := range sums {
		if s.AccountID == *b.AccountID {
			return s.TotalDebit - s.TotalCredit, nil
		}
	}
	return 0, nil
}

func (uc *financeUseCase) ListBudgets(ctx context.Context, query types.PaginationQuery) ([]BudgetResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	budgets, total, err := uc.repo.ListBudgets(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list budgets")
	}

	result := make([]BudgetResponseDTO, len(budgets))
	for i, b := range budgets {
		actual, err := uc.budgetActual(ctx, &b)
		if err != nil {
			return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to compute budget actuals")
		}
		result[i] = *ToBudgetResponse(&b, actual)
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return result, meta, nil
}

// Reports

func (uc *financeUseCase) TrialBalance(ctx context.Context, asOf string) (*TrialBalanceDTO, error) {
	return uc.TrialBalancePeriod(ctx, "", asOf, false)
}

func (uc *financeUseCase) TrialBalancePeriod(ctx context.Context, from, to string, includeZero bool) (*TrialBalanceDTO, error) {
	if err := checkDateRange(from, to); err != nil {
		return nil, err
	}
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list accounts")
	}

	var openSums []domain.JournalActualByAccount
	if from != "" {
		prevDay := prevDateString(from)
		openSums, err = uc.repo.SumPostedByAccount(ctx, "", prevDay)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Failed to compute opening totals")
		}
	}
	openByID := make(map[uuid.UUID]domain.JournalActualByAccount, len(openSums))
	for _, s := range openSums {
		openByID[s.AccountID] = s
	}

	var mutSums []domain.JournalActualByAccount
	if from != "" {
		if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
			mutSums, err = er.SumPostedByAccountExcludingType(ctx, from, to, "CL")
		} else {
			mutSums, err = uc.repo.SumPostedByAccount(ctx, from, to)
		}
	} else {
		mutSums, err = uc.repo.SumPostedByAccount(ctx, "", to)
	}
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute posted totals")
	}
	mutByID := make(map[uuid.UUID]domain.JournalActualByAccount, len(mutSums))
	for _, s := range mutSums {
		mutByID[s.AccountID] = s
	}

	splitNorm := func(accType string, dr, cr float64) (outDr, outCr float64) {
		net := round2(dr - cr)
		if accType == "asset" || accType == "expense" {
			if net >= 0 {
				return net, 0
			}
			return 0, -net
		}
		if net <= 0 {
			return 0, -net
		}
		return net, 0
	}

	var lines []TrialBalanceLineDTO
	var totOpenDr, totOpenCr, totMutDr, totMutCr, totCloseDr, totCloseCr float64
	for _, a := range accounts {
		op := openByID[a.ID]
		mu := mutByID[a.ID]
		hasActivity := (op.TotalDebit != 0 || op.TotalCredit != 0 || mu.TotalDebit != 0 || mu.TotalCredit != 0)
		if !hasActivity && !includeZero {
			continue
		}
		if a.IsHeader && !hasActivity {
			continue
		}

		openDr, openCr := splitNorm(a.Type, op.TotalDebit, op.TotalCredit)
		mutDr := round2(mu.TotalDebit)
		mutCr := round2(mu.TotalCredit)

		var closeDr, closeCr float64
		if from != "" {
			closeDr, closeCr = splitNorm(a.Type, op.TotalDebit+mu.TotalDebit, op.TotalCredit+mu.TotalCredit)
		} else {
			closeDr, closeCr = splitNorm(a.Type, mu.TotalDebit, mu.TotalCredit)
			mutDr, mutCr = closeDr, closeCr
		}

		if !includeZero && openDr == 0 && openCr == 0 && mutDr == 0 && mutCr == 0 && closeDr == 0 && closeCr == 0 {
			continue
		}
		totOpenDr += openDr
		totOpenCr += openCr
		totMutDr += mutDr
		totMutCr += mutCr
		totCloseDr += closeDr
		totCloseCr += closeCr

		lines = append(lines, TrialBalanceLineDTO{
			AccountID:      a.ID,
			AccountCode:    a.Code,
			AccountName:    a.Name,
			AccountType:    a.Type,
			OpeningDebit:   openDr,
			OpeningCredit:  openCr,
			MutationDebit:  mutDr,
			MutationCredit: mutCr,
			ClosingDebit:   closeDr,
			ClosingCredit:  closeCr,
			Debit:          closeDr,
			Credit:         closeCr,
		})
	}

	asOf := to
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	totOpenDr, totOpenCr = round2(totOpenDr), round2(totOpenCr)
	totMutDr, totMutCr = round2(totMutDr), round2(totMutCr)
	totCloseDr, totCloseCr = round2(totCloseDr), round2(totCloseCr)
	return &TrialBalanceDTO{
		From:                from,
		To:                  to,
		AsOf:                asOf,
		Lines:               lines,
		TotalOpeningDebit:   totOpenDr,
		TotalOpeningCredit:  totOpenCr,
		TotalMutationDebit:  totMutDr,
		TotalMutationCredit: totMutCr,
		TotalClosingDebit:   totCloseDr,
		TotalClosingCredit:  totCloseCr,
		TotalDebit:          totCloseDr,
		TotalCredit:         totCloseCr,
		IsBalanced:          math.Abs(totCloseDr-totCloseCr) <= 0.01,
	}, nil
}

func prevDateString(dateStr string) string {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return dateStr
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

func (uc *financeUseCase) ProfitAndLoss(ctx context.Context, from, to string) (*ProfitLossDTO, error) {
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list accounts")
	}
	var sums []domain.JournalActualByAccount
	if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
		sums, err = er.SumPostedByAccountExcludingType(ctx, from, to, "CL")
	} else {
		sums, err = uc.repo.SumPostedByAccount(ctx, from, to)
	}
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute posted totals")
	}
	sumByID := make(map[uuid.UUID]domain.JournalActualByAccount, len(sums))
	for _, s := range sums {
		sumByID[s.AccountID] = s
	}

	var revenue, cogs, expense float64
	var revenueLines, cogsLines, expenseLines []ProfitLossLineDTO
	lines := []ProfitLossLineDTO{}
	for _, a := range accounts {
		s, ok := sumByID[a.ID]
		if !ok {
			continue
		}
		var amt float64
		section := "revenue"
		switch a.Type {
		case "revenue":
			amt = round2(s.TotalCredit - s.TotalDebit)
			revenue += amt
			if amt != 0 {
				revenueLines = append(revenueLines, ProfitLossLineDTO{AccountID: a.ID, AccountCode: a.Code, AccountName: a.Name, Code: a.Code, Name: a.Name, Section: section, Amount: amt})
			}
		case "expense":
			amt = round2(s.TotalDebit - s.TotalCredit)
			section = ClassifyAccount(a)
			if section == CategoryCOGS {
				cogs += amt
				if amt != 0 {
					cogsLines = append(cogsLines, ProfitLossLineDTO{AccountID: a.ID, AccountCode: a.Code, AccountName: a.Name, Code: a.Code, Name: a.Name, Section: section, Amount: amt})
				}
			} else {
				expense += amt
				if amt != 0 {
					expenseLines = append(expenseLines, ProfitLossLineDTO{AccountID: a.ID, AccountCode: a.Code, AccountName: a.Name, Code: a.Code, Name: a.Name, Section: section, Amount: amt})
				}
			}
		default:
			continue
		}
		if amt != 0 {
			lines = append(lines, ProfitLossLineDTO{AccountID: a.ID, AccountCode: a.Code, AccountName: a.Name, Code: a.Code, Name: a.Name, Section: section, Amount: amt})
		}
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].Code < lines[j].Code })

	pct := func(val float64) float64 {
		if revenue == 0 {
			return 0
		}
		return round2((val / revenue) * 100)
	}
	for i := range revenueLines {
		revenueLines[i].Percentage = pct(revenueLines[i].Amount)
	}
	for i := range cogsLines {
		cogsLines[i].Percentage = pct(cogsLines[i].Amount)
	}
	for i := range expenseLines {
		expenseLines[i].Percentage = pct(expenseLines[i].Amount)
	}
	for i := range lines {
		lines[i].Percentage = pct(lines[i].Amount)
	}

	grossProfit := round2(revenue - cogs)
	netProfit := round2(revenue - cogs - expense)
	return &ProfitLossDTO{
		From: from, To: to,
		Revenue: round2(revenue), CostOfGoodsSold: round2(cogs), OperatingExpense: round2(expense),
		GrossProfit: grossProfit, NetProfit: netProfit,
		COGSPct:             pct(cogs),
		GrossMarginPct:      pct(grossProfit),
		OperatingExpensePct: pct(expense),
		NetMarginPct:        pct(netProfit),
		RevenueLines:        revenueLines,
		COGSLines:           cogsLines,
		ExpenseLines:        expenseLines,
		Lines:               lines,
	}, nil
}

func (uc *financeUseCase) BalanceSheet(ctx context.Context, asOf string) (*BalanceSheetDTO, error) {
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list accounts")
	}
	sums, err := uc.repo.SumPostedByAccount(ctx, "", asOf)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute posted totals")
	}
	sumByID := make(map[uuid.UUID]domain.JournalActualByAccount, len(sums))
	for _, s := range sums {
		sumByID[s.AccountID] = s
	}

	var assets, liabilities, equity, earnings float64
	for _, a := range accounts {
		s, ok := sumByID[a.ID]
		if !ok {
			continue
		}
		switch a.Type {
		case "asset":
			assets += s.TotalDebit - s.TotalCredit
		case "liability":
			liabilities += s.TotalCredit - s.TotalDebit
		case "equity":
			equity += s.TotalCredit - s.TotalDebit
		// Revenue and expense accounts are not on the balance sheet themselves;
		// their cumulative net (retained earnings) is what keeps it in balance.
		case "revenue":
			earnings += s.TotalCredit - s.TotalDebit
		case "expense":
			earnings -= s.TotalDebit - s.TotalCredit
		}
	}

	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	return &BalanceSheetDTO{
		AsOf: asOf, Assets: assets, Liabilities: liabilities, Equity: equity, RetainedEarnings: earnings,
		TotalLiabEq: liabilities + equity + earnings,
	}, nil
}

// isCashAccount reports whether an account holds cash or bank balances.
func isCashAccount(a domain.Account) bool {
	return (a.IsCashBank || (a.Type == "asset" && strings.HasPrefix(a.Code, "10"))) && !a.IsHeader
}

func (uc *financeUseCase) CashFlow(ctx context.Context, from, to string) (*CashFlowDTO, error) {
	accounts, err := uc.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list accounts")
	}

	// Only cash and bank accounts (codes 1000-1099) count as cash. Treating every
	// asset as cash would report receivables and inventory movements as inflows.
	var cashAccountIDs []uuid.UUID
	for _, a := range accounts {
		if isCashAccount(a) {
			cashAccountIDs = append(cashAccountIDs, a.ID)
		}
	}

	var sums []domain.JournalActualByAccount
	if er, ok := uc.repo.(domain.ExtendedJournalRepository); ok {
		sums, err = er.SumPostedByAccountExcludingType(ctx, from, to, "CL")
	} else {
		sums, err = uc.repo.SumPostedByAccount(ctx, from, to)
	}
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to compute posted totals")
	}
	cashSet := make(map[uuid.UUID]bool, len(cashAccountIDs))
	for _, id := range cashAccountIDs {
		cashSet[id] = true
	}

	var cashIn, cashOut float64
	for _, s := range sums {
		if !cashSet[s.AccountID] {
			continue
		}
		cashIn += s.TotalDebit
		cashOut += s.TotalCredit
	}

	return &CashFlowDTO{
		From: from, To: to, CashInflow: cashIn, CashOutflow: cashOut, NetCashFlow: cashIn - cashOut,
	}, nil
}

// SeedInitialData populates a minimal chart of accounts on first boot
func (uc *financeUseCase) SeedInitialData(ctx context.Context) error {
	if pr, ok := uc.repo.(domain.PeriodRepository); ok {
		existingP, _ := pr.GetAccountingPeriod(ctx, DefaultCutoffPeriod)
		if existingP == nil {
			_ = pr.UpsertAccountingPeriod(ctx, &domain.AccountingPeriod{
				Period:        DefaultCutoffPeriod,
				FiscalYear:    2026,
				Status:        "open",
				IsCutoffStart: false,
			})
		}
	}

	count, err := uc.repo.CountAccounts(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	tVal := true
	accounts := []CreateAccountDTO{
		{Code: "1000", Name: "Cash and Cash Equivalents", Type: "asset", IsCashBank: &tVal},
		{Code: "1100", Name: "Accounts Receivable", Type: "asset"},
		{Code: "1200", Name: "Inventory", Type: "asset"},
		{Code: "1300", Name: "Supplier Advances", Type: "asset"},
		{Code: "2000", Name: "Accounts Payable", Type: "liability"},
		{Code: "3000", Name: "Owner's Equity", Type: "equity"},
		{Code: "4000", Name: "Sales Revenue", Type: "revenue"},
		{Code: "5000", Name: "Operating Expenses", Type: "expense"},
	}
	for _, a := range accounts {
		_, _ = uc.CreateAccount(ctx, a)
	}
	return nil
}
