package domain

import (
	"context"

	"github.com/google/uuid"
)

// Currency revision item categories.
const (
	RevCatOpeningBalance   = "opening_balance"
	RevCatCashVoucher      = "cash_voucher"
	RevCatInvoicePayment   = "invoice_payment"
	RevCatTransfer         = "transfer"
	RevCatOtherJournal     = "other_journal"
	RevCatStatementLine    = "statement_line"
	RevCatSalesInvoiceRef  = "sales_invoice_ref"
	RevCatTradeInvoiceRef  = "trade_invoice_ref"
	RevCatCompanyDefaultRef = "company_default_ref"
)

// Currency revision actions.
const (
	RevActionConvert  = "convert"
	RevActionReassign = "reassign"
	RevActionVoid     = "void"
	RevActionDelete   = "delete"
	RevActionKeep     = "keep"
	RevActionClear    = "clear"
	RevActionZeroOut  = "zero_out"
)

// CurrencyImpactLine represents a single detail line of a voucher or journal entry.
type CurrencyImpactLine struct {
	LineID      uuid.UUID `json:"lineId"`
	AccountID   uuid.UUID `json:"accountId,omitempty"`
	AccountCode string    `json:"accountCode"`
	AccountName string    `json:"accountName,omitempty"`
	Description string    `json:"description,omitempty"`
	Debit       float64   `json:"debit"`
	Credit      float64   `json:"credit"`
	AmountFC    float64   `json:"amountFc"`
	AmountIDR   float64   `json:"amountIdr"`
	IsCashBank  bool      `json:"isCashBank"`
}

// CurrencyImpactItem is a single record affected by a bank account currency change.
type CurrencyImpactItem struct {
	Category              string               `json:"category"`
	EntityID              uuid.UUID            `json:"entityId"`
	DocumentNo            string               `json:"documentNo"`
	Date                  string               `json:"date"`
	Period                string               `json:"period"`
	Status                string               `json:"status"`
	Title                 string               `json:"title"`
	Counterparty          string               `json:"counterparty,omitempty"`
	SourceType            string               `json:"sourceType,omitempty"`
	SourceID              *uuid.UUID           `json:"sourceId,omitempty"`
	SourceNo              string               `json:"sourceNo,omitempty"`
	Side                  string               `json:"side,omitempty"` // from | to | both (for transfers)
	CurrentCurrency       string               `json:"currentCurrency"`
	CurrentRate           float64              `json:"currentRate"`
	AmountFC              float64              `json:"amountFc"`
	AmountIDR             float64              `json:"amountIdr"`
	CounterCurrency       string               `json:"counterCurrency,omitempty"`
	IsClosedPeriod        bool                 `json:"isClosedPeriod"`
	IsReconciled          bool                 `json:"isReconciled"`
	CompatibleForConvert  bool                 `json:"compatibleForConvert"`
	IncompatibilityReason string               `json:"incompatibilityReason,omitempty"`
	AllowedActions        []string             `json:"allowedActions"`
	RecommendedAction     string               `json:"recommendedAction"`
	Lines                 []CurrencyImpactLine `json:"lines,omitempty"`
	UpdatedAtUnix         int64                `json:"-"`
}

// CurrencyImpactScan is the full scan result produced by CurrencyRevisionRepository.ScanImpact.
type CurrencyImpactScan struct {
	AccountID           uuid.UUID
	GLAccountCode       string
	TotalCount          int
	ClosedPeriods       []string
	ClosedPeriodTxCount int
	SnapshotHash        string
	Items               []CurrencyImpactItem
}

// LineAmountRevision specifies a per-line FC amount override for multi-line vouchers or journals.
type LineAmountRevision struct {
	LineID   uuid.UUID `json:"lineId"`
	AmountFC float64   `json:"amountFc"`
}

// CurrencyItemRevision specifies the user's chosen resolution for one impacted item.
type CurrencyItemRevision struct {
	Category            string               `json:"category"`
	EntityID            uuid.UUID            `json:"entityId"`
	Action              string               `json:"action"`
	TargetBankAccountID *uuid.UUID           `json:"targetBankAccountId,omitempty"`
	ExchangeRate        float64              `json:"exchangeRate,omitempty"`
	AmountFC            float64              `json:"amountFc,omitempty"`
	LineAmountsFC       []LineAmountRevision `json:"lineAmountsFc,omitempty"`
	VoidReason          string               `json:"voidReason,omitempty"`
}

// AccountMasterUpdates carries optional non-currency master fields updated atomically alongside currency revision.
type AccountMasterUpdates struct {
	Name          *string
	Code          *string
	VoucherPrefix *string
	AccountHolder *string
	Branch        *string
	CreditLimit   *float64
	IsActive      *bool
	Status        *string
}

// CurrencyRevisionCommand is the validated input to ApplyRevisionTx.
type CurrencyRevisionCommand struct {
	AccountID      uuid.UUID
	TargetCurrency string
	Reason         string
	SnapshotHash   string
	AccountUpdates *AccountMasterUpdates
	Items          []CurrencyItemRevision
}

// CurrencyRevisionApplyResult summarizes what ApplyRevisionTx committed.
type CurrencyRevisionApplyResult struct {
	Account         *BankAccount
	RevisedCount    int
	ConvertedCount  int
	ReassignedCount int
	VoidedCount     int
	DeletedCount    int
	KeptCount       int
	ZeroedCount     int
}

// CurrencyRevisionOpeningBalance carries opening balance details for creating a replacement account.
type CurrencyRevisionOpeningBalance struct {
	OpeningBalance   float64
	OpeningBalanceFC float64
	OpeningRate      float64
	OpeningDate      string
}

// CurrencyRevisionRepository performs cross-module impact scanning, atomic currency revision,
// and Option 2 atomic account replacement (deactivate old + create new).
type CurrencyRevisionRepository interface {
	ScanImpact(ctx context.Context, account *BankAccount, targetCurrency string) (*CurrencyImpactScan, error)
	ApplyRevisionTx(ctx context.Context, cmd CurrencyRevisionCommand) (*CurrencyRevisionApplyResult, error)
	ReplaceAccountWithNewCurrencyTx(ctx context.Context, oldAccountID uuid.UUID, deactivateReason string, newAccount *BankAccount) (*BankAccount, *BankAccount, error)
}
