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
	"github.com/google/uuid"
)

// Default chart-of-accounts codes used by automatic postings from other
// modules. They match the accounts created by SeedInitialData.
const (
	AccountCash                 = "1000"
	AccountReceivble            = "1100"
	AccountPayable              = "2000"
	AccountRevenue              = "4000"
	AccountExpense              = "5000"
	AccountInventory            = "1200"
	AccountSupplierAdvance      = "1300"
	AccountSalaryExpense        = "5100"
	AccountSalaryPayable        = "2100"
	AccountTaxPayable           = "2200"
	AccountPPh21Payable         = "2210"
	AccountPPh22Payable         = "2220"
	AccountPPh23Payable         = "2230"
	AccountCoopPayable          = "2300"
	AccountReimbursementPayable = "2400"
	AccountOwnerCapital         = "3000"
	AccountOwnerDrawings        = "3100"
	AccountSalesDiscount        = "4100"
	AccountAdditionalCharges    = "4200"
	AccountEMKLIncome           = "4210"
	AccountFreightIncome        = "4220"
	AccountTransportIncome      = "4230"
	AccountOtherIncome          = "4300"
	AccountRounding             = "5900"
	AccountSalesTaxPayable      = "2500"
	AccountCOGS                 = "5200"
	AccountDeliveryExpense      = "5300"
	AccountEMKLExpense          = "5310"
	AccountFreightExpense       = "5320"
	AccountTransportExpense     = "5330"
	AccountEmployeeAdvance      = "1400"
	AccountInputVAT             = "1600"
	AccountWIP                  = "1250"
	AccountScrapLoss            = "5500"
	AccountInventoryAdjustment  = "5510"
	AccountFixedAssets          = "1500"
	AccountAccumDepreciation    = "1590"
	AccountDepreciationExpense  = "5400"
	AccountDisposalLoss         = "5600"
	AccountTempAdvance          = "1410"
	AccountSalesReturns         = "4150"
	AccountLaborApplied         = "5410"
	AccountOverheadApplied      = "5420"
	AccountPurchaseReturns      = "5250"
	AccountSalesAdvance         = "2150"
	AccountRelatedPartyPayable  = "2600"
	AccountOpeningEquity        = "3050"
	AccountRetainedEarnings     = "3200"
	AccountFXGain               = "4310"
	AccountFXLoss               = "5910"
	AccountBankFee              = "5920"
)

