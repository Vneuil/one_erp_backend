package application

import (
	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	"github.com/google/uuid"
)

type CategoryCountDTO struct {
	Category    string `json:"category"`
	Label       string `json:"label"`
	Count       int    `json:"count"`
	ClosedCount int    `json:"closedCount"`
}

type CurrencyImpactLineDTO struct {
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

type CurrencyImpactItemDTO struct {
	Category              string                  `json:"category"`
	EntityID              uuid.UUID               `json:"entityId"`
	DocumentNo            string                  `json:"documentNo"`
	Date                  string                  `json:"date"`
	Period                string                  `json:"period"`
	Status                string                  `json:"status"`
	Title                 string                  `json:"title"`
	Counterparty          string                  `json:"counterparty,omitempty"`
	SourceType            string                  `json:"sourceType,omitempty"`
	SourceID              *uuid.UUID              `json:"sourceId,omitempty"`
	SourceNo              string                  `json:"sourceNo,omitempty"`
	Side                  string                  `json:"side,omitempty"`
	CurrentCurrency       string                  `json:"currentCurrency"`
	CurrentRate           float64                 `json:"currentRate"`
	AmountFC              float64                 `json:"amountFc"`
	AmountIDR             float64                 `json:"amountIdr"`
	CounterCurrency       string                  `json:"counterCurrency,omitempty"`
	IsClosedPeriod        bool                    `json:"isClosedPeriod"`
	IsReconciled          bool                    `json:"isReconciled"`
	CompatibleForConvert  bool                    `json:"compatibleForConvert"`
	IncompatibilityReason string                  `json:"incompatibilityReason,omitempty"`
	AllowedActions        []string                `json:"allowedActions"`
	RecommendedAction     string                  `json:"recommendedAction"`
	SuggestedRate         float64                 `json:"suggestedRate"`
	Lines                 []CurrencyImpactLineDTO `json:"lines,omitempty"`
}

type CurrencyChangeImpactDTO struct {
	AccountID           uuid.UUID              `json:"accountId"`
	AccountName         string                 `json:"accountName"`
	AccountNumber       string                 `json:"accountNumber"`
	CurrentCurrency     string                 `json:"currentCurrency"`
	TargetCurrency      string                 `json:"targetCurrency"`
	GLAccountCode       string                 `json:"glAccountCode,omitempty"`
	TotalCount          int                    `json:"totalCount"`
	CanRevise           bool                   `json:"canRevise"`
	BlockReason         string                 `json:"blockReason,omitempty"`
	ClosedPeriods       []string               `json:"closedPeriods"`
	ClosedPeriodTxCount int                    `json:"closedPeriodTxCount"`
	SnapshotHash        string                 `json:"snapshotHash"`
	CurrentBalanceIDR   float64                `json:"currentBalanceIdr"`
	CurrentBalanceFC    float64                `json:"currentBalanceFc"`
	SummaryByCategory   []CategoryCountDTO     `json:"summaryByCategory"`
	ReplacementAccounts []BankAccountOptionDTO `json:"replacementAccounts"`
	Items               []CurrencyImpactItemDTO `json:"items"`
}

type LineAmountRevisionDTO struct {
	LineID   uuid.UUID `json:"lineId"`
	AmountFC float64   `json:"amountFc"`
}

type CurrencyItemRevisionDTO struct {
	Category            string                  `json:"category"`
	EntityID            uuid.UUID               `json:"entityId"`
	Action              string                  `json:"action"`
	TargetBankAccountID *uuid.UUID              `json:"targetBankAccountId,omitempty"`
	ExchangeRate        float64                 `json:"exchangeRate,omitempty"`
	AmountFC            float64                 `json:"amountFc,omitempty"`
	LineAmountsFC       []LineAmountRevisionDTO `json:"lineAmountsFc,omitempty"`
	VoidReason          string                  `json:"voidReason,omitempty"`
}

type ApplyCurrencyRevisionDTO struct {
	TargetCurrency string                    `json:"targetCurrency"`
	Reason         string                    `json:"reason"`
	SnapshotHash   string                    `json:"snapshotHash"`
	AccountUpdates *CreateBankAccountDTO     `json:"accountUpdates,omitempty"`
	Items          []CurrencyItemRevisionDTO `json:"items"`
}

type CurrencyRevisionValidationDTO struct {
	Valid               bool              `json:"valid"`
	CanApply            bool              `json:"canApply"`
	SnapshotStale       bool              `json:"snapshotStale"`
	ClosedPeriodBlocked bool              `json:"closedPeriodBlocked"`
	ProjectedBalanceIDR float64           `json:"projectedBalanceIdr"`
	ProjectedBalanceFC  float64           `json:"projectedBalanceFc"`
	ItemErrors          map[string]string `json:"itemErrors"`
	GlobalErrors        []string          `json:"globalErrors"`
}

type CurrencyRevisionResultDTO struct {
	Account         *BankAccountResponseDTO `json:"account"`
	RevisedCount    int                     `json:"revisedCount"`
	ConvertedCount  int                     `json:"convertedCount"`
	ReassignedCount int                     `json:"reassignedCount"`
	VoidedCount     int                     `json:"voidedCount"`
	DeletedCount    int                     `json:"deletedCount"`
	KeptCount       int                     `json:"keptCount"`
	ZeroedCount     int                     `json:"zeroedCount"`
}

type ReplaceCurrencyAccountDTO struct {
	CreateBankAccountDTO
	DeactivateReason string `json:"deactivateReason,omitempty"`
}

type ReplaceCurrencyAccountResultDTO struct {
	OldAccount *BankAccountResponseDTO `json:"oldAccount"`
	NewAccount *BankAccountResponseDTO `json:"newAccount"`
}

func categoryLabelID(cat string) string {
	switch cat {
	case domain.RevCatOpeningBalance:
		return "Saldo Awal Rekening"
	case domain.RevCatCashVoucher:
		return "Bukti Kas / Bank Manual"
	case domain.RevCatInvoicePayment:
		return "Pembayaran Invoice / DP"
	case domain.RevCatTransfer:
		return "Transfer Antar Kas / Bank"
	case domain.RevCatOtherJournal:
		return "Jurnal Umum & Sumber Lain"
	case domain.RevCatStatementLine:
		return "Mutasi Rekening Koran"
	case domain.RevCatSalesInvoiceRef:
		return "Referensi Faktur Penjualan"
	case domain.RevCatTradeInvoiceRef:
		return "Referensi PI / CI / SC"
	case domain.RevCatCompanyDefaultRef:
		return "Rekening Default Perusahaan"
	default:
		return cat
	}
}
