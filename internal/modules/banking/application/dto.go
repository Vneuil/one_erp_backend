package application

import (
	"time"

	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	"github.com/google/uuid"
)

// Master Bank

type CreateBankDTO struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	ShortName      string `json:"shortName"`
	SwiftCode      string `json:"swiftCode,omitempty"`
	BIClearingCode string `json:"biClearingCode,omitempty"`
	IsActive       *bool  `json:"isActive,omitempty"`
}

type BankResponseDTO struct {
	ID             uuid.UUID `json:"id"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	ShortName      string    `json:"shortName"`
	SwiftCode      string    `json:"swiftCode,omitempty"`
	BIClearingCode string    `json:"biClearingCode,omitempty"`
	IsActive       bool      `json:"isActive"`
	CreatedAt      time.Time `json:"createdAt"`
}

func ToBankResponse(b *domain.Bank) *BankResponseDTO {
	if b == nil {
		return nil
	}
	return &BankResponseDTO{
		ID:             b.ID,
		Code:           b.Code,
		Name:           b.Name,
		ShortName:      b.ShortName,
		SwiftCode:      b.SwiftCode,
		BIClearingCode: b.BIClearingCode,
		IsActive:       b.IsActive,
		CreatedAt:      b.CreatedAt,
	}
}

// Master Rekening (Cash, Bank, Credit Card)

type CreateBankAccountDTO struct {
	Type              string     `json:"type"` // cash | bank | credit_card
	BankID            *uuid.UUID `json:"bankId,omitempty"`
	BankName          string     `json:"bankName"`
	Code              string     `json:"code"`
	Name              string     `json:"name"`
	AccountNumber     string     `json:"accountNumber"`
	AccountHolder     string     `json:"accountHolder"`
	Currency          string     `json:"currency"`
	VoucherPrefix     string     `json:"voucherPrefix"`
	Branch            string     `json:"branch"`
	LinkedGLAccountID *uuid.UUID `json:"linkedGlAccountId,omitempty"`
	Status            string     `json:"status"`
	IsActive          *bool      `json:"isActive,omitempty"`
	InitialBalance    float64    `json:"initialBalance"`
	OpeningBalance    float64    `json:"openingBalance"`
	OpeningBalanceFC  float64    `json:"openingBalanceFc"`
	OpeningRate       float64    `json:"openingRate"`
	OpeningDate       string     `json:"openingDate"`
	CreditLimit       float64    `json:"creditLimit"`
}

type BankAccountResponseDTO struct {
	ID                uuid.UUID  `json:"id"`
	Type              string     `json:"type"`
	BankID            *uuid.UUID `json:"bankId,omitempty"`
	BankName          string     `json:"bankName"`
	SwiftCode         string     `json:"swiftCode,omitempty"`
	Code              string     `json:"code"`
	Name              string     `json:"name"`
	AccountNumber     string     `json:"accountNumber"`
	AccountHolder     string     `json:"accountHolder"`
	Currency          string     `json:"currency"`
	VoucherPrefix     string     `json:"voucherPrefix"`
	CurrentBalance    float64    `json:"currentBalance"`
	CurrentBalanceFC  float64    `json:"currentBalanceFc"`
	OpeningBalance    float64    `json:"openingBalance"`
	OpeningBalanceFC  float64    `json:"openingBalanceFc"`
	OpeningRate       float64    `json:"openingRate"`
	OpeningDate       string     `json:"openingDate"`
	CreditLimit       float64    `json:"creditLimit"`
	Branch            string     `json:"branch"`
	LinkedGLAccountID *uuid.UUID `json:"linkedGlAccountId,omitempty"`
	GLAccountCode     string     `json:"glAccountCode,omitempty"`
	GLAccountName     string     `json:"glAccountName,omitempty"`
	Status            string     `json:"status"`
	IsActive          bool       `json:"isActive"`
	HasTransactions   bool       `json:"hasTransactions"`
	UnreconciledCount int64      `json:"unreconciledCount"`
	CreatedAt         time.Time  `json:"createdAt"`
}

type BankAccountOptionDTO struct {
	ID            uuid.UUID  `json:"id"`
	Type          string     `json:"type"`
	BankID        *uuid.UUID `json:"bankId,omitempty"`
	BankName      string     `json:"bankName"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	AccountNumber string     `json:"accountNumber"`
	Currency      string     `json:"currency"`
	VoucherPrefix string     `json:"voucherPrefix"`
	GLAccountID   *uuid.UUID `json:"glAccountId,omitempty"`
	GLAccountCode string     `json:"glAccountCode"`
	BalanceIDR    float64    `json:"balanceIdr"`
	BalanceFC     float64    `json:"balanceFc"`
	CreditLimit   float64    `json:"creditLimit"`
}