// defaultAccounts are created on demand when an automatic posting needs a
// standard account the tenant's chart of accounts does not have yet.
var defaultAccounts = map[string]struct{ Name, Type string }{
	AccountCash:                 {"Cash and Cash Equivalents", "asset"},
	AccountReceivble:            {"Accounts Receivable", "asset"},
	AccountInventory:            {"Inventory", "asset"},
	AccountSupplierAdvance:      {"Supplier Advances", "asset"},
	AccountPayable:              {"Accounts Payable", "liability"},
	AccountRevenue:              {"Sales Revenue", "revenue"},
	AccountExpense:              {"Operating Expenses", "expense"},
	AccountSalaryExpense:        {"Salary Expense", "expense"},
	AccountSalaryPayable:        {"Salaries Payable", "liability"},
	AccountTaxPayable:           {"Income Tax Payable", "liability"},
	AccountPPh21Payable:         {"Hutang PPh 21", "liability"},
	AccountPPh22Payable:         {"Hutang PPh 22", "liability"},
	AccountPPh23Payable:         {"Hutang PPh 23", "liability"},
	AccountCoopPayable:          {"Cooperative Payable", "liability"},
	AccountReimbursementPayable: {"Reimbursements Payable", "liability"},
	AccountOwnerCapital:         {"Owner's Equity", "equity"},
	AccountOwnerDrawings:        {"Owner Drawings", "equity"},
	AccountSalesDiscount:        {"Sales Discounts", "revenue"},
	AccountAdditionalCharges:    {"Additional Charges Income", "revenue"},
	AccountEMKLIncome:           {"Pendapatan Biaya EMKL", "revenue"},
	AccountFreightIncome:        {"Pendapatan Biaya Freight Ekspor", "revenue"},
	AccountTransportIncome:      {"Pendapatan Biaya Transport / Trucking", "revenue"},
	AccountOtherIncome:          {"Other Income", "revenue"},
	AccountRounding:             {"Rounding Adjustment", "expense"},
	AccountSalesTaxPayable:      {"Sales Tax Payable", "liability"},
	AccountCOGS:                 {"Cost of Goods Sold", "expense"},
	AccountDeliveryExpense:      {"Delivery Expense", "expense"},
	AccountEMKLExpense:          {"Biaya EMKL & Kepabeanan", "expense"},
	AccountFreightExpense:       {"Biaya Freight Ekspor", "expense"},
	AccountTransportExpense:     {"Biaya Transport / Trucking", "expense"},
	AccountEmployeeAdvance:      {"Employee Advances", "asset"},
	AccountInputVAT:             {InputVATAccountName, "asset"},
	AccountWIP:                  {"Work in Process", "asset"},
	AccountScrapLoss:            {"Scrap Loss", "expense"},
	AccountInventoryAdjustment:  {"Inventory Adjustments", "expense"},
	AccountFixedAssets:          {"Fixed Assets", "asset"},
	AccountAccumDepreciation:    {"Accumulated Depreciation", "asset"},
	AccountDepreciationExpense:  {"Depreciation Expense", "expense"},
	AccountDisposalLoss:         {"Loss on Asset Disposal", "expense"},
	AccountTempAdvance:          {"Temporary Cash Advances (KBS)", "asset"},
	AccountSalesReturns:         {"Sales Returns", "revenue"},
	AccountLaborApplied:         {"Direct Labor Applied", "expense"},
	AccountOverheadApplied:      {"Manufacturing Overhead Applied", "expense"},
	AccountPurchaseReturns:      {"Purchase Returns", "expense"},
	AccountSalesAdvance:         {"Uang Muka Penjualan", "liability"},
	AccountRelatedPartyPayable:  {"Hutang Pihak Terkait / Dana Talangan", "liability"},
	AccountOpeningEquity:        {"Ekuitas Saldo Awal", "equity"},
	AccountRetainedEarnings:     {"Laba Ditahan", "equity"},
	AccountFXGain:               {"Laba Selisih Kurs", "revenue"},
	AccountFXLoss:               {"Rugi Selisih Kurs", "expense"},
	AccountBankFee:              {"Biaya Administrasi Bank", "expense"},
}

// LedgerLine is one side of an automatic posting, addressed by account code so
// callers outside finance never need account UUIDs.
type LedgerLine struct {
	AccountCode  string
	Debit        float64
	Credit       float64
	Currency     string
	ExchangeRate float64
	DebitFC      float64
	CreditFC     float64
	PartyType    string
	PartyID      *uuid.UUID
	PartyName    string
	Description  string
}

// DetailedLedgerEntry extends LedgerEntry with structured journal type,
// source linkage, and explicit entry numbering (used by vouchers, notes, transfers).
type DetailedLedgerEntry struct {
	Date        string
	EntryNumber string // optional explicit entry number; if empty, EntryPrefix is used with docseq
	EntryPrefix string // defaults to "AUTO"
	JournalType string
	SourceDoc   string
	SourceType  string
	SourceID    *uuid.UUID
	Memo        string
	Lines       []LedgerLine
}

// DetailedLedgerPoster posts structured journal entries and returns the created entry.
type DetailedLedgerPoster interface {
	PostDetailedEntry(ctx context.Context, e DetailedLedgerEntry) (*domain.JournalEntry, error)
}

// LedgerPoster lets other modules (sales, procurement, payroll, ...) record a
// balanced, already-posted journal entry in the general ledger.
type LedgerPoster interface {
	// PostEntry is idempotent on sourceDoc: posting the same sourceDoc twice
	// is a no-op, so retries never double-count.
	PostEntry(ctx context.Context, sourceDoc, memo string, lines []LedgerLine) error
	// PostEntryOn is PostEntry with an explicit entry date (YYYY-MM-DD),
	// used when back-filling historical documents. Empty means today.
	PostEntryOn(ctx context.Context, date, sourceDoc, memo string, lines []LedgerLine) error
	// PostedDebitTotal sums the debit side of every entry whose source doc
	// starts with prefix, so a back-fill can post only what is still missing.
	PostedDebitTotal(ctx context.Context, sourceDocPrefix string) (float64, error)
	// UpsertReceivable / UpsertPayable mirror a sales / purchase invoice into
	// the AR / AP sub-ledger (creating it, or refreshing amounts and status),
	// so the aging reports include invoices raised in other modules.
	UpsertReceivable(ctx context.Context, d SubledgerDoc) error
	UpsertPayable(ctx context.Context, d SubledgerDoc) error
	// ReverseEntry posts the mirror image of the entry booked under sourceDoc,
	// as reversalDoc dated date (empty = today). It reports false when there
	// was no such entry (nothing was posted), and is idempotent on reversalDoc.
	ReverseEntry(ctx context.Context, sourceDoc, reversalDoc, date, memo string) (bool, error)
}

