package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AccountLookupRepository

func (r *financeRepository) GetAccountByCode(ctx context.Context, code string) (*domain.Account, error) {
	var a domain.Account
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("code = ?", strings.TrimSpace(code)).First(&a).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

// ExtendedJournalRepository

func (r *financeRepository) ListJournalEntriesFiltered(ctx context.Context, f domain.JournalFilter) ([]domain.JournalEntry, int64, error) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.PerPage <= 0 {
		f.PerPage = 20
	}
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.JournalEntry{}))
	if f.Search != "" {
		p := fmt.Sprintf("%%%s%%", f.Search)
		db = db.Where("entry_number ILIKE ? OR voucher_number ILIKE ? OR memo ILIKE ? OR source_doc ILIKE ? OR reference_no ILIKE ?", p, p, p, p, p)
	}
	if f.JournalType != "" {
		db = db.Where("journal_type = ?", f.JournalType)
	}
	if f.Period != "" {
		db = db.Where("period = ? OR date LIKE ?", f.Period, f.Period+"%")
	}
	if f.From != "" {
		db = db.Where("date >= ?", f.From)
	}
	if f.To != "" {
		db = db.Where("date <= ?", f.To)
	}
	if f.Status != "" {
		db = db.Where("status = ?", f.Status)
	}
	if f.SourceType != "" {
		db = db.Where("source_type = ?", f.SourceType)
	}
	if f.AccountID != nil && *f.AccountID != uuid.Nil {
		db = db.Where("EXISTS (SELECT 1 FROM finance_journal_lines l WHERE l.journal_entry_id = finance_journal_entries.id AND l.account_id = ? AND l.deleted_at IS NULL)", *f.AccountID)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var entries []domain.JournalEntry
	offset := (f.Page - 1) * f.PerPage
	err := db.Preload("Lines").Order("date desc, created_at desc").Offset(offset).Limit(f.PerPage).Find(&entries).Error
	return entries, total, err
}

func (r *financeRepository) ListPostedLinesFiltered(ctx context.Context, from, to string, accountIDs []uuid.UUID, partyType string, partyID *uuid.UUID, partyName string) ([]domain.JournalLineDetail, error) {
	var out []domain.JournalLineDetail
	db := r.db.WithContext(ctx).
		Table("finance_journal_lines AS l").
		Select("l.journal_entry_id AS journal_entry_id, l.account_id AS account_id, e.date AS date, e.entry_number AS entry_number, e.voucher_number AS voucher_number, e.journal_type AS journal_type, e.memo AS memo, e.source_doc AS source_doc, e.source_type AS source_type, e.source_id AS source_id, l.description AS description, l.currency AS currency, l.exchange_rate AS exchange_rate, l.debit AS debit, l.credit AS credit, l.debit_fc AS debit_fc, l.credit_fc AS credit_fc, l.party_type AS party_type, l.party_id AS party_id, l.party_name AS party_name").
		Joins("JOIN finance_journal_entries AS e ON e.id = l.journal_entry_id").
		Where("e.status = ?", "posted").
		Where("e.deleted_at IS NULL").
		Where("l.deleted_at IS NULL")
	if from != "" {
		db = db.Where("e.date >= ?", from)
	}
	if to != "" {
		db = db.Where("e.date <= ?", to)
	}
	if accountIDs != nil {
		db = db.Where("l.account_id IN ?", accountIDs)
	}
	if partyType != "" {
		db = db.Where("l.party_type = ?", partyType)
	}
	if partyID != nil && *partyID != uuid.Nil {
		db = db.Where("l.party_id = ?", *partyID)
	} else if partyName != "" {
		db = db.Where("l.party_name ILIKE ?", partyName)
	}
	err := db.Order("e.date asc, e.created_at asc, l.created_at asc").Scan(&out).Error
	return out, err
}

func (r *financeRepository) SumPostedByAccountExcludingType(ctx context.Context, from, to, excludeJournalType string) ([]domain.JournalActualByAccount, error) {
	var results []domain.JournalActualByAccount
	db := r.db.WithContext(ctx).
		Table("finance_journal_lines AS l").
		Select("l.account_id AS account_id, COALESCE(SUM(l.debit),0) AS total_debit, COALESCE(SUM(l.credit),0) AS total_credit").
		Joins("JOIN finance_journal_entries AS e ON e.id = l.journal_entry_id").
		Where("e.status = ?", "posted").
		Where("e.deleted_at IS NULL").
		Where("l.deleted_at IS NULL").
		Group("l.account_id")
	if excludeJournalType != "" {
		db = db.Where("COALESCE(e.journal_type, '') <> ?", excludeJournalType)
	}
	if from != "" {
		db = db.Where("e.date >= ?", from)
	}
	if to != "" {
		db = db.Where("e.date <= ?", to)
	}
	err := db.Scan(&results).Error
	return results, err
}

