package infrastructure

import (
	"context"
	"strings"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type cashBankResolver struct {
	repo *bankingRepository
}

func NewCashBankAccountResolver(db *gorm.DB) financeApp.CashBankAccountResolver {
	return &cashBankResolver{repo: &bankingRepository{db: db}}
}

func (r *cashBankResolver) ResolveAccount(ctx context.Context, id uuid.UUID) (*financeApp.ResolvedCashBankAccount, error) {
	acct, err := r.repo.GetBankAccountByID(ctx, id)
	if err != nil || acct == nil {
		return nil, err
	}
	var glCode string
	if acct.LinkedGLAccountID != nil {
		infos, err := r.repo.GetGLAccountsByIDs(ctx, []uuid.UUID{*acct.LinkedGLAccountID})
		if err != nil {
			return nil, err
		}
		if info, ok := infos[*acct.LinkedGLAccountID]; ok {
			glCode = info.Code
		}
	}
	typ := acct.Type
	if typ == "" {
		typ = "bank"
	}
	curr := strings.ToUpper(strings.TrimSpace(acct.Currency))
	if curr == "" {
		curr = "IDR"
	}
	name := acct.Name
	if name == "" {
		name = acct.BankName
	}
	return &financeApp.ResolvedCashBankAccount{
		ID:            acct.ID,
		Type:          typ,
		BankName:      acct.BankName,
		Name:          name,
		Currency:      curr,
		VoucherPrefix: acct.VoucherPrefix,
		GLAccountID:   acct.LinkedGLAccountID,
		GLAccountCode: glCode,
		IsActive:      acct.IsActive && acct.Status == "active",
	}, nil
}

type reconciliationChecker struct {
	repo *bankingRepository
}

func NewReconciliationChecker(db *gorm.DB) financeApp.ReconciliationChecker {
	return &reconciliationChecker{repo: &bankingRepository{db: db}}
}

func (c *reconciliationChecker) UnreconciledAccountsAsOf(ctx context.Context, periodEnd string) ([]financeApp.UnreconciledBankAccountDTO, error) {
	if !c.repo.db.Migrator().HasTable("banking_bank_accounts") || !c.repo.db.Migrator().HasTable("banking_bank_statement_lines") {
		return []financeApp.UnreconciledBankAccountDTO{}, nil
	}
	accounts, err := c.repo.ListAllBankAccounts(ctx, true)
	if err != nil {
		return nil, err
	}
	var out []financeApp.UnreconciledBankAccountDTO
	for _, a := range accounts {
		if a.Type == "cash" {
			continue
		}
		cnt, err := c.repo.CountUnreconciledStatementLinesAsOf(ctx, a.ID, periodEnd)
		if err != nil {
			return nil, err
		}
		if cnt > 0 {
			name := a.Name
			if name == "" {
				name = a.BankName
			}
			out = append(out, financeApp.UnreconciledBankAccountDTO{
				BankAccountID:     a.ID,
				Name:              name,
				AccountNumber:     a.AccountNumber,
				UnreconciledCount: cnt,
			})
		}
	}
	return out, nil
}
