package application

import (
	"time"

	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/google/uuid"
)

// Accounts

type CreateAccountDTO struct {
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	ParentID   *uuid.UUID `json:"parentId,omitempty"`
	IsActive   *bool      `json:"isActive,omitempty"`
	IsCashBank *bool      `json:"isCashBank,omitempty"`
	IsHeader   *bool      `json:"isHeader,omitempty"`
	Currency   string     `json:"currency,omitempty"`
	// Category: marketing | admin_general | non_operating (optional).
	Category *string `json:"category,omitempty"`
}

type AccountResponseDTO struct {
	ID         uuid.UUID  `json:"id"`
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	ParentID   *uuid.UUID `json:"parentId,omitempty"`
	IsActive   bool       `json:"isActive"`
	IsCashBank bool       `json:"isCashBank"`
	IsHeader   bool       `json:"isHeader"`
	Category   string     `json:"category"`
	Balance    float64    `json:"balance"`
	Currency   string     `json:"currency"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"createdAt"`
}

func ToAccountResponse(a *domain.Account, balance float64) *AccountResponseDTO {
	if a == nil {
		return nil
	}
	status := "inactive"
	if a.IsActive {
		status = "active"
	}
	currency := a.Currency
	if currency == "" {
		currency = "IDR"
	}
	return &AccountResponseDTO{
		ID:         a.ID,
		Code:       a.Code,
		Name:       a.Name,
		Type:       a.Type,
		ParentID:   a.ParentID,
		IsActive:   a.IsActive,
		IsCashBank: a.IsCashBank,
		IsHeader:   a.IsHeader,
		Category:   ClassifyAccount(*a),
		Balance:    balance,
		Currency:   currency,
		Status:     status,
		CreatedAt:  a.CreatedAt,
	}
}

// Journal entries

type JournalLineDTO struct {
	AccountID    uuid.UUID  `json:"accountId"`
	Debit        float64    `json:"debit"`
	Credit       float64    `json:"credit"`
	Currency     string     `json:"currency,omitempty"`
	ExchangeRate float64    `json:"exchangeRate,omitempty"`
	DebitFC      float64    `json:"debitFc,omitempty"`
	CreditFC     float64    `json:"creditFc,omitempty"`
	PartyType    string     `json:"partyType,omitempty"`
	PartyID      *uuid.UUID `json:"partyId,omitempty"`
	PartyName    string     `json:"partyName,omitempty"`
	Description  string     `json:"description"`
}

type CreateJournalEntryDTO struct {
	EntryNumber   string           `json:"entryNumber"`
	VoucherNumber string           `json:"voucherNumber,omitempty"`
	Date          string           `json:"date"`
	Memo          string           `json:"memo"`
	ReferenceNo   string           `json:"referenceNo,omitempty"`
	SourceDoc     string           `json:"sourceDoc"`
	JournalType   string           `json:"journalType,omitempty"`
	AutoPost      bool             `json:"autoPost,omitempty"`
	Lines         []JournalLineDTO `json:"lines"`
}

type JournalLineResponseDTO struct {
	ID           uuid.UUID  `json:"id"`
	AccountID    uuid.UUID  `json:"accountId"`
	AccountCode  string     `json:"accountCode,omitempty"`
	AccountName  string     `json:"accountName,omitempty"`
	Debit        float64    `json:"debit"`
	Credit       float64    `json:"credit"`
	Currency     string     `json:"currency,omitempty"`
	ExchangeRate float64    `json:"exchangeRate,omitempty"`
	DebitFC      float64    `json:"debitFc,omitempty"`
	CreditFC     float64    `json:"creditFc,omitempty"`
	PartyType    string     `json:"partyType,omitempty"`
	PartyID      *uuid.UUID `json:"partyId,omitempty"`
	PartyName    string     `json:"partyName,omitempty"`
	Description  string     `json:"description"`
}