func (r *financeRepository) MarkJournalEntryReversed(ctx context.Context, originalID, reversalID uuid.UUID) error {
	return r.db.WithContext(ctx).Model(&domain.JournalEntry{}).Where("id = ?", originalID).Update("reversed_by_id", reversalID).Error
}

// ExtendedCashVoucherRepository

func (r *financeRepository) ListCashVouchersFiltered(ctx context.Context, f domain.CashVoucherFilter) ([]domain.CashVoucher, error) {
	var out []domain.CashVoucher
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Preload("Lines")
	if f.Type != "" {
		db = db.Where("type = ?", f.Type)
	}
	if f.Kind != "" {
		db = db.Where("kind = ?", f.Kind)
	}
	if f.Status != "" {
		db = db.Where("status = ?", f.Status)
	}
	if f.CashBankAccountID != nil && *f.CashBankAccountID != uuid.Nil {
		db = db.Where("cash_bank_account_id = ?", *f.CashBankAccountID)
	}
	if f.SourceType != "" {
		db = db.Where("source_type = ?", f.SourceType)
	}
	if f.PartyType != "" {
		db = db.Where("party_type = ?", f.PartyType)
	}
	if f.From != "" {
		db = db.Where("date >= ?", f.From)
	}
	if f.To != "" {
		db = db.Where("date <= ?", f.To)
	}
	err := db.Order("date desc, created_at desc").Find(&out).Error
	return out, err
}

func (r *financeRepository) ListCashVouchersBySource(ctx context.Context, sourceType string, sourceID uuid.UUID) ([]domain.CashVoucher, error) {
	var out []domain.CashVoucher
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Preload("Lines").
		Where("source_type = ? AND source_id = ?", sourceType, sourceID).
		Order("date desc, created_at desc").Find(&out).Error
	return out, err
}

func (r *financeRepository) GetCashVoucherBySourceDoc(ctx context.Context, sourceDoc string) (*domain.CashVoucher, error) {
	var found []domain.CashVoucher
	if err := r.db.WithContext(ctx).Preload("Lines").Where("source_doc = ?", sourceDoc).Limit(1).Find(&found).Error; err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, nil
	}
	return &found[0], nil
}

func (r *financeRepository) SaveCashVoucherFull(ctx context.Context, v *domain.CashVoucher) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(v.Lines) == 0 {
			return tx.Omit("Lines").Save(v).Error
		}
		if err := tx.Unscoped().Where("voucher_id = ?", v.ID).Delete(&domain.CashVoucherLine{}).Error; err != nil {
			return err
		}
		for i := range v.Lines {
			v.Lines[i].VoucherID = v.ID
			v.Lines[i].DeletedAt = gorm.DeletedAt{}
		}
		return tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(v).Error
	})
}

func (r *financeRepository) DeleteCashVoucher(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("voucher_id = ?", id).Delete(&domain.CashVoucherLine{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&domain.CashVoucher{}).Error
	})
}

// PeriodRepository

func (r *financeRepository) GetAccountingPeriod(ctx context.Context, period string) (*domain.AccountingPeriod, error) {
	if !r.db.Migrator().HasTable(&domain.AccountingPeriod{}) {
		return nil, nil
	}
	var out []domain.AccountingPeriod
	if err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("period = ?", period).Limit(1).Find(&out).Error; err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return &out[0], nil
}

func (r *financeRepository) GetCutoffPeriod(ctx context.Context) (*domain.AccountingPeriod, error) {
	if !r.db.Migrator().HasTable(&domain.AccountingPeriod{}) {
		return nil, nil
	}
	var out []domain.AccountingPeriod
	if err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("is_cutoff_start = ?", true).Order("period asc").Limit(1).Find(&out).Error; err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return &out[0], nil
}

func (r *financeRepository) ListAccountingPeriods(ctx context.Context, year int) ([]domain.AccountingPeriod, error) {
	if !r.db.Migrator().HasTable(&domain.AccountingPeriod{}) {
		return []domain.AccountingPeriod{}, nil
	}
	var out []domain.AccountingPeriod
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx))
	if year > 0 {
		db = db.Where("fiscal_year = ?", year)
	}
	err := db.Order("period asc").Find(&out).Error
	return out, err
}

