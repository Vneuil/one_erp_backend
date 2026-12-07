package domain

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// Bank is the Master Bank entity (BCA, Mandiri, CIMB Niaga, BRI, etc.).
type Bank struct {
	types.BaseEntity
	CompanyID      *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Code           string     `gorm:"type:varchar(20);not null;index" json:"code"`
	Name           string     `gorm:"type:varchar(255);not null" json:"name"`
	ShortName      string     `gorm:"type:varchar(50)" json:"shortName"`
	SwiftCode      string     `gorm:"type:varchar(20)" json:"swiftCode,omitempty"`
	BIClearingCode string     `gorm:"type:varchar(20)" json:"biClearingCode,omitempty"`
	IsActive       bool       `gorm:"default:true" json:"isActive"`
}

func (Bank) TableName() string {
	return "banking_banks"
}

// BankAccount represents a company Cash, Bank, or Credit Card account (Master Rekening).
type BankAccount struct {
	types.BaseEntity
	CompanyID *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	// TenantID scopes this account to a branch/subsidiary Tenant within
	// the Company's database (nil for companies with only their default Tenant).
	TenantID          *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Type              string     `gorm:"type:varchar(20);not null;default:'bank';index" json:"type"` // cash | bank | credit_card
	BankID            *uuid.UUID `gorm:"type:uuid;index" json:"bankId,omitempty"`
	BankName          string     `gorm:"type:varchar(255)" json:"bankName"`
	Code              string     `gorm:"type:varchar(30);index" json:"code"`
	Name              string     `gorm:"type:varchar(255)" json:"name"`
	AccountNumber     string     `gorm:"type:varchar(50);index" json:"accountNumber"`
	AccountHolder     string     `gorm:"type:varchar(255)" json:"accountHolder"`
	Currency          string     `gorm:"type:varchar(10);default:'IDR'" json:"currency"`
	VoucherPrefix     string     `gorm:"type:varchar(20);index" json:"voucherPrefix"`
	CurrentBalance    float64    `gorm:"type:decimal(18,2);default:0" json:"currentBalance"`
	OpeningBalance    float64    `gorm:"type:decimal(18,2);default:0" json:"openingBalance"`
	OpeningBalanceFC  float64    `gorm:"type:decimal(18,2);default:0" json:"openingBalanceFc"`
	OpeningRate       float64    `gorm:"type:decimal(18,6);default:1" json:"openingRate"`
	OpeningDate       string     `gorm:"type:varchar(10);default:'2026-12-01'" json:"openingDate"`
	CreditLimit       float64    `gorm:"type:decimal(18,2);default:0" json:"creditLimit"`
	Branch            string     `gorm:"type:varchar(255)" json:"branch"`
	LinkedGLAccountID *uuid.UUID `gorm:"type:uuid;index" json:"linkedGlAccountId,omitempty"`
	Status            string     `gorm:"type:varchar(20);default:'active'" json:"status"`
	IsActive          bool       `gorm:"default:true" json:"isActive"`
}

func (BankAccount) TableName() string {
	return "banking_bank_accounts"
}

// BankStatementLine is a single line from an imported bank statement.
type BankStatementLine struct {
	types.BaseEntity
	BankAccountID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"bankAccountId"`
	TransactionDate      string     `gorm:"type:varchar(50);not null" json:"transactionDate"`
	Description          string     `gorm:"type:varchar(255)" json:"description"`
	Amount               float64    `gorm:"type:decimal(18,2);not null" json:"amount"` // positive = credit/inflow, negative = debit/outflow
	IsReconciled         bool       `gorm:"default:false" json:"isReconciled"`
	ReconciledAt         *string    `gorm:"type:varchar(50)" json:"reconciledAt,omitempty"`
	MatchedJournalLineID *uuid.UUID `gorm:"type:uuid;index" json:"matchedJournalLineId,omitempty"`
}

func (BankStatementLine) TableName() string {
	return "banking_bank_statement_lines"
}

// GLAccountInfo is a loose read projection of finance_accounts.
type GLAccountInfo struct {
	ID   uuid.UUID
	Code string
	Name string
}

// GLAccountTotals aggregates posted journal debits/credits for an account.
type GLAccountTotals struct {
	AccountID   uuid.UUID
	TotalDebit  float64
	TotalCredit float64
	DebitFC     float64
	CreditFC    float64
	LineCount   int64
}

// GLMutationLine is a posted journal line for one cash/bank GL account.
type GLMutationLine struct {
	JournalEntryID uuid.UUID
	AccountID      uuid.UUID
	Date           string
	EntryNumber    string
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

type BankingRepository interface {
	// Banks (Master Bank)
	CreateBank(ctx context.Context, b *Bank) error
	GetBankByID(ctx context.Context, id uuid.UUID) (*Bank, error)
	GetBankByCode(ctx context.Context, code string) (*Bank, error)
	ListBanks(ctx context.Context, search string, activeOnly bool) ([]Bank, error)
	UpdateBank(ctx context.Context, b *Bank) error

	// Bank / Cash / Credit-Card accounts (Master Rekening)
	CreateBankAccount(ctx context.Context, a *BankAccount) error
	GetBankAccountByID(ctx context.Context, id uuid.UUID) (*BankAccount, error)
	GetBankAccountByVoucherPrefix(ctx context.Context, prefix string) (*BankAccount, error)
	ListBankAccounts(ctx context.Context, query types.PaginationQuery) ([]BankAccount, int64, error)
	ListAllBankAccounts(ctx context.Context, activeOnly bool) ([]BankAccount, error)
	UpdateBankAccount(ctx context.Context, a *BankAccount) error
	CountBankAccounts(ctx context.Context) (int64, error)

	// Statement lines & reconciliation
	CreateBankStatementLine(ctx context.Context, l *BankStatementLine) error
	CreateBankStatementLines(ctx context.Context, lines []BankStatementLine) error
	GetBankStatementLineByID(ctx context.Context, id uuid.UUID) (*BankStatementLine, error)
	ListBankStatementLines(ctx context.Context, bankAccountID uuid.UUID, query types.PaginationQuery) ([]BankStatementLine, int64, error)
	ListUnreconciledStatementLines(ctx context.Context, bankAccountID uuid.UUID) ([]BankStatementLine, error)
	CountUnreconciledStatementLinesAsOf(ctx context.Context, bankAccountID uuid.UUID, asOf string) (int64, error)
	UpdateBankStatementLine(ctx context.Context, l *BankStatementLine) error
	CountUnreconciledStatementLines(ctx context.Context, bankAccountID uuid.UUID) (int64, error)

	// Loose cross-module read queries into finance tables (no FK)
	FindCandidateJournalLines(ctx context.Context, glAccountID uuid.UUID) ([]JournalLineCandidate, error)
	GetJournalLineByID(ctx context.Context, id uuid.UUID) (*JournalLineCandidate, error)
	GetGLAccountsByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]GLAccountInfo, error)
	SumPostedByGLAccountIDs(ctx context.Context, glAccountIDs []uuid.UUID, from, to string) (map[uuid.UUID]GLAccountTotals, error)
	ListGLMutations(ctx context.Context, glAccountIDs []uuid.UUID, from, to string) ([]GLMutationLine, error)
}

// JournalLineCandidate is a minimal read projection of finance.JournalLine used for matching.
// It is populated via a loose cross-module query (no FK), matching the finance/procurement convention.
type JournalLineCandidate struct {
	ID        uuid.UUID
	AccountID uuid.UUID
	Date      string
	Debit     float64
	Credit    float64
}
