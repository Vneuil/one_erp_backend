package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type fullFinanceStubRepo struct {
	accounts     []domain.Account
	entries      []*domain.JournalEntry
	vouchers     []*domain.CashVoucher
	transfers    map[uuid.UUID]*domain.CashBankTransfer
	notes        map[uuid.UUID]*domain.DebitCreditNote
	otherParties map[uuid.UUID]*domain.OtherParty
	periods      map[string]*domain.AccountingPeriod
	periodLogs   []domain.AccountingPeriodLog
	receivables  map[string]*domain.Receivable
	payables     map[string]*domain.Payable
}

func newFullFinanceStubRepo() *fullFinanceStubRepo {
	r := &fullFinanceStubRepo{
		transfers:    map[uuid.UUID]*domain.CashBankTransfer{},
		notes:        map[uuid.UUID]*domain.DebitCreditNote{},
		otherParties: map[uuid.UUID]*domain.OtherParty{},
		periods:      map[string]*domain.AccountingPeriod{},
		receivables:  map[string]*domain.Receivable{},
		payables:     map[string]*domain.Payable{},
	}
	defaults := []domain.Account{
		{Code: "1000", Name: "Cash", Type: "asset", IsActive: true, IsCashBank: true, Currency: "IDR"},
		{Code: "1010", Name: "Kas Operasional", Type: "asset", IsActive: true, IsCashBank: true, Currency: "IDR"},
		{Code: "1070", Name: "Mandiri USD", Type: "asset", IsActive: true, IsCashBank: true, Currency: "USD"},
		{Code: "1100", Name: "Accounts Receivable", Type: "asset", IsActive: true, Currency: "IDR"},
		{Code: "1400", Name: "Piutang Karyawan", Type: "asset", IsActive: true, Currency: "IDR"},
		{Code: "2000", Name: "Accounts Payable", Type: "liability", IsActive: true, Currency: "IDR"},
		{Code: "2150", Name: "Uang Muka Penjualan", Type: "liability", IsActive: true, Currency: "IDR"},
		{Code: "2600", Name: "Hutang Pihak Terkait", Type: "liability", IsActive: true, Currency: "IDR"},
		{Code: "3050", Name: "Ekuitas Saldo Awal", Type: "equity", IsActive: true, Currency: "IDR"},
		{Code: "3200", Name: "Laba Ditahan", Type: "equity", IsActive: true, Currency: "IDR"},
		{Code: "4000", Name: "Sales Revenue", Type: "revenue", IsActive: true, Currency: "IDR"},
		{Code: "4100", Name: "Potongan Penjualan", Type: "revenue", IsActive: true, Currency: "IDR"},
		{Code: "4310", Name: "Laba Selisih Kurs", Type: "revenue", IsActive: true, Currency: "IDR"},
		{Code: "5000", Name: "Operating Expenses", Type: "expense", IsActive: true, Currency: "IDR"},
		{Code: "5910", Name: "Rugi Selisih Kurs", Type: "expense", IsActive: true, Currency: "IDR"},
		{Code: "5920", Name: "Biaya Administrasi Bank", Type: "expense", IsActive: true, Currency: "IDR"},
	}
	for _, a := range defaults {
		a.ID = uuid.New()
		r.accounts = append(r.accounts, a)
	}
	return r
}