// SubledgerDoc describes an invoice to mirror into the AR/AP sub-ledger.
// SourceDoc is the stable key of the originating document.
type SubledgerDoc struct {
	SourceDoc    string
	PartyID      *uuid.UUID
	PartyName    string
	DocNo        string
	IssueDate    string
	DueDate      string
	PaymentTerms string
	Total        float64
	Paid         float64
}

// LedgerEntry is a document-derived posting: builders in each module return
// one so live posting and back-fill share the same account mapping.
type LedgerEntry struct {
	SourceDoc string
	Memo      string
	Lines     []LedgerLine
}

type ledgerPoster struct {
	repo domain.FinanceRepository
}

func NewLedgerPoster(repo domain.FinanceRepository) LedgerPoster {
	return &ledgerPoster{repo: repo}
}

func newLedgerPosterInternal(repo domain.FinanceRepository) *ledgerPoster {
	return &ledgerPoster{repo: repo}
}

func (p *ledgerPoster) EnsureOpen(ctx context.Context, date string) error {
	return EnsurePeriodOpen(ctx, p.repo, date)
}

func inferJournalType(sourceDoc string) string {
	switch {
	case strings.HasPrefix(sourceDoc, "sales-invoice:"):
		return "SI"
	case strings.HasPrefix(sourceDoc, "purchase-invoice:"):
		return "PI"
	case strings.HasPrefix(sourceDoc, "sales-return:"):
		return "SR"
	case strings.HasPrefix(sourceDoc, "purchase-return:"):
		return "PR"
	case strings.HasPrefix(sourceDoc, "opening-"):
		return "OB"
	case strings.HasPrefix(sourceDoc, "year-end-close:"):
		return "CL"
	case strings.HasPrefix(sourceDoc, "debit-note:"):
		return "ND"
	case strings.HasPrefix(sourceDoc, "credit-note:"):
		return "NK"
	case strings.HasPrefix(sourceDoc, "transfer:"):
		return "TRF"
	default:
		return "AUTO"
	}
}

func (p *ledgerPoster) PostedDebitTotal(ctx context.Context, prefix string) (float64, error) {
	return p.repo.SumDebitBySourceDocPrefix(ctx, prefix)
}

func (p *ledgerPoster) PostEntry(ctx context.Context, sourceDoc, memo string, lines []LedgerLine) error {
	return p.PostEntryOn(ctx, "", sourceDoc, memo, lines)
}

func (p *ledgerPoster) PostEntryOn(ctx context.Context, date, sourceDoc, memo string, lines []LedgerLine) error {
	_, err := p.PostDetailedEntry(ctx, DetailedLedgerEntry{
		Date:        date,
		EntryPrefix: "AUTO",
		JournalType: inferJournalType(sourceDoc),
		SourceDoc:   sourceDoc,
		Memo:        memo,
		Lines:       lines,
	})
	return err
}

