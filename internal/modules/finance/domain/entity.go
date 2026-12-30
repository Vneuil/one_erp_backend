package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// Account represents a Chart of Accounts (COA) node
type Account struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this account to one business unit within the company
	// (see modules/workspace). Nil means it belongs to no specific tenant.
	TenantID *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Code     string     `gorm:"type:varchar(50);not null;index" json:"code"`
	Name     string     `gorm:"type:varchar(255);not null" json:"name"`
	Type     string     `gorm:"type:varchar(50);not null" json:"type"`
	ParentID *uuid.UUID `gorm:"type:uuid;index" json:"parentId,omitempty"`
	IsActive bool       `gorm:"default:true" json:"isActive"`
	IsCashBank bool     `gorm:"default:false" json:"isCashBank"`
	IsHeader   bool     `gorm:"default:false" json:"isHeader"`
	Currency   string   `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	// Category sub-classifies revenue/expense accounts for the statutory
	// expense reports: marketing, admin_general or non_operating. Empty falls
	// back to the default mapping in application.ClassifyAccount.
	Category string `gorm:"type:varchar(30)" json:"category,omitempty"`
}

func (Account) TableName() string {
	return "finance_accounts"
}

// JournalEntry is the double-entry journal voucher header
type JournalEntry struct {
	types.BaseEntity
	CompanyID      *uuid.UUID    `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID       *uuid.UUID    `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EntryNumber    string        `gorm:"type:varchar(50);not null;index" json:"entryNumber"`
	VoucherNumber  string        `gorm:"type:varchar(100);index" json:"voucherNumber,omitempty"`
	Date           string        `gorm:"type:varchar(50);not null;index" json:"date"`
	Period         string        `gorm:"type:varchar(7);index" json:"period,omitempty"`
	JournalType    string        `gorm:"type:varchar(20);index" json:"journalType,omitempty"`
	Memo           string        `gorm:"type:text" json:"memo"`
	SourceDoc      string        `gorm:"type:varchar(100)" json:"sourceDoc"`
	// ReferenceNo is the free-text "Nomor Bukti" typed by the user; empty by default.
	ReferenceNo    string        `gorm:"type:varchar(100)" json:"referenceNo"`
	SourceType     string        `gorm:"type:varchar(40);index" json:"sourceType,omitempty"`
	SourceID       *uuid.UUID    `gorm:"type:uuid;index" json:"sourceId,omitempty"`
	Status         string        `gorm:"type:varchar(50);default:'draft'" json:"status"`
	ReversalOfID   *uuid.UUID    `gorm:"type:uuid;index" json:"reversalOfId,omitempty"`
	ReversedByID   *uuid.UUID    `gorm:"type:uuid;index" json:"reversedById,omitempty"`
	PostedAt       *time.Time    `json:"postedAt,omitempty"`
	PostedBy       string        `gorm:"type:varchar(255)" json:"postedBy,omitempty"`
	CreatedByEmail string        `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
	Lines          []JournalLine `gorm:"foreignKey:JournalEntryID" json:"lines,omitempty"`
}

func (JournalEntry) TableName() string {
	return "finance_journal_entries"
}

// JournalLine is a single debit/credit line of a journal entry
type JournalLine struct {
	types.BaseEntity
	JournalEntryID uuid.UUID  `gorm:"type:uuid;not null;index" json:"journalEntryId"`
	AccountID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"accountId"`
	Debit          float64    `gorm:"type:decimal(18,2);default:0" json:"debit"`
	Credit         float64    `gorm:"type:decimal(18,2);default:0" json:"credit"`
	Currency       string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate   float64    `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	DebitFC        float64    `gorm:"type:decimal(18,2);default:0" json:"debitFc"`
	CreditFC       float64    `gorm:"type:decimal(18,2);default:0" json:"creditFc"`
	PartyType      string     `gorm:"type:varchar(20);index" json:"partyType,omitempty"`
	PartyID        *uuid.UUID `gorm:"type:uuid;index" json:"partyId,omitempty"`
	PartyName      string     `gorm:"type:varchar(255)" json:"partyName,omitempty"`
	Description    string     `gorm:"type:varchar(255)" json:"description"`
}

func (JournalLine) TableName() string {
	return "finance_journal_lines"
}

// Payable is a vendor bill (Accounts Payable)
type Payable struct {
	types.BaseEntity
	CompanyID    *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	SupplierID   *uuid.UUID `gorm:"type:uuid;index" json:"supplierId,omitempty"`
	VendorName   string     `gorm:"type:varchar(255);not null" json:"vendorName"`
	InvoiceNo    string     `gorm:"type:varchar(50);not null;index" json:"invoiceNo"`
	IssueDate    string     `gorm:"type:varchar(50)" json:"issueDate"`
	DueDate      string     `gorm:"type:varchar(50)" json:"dueDate"`
	TotalInvoice float64    `gorm:"type:decimal(15,2);not null" json:"totalInvoice"`
	PaidAmount   float64    `gorm:"type:decimal(15,2);default:0" json:"paidAmount"`
	PaymentTerms string     `gorm:"type:varchar(50)" json:"paymentTerms"`
	Status       string     `gorm:"type:varchar(50);default:'pending'" json:"status"`
	// SourceDoc links a bill created automatically from a procurement purchase
	// invoice; empty for manually entered bills. Linked bills are paid via the source invoice.
	SourceDoc string `gorm:"type:varchar(100);index" json:"sourceDoc,omitempty"`
}

func (Payable) TableName() string {
	return "finance_payables"
}