func (r *fullFinanceStubRepo) ListAllAccounts(context.Context) ([]domain.Account, error) {
	return r.accounts, nil
}
func (r *fullFinanceStubRepo) CreateAccount(_ context.Context, a *domain.Account) error {
	a.ID = uuid.New()
	r.accounts = append(r.accounts, *a)
	return nil
}
func (r *fullFinanceStubRepo) GetAccountByID(_ context.Context, id uuid.UUID) (*domain.Account, error) {
	for i := range r.accounts {
		if r.accounts[i].ID == id {
			cp := r.accounts[i]
			return &cp, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) ListAccounts(context.Context, types.PaginationQuery) ([]domain.Account, int64, error) {
	return r.accounts, int64(len(r.accounts)), nil
}
func (r *fullFinanceStubRepo) UpdateAccount(_ context.Context, a *domain.Account) error {
	for i := range r.accounts {
		if r.accounts[i].ID == a.ID {
			r.accounts[i] = *a
		}
	}
	return nil
}
func (r *fullFinanceStubRepo) CountAccounts(context.Context) (int64, error) {
	return int64(len(r.accounts)), nil
}
func (r *fullFinanceStubRepo) CreateJournalEntry(_ context.Context, je *domain.JournalEntry) error {
	if je.ID == uuid.Nil {
		je.ID = uuid.New()
	}
	for i := range je.Lines {
		if je.Lines[i].ID == uuid.Nil {
			je.Lines[i].ID = uuid.New()
		}
		je.Lines[i].JournalEntryID = je.ID
	}
	r.entries = append(r.entries, je)
	return nil
}
func (r *fullFinanceStubRepo) GetJournalEntryByID(_ context.Context, id uuid.UUID) (*domain.JournalEntry, error) {
	for _, e := range r.entries {
		if e.ID == id {
			return e, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) GetJournalEntryBySourceDoc(_ context.Context, src string) (*domain.JournalEntry, error) {
	for _, e := range r.entries {
		if e.SourceDoc == src && src != "" {
			return e, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) SumDebitBySourceDocPrefix(_ context.Context, p string) (float64, error) {
	var sum float64
	for _, e := range r.entries {
		if strings.HasPrefix(e.SourceDoc, p) {
			for _, l := range e.Lines {
				sum += l.Debit
			}
		}
	}
	return sum, nil
}
func (r *fullFinanceStubRepo) ListJournalEntries(context.Context, types.PaginationQuery) ([]domain.JournalEntry, int64, error) {
	var out []domain.JournalEntry
	for _, e := range r.entries {
		out = append(out, *e)
	}
	return out, int64(len(out)), nil
}
func (r *fullFinanceStubRepo) ListPostedJournalEntries(_ context.Context, from, to string) ([]domain.JournalEntry, error) {
	var out []domain.JournalEntry
	for _, e := range r.entries {
		if e.Status == "posted" && (from == "" || e.Date >= from) && (to == "" || e.Date <= to) {
			out = append(out, *e)
		}
	}
	return out, nil
}
func (r *fullFinanceStubRepo) UpdateJournalEntryStatus(_ context.Context, id uuid.UUID, status string) error {
	for _, e := range r.entries {
		if e.ID == id {
			e.Status = status
		}
	}
	return nil
}
func (r *fullFinanceStubRepo) UpdateJournalEntry(_ context.Context, je *domain.JournalEntry) error {
	for i, e := range r.entries {
		if e.ID == je.ID {
			r.entries[i] = je
		}
	}
	return nil
}
func (r *fullFinanceStubRepo) CountJournalEntries(context.Context) (int64, error) {
	return int64(len(r.entries)), nil
}
func (r *fullFinanceStubRepo) SumPostedByAccount(ctx context.Context, from, to string) ([]domain.JournalActualByAccount, error) {
	return r.SumPostedByAccountExcludingType(ctx, from, to, "")
}
func (r *fullFinanceStubRepo) SumPostedByAccountExcludingType(_ context.Context, from, to, excludeType string) ([]domain.JournalActualByAccount, error) {
	agg := map[uuid.UUID]*domain.JournalActualByAccount{}
	for _, e := range r.entries {
		if e.Status != "posted" {
			continue
		}
		if excludeType != "" && e.JournalType == excludeType {
			continue
		}
		if from != "" && e.Date < from {
			continue
		}
		if to != "" && e.Date > to {
			continue
		}
		for _, l := range e.Lines {
			a := agg[l.AccountID]
			if a == nil {
				a = &domain.JournalActualByAccount{AccountID: l.AccountID}
				agg[l.AccountID] = a
			}
			a.TotalDebit += l.Debit
			a.TotalCredit += l.Credit
		}
	}
	var out []domain.JournalActualByAccount
	for _, v := range agg {
		out = append(out, *v)
	}
	return out, nil
}
func (r *fullFinanceStubRepo) ListJournalEntriesFiltered(_ context.Context, f domain.JournalFilter) ([]domain.JournalEntry, int64, error) {
	var out []domain.JournalEntry
	for _, e := range r.entries {
		if f.JournalType != "" && e.JournalType != f.JournalType {
			continue
		}
		if f.Status != "" && e.Status != f.Status {
			continue
		}
		out = append(out, *e)
	}
	return out, int64(len(out)), nil
}
func (r *fullFinanceStubRepo) ListPostedLines(ctx context.Context, from, to string, accountIDs []uuid.UUID) ([]domain.JournalLineDetail, error) {
	return r.ListPostedLinesFiltered(ctx, from, to, accountIDs, "", nil, "")
}
func (r *fullFinanceStubRepo) ListPostedLinesFiltered(_ context.Context, from, to string, accountIDs []uuid.UUID, partyType string, partyID *uuid.UUID, partyName string) ([]domain.JournalLineDetail, error) {
	wanted := map[uuid.UUID]bool{}
	for _, id := range accountIDs {
		wanted[id] = true
	}
	var out []domain.JournalLineDetail
	for _, e := range r.entries {
		if e.Status != "posted" {
			continue
		}
		if from != "" && e.Date < from {
			continue
		}
		if to != "" && e.Date > to {
			continue
		}
		for _, l := range e.Lines {
			if accountIDs != nil && !wanted[l.AccountID] {
				continue
			}
			if partyType != "" && l.PartyType != partyType {
				continue
			}
			if partyID != nil && (l.PartyID == nil || *l.PartyID != *partyID) {
				continue
			}
			if partyName != "" && !strings.EqualFold(l.PartyName, partyName) {
				continue
			}
			out = append(out, domain.JournalLineDetail{
				JournalEntryID: e.ID, AccountID: l.AccountID, Date: e.Date, EntryNumber: e.EntryNumber,
				JournalType: e.JournalType, Memo: e.Memo, SourceDoc: e.SourceDoc, SourceType: e.SourceType,
				SourceID: e.SourceID, Description: l.Description, Currency: l.Currency, ExchangeRate: l.ExchangeRate,
				Debit: l.Debit, Credit: l.Credit, DebitFC: l.DebitFC, CreditFC: l.CreditFC,
				PartyType: l.PartyType, PartyID: l.PartyID, PartyName: l.PartyName,
			})
		}
	}
	return out, nil
}
func (r *fullFinanceStubRepo) MarkJournalEntryReversed(_ context.Context, origID, revID uuid.UUID) error {
	for _, e := range r.entries {
		if e.ID == origID {
			e.ReversedByID = &revID
		}
	}
	return nil
}

// Vouchers
func (r *fullFinanceStubRepo) CreateCashVoucher(_ context.Context, v *domain.CashVoucher) error {
	if v.ID == uuid.Nil {
		v.ID = uuid.New()
	}
	r.vouchers = append(r.vouchers, v)
	return nil
}
func (r *fullFinanceStubRepo) UpdateCashVoucher(_ context.Context, v *domain.CashVoucher) error {
	for i := range r.vouchers {
		if r.vouchers[i].ID == v.ID {
			r.vouchers[i] = v
		}
	}
	return nil
}
func (r *fullFinanceStubRepo) VoidCashVoucher(context.Context, *domain.CashVoucher) error { return nil }
func (r *fullFinanceStubRepo) GetCashVoucherByID(_ context.Context, id uuid.UUID) (*domain.CashVoucher, error) {
	for _, v := range r.vouchers {
		if v.ID == id {
			return v, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) ListCashVouchers(_ context.Context, typ, from, to string) ([]domain.CashVoucher, error) {
	var out []domain.CashVoucher
	for _, v := range r.vouchers {
		if typ != "" && v.Type != typ {
			continue
		}
		if from != "" && v.Date < from {
			continue
		}
		if to != "" && v.Date > to {
			continue
		}
		out = append(out, *v)
	}
	return out, nil
}
func (r *fullFinanceStubRepo) CountCashVouchers(context.Context, string, string) (int64, error) {
	return int64(len(r.vouchers)), nil
}
func (r *fullFinanceStubRepo) ListCashVouchersFiltered(_ context.Context, f domain.CashVoucherFilter) ([]domain.CashVoucher, error) {
	var out []domain.CashVoucher
	for _, v := range r.vouchers {
		if f.Type != "" && v.Type != f.Type {
			continue
		}
		if f.Kind != "" && v.Kind != f.Kind {
			continue
		}
		if f.Status != "" && v.Status != f.Status {
			continue
		}
		out = append(out, *v)
	}
	return out, nil
}
func (r *fullFinanceStubRepo) ListCashVouchersBySource(_ context.Context, st string, sid uuid.UUID) ([]domain.CashVoucher, error) {
	var out []domain.CashVoucher
	for _, v := range r.vouchers {
		if v.SourceType == st && v.SourceID != nil && *v.SourceID == sid {
			out = append(out, *v)
		}
	}
	return out, nil
}
func (r *fullFinanceStubRepo) GetCashVoucherBySourceDoc(_ context.Context, sd string) (*domain.CashVoucher, error) {
	for _, v := range r.vouchers {
		if v.SourceDoc == sd {
			return v, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) SaveCashVoucherFull(_ context.Context, v *domain.CashVoucher) error {
	return r.UpdateCashVoucher(context.Background(), v)
}
func (r *fullFinanceStubRepo) DeleteCashVoucher(_ context.Context, id uuid.UUID) error {
	for i, v := range r.vouchers {
		if v.ID == id {
			r.vouchers = append(r.vouchers[:i], r.vouchers[i+1:]...)
			break
		}
	}
	return nil
}

// Periods
func (r *fullFinanceStubRepo) GetAccountingPeriod(_ context.Context, period string) (*domain.AccountingPeriod, error) {
	if p, ok := r.periods[period]; ok {
		cp := *p
		return &cp, nil
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) GetCutoffPeriod(context.Context) (*domain.AccountingPeriod, error) {
	for _, p := range r.periods {
		if p.IsCutoffStart {
			cp := *p
			return &cp, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) ListAccountingPeriods(_ context.Context, year int) ([]domain.AccountingPeriod, error) {
	var out []domain.AccountingPeriod
	for _, p := range r.periods {
		if year == 0 || p.FiscalYear == year {
			out = append(out, *p)
		}
	}
	return out, nil
}
func (r *fullFinanceStubRepo) UpsertAccountingPeriod(_ context.Context, p *domain.AccountingPeriod) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	cp := *p
	r.periods[p.Period] = &cp
	return nil
}
func (r *fullFinanceStubRepo) CreateAccountingPeriodLog(_ context.Context, l *domain.AccountingPeriodLog) error {
	r.periodLogs = append(r.periodLogs, *l)
	return nil
}
func (r *fullFinanceStubRepo) ListAccountingPeriodLogs(_ context.Context, period string) ([]domain.AccountingPeriodLog, error) {
	var out []domain.AccountingPeriodLog
	for _, l := range r.periodLogs {
		if period == "" || l.Period == period {
			out = append(out, l)
		}
	}
	return out, nil
}
func (r *fullFinanceStubRepo) CountDraftDocsInPeriod(_ context.Context, period string) (int64, int64, int64, int64, error) {
	var dv, dn, dt, dm int64
	for _, v := range r.vouchers {
		if v.Status == "draft" && strings.HasPrefix(v.Date, period) {
			dv++
		}
	}
	for _, n := range r.notes {
		if n.Status == "draft" && strings.HasPrefix(n.Date, period) {
			dn++
		}
	}
	for _, t := range r.transfers {
		if t.Status == "draft" && strings.HasPrefix(t.Date, period) {
			dt++
		}
	}
	for _, e := range r.entries {
		if e.Status == "draft" && strings.HasPrefix(e.Date, period) {
			dm++
		}
	}
	return dv, dn, dt, dm, nil
}

// Transfers
func (r *fullFinanceStubRepo) CreateTransfer(_ context.Context, t *domain.CashBankTransfer) error {
	r.transfers[t.ID] = t
	return nil
}
func (r *fullFinanceStubRepo) UpdateTransfer(_ context.Context, t *domain.CashBankTransfer) error {
	r.transfers[t.ID] = t
	return nil
}
func (r *fullFinanceStubRepo) GetTransferByID(_ context.Context, id uuid.UUID) (*domain.CashBankTransfer, error) {
	return r.transfers[id], nil
}
func (r *fullFinanceStubRepo) ListTransfers(context.Context, string, string, string) ([]domain.CashBankTransfer, error) {
	var out []domain.CashBankTransfer
	for _, t := range r.transfers {
		out = append(out, *t)
	}
	return out, nil
}

// Other parties
func (r *fullFinanceStubRepo) CreateOtherParty(_ context.Context, p *domain.OtherParty) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	r.otherParties[p.ID] = p
	return nil
}
func (r *fullFinanceStubRepo) UpdateOtherParty(_ context.Context, p *domain.OtherParty) error {
	r.otherParties[p.ID] = p
	return nil
}
func (r *fullFinanceStubRepo) GetOtherPartyByID(_ context.Context, id uuid.UUID) (*domain.OtherParty, error) {
	return r.otherParties[id], nil
}
func (r *fullFinanceStubRepo) ListOtherParties(context.Context, string, string) ([]domain.OtherParty, error) {
	var out []domain.OtherParty
	for _, p := range r.otherParties {
		out = append(out, *p)
	}
	return out, nil
}
func (r *fullFinanceStubRepo) DeleteOtherParty(_ context.Context, id uuid.UUID) error {
	delete(r.otherParties, id)
	return nil
}

// Notes
func (r *fullFinanceStubRepo) CreateNote(_ context.Context, n *domain.DebitCreditNote) error {
	r.notes[n.ID] = n
	return nil
}
func (r *fullFinanceStubRepo) UpdateNote(_ context.Context, n *domain.DebitCreditNote) error {
	r.notes[n.ID] = n
	return nil
}
func (r *fullFinanceStubRepo) GetNoteByID(_ context.Context, id uuid.UUID) (*domain.DebitCreditNote, error) {
	return r.notes[id], nil
}
func (r *fullFinanceStubRepo) ListNotes(context.Context, domain.NoteFilter) ([]domain.DebitCreditNote, error) {
	var out []domain.DebitCreditNote
	for _, n := range r.notes {
		out = append(out, *n)
	}
	return out, nil
}

// Subledger & remaining FinanceRepository stubs
func (r *fullFinanceStubRepo) CreateReceivable(_ context.Context, rec *domain.Receivable) error {
	rec.ID = uuid.New()
	r.receivables[rec.SourceDoc] = rec
	return nil
}
func (r *fullFinanceStubRepo) GetReceivableByID(_ context.Context, id uuid.UUID) (*domain.Receivable, error) {
	for _, rec := range r.receivables {
		if rec.ID == id {
			return rec, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) GetReceivableBySourceDoc(_ context.Context, s string) (*domain.Receivable, error) {
	return r.receivables[s], nil
}
func (r *fullFinanceStubRepo) UpdateReceivable(_ context.Context, rec *domain.Receivable) error {
	r.receivables[rec.SourceDoc] = rec
	return nil
}
func (r *fullFinanceStubRepo) ListReceivables(context.Context, types.PaginationQuery) ([]domain.Receivable, int64, error) {
	return nil, 0, nil
}
func (r *fullFinanceStubRepo) ListAllReceivables(context.Context) ([]domain.Receivable, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) CountReceivables(context.Context) (int64, error) { return 0, nil }
func (r *fullFinanceStubRepo) CreatePayable(_ context.Context, p *domain.Payable) error {
	p.ID = uuid.New()
	r.payables[p.SourceDoc] = p
	return nil
}
func (r *fullFinanceStubRepo) GetPayableByID(_ context.Context, id uuid.UUID) (*domain.Payable, error) {
	for _, p := range r.payables {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, nil
}
func (r *fullFinanceStubRepo) GetPayableBySourceDoc(_ context.Context, s string) (*domain.Payable, error) {
	return r.payables[s], nil
}
func (r *fullFinanceStubRepo) UpdatePayable(_ context.Context, p *domain.Payable) error {
	r.payables[p.SourceDoc] = p
	return nil
}
func (r *fullFinanceStubRepo) ListPayables(context.Context, types.PaginationQuery) ([]domain.Payable, int64, error) {
	return nil, 0, nil
}
func (r *fullFinanceStubRepo) ListAllPayables(context.Context) ([]domain.Payable, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) CountPayables(context.Context) (int64, error) { return 0, nil }
func (r *fullFinanceStubRepo) CreateCashAdvance(context.Context, *domain.CashAdvance) error {
	return nil
}
func (r *fullFinanceStubRepo) UpdateCashAdvance(context.Context, *domain.CashAdvance) error {
	return nil
}
func (r *fullFinanceStubRepo) GetCashAdvanceByID(context.Context, uuid.UUID) (*domain.CashAdvance, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) ListCashAdvances(context.Context, string, string, string) ([]domain.CashAdvance, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) CountCashAdvances(context.Context, string) (int64, error) {
	return 0, nil
}
func (r *fullFinanceStubRepo) CountCashRequests(context.Context, string) (int64, error) {
	return 0, nil
}
func (r *fullFinanceStubRepo) ReplaceCashAdvancePlanLines(context.Context, uuid.UUID, []domain.CashAdvancePlanLine) error {
	return nil
}
func (r *fullFinanceStubRepo) ReplaceCashAdvanceSettlementLines(context.Context, uuid.UUID, []domain.CashAdvanceSettlementLine) error {
	return nil
}
func (r *fullFinanceStubRepo) CreateTempAdvance(context.Context, *domain.TempAdvance) error {
	return nil
}
func (r *fullFinanceStubRepo) GetTempAdvanceByID(context.Context, uuid.UUID) (*domain.TempAdvance, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) ListTempAdvances(context.Context, string, string, string) ([]domain.TempAdvance, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) CountTempAdvances(context.Context, string) (int64, error) {
	return 0, nil
}
func (r *fullFinanceStubRepo) SaveTempAdvanceState(context.Context, *domain.TempAdvance) error {
	return nil
}
func (r *fullFinanceStubRepo) SettleTempAdvance(context.Context, *domain.TempAdvance) error {
	return nil
}
func (r *fullFinanceStubRepo) CreateCapitalTransaction(context.Context, *domain.CapitalTransaction) error {
	return nil
}
func (r *fullFinanceStubRepo) UpdateCapitalTransaction(context.Context, *domain.CapitalTransaction) error {
	return nil
}
func (r *fullFinanceStubRepo) ListCapitalTransactions(context.Context, string, string) ([]domain.CapitalTransaction, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) CreateOtherIncome(context.Context, *domain.OtherIncome) error {
	return nil
}
func (r *fullFinanceStubRepo) UpdateOtherIncome(context.Context, *domain.OtherIncome) error {
	return nil
}
func (r *fullFinanceStubRepo) ListOtherIncome(context.Context, string, string) ([]domain.OtherIncome, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) CreatePettyCashFund(context.Context, *domain.PettyCashFund) error {
	return nil
}
func (r *fullFinanceStubRepo) GetPettyCashFundByID(context.Context, uuid.UUID) (*domain.PettyCashFund, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) ListPettyCashFunds(context.Context, types.PaginationQuery) ([]domain.PettyCashFund, int64, error) {
	return nil, 0, nil
}
func (r *fullFinanceStubRepo) UpdatePettyCashFund(context.Context, *domain.PettyCashFund) error {
	return nil
}
func (r *fullFinanceStubRepo) CountPettyCashFunds(context.Context) (int64, error) { return 0, nil }
func (r *fullFinanceStubRepo) CreatePettyCashTransaction(context.Context, *domain.PettyCashTransaction) error {
	return nil
}
func (r *fullFinanceStubRepo) ListPettyCashTransactions(context.Context, uuid.UUID) ([]domain.PettyCashTransaction, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) GetPettyCashTransactionByID(context.Context, uuid.UUID) (*domain.PettyCashTransaction, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) UpdatePettyCashTransaction(context.Context, *domain.PettyCashTransaction) error {
	return nil
}
func (r *fullFinanceStubRepo) CreateBudget(context.Context, *domain.Budget) error { return nil }
func (r *fullFinanceStubRepo) GetBudgetByID(context.Context, uuid.UUID) (*domain.Budget, error) {
	return nil, nil
}
func (r *fullFinanceStubRepo) ListBudgets(context.Context, types.PaginationQuery) ([]domain.Budget, int64, error) {
	return nil, 0, nil
}
func (r *fullFinanceStubRepo) UpdateBudget(context.Context, *domain.Budget) error       { return nil }
func (r *fullFinanceStubRepo) DeleteBudget(context.Context, uuid.UUID) (bool, error)    { return false, nil }
func (r *fullFinanceStubRepo) CountBudgets(context.Context) (int64, error)              { return 0, nil }

type stubAcctResolver struct {
	accounts map[uuid.UUID]ResolvedCashBankAccount
}

func (s *stubAcctResolver) ResolveAccount(_ context.Context, id uuid.UUID) (*ResolvedCashBankAccount, error) {
	a, ok := s.accounts[id]
	if !ok {
		return nil, nil
	}
	return &a, nil
}

type stubRateProvider struct{}

func (stubRateProvider) GetLatestRate(_ context.Context, code, _ string) (float64, error) {
	if code == "USD" {
		return 16000, nil
	}
	return 1, nil
}

type stubInvoiceAdjuster struct {
	ref      *InvoiceNoteRef
	credited float64
}

func (s *stubInvoiceAdjuster) GetInvoiceForNote(_ context.Context, invType string, id uuid.UUID) (*InvoiceNoteRef, error) {
	if s.ref != nil && s.ref.InvoiceID == id {
		cp := *s.ref
		cp.Outstanding -= s.credited
		return &cp, nil
	}
	return nil, nil
}
func (s *stubInvoiceAdjuster) ApplyNoteCredit(_ context.Context, _ string, _ uuid.UUID, amount float64) error {
	s.credited += amount
	return nil
}
func (s *stubInvoiceAdjuster) RevertNoteCredit(_ context.Context, _ string, _ uuid.UUID, amount float64) error {
	s.credited -= amount
	return nil
}

func TestPeriodPermissionsCutoffLockAndYearEndClosing(t *testing.T) {
	repo := newFullFinanceStubRepo()
	uc := NewFinanceUseCase(repo)

	staffCtx := actor.WithRoles(context.Background(), []string{"staff"})
	acctCtx := actor.WithRoles(context.Background(), []string{"staff", "Accounting"})
	finCtx := actor.WithRoles(context.Background(), []string{"staff", "Finance"})

	// Staff cannot activate cut-off or close/reopen periods
	if _, err := uc.ActivateCutoff(staffCtx, "2026-12"); err == nil {
		t.Fatal("staff must not activate cutoff")
	}
	if _, err := uc.ActivateCutoff(acctCtx, "2026-12"); err != nil {
		t.Fatal(err)
	}

	// Pre-cutoff date (< 2026-12) must be rejected by PeriodGuard
	poster := NewLedgerPoster(repo)
	if err := poster.PostEntryOn(acctCtx, "2026-11-30", "pre-cutoff", "Too early", []LedgerLine{
		{AccountCode: "1000", Debit: 100}, {AccountCode: "4000", Credit: 100},
	}); err == nil {
		t.Fatal("expected pre-cutoff date 2026-11-30 to be blocked")
	}

	// Post December revenue (1,000,000) & expense (300,000)
	if err := poster.PostEntryOn(acctCtx, "2026-12-15", "rev-12", "Sales Dec", []LedgerLine{
		{AccountCode: "1000", Debit: 1_000_000}, {AccountCode: "4000", Credit: 1_000_000},
	}); err != nil {
		t.Fatal(err)
	}
	if err := poster.PostEntryOn(acctCtx, "2026-12-20", "exp-12", "Expense Dec", []LedgerLine{
		{AccountCode: "5000", Debit: 300_000}, {AccountCode: "1000", Credit: 300_000},
	}); err != nil {
		t.Fatal(err)
	}

	// Close 2026-12 -> creates CL closing entry of 700,000 into 3200 Laba Ditahan
	closedP, err := uc.ClosePeriod(acctCtx, "2026-12", true)
	if err != nil {
		t.Fatal(err)
	}
	if closedP.Status != "closed" || closedP.ClosingJournalID == nil {
		t.Fatalf("expected closed period with closingJournalId, got %+v", closedP)
	}

	// Posting into closed 2026-12 must fail
	if err := poster.PostEntryOn(acctCtx, "2026-12-25", "late-dec", "Late", []LedgerLine{
		{AccountCode: "1000", Debit: 50}, {AccountCode: "4000", Credit: 50},
	}); err == nil {
		t.Fatal("expected closed period 2026-12 to block posting")
	}

	// December P&L and Trial Balance still show 1,000,000 revenue / 300,000 expense (CL excluded!)
	pl, err := uc.ProfitAndLoss(acctCtx, "2026-12-01", "2026-12-31")
	if err != nil || pl.NetProfit != 700_000 {
		t.Fatalf("expected NetProfit 700000 excluding CL, got %+v err=%v", pl, err)
	}
	var lineNet float64
	for _, l := range pl.Lines {
		if l.Section == "revenue" {
			lineNet += l.Amount
		} else {
			lineNet -= l.Amount
		}
	}
	if len(pl.Lines) == 0 || lineNet != pl.NetProfit {
		t.Fatalf("expected account lines to add up to NetProfit, got %+v", pl.Lines)
	}
	tb, err := uc.TrialBalancePeriod(acctCtx, "2026-12-01", "2026-12-31", false)
	if err != nil || !tb.IsBalanced {
		t.Fatalf("expected balanced Dec trial balance, got %+v err=%v", tb, err)
	}

	// January 2027 opening balance has 700,000 in 3200 Retained Earnings and 0 in 4000/5000!
	tbJan, err := uc.TrialBalancePeriod(acctCtx, "2027-01-01", "2027-01-31", false)
	if err != nil || !tbJan.IsBalanced {
		t.Fatalf("expected balanced Jan 2027 TB, got %+v err=%v", tbJan, err)
	}
	var retainedOpen float64
	for _, l := range tbJan.Lines {
		if l.AccountCode == "3200" {
			retainedOpen = l.OpeningCredit
		}
		if l.AccountCode == "4000" || l.AccountCode == "5000" {
			if l.OpeningDebit != 0 || l.OpeningCredit != 0 {
				t.Fatalf("revenue/expense should be zeroed at Jan 1 opening, got %+v", l)
			}
		}
	}
	if retainedOpen != 700_000 {
		t.Fatalf("expected 3200 opening credit 700000, got %v", retainedOpen)
	}

	// Finance role can reopen with a mandatory reason (and reverses CL closing entry)
	if _, err := uc.ReopenPeriod(staffCtx, "2026-12", "x"); err == nil {
		t.Fatal("staff must not reopen period")
	}
	reopened, err := uc.ReopenPeriod(finCtx, "2026-12", "Ada invoice susulan dari supplier")
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Status != "open" || reopened.ClosingJournalID != nil {
		t.Fatalf("expected reopened period, got %+v", reopened)
	}
	_ = time.Now()
}

func TestVouchersTransfersNotesAndPartyLedger(t *testing.T) {
	repo := newFullFinanceStubRepo()
	kasID := uuid.New()
	usdID := uuid.New()
	resolver := &stubAcctResolver{accounts: map[uuid.UUID]ResolvedCashBankAccount{
		kasID: {ID: kasID, Type: "cash", Name: "Kas Operasional", Currency: "IDR", VoucherPrefix: "KASOPS", GLAccountCode: "1010", IsActive: true},
		usdID: {ID: usdID, Type: "bank", Name: "Mandiri USD", Currency: "USD", VoucherPrefix: "MDRUSD", GLAccountCode: "1070", IsActive: true},
	}}
	invID := uuid.New()
	custID := uuid.New()
	adj := &stubInvoiceAdjuster{ref: &InvoiceNoteRef{
		InvoiceID: invID, InvoiceNumber: "INV-001", PartyID: &custID, PartyName: "PT Ekspor",
		Currency: "IDR", ExchangeRate: 1, Outstanding: 10_000_000,
	}}
	uc := NewFinanceUseCase(repo, WithAccountResolver(resolver), WithRateProvider(stubRateProvider{}), WithInvoiceAdjuster(adj))
	ctx := context.Background()

	// 1. Draft -> Post voucher with per-account numbering + Other Party (Bu Ela loan)
	ela, err := uc.CreateOtherParty(ctx, OtherPartyInput{Code: "ELA", Name: "Bu Ela", Category: "internal"})
	if err != nil {
		t.Fatal(err)
	}
	draftV, err := uc.CreateCashVoucher(ctx, CashVoucherInput{
		Type: "receipt", Date: "2026-12-03", CashBankAccountID: &kasID,
		PartyType: "other", PartyID: &ela.ID, PartyName: ela.Name,
		Description: "Dana talangan Bu Ela", SaveAsDraft: true,
		Lines: []CashVoucherLineInput{{AccountCode: "2600", Description: "Pinjaman internal", Amount: 5_000_000}},
	})
	if err != nil || draftV.Status != "draft" || draftV.Posted {
		t.Fatalf("expected draft voucher, got %+v err=%v", draftV, err)
	}
	postedV, err := uc.PostCashVoucher(ctx, draftV.ID)
	if err != nil {
		t.Fatal(err)
	}
	if postedV.Number != "KASOPS-KM-001-1226" || !postedV.Posted || postedV.Status != "posted" {
		t.Fatalf("unexpected posted voucher: %+v", postedV)
	}

	// Party ledger for Bu Ela shows credit 5,000,000
	pl, err := uc.GetPartyLedger(ctx, "other", &ela.ID, ela.Name, "2026-12-01", "2026-12-31")
	if err != nil || pl.ClosingBalance != -5_000_000 {
		t.Fatalf("expected Bu Ela credit balance -5,000,000, got %+v err=%v", pl, err)
	}

	// 2. Cross-currency Transfer: USD 1,000 @ 16,000 -> Kas IDR 16,100,000 (FX Gain 100,000) + fee 25,000
	trf, err := uc.CreateTransfer(ctx, CashBankTransferInput{
		Date: "2026-12-05", FromAccountID: usdID, ToAccountID: kasID,
		FromAmountFC: 1000, FromRate: 16000, ToAmountFC: 16_100_000, BankFeeIDR: 25_000,
		Description: "Tarik USD ke Kas",
	})
	if err != nil || trf.Status != "posted" || trf.Number != "TRF-001-1226" {
		t.Fatalf("unexpected transfer: %+v err=%v", trf, err)
	}

	// 3. Credit Note linked to Sales Invoice reduces CreditedAmount, VoidNote restores it
	note, err := uc.CreateNote(ctx, DebitCreditNoteInput{
		Type: "credit", Date: "2026-12-05", PartyType: "customer", PartyID: &custID, PartyName: "PT Ekspor",
		RefInvoiceType: "sales_invoice", RefInvoiceID: &invID, Description: "Potongan contoh barang",
		Lines: []NoteLineInput{{AccountCode: "4100", Description: "Potongan", Amount: 1_500_000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if note.Number != "NK-001-1226" || adj.credited != 1_500_000 {
		t.Fatalf("expected NK-001-1226 and credited 1,500,000, got %+v credited=%v", note, adj.credited)
	}
	if _, err := uc.VoidNote(ctx, note.ID, "Salah nominal"); err != nil {
		t.Fatal(err)
	}
	if adj.credited != 0 {
		t.Fatalf("expected credited restored to 0 after void, got %v", adj.credited)
	}
}