func (p *ledgerPoster) PostDetailedEntry(ctx context.Context, e DetailedLedgerEntry) (*domain.JournalEntry, error) {
	if e.SourceDoc == "" {
		return nil, fmt.Errorf("ledger: sourceDoc is required")
	}
	// Zero-amount lines carry no information; drop them so callers can pass
	// optional components (e.g. tax, cooperative deduction) unconditionally.
	nonZero := make([]LedgerLine, 0, len(e.Lines))
	for _, l := range e.Lines {
		if l.Debit != 0 || l.Credit != 0 {
			nonZero = append(nonZero, l)
		}
	}
	if len(nonZero) < 2 {
		return nil, fmt.Errorf("ledger: at least two non-zero lines are required")
	}

	existing, err := p.repo.GetJournalEntryBySourceDoc(ctx, e.SourceDoc)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	date := strings.TrimSpace(e.Date)
	now := time.Now()
	if date == "" {
		date = now.Format("2006-01-02")
	}
	if err := EnsurePeriodOpen(ctx, p.repo, date); err != nil {
		return nil, err
	}

	accounts, err := p.repo.ListAllAccounts(ctx)
	if err != nil {
		return nil, err
	}
	byCode := make(map[string]domain.Account, len(accounts))
	for _, a := range accounts {
		byCode[a.Code] = a
	}

	var debit, credit float64
	jl := make([]domain.JournalLine, 0, len(nonZero))
	for _, l := range nonZero {
		acc, ok := byCode[l.AccountCode]
		if !ok {
			def, known := defaultAccounts[l.AccountCode]
			if !known {
				return nil, fmt.Errorf("ledger: account %s not found in chart of accounts", l.AccountCode)
			}
			created := domain.Account{
				Code:       l.AccountCode,
				Name:       def.Name,
				Type:       def.Type,
				IsActive:   true,
				IsCashBank: l.AccountCode == AccountCash,
				Currency:   "IDR",
			}
			if err := p.repo.CreateAccount(ctx, &created); err != nil {
				return nil, err
			}
			acc = created
			byCode[l.AccountCode] = acc
		}
		if acc.IsHeader {
			return nil, fmt.Errorf("ledger: account %s (%s) is a header account and cannot be posted", acc.Code, acc.Name)
		}
		if acc.Name != "" && !acc.IsActive {
			return nil, fmt.Errorf("ledger: account %s (%s) is inactive", acc.Code, acc.Name)
		}
		curr := strings.TrimSpace(l.Currency)
		if curr == "" {
			curr = "IDR"
		}
		rate := l.ExchangeRate
		if rate <= 0 {
			rate = 1
		}
		debit += l.Debit
		credit += l.Credit
		jl = append(jl, domain.JournalLine{
			AccountID:    acc.ID,
			Debit:        l.Debit,
			Credit:       l.Credit,
			Currency:     curr,
			ExchangeRate: rate,
			DebitFC:      l.DebitFC,
			CreditFC:     l.CreditFC,
			PartyType:    l.PartyType,
			PartyID:      l.PartyID,
			PartyName:    l.PartyName,
			Description:  l.Description,
		})
	}
	if math.Abs(debit-credit) > 0.005 {
		return nil, fmt.Errorf("ledger: unbalanced entry (debit %.2f, credit %.2f)", debit, credit)
	}

	entryNo := strings.TrimSpace(e.EntryNumber)
	if entryNo == "" {
		prefix := strings.TrimSpace(e.EntryPrefix)
		if prefix == "" {
			prefix = "AUTO"
		}
		entryNo, err = docseq.Next(ctx, p.repo, prefix, date)
		if err != nil {
			return nil, err
		}
	}
	jType := strings.TrimSpace(e.JournalType)
	if jType == "" {
		jType = inferJournalType(e.SourceDoc)
	}
	period := ""
	if len(date) >= 7 {
		period = date[:7]
	}
	postedBy := actor.EmailFrom(ctx)
	je := &domain.JournalEntry{
		EntryNumber:    entryNo,
		Date:           date,
		Period:         period,
		JournalType:    jType,
		Memo:           e.Memo,
		SourceDoc:      e.SourceDoc,
		SourceType:     e.SourceType,
		SourceID:       e.SourceID,
		Status:         "posted",
		PostedAt:       &now,
		PostedBy:       postedBy,
		CreatedByEmail: postedBy,
		Lines:          jl,
	}
	if err := p.repo.CreateJournalEntry(ctx, je); err != nil {
		return nil, err
	}
	return je, nil
}