// Receivable is a customer invoice (Accounts Receivable)
type Receivable struct {
	types.BaseEntity
	CompanyID    *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID     *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	CustomerID   *uuid.UUID `gorm:"type:uuid;index" json:"customerId,omitempty"`
	CustomerName string     `gorm:"type:varchar(255);not null" json:"customerName"`
	InvoiceNo    string     `gorm:"type:varchar(50);not null;index" json:"invoiceNo"`
	IssueDate    string     `gorm:"type:varchar(50)" json:"issueDate"`
	DueDate      string     `gorm:"type:varchar(50)" json:"dueDate"`
	TotalInvoice float64    `gorm:"type:decimal(15,2);not null" json:"totalInvoice"`
	PaidAmount   float64    `gorm:"type:decimal(15,2);default:0" json:"paidAmount"`
	PaymentTerms string     `gorm:"type:varchar(50)" json:"paymentTerms"`
	Status       string     `gorm:"type:varchar(50);default:'pending'" json:"status"`
	// SourceDoc links a receivable created automatically from a sales invoice;
	// empty for manually entered receivables. Linked receivables are paid via the source invoice.
	SourceDoc string `gorm:"type:varchar(100);index" json:"sourceDoc,omitempty"`
}

func (Receivable) TableName() string {
	return "finance_receivables"
}

// PettyCashFund is an imprest cash fund per branch/warehouse
type PettyCashFund struct {
	types.BaseEntity
	CompanyID      *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	BranchName     string     `gorm:"type:varchar(255);not null" json:"branchName"`
	Custodian      string     `gorm:"type:varchar(150)" json:"custodian"`
	MaxFloat       float64    `gorm:"type:decimal(15,2);not null" json:"maxFloat"`
	CurrentBalance float64    `gorm:"type:decimal(15,2);not null" json:"currentBalance"`
	Status         string     `gorm:"type:varchar(50);default:'Sufficient'" json:"status"`
}

func (PettyCashFund) TableName() string {
	return "finance_petty_cash_funds"
}

// PettyCashTransaction is an in/out movement against a petty cash fund
type PettyCashTransaction struct {
	types.BaseEntity
	FundID         uuid.UUID `gorm:"type:uuid;not null;index" json:"fundId"`
	Type           string    `gorm:"type:varchar(20);not null" json:"type"` // in | out
	Amount         float64   `gorm:"type:decimal(15,2);not null" json:"amount"`
	Description    string    `gorm:"type:varchar(255)" json:"description"`
	Date           string    `gorm:"type:varchar(50)" json:"date"`
	ApprovalStatus string    `gorm:"type:varchar(50);default:'approved'" json:"approvalStatus"`
	CreatedByEmail string    `gorm:"type:varchar(255);index" json:"createdByEmail,omitempty"`
}

func (PettyCashTransaction) TableName() string {
	return "finance_petty_cash_transactions"
}

// Budget is a spending limit per department/account for a period
type Budget struct {
	types.BaseEntity
	CompanyID       *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID        *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Department      string     `gorm:"type:varchar(150);not null" json:"department"`
	AccountCategory string     `gorm:"type:varchar(255);not null" json:"accountCategory"`
	AccountID       *uuid.UUID `gorm:"type:uuid;index" json:"accountId,omitempty"`
	Period          string     `gorm:"type:varchar(20);not null" json:"period"`
	AllocatedBudget float64    `gorm:"type:decimal(15,2);not null" json:"allocatedBudget"`
}

func (Budget) TableName() string {
	return "finance_budgets"
}

// CapitalTransaction is an owner putting money into the business (injection) or
// taking it out (drawing). Both post to the general ledger.
type CapitalTransaction struct {
	types.BaseEntity
	CompanyID          *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID           *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Type               string     `gorm:"type:varchar(20);not null;index" json:"type"` // injection | drawing
	OwnerName          string     `gorm:"type:varchar(255);not null" json:"ownerName"`
	Amount             float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	Date               string     `gorm:"type:varchar(10);not null;index" json:"date"`
	Description        string     `gorm:"type:varchar(500)" json:"description"`
	PaymentAccountCode string     `gorm:"type:varchar(50);not null;default:'1000'" json:"paymentAccountCode"`
	Posted             bool       `gorm:"not null;default:false" json:"posted"`
	CreatedByEmail     string     `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
}

func (CapitalTransaction) TableName() string { return "finance_capital_transactions" }

// OtherIncome is income outside sales (interest, rent received, grants, asset
// disposal gains...) recorded directly against cash/bank.
type OtherIncome struct {
	types.BaseEntity
	CompanyID          *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID           *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Category           string     `gorm:"type:varchar(100);not null;index" json:"category"`
	Amount             float64    `gorm:"type:decimal(15,2);not null" json:"amount"`
	Date               string     `gorm:"type:varchar(10);not null;index" json:"date"`
	Description        string     `gorm:"type:varchar(500)" json:"description"`
	PaymentAccountCode string     `gorm:"type:varchar(50);not null;default:'1000'" json:"paymentAccountCode"`
	Posted             bool       `gorm:"not null;default:false" json:"posted"`
	CreatedByEmail     string     `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
}

func (OtherIncome) TableName() string { return "finance_other_income" }

