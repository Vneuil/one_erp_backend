package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type bankingRepository struct {
	db *gorm.DB
}

func NewBankingRepository(db *gorm.DB) domain.BankingRepository {
	return &bankingRepository{db: db}
}

// Banks (Master Bank)

func (r *bankingRepository) CreateBank(ctx context.Context, b *domain.Bank) error {
	tenantctx.SetTenantID(ctx, &b.TenantID)
	return r.db.WithContext(ctx).Create(b).Error
}

func (r *bankingRepository) GetBankByID(ctx context.Context, id uuid.UUID) (*domain.Bank, error) {
	var b domain.Bank
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *bankingRepository) GetBankByCode(ctx context.Context, code string) (*domain.Bank, error) {
	var found []domain.Bank
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("UPPER(code) = ?", strings.ToUpper(strings.TrimSpace(code))).Limit(1).Find(&found).Error
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return &found[0], nil
}

func (r *bankingRepository) ListBanks(ctx context.Context, search string, activeOnly bool) ([]domain.Bank, error) {
	var out []domain.Bank
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.Bank{}))
	if search != "" {
		pat := fmt.Sprintf("%%%s%%", search)
		db = db.Where("code ILIKE ? OR name ILIKE ? OR short_name ILIKE ?", pat, pat, pat)
	}
	if activeOnly {
		db = db.Where("is_active = ?", true)
	}
	err := db.Order("name asc").Find(&out).Error
	return out, err
}

func (r *bankingRepository) UpdateBank(ctx context.Context, b *domain.Bank) error {
	return r.db.WithContext(ctx).Save(b).Error
}

// Bank / Cash / Credit Card accounts

func (r *bankingRepository) CreateBankAccount(ctx context.Context, a *domain.BankAccount) error {
	tenantctx.SetTenantID(ctx, &a.TenantID)
	return r.db.WithContext(ctx).Create(a).Error
}

func (r *bankingRepository) GetBankAccountByID(ctx context.Context, id uuid.UUID) (*domain.BankAccount, error) {
	var a domain.BankAccount
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).First(&a).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

func (r *bankingRepository) GetBankAccountByVoucherPrefix(ctx context.Context, prefix string) (*domain.BankAccount, error) {
	var found []domain.BankAccount
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("UPPER(voucher_prefix) = ?", strings.ToUpper(strings.TrimSpace(prefix))).Limit(1).Find(&found).Error
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return &found[0], nil
}

func (r *bankingRepository) ListBankAccounts(ctx context.Context, query types.PaginationQuery) ([]domain.BankAccount, int64, error) {
	var accounts []domain.BankAccount
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.BankAccount{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("bank_name ILIKE ? OR account_number ILIKE ? OR name ILIKE ? OR code ILIKE ? OR voucher_prefix ILIKE ?", pattern, pattern, pattern, pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Order("type asc, code asc, created_at desc").Offset(offset).Limit(query.PerPage).Find(&accounts).Error
	return accounts, total, err
}

func (r *bankingRepository) ListAllBankAccounts(ctx context.Context, activeOnly bool) ([]domain.BankAccount, error) {
	var accounts []domain.BankAccount
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.BankAccount{}))
	if activeOnly {
		db = db.Where("is_active = ? AND status = ?", true, "active")
	}
	err := db.Order("type asc, code asc, name asc").Find(&accounts).Error
	return accounts, err
}

func (r *bankingRepository) UpdateBankAccount(ctx context.Context, a *domain.BankAccount) error {
	return r.db.WithContext(ctx).Save(a).Error
}

func (r *bankingRepository) CountBankAccounts(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.BankAccount{}).Count(&total).Error
	return total, err
}

// Statement lines

func (r *bankingRepository) CreateBankStatementLine(ctx context.Context, l *domain.BankStatementLine) error {
	return r.db.WithContext(ctx).Create(l).Error
}

func (r *bankingRepository) CreateBankStatementLines(ctx context.Context, lines []domain.BankStatementLine) error {
	if len(lines) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&lines).Error
}

func (r *bankingRepository) GetBankStatementLineByID(ctx context.Context, id uuid.UUID) (*domain.BankStatementLine, error) {
	var l domain.BankStatementLine
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&l).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &l, nil
}

func (r *bankingRepository) ListBankStatementLines(ctx context.Context, bankAccountID uuid.UUID, query types.PaginationQuery) ([]domain.BankStatementLine, int64, error) {
	var lines []domain.BankStatementLine
	var total int64

	db := r.db.WithContext(ctx).Model(&domain.BankStatementLine{}).Where("bank_account_id = ?", bankAccountID)
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("description ILIKE ?", pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Order("transaction_date desc").Offset(offset).Limit(query.PerPage).Find(&lines).Error
	return lines, total, err
}

func (r *bankingRepository) ListUnreconciledStatementLines(ctx context.Context, bankAccountID uuid.UUID) ([]domain.BankStatementLine, error) {
	var lines []domain.BankStatementLine
	err := r.db.WithContext(ctx).
		Where("bank_account_id = ? AND is_reconciled = ?", bankAccountID, false).
		Order("transaction_date asc").
		Find(&lines).Error
	return lines, err
}

func (r *bankingRepository) CountUnreconciledStatementLinesAsOf(ctx context.Context, bankAccountID uuid.UUID, asOf string) (int64, error) {
	var total int64
	db := r.db.WithContext(ctx).Model(&domain.BankStatementLine{}).
		Where("bank_account_id = ? AND is_reconciled = ?", bankAccountID, false)
	if asOf != "" {
		db = db.Where("transaction_date <= ?", asOf)
	}
	err := db.Count(&total).Error
	return total, err
}

func (r *bankingRepository) UpdateBankStatementLine(ctx context.Context, l *domain.BankStatementLine) error {
	return r.db.WithContext(ctx).Save(l).Error
}

func (r *bankingRepository) CountUnreconciledStatementLines(ctx context.Context, bankAccountID uuid.UUID) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.BankStatementLine{}).
		Where("bank_account_id = ? AND is_reconciled = ?", bankAccountID, false).
		Count(&total).Error
	return total, err
}