type JournalEntryResponseDTO struct {
	ID             uuid.UUID                `json:"id"`
	EntryNumber    string                   `json:"entryNumber"`
	VoucherNumber  string                   `json:"voucherNumber,omitempty"`
	Date           string                   `json:"date"`
	Period         string                   `json:"period,omitempty"`
	JournalType    string                   `json:"journalType,omitempty"`
	Memo           string                   `json:"memo"`
	SourceDoc      string                   `json:"sourceDoc"`
	ReferenceNo    string                   `json:"referenceNo"`
	SourceType     string                   `json:"sourceType,omitempty"`
	SourceID       *uuid.UUID               `json:"sourceId,omitempty"`
	Status         string                   `json:"status"`
	ReversalOfID   *uuid.UUID               `json:"reversalOfId,omitempty"`
	ReversedByID   *uuid.UUID               `json:"reversedById,omitempty"`
	PostedAt       *time.Time               `json:"postedAt,omitempty"`
	PostedBy       string                   `json:"postedBy,omitempty"`
	CreatedByEmail string                   `json:"createdByEmail,omitempty"`
	TotalDebit     float64                  `json:"totalDebit"`
	TotalCredit    float64                  `json:"totalCredit"`
	Lines          []JournalLineResponseDTO `json:"lines,omitempty"`
	CreatedAt      time.Time                `json:"createdAt"`
}

func ToJournalEntryResponse(je *domain.JournalEntry) *JournalEntryResponseDTO {
	if je == nil {
		return nil
	}
	var totalDebit, totalCredit float64
	lines := make([]JournalLineResponseDTO, len(je.Lines))
	for i, l := range je.Lines {
		totalDebit += l.Debit
		totalCredit += l.Credit
		curr := l.Currency
		if curr == "" {
			curr = "IDR"
		}
		rate := l.ExchangeRate
		if rate == 0 {
			rate = 1
		}
		lines[i] = JournalLineResponseDTO{
			ID:           l.ID,
			AccountID:    l.AccountID,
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
		}
	}
	return &JournalEntryResponseDTO{
		ID:             je.ID,
		EntryNumber:    je.EntryNumber,
		VoucherNumber:  je.VoucherNumber,
		Date:           je.Date,
		Period:         je.Period,
		JournalType:    je.JournalType,
		Memo:           je.Memo,
		SourceDoc:      je.SourceDoc,
		ReferenceNo:    je.ReferenceNo,
		SourceType:     je.SourceType,
		SourceID:       je.SourceID,
		Status:         je.Status,
		ReversalOfID:   je.ReversalOfID,
		ReversedByID:   je.ReversedByID,
		PostedAt:       je.PostedAt,
		PostedBy:       je.PostedBy,
		CreatedByEmail: je.CreatedByEmail,
		TotalDebit:     totalDebit,
		TotalCredit:    totalCredit,
		Lines:          lines,
		CreatedAt:      je.CreatedAt,
	}
}

func ToJournalEntryResponseList(entries []domain.JournalEntry) []JournalEntryResponseDTO {
	result := make([]JournalEntryResponseDTO, len(entries))
	for i, e := range entries {
		result[i] = *ToJournalEntryResponse(&e)
	}
	return result
}

// Payables

type CreatePayableDTO struct {
	SupplierID   *uuid.UUID `json:"supplierId,omitempty"`
	VendorName   string     `json:"vendorName"`
	InvoiceNo    string     `json:"invoiceNo"`
	IssueDate    string     `json:"issueDate"`
	DueDate      string     `json:"dueDate"`
	TotalInvoice float64    `json:"totalInvoice"`
	PaymentTerms string     `json:"paymentTerms"`
}

type RecordPaymentDTO struct {
	Amount            float64    `json:"amount"`
	CashBankAccountID *uuid.UUID `json:"cashBankAccountId,omitempty"`
	Date              string     `json:"date,omitempty"`
	ExchangeRate      float64    `json:"exchangeRate,omitempty"`
	AmountIDR         float64    `json:"amountIdr,omitempty"`
	PaymentMethod     string     `json:"paymentMethod,omitempty"`
	ReferenceNo       string     `json:"referenceNo,omitempty"`
	Notes             string     `json:"notes,omitempty"`
}