// CashVoucher is a cash/bank receipt (Bukti Kas/Bank Masuk) or payment (Bukti
// Kas/Bank Keluar) against one cash or bank account, spread over one or more
// counter accounts. It posts to the general ledger when saved.
type CashVoucher struct {
	types.BaseEntity
	CompanyID         *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Number            string     `gorm:"type:varchar(50);not null;index" json:"number"`
	Type              string     `gorm:"type:varchar(20);not null;index" json:"type"` // receipt | payment
	Kind              string     `gorm:"type:varchar(20);index" json:"kind,omitempty"` // cash_in | cash_out | bank_in | bank_out
	Date              string     `gorm:"type:varchar(10);not null;index" json:"date"`
	CashBankAccountID *uuid.UUID `gorm:"type:uuid;index" json:"cashBankAccountId,omitempty"`
	CashAccountCode   string     `gorm:"type:varchar(50);not null" json:"cashAccountCode"`
	Counterparty      string     `gorm:"type:varchar(255)" json:"counterparty"`
	PartyType         string     `gorm:"type:varchar(20);index" json:"partyType,omitempty"`
	PartyID           *uuid.UUID `gorm:"type:uuid;index" json:"partyId,omitempty"`
	PartyName         string     `gorm:"type:varchar(255)" json:"partyName,omitempty"`
	Description       string     `gorm:"type:varchar(500)" json:"description"`
	Currency          string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate      float64    `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	TotalFC           float64    `gorm:"type:decimal(18,2);default:0" json:"totalFc"`
	Total             float64    `gorm:"type:decimal(18,2);not null" json:"total"`
	Status            string     `gorm:"type:varchar(20);default:'posted';index" json:"status"` // draft | posted | void
	Posted            bool       `gorm:"not null;default:false" json:"posted"`
	PostedAt          *time.Time `json:"postedAt,omitempty"`
	PostedBy          string     `gorm:"type:varchar(255)" json:"postedBy,omitempty"`
	SourceDoc         string     `gorm:"type:varchar(120);index" json:"sourceDoc,omitempty"`
	SourceType        string     `gorm:"type:varchar(40);index" json:"sourceType,omitempty"` // manual | sales_invoice | purchase_invoice | sales_dp | purchase_dp | payable | receivable
	SourceID          *uuid.UUID `gorm:"type:uuid;index" json:"sourceId,omitempty"`
	SourceNo          string     `gorm:"type:varchar(60)" json:"sourceNo,omitempty"`
	PaymentMethod     string     `gorm:"type:varchar(40)" json:"paymentMethod,omitempty"`
	ReferenceNo       string     `gorm:"type:varchar(100)" json:"referenceNo,omitempty"`
	JournalEntryID    *uuid.UUID `gorm:"type:uuid;index" json:"journalEntryId,omitempty"`
	CreatedByEmail    string     `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
	// Voided vouchers stay on record; their journal entry has been reversed.
	Voided     bool              `gorm:"not null;default:false;index" json:"voided"`
	VoidedAt   *time.Time        `json:"voidedAt,omitempty"`
	VoidedBy   string            `gorm:"type:varchar(255)" json:"voidedBy,omitempty"`
	VoidReason string            `gorm:"type:varchar(255)" json:"voidReason,omitempty"`
	Lines      []CashVoucherLine `gorm:"foreignKey:VoucherID" json:"lines,omitempty"`
}

func (CashVoucher) TableName() string { return "finance_cash_vouchers" }

// CashVoucherLine is one counter-account allocation of a cash voucher.
type CashVoucherLine struct {
	types.BaseEntity
	VoucherID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"voucherId"`
	AccountCode string     `gorm:"type:varchar(50);not null" json:"accountCode"`
	Description string     `gorm:"type:varchar(255)" json:"description"`
	AmountFC    float64    `gorm:"type:decimal(18,2);default:0" json:"amountFc"`
	Amount      float64    `gorm:"type:decimal(18,2);not null" json:"amount"`
	PartyType   string     `gorm:"type:varchar(20)" json:"partyType,omitempty"`
	PartyID     *uuid.UUID `gorm:"type:uuid" json:"partyId,omitempty"`
	PartyName   string     `gorm:"type:varchar(255)" json:"partyName,omitempty"`
}

func (CashVoucherLine) TableName() string { return "finance_cash_voucher_lines" }

// TempAdvance is a Kas Bon Sementara (KBS): cash handed out against a
// purpose and later accounted for with receipts. Open until settled; settling
// books the actual expenses and returns (or tops up) the difference in cash.
type TempAdvance struct {
	types.BaseEntity
	CompanyID        *uuid.UUID        `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID         *uuid.UUID        `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Number           string            `gorm:"type:varchar(50);not null;index" json:"number"`
	Date             string            `gorm:"type:varchar(10);not null;index" json:"date"`
	DueDate          string            `gorm:"type:varchar(10)" json:"dueDate,omitempty"`
	RecipientName    string            `gorm:"type:varchar(255);not null" json:"recipientName"`
	EmployeeID       *uuid.UUID        `gorm:"type:uuid" json:"employeeId,omitempty"`
	Purpose          string            `gorm:"type:varchar(500)" json:"purpose"`
	Amount           float64           `gorm:"type:decimal(15,2);not null" json:"amount"`
	CashAccountCode  string            `gorm:"type:varchar(50);not null" json:"cashAccountCode"`
	Status           string            `gorm:"type:varchar(20);not null;default:'open';index" json:"status"` // open | settled | cancelled
	Posted           bool              `gorm:"not null;default:false" json:"posted"`
	SettledDate      string            `gorm:"type:varchar(10)" json:"settledDate,omitempty"`
	SpentTotal       float64           `gorm:"type:decimal(15,2);default:0" json:"spentTotal"`
	ReturnedAmount   float64           `gorm:"type:decimal(15,2);default:0" json:"returnedAmount"`
	ExtraPaid        float64           `gorm:"type:decimal(15,2);default:0" json:"extraPaid"`
	SettlementPosted bool              `gorm:"not null;default:false" json:"settlementPosted"`
	CancelledDate    string            `gorm:"type:varchar(10)" json:"cancelledDate,omitempty"`
	CreatedByEmail   string            `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
	Lines            []TempAdvanceLine `gorm:"foreignKey:AdvanceID" json:"lines,omitempty"`
}

func (TempAdvance) TableName() string { return "finance_temp_advances" }