func (r *financeRepository) UpsertAccountingPeriod(ctx context.Context, p *domain.AccountingPeriod) error {
	tenantctx.SetTenantID(ctx, &p.TenantID)
	if p.ID == uuid.Nil {
		existing, err := r.GetAccountingPeriod(ctx, p.Period)
		if err != nil {
			return err
		}
		if existing != nil {
			p.ID = existing.ID
			p.CreatedAt = existing.CreatedAt
		} else {
			p.ID = uuid.New()
		}
	}
	return r.db.WithContext(ctx).Save(p).Error
}

func (r *financeRepository) CreateAccountingPeriodLog(ctx context.Context, l *domain.AccountingPeriodLog) error {
	tenantctx.SetTenantID(ctx, &l.TenantID)
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	return r.db.WithContext(ctx).Create(l).Error
}

func (r *financeRepository) ListAccountingPeriodLogs(ctx context.Context, period string) ([]domain.AccountingPeriodLog, error) {
	if !r.db.Migrator().HasTable(&domain.AccountingPeriodLog{}) {
		return []domain.AccountingPeriodLog{}, nil
	}
	var out []domain.AccountingPeriodLog
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx))
	if period != "" {
		db = db.Where("period = ?", period)
	}
	err := db.Order("created_at desc").Find(&out).Error
	return out, err
}

func (r *financeRepository) CountDraftDocsInPeriod(ctx context.Context, period string) (draftVouchers int64, draftNotes int64, draftTransfers int64, draftMemorials int64, err error) {
	like := period + "%"
	if r.db.Migrator().HasTable(&domain.CashVoucher{}) {
		if e := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CashVoucher{})).Where("status = ? AND date LIKE ?", "draft", like).Count(&draftVouchers).Error; e != nil {
			return 0, 0, 0, 0, e
		}
	}
	if r.db.Migrator().HasTable(&domain.DebitCreditNote{}) {
		if e := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.DebitCreditNote{})).Where("status = ? AND date LIKE ?", "draft", like).Count(&draftNotes).Error; e != nil {
			return 0, 0, 0, 0, e
		}
	}
	if r.db.Migrator().HasTable(&domain.CashBankTransfer{}) {
		if e := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.CashBankTransfer{})).Where("status = ? AND date LIKE ?", "draft", like).Count(&draftTransfers).Error; e != nil {
			return 0, 0, 0, 0, e
		}
	}
	if r.db.Migrator().HasTable(&domain.JournalEntry{}) {
		if e := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.JournalEntry{})).Where("status = ? AND date LIKE ?", "draft", like).Count(&draftMemorials).Error; e != nil {
			return 0, 0, 0, 0, e
		}
	}
	return draftVouchers, draftNotes, draftTransfers, draftMemorials, nil
}

// TransferRepository

func (r *financeRepository) CreateTransfer(ctx context.Context, t *domain.CashBankTransfer) error {
	tenantctx.SetTenantID(ctx, &t.TenantID)
	return r.db.WithContext(ctx).Create(t).Error
}

func (r *financeRepository) UpdateTransfer(ctx context.Context, t *domain.CashBankTransfer) error {
	return r.db.WithContext(ctx).Save(t).Error
}

func (r *financeRepository) GetTransferByID(ctx context.Context, id uuid.UUID) (*domain.CashBankTransfer, error) {
	var t domain.CashBankTransfer
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).First(&t).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func (r *financeRepository) ListTransfers(ctx context.Context, status, from, to string) ([]domain.CashBankTransfer, error) {
	var out []domain.CashBankTransfer
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx))
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if from != "" {
		db = db.Where("date >= ?", from)
	}
	if to != "" {
		db = db.Where("date <= ?", to)
	}
	err := db.Order("date desc, created_at desc").Find(&out).Error
	return out, err
}

// OtherPartyRepository

func (r *financeRepository) CreateOtherParty(ctx context.Context, p *domain.OtherParty) error {
	tenantctx.SetTenantID(ctx, &p.TenantID)
	return r.db.WithContext(ctx).Create(p).Error
}

func (r *financeRepository) UpdateOtherParty(ctx context.Context, p *domain.OtherParty) error {
	return r.db.WithContext(ctx).Save(p).Error
}