type PayableResponseDTO struct {
	ID           uuid.UUID  `json:"id"`
	SupplierID   *uuid.UUID `json:"supplierId,omitempty"`
	VendorName   string     `json:"vendorName"`
	InvoiceNo    string     `json:"invoiceNo"`
	IssueDate    string     `json:"issueDate"`
	DueDate      string     `json:"dueDate"`
	TotalInvoice float64    `json:"totalInvoice"`
	PaidAmount   float64    `json:"paidAmount"`
	Outstanding  float64    `json:"outstanding"`
	PaymentTerms string     `json:"paymentTerms"`
	Status       string     `json:"status"`
	// SourceDoc is set when the payable was created from a purchase invoice.
	SourceDoc string    `json:"sourceDoc,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

func ToPayableResponse(p *domain.Payable) *PayableResponseDTO {
	if p == nil {
		return nil
	}
	return &PayableResponseDTO{
		ID:           p.ID,
		SupplierID:   p.SupplierID,
		VendorName:   p.VendorName,
		InvoiceNo:    p.InvoiceNo,
		IssueDate:    p.IssueDate,
		DueDate:      p.DueDate,
		TotalInvoice: p.TotalInvoice,
		PaidAmount:   p.PaidAmount,
		Outstanding:  p.TotalInvoice - p.PaidAmount,
		PaymentTerms: p.PaymentTerms,
		Status:       p.Status,
		SourceDoc:    p.SourceDoc,
		CreatedAt:    p.CreatedAt,
	}
}

func ToPayableResponseList(payables []domain.Payable) []PayableResponseDTO {
	result := make([]PayableResponseDTO, len(payables))
	for i, p := range payables {
		result[i] = *ToPayableResponse(&p)
	}
	return result
}

// Receivables

type CreateReceivableDTO struct {
	CustomerID   *uuid.UUID `json:"customerId,omitempty"`
	CustomerName string     `json:"customerName"`
	InvoiceNo    string     `json:"invoiceNo"`
	IssueDate    string     `json:"issueDate"`
	DueDate      string     `json:"dueDate"`
	TotalInvoice float64    `json:"totalInvoice"`
}

type ReceivableResponseDTO struct {
	ID           uuid.UUID  `json:"id"`
	CustomerID   *uuid.UUID `json:"customerId,omitempty"`
	CustomerName string     `json:"customerName"`
	InvoiceNo    string     `json:"invoiceNo"`
	IssueDate    string     `json:"issueDate"`
	DueDate      string     `json:"dueDate"`
	TotalInvoice float64    `json:"totalInvoice"`
	PaidAmount   float64    `json:"paidAmount"`
	Outstanding  float64    `json:"outstanding"`
	PaymentTerms string     `json:"paymentTerms"`
	Aging        string     `json:"aging"`
	Status       string     `json:"status"`
	// SourceDoc is set when the receivable was created from a sales invoice.
	SourceDoc string    `json:"sourceDoc,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

func ToReceivableResponse(r *domain.Receivable, asOf time.Time) *ReceivableResponseDTO {
	if r == nil {
		return nil
	}
	return &ReceivableResponseDTO{
		ID:           r.ID,
		CustomerID:   r.CustomerID,
		CustomerName: r.CustomerName,
		InvoiceNo:    r.InvoiceNo,
		IssueDate:    r.IssueDate,
		DueDate:      r.DueDate,
		TotalInvoice: r.TotalInvoice,
		PaidAmount:   r.PaidAmount,
		Outstanding:  r.TotalInvoice - r.PaidAmount,
		PaymentTerms: r.PaymentTerms,
		Aging:        agingBracket(r.DueDate, asOf),
		Status:       r.Status,
		SourceDoc:    r.SourceDoc,
		CreatedAt:    r.CreatedAt,
	}
}

func ToReceivableResponseList(receivables []domain.Receivable, asOf time.Time) []ReceivableResponseDTO {
	result := make([]ReceivableResponseDTO, len(receivables))
	for i, r := range receivables {
		result[i] = *ToReceivableResponse(&r, asOf)
	}
	return result
}

func agingBracket(dueDate string, asOf time.Time) string {
	due, err := time.Parse("2006-01-02", dueDate)
	if err != nil {
		return "Unknown"
	}
	days := int(asOf.Sub(due).Hours() / 24)
	switch {
	case days <= 0:
		return "Not Due"
	case days <= 30:
		return "Current (0-30 days)"
	case days <= 60:
		return "Past Due (31-60 days)"
	case days <= 90:
		return "Past Due (61-90 days)"
	default:
		return "Past Due (90+ days)"
	}
}

// Petty cash

type CreatePettyCashFundDTO struct {
	BranchName string  `json:"branchName"`
	Custodian  string  `json:"custodian"`
	MaxFloat   float64 `json:"maxFloat"`
}

type PettyCashTransactionDTO struct {
	Type        string  `json:"type"`
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
}

type PettyCashFundResponseDTO struct {
	ID                  uuid.UUID `json:"id"`
	BranchName          string    `json:"branchName"`
	Custodian           string    `json:"custodian"`
	MaxFloat            float64   `json:"maxFloat"`
	CurrentBalance      float64   `json:"currentBalance"`
	TotalSpentThisMonth float64   `json:"totalSpentThisMonth"`
	LastReplenished     string    `json:"lastReplenished"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"createdAt"`
}

func ToPettyCashFundResponse(f *domain.PettyCashFund, spentThisMonth float64, lastReplenished string) *PettyCashFundResponseDTO {
	if f == nil {
		return nil
	}
	return &PettyCashFundResponseDTO{
		ID:                  f.ID,
		BranchName:          f.BranchName,
		Custodian:           f.Custodian,
		MaxFloat:            f.MaxFloat,
		CurrentBalance:      f.CurrentBalance,
		TotalSpentThisMonth: spentThisMonth,
		LastReplenished:     lastReplenished,
		Status:              f.Status,
		CreatedAt:           f.CreatedAt,
	}
}

// Budgets

type CreateBudgetDTO struct {
	Department      string     `json:"department"`
	AccountCategory string     `json:"accountCategory"`
	AccountID       *uuid.UUID `json:"accountId,omitempty"`
	Period          string     `json:"period"`
	AllocatedBudget float64    `json:"allocatedBudget"`
}

type BudgetResponseDTO struct {
	ID              uuid.UUID  `json:"id"`
	Department      string     `json:"department"`
	AccountCategory string     `json:"accountCategory"`
	AccountID       *uuid.UUID `json:"accountId,omitempty"`
	Period          string     `json:"period"`
	AllocatedBudget float64    `json:"allocatedBudget"`
	ActualSpent     float64    `json:"actualSpent"`
	Variance        float64    `json:"variance"`
	UtilizationRate float64    `json:"utilizationRate"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"createdAt"`
}

func ToBudgetResponse(b *domain.Budget, actualSpent float64) *BudgetResponseDTO {
	if b == nil {
		return nil
	}
	variance := b.AllocatedBudget - actualSpent
	utilization := 0.0
	if b.AllocatedBudget > 0 {
		utilization = actualSpent / b.AllocatedBudget * 100
	}
	status := "Safe"
	if utilization > 100 {
		status = "Exceeded"
	} else if utilization > 85 {
		status = "Warning (Near Limit)"
	}
	return &BudgetResponseDTO{
		ID:              b.ID,
		Department:      b.Department,
		AccountCategory: b.AccountCategory,
		AccountID:       b.AccountID,
		Period:          b.Period,
		AllocatedBudget: b.AllocatedBudget,
		ActualSpent:     actualSpent,
		Variance:        variance,
		UtilizationRate: utilization,
		Status:          status,
		CreatedAt:       b.CreatedAt,
	}
}

// Reports

type TrialBalanceLineDTO struct {
	AccountID      uuid.UUID `json:"accountId"`
	AccountCode    string    `json:"accountCode"`
	AccountName    string    `json:"accountName"`
	AccountType    string    `json:"accountType"`
	OpeningDebit   float64   `json:"openingDebit"`
	OpeningCredit  float64   `json:"openingCredit"`
	MutationDebit  float64   `json:"mutationDebit"`
	MutationCredit float64   `json:"mutationCredit"`
	ClosingDebit   float64   `json:"closingDebit"`
	ClosingCredit  float64   `json:"closingCredit"`
	Debit          float64   `json:"debit"`
	Credit         float64   `json:"credit"`
}

type TrialBalanceDTO struct {
	From                string                `json:"from,omitempty"`
	To                  string                `json:"to,omitempty"`
	AsOf                string                `json:"asOf"`
	Lines               []TrialBalanceLineDTO `json:"lines"`
	TotalOpeningDebit   float64               `json:"totalOpeningDebit"`
	TotalOpeningCredit  float64               `json:"totalOpeningCredit"`
	TotalMutationDebit  float64               `json:"totalMutationDebit"`
	TotalMutationCredit float64               `json:"totalMutationCredit"`
	TotalClosingDebit   float64               `json:"totalClosingDebit"`
	TotalClosingCredit  float64               `json:"totalClosingCredit"`
	TotalDebit          float64               `json:"totalDebit"`
	TotalCredit         float64               `json:"totalCredit"`
	IsBalanced          bool                  `json:"isBalanced"`
}

// ProfitLossLineDTO is one account row in the Profit & Loss statement.
// Section is "revenue" or the expense category (cogs, marketing, admin_general, non_operating).
type ProfitLossLineDTO struct {
	AccountID   uuid.UUID `json:"accountId,omitempty"`
	AccountCode string    `json:"accountCode,omitempty"`
	AccountName string    `json:"accountName,omitempty"`
	Code        string    `json:"code,omitempty"`
	Name        string    `json:"name,omitempty"`
	Section     string    `json:"section,omitempty"`
	Amount      float64   `json:"amount"`
	Percentage  float64   `json:"percentage"`
}

type ProfitLossDTO struct {
	From                string              `json:"from"`
	To                  string              `json:"to"`
	Revenue             float64             `json:"revenue"`
	CostOfGoodsSold     float64             `json:"costOfGoodsSold"`
	GrossProfit         float64             `json:"grossProfit"`
	OperatingExpense    float64             `json:"operatingExpense"`
	NetProfit           float64             `json:"netProfit"`
	COGSPct             float64             `json:"cogsPct"`
	GrossMarginPct      float64             `json:"grossMarginPct"`
	OperatingExpensePct float64             `json:"operatingExpensePct"`
	NetMarginPct        float64             `json:"netMarginPct"`
	RevenueLines        []ProfitLossLineDTO `json:"revenueLines,omitempty"`
	COGSLines           []ProfitLossLineDTO `json:"cogsLines,omitempty"`
	ExpenseLines        []ProfitLossLineDTO `json:"expenseLines,omitempty"`
	// Lines is the per-account detail behind the totals above.
	Lines []ProfitLossLineDTO `json:"lines"`
}

type BalanceSheetDTO struct {
	AsOf        string  `json:"asOf"`
	Assets      float64 `json:"assets"`
	Liabilities float64 `json:"liabilities"`
	Equity      float64 `json:"equity"`
	// RetainedEarnings is cumulative revenue minus expenses up to AsOf.
	RetainedEarnings float64 `json:"retainedEarnings"`
	TotalLiabEq      float64 `json:"totalLiabilitiesAndEquity"`
}

type CashFlowDTO struct {
	From        string  `json:"from"`
	To          string  `json:"to"`
	CashInflow  float64 `json:"cashInflow"`
	CashOutflow float64 `json:"cashOutflow"`
	NetCashFlow float64 `json:"netCashFlow"`
}

type AgingBucketDTO struct {
	Bucket string  `json:"bucket"`
	Amount float64 `json:"amount"`
}

type AgingReportDTO struct {
	AsOf    string           `json:"asOf"`
	Buckets []AgingBucketDTO `json:"buckets"`
	Total   float64          `json:"total"`
}