// TempAdvanceLine is one accounted expense of a settled KBS.
type TempAdvanceLine struct {
	types.BaseEntity
	AdvanceID   uuid.UUID `gorm:"type:uuid;not null;index" json:"advanceId"`
	AccountCode string    `gorm:"type:varchar(50);not null" json:"accountCode"`
	Description string    `gorm:"type:varchar(255)" json:"description"`
	Amount      float64   `gorm:"type:decimal(15,2);not null" json:"amount"`
}

func (TempAdvanceLine) TableName() string { return "finance_temp_advance_lines" }

// CashAdvance is an operational temporary cash advance (Kas Bon Sementara - KBS)
type CashAdvance struct {
	types.BaseEntity
	CompanyID               *uuid.UUID                  `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID                *uuid.UUID                  `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	CRNumber                string                      `gorm:"type:varchar(50);not null;index" json:"crNumber"`
	KBSNumber               string                      `gorm:"type:varchar(50);index" json:"kbsNumber,omitempty"`
	EmployeeName            string                      `gorm:"type:varchar(255);not null" json:"employeeName"`
	Department              string                      `gorm:"type:varchar(150)" json:"department"`
	Purpose                 string                      `gorm:"type:text;not null" json:"purpose"`
	CRAmount                float64                     `gorm:"type:decimal(15,2);not null" json:"crAmount"`
	CRDate                  string                      `gorm:"type:varchar(10);not null" json:"crDate"`
	CRStatus                string                      `gorm:"type:varchar(30);not null;default:'pending'" json:"crStatus"` // pending | approved | rejected
	CRRejectReason          string                      `gorm:"type:text" json:"crRejectReason,omitempty"`
	KBSDate                 string                      `gorm:"type:varchar(10)" json:"kbsDate,omitempty"`
	KBSDueDate              string                      `gorm:"type:varchar(10)" json:"kbsDueDate,omitempty"`
	KBSAmount               float64                     `gorm:"type:decimal(15,2);default:0" json:"kbsAmount"`
	KBSStatus               string                      `gorm:"type:varchar(30);default:'draft'" json:"kbsStatus"` // draft | pending | approved | revision
	KBSRejectReason         string                      `gorm:"type:text" json:"kbsRejectReason,omitempty"`
	DisburseDate            string                      `gorm:"type:varchar(10)" json:"disburseDate,omitempty"`
	DisburseCashAccountCode string                      `gorm:"type:varchar(50)" json:"disburseCashAccountCode,omitempty"`
	DisbursePaymentMethod   string                      `gorm:"type:varchar(50)" json:"disbursePaymentMethod,omitempty"`
	DisburseAmount          float64                     `gorm:"type:decimal(15,2);default:0" json:"disburseAmount"`
	DisburseJournalID       *uuid.UUID                  `gorm:"type:uuid" json:"disburseJournalId,omitempty"`
	DisbursedByEmail        string                      `gorm:"type:varchar(255)" json:"disbursedByEmail,omitempty"`
	PJDate                  string                      `gorm:"type:varchar(10)" json:"pjDate,omitempty"`
	PJTotalRealized         float64                     `gorm:"type:decimal(15,2);default:0" json:"pjTotalRealized"`
	PJBalanceAmount         float64                     `gorm:"type:decimal(15,2);default:0" json:"pjBalanceAmount"`
	PJStatus                string                      `gorm:"type:varchar(30);default:'none'" json:"pjStatus"` // none | pending | approved | revision | settled
	PJRejectReason          string                      `gorm:"type:text" json:"pjRejectReason,omitempty"`
	SettlementAction        string                      `gorm:"type:varchar(50)" json:"settlementAction,omitempty"` // none | refund_to_company | reimburse_to_employee | exact
	SettlementAccountCode   string                      `gorm:"type:varchar(50)" json:"settlementAccountCode,omitempty"`
	SettlementJournalID     *uuid.UUID                  `gorm:"type:uuid" json:"settlementJournalId,omitempty"`
	BKKNumber               string                      `gorm:"type:varchar(50)" json:"bkkNumber,omitempty"`
	CreatedByEmail          string                      `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
	ApprovedCRByEmail       string                      `gorm:"type:varchar(255)" json:"approvedCrByEmail,omitempty"`
	ApprovedKBSByEmail      string                      `gorm:"type:varchar(255)" json:"approvedKbsByEmail,omitempty"`
	ApprovedPJByEmail       string                      `gorm:"type:varchar(255)" json:"approvedPjByEmail,omitempty"`
	PlanLines               []CashAdvancePlanLine       `gorm:"foreignKey:CashAdvanceID" json:"planLines,omitempty"`
	SettlementLines         []CashAdvanceSettlementLine `gorm:"foreignKey:CashAdvanceID" json:"settlementLines,omitempty"`
}

func (CashAdvance) TableName() string { return "finance_cash_advances" }

type CashAdvancePlanLine struct {
	types.BaseEntity
	CashAdvanceID     uuid.UUID `gorm:"type:uuid;not null;index" json:"cashAdvanceId"`
	Description       string    `gorm:"type:varchar(255);not null" json:"description"`
	EstimatedAmount   float64   `gorm:"type:decimal(15,2);not null" json:"estimatedAmount"`
	TargetAccountCode string    `gorm:"type:varchar(50)" json:"targetAccountCode,omitempty"`
}

func (CashAdvancePlanLine) TableName() string { return "finance_cash_advance_plan_lines" }

type CashAdvanceSettlementLine struct {
	types.BaseEntity
	CashAdvanceID uuid.UUID `gorm:"type:uuid;not null;index" json:"cashAdvanceId"`
	Description   string    `gorm:"type:varchar(255);not null" json:"description"`
	AccountCode   string    `gorm:"type:varchar(50);not null" json:"accountCode"`
	Amount        float64   `gorm:"type:decimal(15,2);not null" json:"amount"`
	ReceiptNo     string    `gorm:"type:varchar(100)" json:"receiptNo,omitempty"`
	ReceiptDate   string    `gorm:"type:varchar(10)" json:"receiptDate,omitempty"`
	AttachmentURL string    `gorm:"type:varchar(500)" json:"attachmentUrl,omitempty"`
}

func (CashAdvanceSettlementLine) TableName() string { return "finance_cash_advance_settlement_lines" }

// JournalLineDetail is a posted journal line joined with its entry header,
// used by the general ledger and cash book reports.
type JournalLineDetail struct {
	JournalEntryID uuid.UUID
	AccountID      uuid.UUID
	Date           string
	EntryNumber    string
	VoucherNumber  string
	JournalType    string
	Memo           string
	SourceDoc      string
	SourceType     string
	SourceID       *uuid.UUID
	Description    string
	Currency       string
	ExchangeRate   float64
	Debit          float64
	Credit         float64
	DebitFC        float64
	CreditFC       float64
	PartyType      string
	PartyID        *uuid.UUID
	PartyName      string
}

// AccountingPeriod governs monthly and year-end period locking (Tutup Buku).
type AccountingPeriod struct {
	types.BaseEntity
	CompanyID         *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Period            string     `gorm:"type:varchar(7);not null;uniqueIndex:idx_fin_period_tenant" json:"period"` // YYYY-MM
	FiscalYear        int        `gorm:"not null;index" json:"fiscalYear"`
	Status            string     `gorm:"type:varchar(20);not null;default:'open'" json:"status"` // open | closed
	IsCutoffStart     bool       `gorm:"not null;default:false" json:"isCutoffStart"`
	ClosedAt          *time.Time `json:"closedAt,omitempty"`
	ClosedBy          string     `gorm:"type:varchar(255)" json:"closedBy,omitempty"`
	ReopenedAt        *time.Time `json:"reopenedAt,omitempty"`
	ReopenedBy        string     `gorm:"type:varchar(255)" json:"reopenedBy,omitempty"`
	ReopenReason      string     `gorm:"type:text" json:"reopenReason,omitempty"`
	ChecklistSnapshot string     `gorm:"type:text" json:"checklistSnapshot,omitempty"`
	ClosingJournalID  *uuid.UUID `gorm:"type:uuid" json:"closingJournalId,omitempty"`
}

func (AccountingPeriod) TableName() string { return "finance_accounting_periods" }

type AccountingPeriodLog struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID  *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Period    string     `gorm:"type:varchar(7);not null;index" json:"period"`
	Action    string     `gorm:"type:varchar(30);not null" json:"action"` // close | reopen | set_cutoff
	Actor     string     `gorm:"type:varchar(255)" json:"actor"`
	Reason    string     `gorm:"type:text" json:"reason,omitempty"`
	Snapshot  string     `gorm:"type:text" json:"snapshot,omitempty"`
}

func (AccountingPeriodLog) TableName() string { return "finance_period_logs" }

// CashBankTransfer records a transfer between two Cash/Bank/Credit-Card accounts.
type CashBankTransfer struct {
	types.BaseEntity
	CompanyID       *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID        *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Number          string     `gorm:"type:varchar(50);not null;index" json:"number"`
	Date            string     `gorm:"type:varchar(10);not null;index" json:"date"`
	FromAccountID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"fromAccountId"`
	FromAccountCode string     `gorm:"type:varchar(50)" json:"fromAccountCode"`
	FromAccountName string     `gorm:"type:varchar(255)" json:"fromAccountName"`
	FromCurrency    string     `gorm:"type:varchar(10);default:'IDR'" json:"fromCurrency"`
	FromAmountFC    float64    `gorm:"type:decimal(18,2);not null" json:"fromAmountFc"`
	FromRate        float64    `gorm:"type:decimal(18,6);default:1" json:"fromRate"`
	FromAmountIDR   float64    `gorm:"type:decimal(18,2);not null" json:"fromAmountIdr"`
	ToAccountID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"toAccountId"`
	ToAccountCode   string     `gorm:"type:varchar(50)" json:"toAccountCode"`
	ToAccountName   string     `gorm:"type:varchar(255)" json:"toAccountName"`
	ToCurrency      string     `gorm:"type:varchar(10);default:'IDR'" json:"toCurrency"`
	ToAmountFC      float64    `gorm:"type:decimal(18,2);not null" json:"toAmountFc"`
	ToRate          float64    `gorm:"type:decimal(18,6);default:1" json:"toRate"`
	ToAmountIDR     float64    `gorm:"type:decimal(18,2);not null" json:"toAmountIdr"`
	BankFeeIDR      float64    `gorm:"type:decimal(18,2);default:0" json:"bankFeeIdr"`
	Description     string     `gorm:"type:varchar(500)" json:"description"`
	ReferenceNo     string     `gorm:"type:varchar(100)" json:"referenceNo,omitempty"`
	Status          string     `gorm:"type:varchar(20);not null;default:'draft';index" json:"status"` // draft | posted | void
	JournalEntryID  *uuid.UUID `gorm:"type:uuid;index" json:"journalEntryId,omitempty"`
	PostedAt        *time.Time `json:"postedAt,omitempty"`
	PostedBy        string     `gorm:"type:varchar(255)" json:"postedBy,omitempty"`
	VoidedAt        *time.Time `json:"voidedAt,omitempty"`
	VoidedBy        string     `gorm:"type:varchar(255)" json:"voidedBy,omitempty"`
	VoidReason      string     `gorm:"type:varchar(255)" json:"voidReason,omitempty"`
	CreatedByEmail  string     `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
}