func (r *financeRepository) GetOtherPartyByID(ctx context.Context, id uuid.UUID) (*domain.OtherParty, error) {
	var p domain.OtherParty
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).First(&p).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (r *financeRepository) ListOtherParties(ctx context.Context, search, category string) ([]domain.OtherParty, error) {
	var out []domain.OtherParty
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx))
	if search != "" {
		pat := fmt.Sprintf("%%%s%%", search)
		db = db.Where("code ILIKE ? OR name ILIKE ?", pat, pat)
	}
	if category != "" {
		db = db.Where("category = ?", category)
	}
	err := db.Order("name asc").Find(&out).Error
	return out, err
}

func (r *financeRepository) DeleteOtherParty(ctx context.Context, id uuid.UUID) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx)).Where("id = ?", id).Delete(&domain.OtherParty{}).Error
}

// NoteRepository

func (r *financeRepository) CreateNote(ctx context.Context, n *domain.DebitCreditNote) error {
	tenantctx.SetTenantID(ctx, &n.TenantID)
	return r.db.WithContext(ctx).Create(n).Error
}

func (r *financeRepository) UpdateNote(ctx context.Context, n *domain.DebitCreditNote) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("note_id = ?", n.ID).Delete(&domain.DebitCreditNoteLine{}).Error; err != nil {
			return err
		}
		for i := range n.Lines {
			n.Lines[i].NoteID = n.ID
			n.Lines[i].DeletedAt = gorm.DeletedAt{}
		}
		return tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(n).Error
	})
}

func (r *financeRepository) GetNoteByID(ctx context.Context, id uuid.UUID) (*domain.DebitCreditNote, error) {
	var n domain.DebitCreditNote
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Preload("Lines").Where("id = ?", id).First(&n).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &n, nil
}

func (r *financeRepository) ListNotes(ctx context.Context, f domain.NoteFilter) ([]domain.DebitCreditNote, error) {
	var out []domain.DebitCreditNote
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx)).Preload("Lines")
	if f.Type != "" {
		db = db.Where("type = ?", f.Type)
	}
	if f.Status != "" {
		db = db.Where("status = ?", f.Status)
	}
	if f.PartyType != "" {
		db = db.Where("party_type = ?", f.PartyType)
	}
	if f.From != "" {
		db = db.Where("date >= ?", f.From)
	}
	if f.To != "" {
		db = db.Where("date <= ?", f.To)
	}
	err := db.Order("date desc, created_at desc").Find(&out).Error
	return out, err
}

// ExtendedJournalVoucherRepository

func (r *financeRepository) UpdateJournalVoucherNumber(ctx context.Context, id uuid.UUID, voucherNumber string) error {
	return tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.JournalEntry{})).
		Where("id = ?", id).
		Update("voucher_number", strings.TrimSpace(voucherNumber)).Error
}

func (r *financeRepository) ReplaceJournalEntryLines(ctx context.Context, entry *domain.JournalEntry) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("journal_entry_id = ?", entry.ID).Delete(&domain.JournalLine{}).Error; err != nil {
			return err
		}
		for i := range entry.Lines {
			entry.Lines[i].JournalEntryID = entry.ID
			entry.Lines[i].DeletedAt = gorm.DeletedAt{}
		}
		return tx.Session(&gorm.Session{FullSaveAssociations: true}).Save(entry).Error
	})
}

func (r *financeRepository) DeleteJournalEntry(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("journal_entry_id = ?", id).Delete(&domain.JournalLine{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&domain.JournalEntry{}).Error
	})
}

func (r *financeRepository) DeleteNote(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("note_id = ?", id).Delete(&domain.DebitCreditNoteLine{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&domain.DebitCreditNote{}).Error
	})
}

func (r *financeRepository) ListOpeningBalances(ctx context.Context, fiscalYear int) ([]domain.OpeningBalance, error) {
	var out []domain.OpeningBalance
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx)).
		Where("fiscal_year = ?", fiscalYear).
		Find(&out).Error
	return out, err
}

func (r *financeRepository) ReplaceOpeningBalances(ctx context.Context, fiscalYear int, rows []domain.OpeningBalance) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tenantctx.Scope(ctx, tx.Unscoped().Where("fiscal_year = ?", fiscalYear)).Delete(&domain.OpeningBalance{}).Error; err != nil {
			return err
		}
		for i := range rows {
			rows[i].FiscalYear = fiscalYear
			tenantctx.SetTenantID(ctx, &rows[i].TenantID)
			if err := tx.Create(&rows[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