// Journal lines - loose cross-module read against finance tables (no FK, matches finance/procurement convention)

func (r *bankingRepository) FindCandidateJournalLines(ctx context.Context, glAccountID uuid.UUID) ([]domain.JournalLineCandidate, error) {
	var results []domain.JournalLineCandidate
	err := r.db.WithContext(ctx).
		Table("finance_journal_lines AS l").
		Select("l.id AS id, l.account_id AS account_id, e.date AS date, l.debit AS debit, l.credit AS credit").
		Joins("JOIN finance_journal_entries AS e ON e.id = l.journal_entry_id").
		Where("l.account_id = ?", glAccountID).
		Where("e.status = ?", "posted").
		Where("e.deleted_at IS NULL").
		Where("l.deleted_at IS NULL").
		Where("l.id NOT IN (SELECT matched_journal_line_id FROM banking_bank_statement_lines WHERE matched_journal_line_id IS NOT NULL AND deleted_at IS NULL)").
		Scan(&results).Error
	return results, err
}

func (r *bankingRepository) GetJournalLineByID(ctx context.Context, id uuid.UUID) (*domain.JournalLineCandidate, error) {
	var result domain.JournalLineCandidate
	err := r.db.WithContext(ctx).
		Table("finance_journal_lines AS l").
		Select("l.id AS id, l.account_id AS account_id, e.date AS date, l.debit AS debit, l.credit AS credit").
		Joins("JOIN finance_journal_entries AS e ON e.id = l.journal_entry_id").
		Where("l.id = ?", id).
		Where("l.deleted_at IS NULL").
		Scan(&result).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if result.ID == uuid.Nil {
		return nil, nil
	}
	return &result, nil
}

func (r *bankingRepository) GetGLAccountsByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.GLAccountInfo, error) {
	out := make(map[uuid.UUID]domain.GLAccountInfo)
	if len(ids) == 0 || !r.db.Migrator().HasTable("finance_accounts") {
		return out, nil
	}
	var rows []domain.GLAccountInfo
	err := r.db.WithContext(ctx).Table("finance_accounts").
		Select("id, code, name").
		Where("id IN ? AND deleted_at IS NULL", ids).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

func (r *bankingRepository) SumPostedByGLAccountIDs(ctx context.Context, glAccountIDs []uuid.UUID, from, to string) (map[uuid.UUID]domain.GLAccountTotals, error) {
	out := make(map[uuid.UUID]domain.GLAccountTotals)
	if len(glAccountIDs) == 0 || !r.db.Migrator().HasTable("finance_journal_lines") {
		return out, nil
	}
	var rows []domain.GLAccountTotals
	db := r.db.WithContext(ctx).
		Table("finance_journal_lines AS l").
		Select("l.account_id AS account_id, COALESCE(SUM(l.debit),0) AS total_debit, COALESCE(SUM(l.credit),0) AS total_credit, COALESCE(SUM(CASE WHEN l.debit_fc > 0 THEN l.debit_fc ELSE l.debit END),0) AS debit_fc, COALESCE(SUM(CASE WHEN l.credit_fc > 0 THEN l.credit_fc ELSE l.credit END),0) AS credit_fc, COUNT(*) AS line_count").
		Joins("JOIN finance_journal_entries AS e ON e.id = l.journal_entry_id").
		Where("e.status = ?", "posted").
		Where("e.deleted_at IS NULL").
		Where("l.deleted_at IS NULL").
		Where("l.account_id IN ?", glAccountIDs).
		Group("l.account_id")
	if from != "" {
		db = db.Where("e.date >= ?", from)
	}
	if to != "" {
		db = db.Where("e.date <= ?", to)
	}
	if err := db.Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.AccountID] = row
	}
	return out, nil
}

func (r *bankingRepository) ListGLMutations(ctx context.Context, glAccountIDs []uuid.UUID, from, to string) ([]domain.GLMutationLine, error) {
	if len(glAccountIDs) == 0 || !r.db.Migrator().HasTable("finance_journal_lines") {
		return []domain.GLMutationLine{}, nil
	}
	var rows []domain.GLMutationLine
	db := r.db.WithContext(ctx).
		Table("finance_journal_lines AS l").
		Select("l.journal_entry_id AS journal_entry_id, l.account_id AS account_id, e.date AS date, e.entry_number AS entry_number, e.journal_type AS journal_type, e.memo AS memo, e.source_doc AS source_doc, e.source_type AS source_type, e.source_id AS source_id, l.description AS description, l.currency AS currency, l.exchange_rate AS exchange_rate, l.debit AS debit, l.credit AS credit, l.debit_fc AS debit_fc, l.credit_fc AS credit_fc, l.party_type AS party_type, l.party_id AS party_id, l.party_name AS party_name").
		Joins("JOIN finance_journal_entries AS e ON e.id = l.journal_entry_id").
		Where("e.status = ?", "posted").
		Where("e.deleted_at IS NULL").
		Where("l.deleted_at IS NULL").
		Where("l.account_id IN ?", glAccountIDs)
	if from != "" {
		db = db.Where("e.date >= ?", from)
	}
	if to != "" {
		db = db.Where("e.date <= ?", to)
	}
	err := db.Order("e.date asc, e.created_at asc, l.created_at asc").Scan(&rows).Error
	return rows, err
}