func (CashBankTransfer) TableName() string { return "finance_cash_bank_transfers" }

// OtherParty represents recurring internal/non-trade counterparties (e.g. Bu Ela loans, KBKP).
type OtherParty struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID  *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Code      string     `gorm:"type:varchar(40);not null;index" json:"code"`
	Name      string     `gorm:"type:varchar(255);not null" json:"name"`
	Category  string     `gorm:"type:varchar(40);default:'lainnya'" json:"category"` // internal | pemegang_saham | vendor_jasa | lainnya
	Phone     string     `gorm:"type:varchar(50)" json:"phone,omitempty"`
	Notes     string     `gorm:"type:text" json:"notes,omitempty"`
	IsActive  bool       `gorm:"default:true" json:"isActive"`
}

func (OtherParty) TableName() string { return "finance_other_parties" }

// DebitCreditNote is a manual Nota Debit (ND) or Nota Kredit (NK), standalone or linked to an invoice.
type DebitCreditNote struct {
	types.BaseEntity
	CompanyID          *uuid.UUID            `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID           *uuid.UUID            `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Number             string                `gorm:"type:varchar(50);not null;index" json:"number"`
	Type               string                `gorm:"type:varchar(20);not null;index" json:"type"` // debit | credit
	Date               string                `gorm:"type:varchar(10);not null;index" json:"date"`
	DueDate            string                `gorm:"type:varchar(10)" json:"dueDate,omitempty"`
	PartyType          string                `gorm:"type:varchar(20);not null;index" json:"partyType"` // customer | supplier | employee | other
	PartyID            *uuid.UUID            `gorm:"type:uuid;index" json:"partyId,omitempty"`
	PartyName          string                `gorm:"type:varchar(255);not null" json:"partyName"`
	ControlAccountCode string                `gorm:"type:varchar(50);not null" json:"controlAccountCode"`
	RefInvoiceType     string                `gorm:"type:varchar(30)" json:"refInvoiceType,omitempty"` // sales_invoice | purchase_invoice
	RefInvoiceID       *uuid.UUID            `gorm:"type:uuid;index" json:"refInvoiceId,omitempty"`
	RefInvoiceNo       string                `gorm:"type:varchar(60)" json:"refInvoiceNo,omitempty"`
	Currency           string                `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	ExchangeRate       float64               `gorm:"type:decimal(18,6);default:1" json:"exchangeRate"`
	TotalFC            float64               `gorm:"type:decimal(18,2);default:0" json:"totalFc"`
	Total              float64               `gorm:"type:decimal(18,2);not null" json:"total"`
	PaidAmount         float64               `gorm:"type:decimal(18,2);default:0" json:"paidAmount"`
	Description        string                `gorm:"type:text" json:"description,omitempty"`
	ReferenceNo        string                `gorm:"type:varchar(100)" json:"referenceNo,omitempty"`
	Status             string                `gorm:"type:varchar(20);not null;default:'draft';index" json:"status"` // draft | posted | void
	JournalEntryID     *uuid.UUID            `gorm:"type:uuid;index" json:"journalEntryId,omitempty"`
	PostedAt           *time.Time            `json:"postedAt,omitempty"`
	PostedBy           string                `gorm:"type:varchar(255)" json:"postedBy,omitempty"`
	VoidedAt           *time.Time            `json:"voidedAt,omitempty"`
	VoidedBy           string                `gorm:"type:varchar(255)" json:"voidedBy,omitempty"`
	VoidReason         string                `gorm:"type:varchar(255)" json:"voidReason,omitempty"`
	CreatedByEmail     string                `gorm:"type:varchar(255)" json:"createdByEmail,omitempty"`
	Lines              []DebitCreditNoteLine `gorm:"foreignKey:NoteID" json:"lines,omitempty"`
}

func (DebitCreditNote) TableName() string { return "finance_notes" }

type DebitCreditNoteLine struct {
	types.BaseEntity
	NoteID      uuid.UUID `gorm:"type:uuid;not null;index" json:"noteId"`
	AccountCode string    `gorm:"type:varchar(50);not null" json:"accountCode"`
	Description string    `gorm:"type:varchar(255)" json:"description"`
	AmountFC    float64   `gorm:"type:decimal(18,2);default:0" json:"amountFc"`
	Amount      float64   `gorm:"type:decimal(18,2);not null" json:"amount"`
}

func (DebitCreditNoteLine) TableName() string { return "finance_note_lines" }

// JournalFilter defines query filters for General Journal listing.
type JournalFilter struct {
	Page        int
	PerPage     int
	Search      string
	JournalType string
	Period      string
	From        string
	To          string
	Status      string
	SourceType  string
	AccountID   *uuid.UUID
}

// CashVoucherFilter defines query filters for Cash/Bank vouchers.
type CashVoucherFilter struct {
	Type              string
	Kind              string
	Status            string
	CashBankAccountID *uuid.UUID
	SourceType        string
	PartyType         string
	From              string
	To                string
}

// NoteFilter defines query filters for Debit/Credit notes.
type NoteFilter struct {
	Type      string
	Status    string
	PartyType string
	From      string
	To        string
}

// Optional extension interfaces (kept separate from FinanceRepository so existing
// test fakes that embed nil FinanceRepository continue to pass untouched).

type AccountLookupRepository interface {
	GetAccountByCode(ctx context.Context, code string) (*Account, error)
}

type ExtendedJournalRepository interface {
	ListJournalEntriesFiltered(ctx context.Context, f JournalFilter) ([]JournalEntry, int64, error)
	ListPostedLinesFiltered(ctx context.Context, from, to string, accountIDs []uuid.UUID, partyType string, partyID *uuid.UUID, partyName string) ([]JournalLineDetail, error)
	SumPostedByAccountExcludingType(ctx context.Context, from, to, excludeJournalType string) ([]JournalActualByAccount, error)
	MarkJournalEntryReversed(ctx context.Context, originalID, reversalID uuid.UUID) error
}

type ExtendedCashVoucherRepository interface {
	ListCashVouchersFiltered(ctx context.Context, f CashVoucherFilter) ([]CashVoucher, error)
	ListCashVouchersBySource(ctx context.Context, sourceType string, sourceID uuid.UUID) ([]CashVoucher, error)
	GetCashVoucherBySourceDoc(ctx context.Context, sourceDoc string) (*CashVoucher, error)
	SaveCashVoucherFull(ctx context.Context, v *CashVoucher) error
	DeleteCashVoucher(ctx context.Context, id uuid.UUID) error
}

type PeriodRepository interface {
	GetAccountingPeriod(ctx context.Context, period string) (*AccountingPeriod, error)
	GetCutoffPeriod(ctx context.Context) (*AccountingPeriod, error)
	ListAccountingPeriods(ctx context.Context, year int) ([]AccountingPeriod, error)
	UpsertAccountingPeriod(ctx context.Context, p *AccountingPeriod) error
	CreateAccountingPeriodLog(ctx context.Context, l *AccountingPeriodLog) error
	ListAccountingPeriodLogs(ctx context.Context, period string) ([]AccountingPeriodLog, error)
	CountDraftDocsInPeriod(ctx context.Context, period string) (draftVouchers int64, draftNotes int64, draftTransfers int64, draftMemorials int64, err error)
}

type TransferRepository interface {
	CreateTransfer(ctx context.Context, t *CashBankTransfer) error
	UpdateTransfer(ctx context.Context, t *CashBankTransfer) error
	GetTransferByID(ctx context.Context, id uuid.UUID) (*CashBankTransfer, error)
	ListTransfers(ctx context.Context, status, from, to string) ([]CashBankTransfer, error)
}

type OtherPartyRepository interface {
	CreateOtherParty(ctx context.Context, p *OtherParty) error
	UpdateOtherParty(ctx context.Context, p *OtherParty) error
	GetOtherPartyByID(ctx context.Context, id uuid.UUID) (*OtherParty, error)
	ListOtherParties(ctx context.Context, search, category string) ([]OtherParty, error)
	DeleteOtherParty(ctx context.Context, id uuid.UUID) error
}

type NoteRepository interface {
	CreateNote(ctx context.Context, n *DebitCreditNote) error
	UpdateNote(ctx context.Context, n *DebitCreditNote) error
	GetNoteByID(ctx context.Context, id uuid.UUID) (*DebitCreditNote, error)
	ListNotes(ctx context.Context, f NoteFilter) ([]DebitCreditNote, error)
}

type FinanceRepository interface {
	// Cash Advances (KBS)
	CreateCashAdvance(ctx context.Context, ca *CashAdvance) error
	UpdateCashAdvance(ctx context.Context, ca *CashAdvance) error
	GetCashAdvanceByID(ctx context.Context, id uuid.UUID) (*CashAdvance, error)
	ListCashAdvances(ctx context.Context, status, from, to string) ([]CashAdvance, error)
	CountCashAdvances(ctx context.Context, numberPrefix string) (int64, error)
	CountCashRequests(ctx context.Context, numberPrefix string) (int64, error)
	ReplaceCashAdvancePlanLines(ctx context.Context, advanceID uuid.UUID, lines []CashAdvancePlanLine) error
	ReplaceCashAdvanceSettlementLines(ctx context.Context, advanceID uuid.UUID, lines []CashAdvanceSettlementLine) error

	// Cash vouchers
	CreateCashVoucher(ctx context.Context, v *CashVoucher) error
	UpdateCashVoucher(ctx context.Context, v *CashVoucher) error
	VoidCashVoucher(ctx context.Context, v *CashVoucher) error
	GetCashVoucherByID(ctx context.Context, id uuid.UUID) (*CashVoucher, error)
	ListCashVouchers(ctx context.Context, typ, from, to string) ([]CashVoucher, error)
	CountCashVouchers(ctx context.Context, typ, numberPrefix string) (int64, error)

	// Temporary cash advances (KBS)
	CreateTempAdvance(ctx context.Context, a *TempAdvance) error
	GetTempAdvanceByID(ctx context.Context, id uuid.UUID) (*TempAdvance, error)
	ListTempAdvances(ctx context.Context, status, from, to string) ([]TempAdvance, error)
	CountTempAdvances(ctx context.Context, numberPrefix string) (int64, error)
	// SaveTempAdvanceState persists status/posting fields only.
	SaveTempAdvanceState(ctx context.Context, a *TempAdvance) error
	// SettleTempAdvance stores the settlement lines and state in one transaction.
	SettleTempAdvance(ctx context.Context, a *TempAdvance) error

	// ListPostedLines returns posted journal lines in date order. A nil
	// accountIDs filter means every account.
	ListPostedLines(ctx context.Context, from, to string, accountIDs []uuid.UUID) ([]JournalLineDetail, error)

	// Owner capital and other income
	CreateCapitalTransaction(ctx context.Context, c *CapitalTransaction) error
	UpdateCapitalTransaction(ctx context.Context, c *CapitalTransaction) error
	ListCapitalTransactions(ctx context.Context, typ, period string) ([]CapitalTransaction, error)
	CreateOtherIncome(ctx context.Context, o *OtherIncome) error
	UpdateOtherIncome(ctx context.Context, o *OtherIncome) error
	ListOtherIncome(ctx context.Context, category, period string) ([]OtherIncome, error)

	// Accounts
	CreateAccount(ctx context.Context, a *Account) error
	GetAccountByID(ctx context.Context, id uuid.UUID) (*Account, error)
	ListAccounts(ctx context.Context, query types.PaginationQuery) ([]Account, int64, error)
	ListAllAccounts(ctx context.Context) ([]Account, error)
	UpdateAccount(ctx context.Context, a *Account) error
	CountAccounts(ctx context.Context) (int64, error)

	// Journal entries
	CreateJournalEntry(ctx context.Context, je *JournalEntry) error
	GetJournalEntryByID(ctx context.Context, id uuid.UUID) (*JournalEntry, error)
	GetJournalEntryBySourceDoc(ctx context.Context, sourceDoc string) (*JournalEntry, error)
	SumDebitBySourceDocPrefix(ctx context.Context, prefix string) (float64, error)
	ListJournalEntries(ctx context.Context, query types.PaginationQuery) ([]JournalEntry, int64, error)
	ListPostedJournalEntries(ctx context.Context, from, to string) ([]JournalEntry, error)
	UpdateJournalEntryStatus(ctx context.Context, id uuid.UUID, status string) error
	UpdateJournalEntry(ctx context.Context, je *JournalEntry) error
	CountJournalEntries(ctx context.Context) (int64, error)

	// Payables
	CreatePayable(ctx context.Context, p *Payable) error
	GetPayableByID(ctx context.Context, id uuid.UUID) (*Payable, error)
	GetPayableBySourceDoc(ctx context.Context, sourceDoc string) (*Payable, error)
	ListPayables(ctx context.Context, query types.PaginationQuery) ([]Payable, int64, error)
	ListAllPayables(ctx context.Context) ([]Payable, error)
	UpdatePayable(ctx context.Context, p *Payable) error
	CountPayables(ctx context.Context) (int64, error)

	// Receivables
	CreateReceivable(ctx context.Context, r *Receivable) error
	GetReceivableByID(ctx context.Context, id uuid.UUID) (*Receivable, error)
	GetReceivableBySourceDoc(ctx context.Context, sourceDoc string) (*Receivable, error)
	ListReceivables(ctx context.Context, query types.PaginationQuery) ([]Receivable, int64, error)
	ListAllReceivables(ctx context.Context) ([]Receivable, error)
	UpdateReceivable(ctx context.Context, r *Receivable) error
	CountReceivables(ctx context.Context) (int64, error)

	// Petty cash
	CreatePettyCashFund(ctx context.Context, f *PettyCashFund) error
	GetPettyCashFundByID(ctx context.Context, id uuid.UUID) (*PettyCashFund, error)
	ListPettyCashFunds(ctx context.Context, query types.PaginationQuery) ([]PettyCashFund, int64, error)
	UpdatePettyCashFund(ctx context.Context, f *PettyCashFund) error
	CountPettyCashFunds(ctx context.Context) (int64, error)
	CreatePettyCashTransaction(ctx context.Context, t *PettyCashTransaction) error
	ListPettyCashTransactions(ctx context.Context, fundID uuid.UUID) ([]PettyCashTransaction, error)
	GetPettyCashTransactionByID(ctx context.Context, id uuid.UUID) (*PettyCashTransaction, error)
	UpdatePettyCashTransaction(ctx context.Context, t *PettyCashTransaction) error

	// Budgets
	CreateBudget(ctx context.Context, b *Budget) error
	GetBudgetByID(ctx context.Context, id uuid.UUID) (*Budget, error)
	ListBudgets(ctx context.Context, query types.PaginationQuery) ([]Budget, int64, error)
	UpdateBudget(ctx context.Context, b *Budget) error
	DeleteBudget(ctx context.Context, id uuid.UUID) (bool, error)
	CountBudgets(ctx context.Context) (int64, error)

	// Reports
	SumPostedByAccount(ctx context.Context, from, to string) ([]JournalActualByAccount, error)
}

// OpeningBalance stores an editable per-fiscal-year opening balance line for
// a COA account (S3-10). Changes sync to a system OB journal for that year.
type OpeningBalance struct {
	types.BaseEntity
	CompanyID  *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID   *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	FiscalYear int        `gorm:"not null;uniqueIndex:idx_opening_bal_year_acc" json:"fiscalYear"`
	AccountID  uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_opening_bal_year_acc" json:"accountId"`
	Debit      float64    `gorm:"type:decimal(18,2);default:0" json:"debit"`
	Credit     float64    `gorm:"type:decimal(18,2);default:0" json:"credit"`
	Notes      string     `gorm:"type:varchar(255)" json:"notes,omitempty"`
	UpdatedBy  string     `gorm:"type:varchar(255)" json:"updatedBy,omitempty"`
}

func (OpeningBalance) TableName() string {
	return "finance_opening_balances"
}

// ExtendedJournalVoucherRepository adds optional VoucherNumber updates and
// fiscal-year OpeningBalance persistence without breaking existing test fakes.
type ExtendedJournalVoucherRepository interface {
	UpdateJournalVoucherNumber(ctx context.Context, id uuid.UUID, voucherNumber string) error
	ReplaceJournalEntryLines(ctx context.Context, entry *JournalEntry) error
	DeleteJournalEntry(ctx context.Context, id uuid.UUID) error
	DeleteNote(ctx context.Context, id uuid.UUID) error
	ListOpeningBalances(ctx context.Context, fiscalYear int) ([]OpeningBalance, error)
	ReplaceOpeningBalances(ctx context.Context, fiscalYear int, rows []OpeningBalance) error
}

// JournalActualByAccount aggregates posted journal debit/credit totals per account
type JournalActualByAccount struct {
	AccountID   uuid.UUID
	TotalDebit  float64
	TotalCredit float64
}