func ToBankAccountResponse(a *domain.BankAccount, unreconciledCount int64) *BankAccountResponseDTO {
	if a == nil {
		return nil
	}
	typ := a.Type
	if typ == "" {
		typ = "bank"
	}
	curr := a.Currency
	if curr == "" {
		curr = "IDR"
	}
	name := a.Name
	if name == "" {
		name = a.BankName
	}
	return &BankAccountResponseDTO{
		ID:                a.ID,
		Type:              typ,
		BankID:            a.BankID,
		BankName:          a.BankName,
		Code:              a.Code,
		Name:              name,
		AccountNumber:     a.AccountNumber,
		AccountHolder:     a.AccountHolder,
		Currency:          curr,
		VoucherPrefix:     a.VoucherPrefix,
		CurrentBalance:    a.CurrentBalance,
		CurrentBalanceFC:  a.CurrentBalance,
		OpeningBalance:    a.OpeningBalance,
		OpeningBalanceFC:  a.OpeningBalanceFC,
		OpeningRate:       a.OpeningRate,
		OpeningDate:       a.OpeningDate,
		CreditLimit:       a.CreditLimit,
		Branch:            a.Branch,
		LinkedGLAccountID: a.LinkedGLAccountID,
		Status:            a.Status,
		IsActive:          a.IsActive,
		UnreconciledCount: unreconciledCount,
		CreatedAt:         a.CreatedAt,
	}
}

// Statement lines

type CreateStatementLineDTO struct {
	TransactionDate string  `json:"transactionDate"`
	Description     string  `json:"description"`
	Amount          float64 `json:"amount"`
}

type ImportStatementLinesDTO struct {
	Lines []CreateStatementLineDTO `json:"lines"`
}

type ManualMatchDTO struct {
	JournalLineID uuid.UUID `json:"journalLineId"`
}

type StatementLineResponseDTO struct {
	ID                   uuid.UUID  `json:"id"`
	BankAccountID        uuid.UUID  `json:"bankAccountId"`
	TransactionDate      string     `json:"transactionDate"`
	Description          string     `json:"description"`
	Amount               float64    `json:"amount"`
	IsReconciled         bool       `json:"isReconciled"`
	ReconciledAt         *string    `json:"reconciledAt,omitempty"`
	MatchedJournalLineID *uuid.UUID `json:"matchedJournalLineId,omitempty"`
	CreatedAt            time.Time  `json:"createdAt"`
}

func ToStatementLineResponse(l *domain.BankStatementLine) *StatementLineResponseDTO {
	if l == nil {
		return nil
	}
	return &StatementLineResponseDTO{
		ID:                   l.ID,
		BankAccountID:        l.BankAccountID,
		TransactionDate:      l.TransactionDate,
		Description:          l.Description,
		Amount:               l.Amount,
		IsReconciled:         l.IsReconciled,
		ReconciledAt:         l.ReconciledAt,
		MatchedJournalLineID: l.MatchedJournalLineID,
		CreatedAt:            l.CreatedAt,
	}
}

func ToStatementLineResponseList(lines []domain.BankStatementLine) []StatementLineResponseDTO {
	result := make([]StatementLineResponseDTO, len(lines))
	for i, l := range lines {
		result[i] = *ToStatementLineResponse(&l)
	}
	return result
}

// Reconciliation

type ReconcileSummaryDTO struct {
	MatchedCount      int `json:"matchedCount"`
	UnreconciledCount int `json:"unreconciledCount"`
}