func (p *ledgerPoster) ReverseEntry(ctx context.Context, sourceDoc, reversalDoc, date, memo string) (bool, error) {
	if done, err := p.repo.GetJournalEntryBySourceDoc(ctx, reversalDoc); err != nil {
		return false, err
	} else if done != nil {
		return true, nil
	}
	head, err := p.repo.GetJournalEntryBySourceDoc(ctx, sourceDoc)
	if err != nil {
		return false, err
	}
	if head == nil {
		return false, nil
	}
	orig, err := p.repo.GetJournalEntryByID(ctx, head.ID)
	if err != nil {
		return false, err
	}
	if orig == nil || len(orig.Lines) == 0 {
		return false, nil
	}
	now := time.Now()
	if date == "" {
		date = now.Format("2006-01-02")
	}
	if err := EnsurePeriodOpen(ctx, p.repo, date); err != nil {
		return false, err
	}
	lines := make([]domain.JournalLine, len(orig.Lines))
	for i, l := range orig.Lines {
		desc := "Batal " + l.Description
		if len(desc) > 255 {
			r := []rune(desc)
			if len(r) > 255 {
				desc = string(r[:255])
			}
			for len(desc) > 255 {
				r = []rune(desc)
				desc = string(r[:len(r)-1])
			}
		}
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
			Description:  desc,
		}
	}
	entryNo, err := docseq.Next(ctx, p.repo, "AUTO", date)
	if err != nil {
		return false, err
	}
	period := ""
	if len(date) >= 7 {
		period = date[:7]
	}
	revOf := orig.ID
	postedBy := actor.EmailFrom(ctx)
	je := &domain.JournalEntry{
		EntryNumber:    entryNo,
		Date:           date,
		Period:         period,
		JournalType:    orig.JournalType,
		Memo:           memo,
		SourceDoc:      reversalDoc,
		SourceType:     orig.SourceType,
		SourceID:       orig.SourceID,
		ReversalOfID:   &revOf,
		Status:         "posted",
		PostedAt:       &now,
		PostedBy:       postedBy,
		CreatedByEmail: postedBy,
		Lines:          lines,
	}
	if err := p.repo.CreateJournalEntry(ctx, je); err != nil {
		return false, err
	}
	if er, ok := p.repo.(domain.ExtendedJournalRepository); ok {
		_ = er.MarkJournalEntryReversed(ctx, orig.ID, je.ID)
	}
	return true, nil
}

func (p *ledgerPoster) UpsertReceivable(ctx context.Context, d SubledgerDoc) error {
	if d.SourceDoc == "" {
		return fmt.Errorf("subledger: sourceDoc is required")
	}
	rec, err := p.repo.GetReceivableBySourceDoc(ctx, d.SourceDoc)
	if err != nil {
		return err
	}
	if rec == nil {
		rec = &domain.Receivable{SourceDoc: d.SourceDoc}
	}
	rec.CustomerID, rec.CustomerName, rec.InvoiceNo = d.PartyID, d.PartyName, d.DocNo
	rec.IssueDate, rec.DueDate = d.IssueDate, d.DueDate
	rec.PaymentTerms = d.PaymentTerms
	rec.TotalInvoice, rec.PaidAmount = d.Total, d.Paid
	rec.Status = paymentStatus(d.Total, d.Paid, d.DueDate)
	if rec.ID == uuid.Nil {
		return p.repo.CreateReceivable(ctx, rec)
	}
	return p.repo.UpdateReceivable(ctx, rec)
}

func (p *ledgerPoster) UpsertPayable(ctx context.Context, d SubledgerDoc) error {
	if d.SourceDoc == "" {
		return fmt.Errorf("subledger: sourceDoc is required")
	}
	pay, err := p.repo.GetPayableBySourceDoc(ctx, d.SourceDoc)
	if err != nil {
		return err
	}
	if pay == nil {
		pay = &domain.Payable{SourceDoc: d.SourceDoc}
	}
	pay.SupplierID, pay.VendorName, pay.InvoiceNo = d.PartyID, d.PartyName, d.DocNo
	pay.IssueDate, pay.DueDate = d.IssueDate, d.DueDate
	pay.PaymentTerms = d.PaymentTerms
	pay.TotalInvoice, pay.PaidAmount = d.Total, d.Paid
	pay.Status = paymentStatus(d.Total, d.Paid, d.DueDate)
	if pay.ID == uuid.Nil {
		return p.repo.CreatePayable(ctx, pay)
	}
	return p.repo.UpdatePayable(ctx, pay)
}
