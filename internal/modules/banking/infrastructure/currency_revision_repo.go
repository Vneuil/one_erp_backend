package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeDomain "github.com/divinecoid/one-backend/internal/modules/finance/domain"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type currencyRevisionRepository struct {
	db *gorm.DB
}

func NewCurrencyRevisionRepository(db *gorm.DB) domain.CurrencyRevisionRepository {
	return &currencyRevisionRepository{db: db}
}

func round2Rev(v float64) float64 {
	return math.Round(v*100) / 100
}

func periodFromDate(d string) string {
	d = strings.TrimSpace(d)
	if len(d) >= 7 {
		return d[:7]
	}
	return ""
}

func normCurr(c string) string {
	c = strings.ToUpper(strings.TrimSpace(c))
	if c == "" {
		return "IDR"
	}
	return c
}

func revItemKey(cat string, id uuid.UUID) string {
	return cat + ":" + id.String()
}

func (r *currencyRevisionRepository) ScanImpact(ctx context.Context, account *domain.BankAccount, targetCurrency string) (*domain.CurrencyImpactScan, error) {
	return scanImpactWithDB(ctx, r.db, account, normCurr(targetCurrency))
}

func loadClosedPeriods(ctx context.Context, db *gorm.DB) map[string]bool {
	closed := make(map[string]bool)
	if !db.Migrator().HasTable("finance_accounting_periods") {
		return closed
	}
	var periods []string
	tenantctx.Scope(ctx, db.WithContext(ctx).Table("finance_accounting_periods")).
		Where("status = ? AND deleted_at IS NULL", "closed").
		Pluck("period", &periods)
	for _, p := range periods {
		p = strings.TrimSpace(p)
		if p != "" {
			closed[p] = true
		}
	}
	return closed
}

func loadAccountMeta(ctx context.Context, db *gorm.DB, id uuid.UUID) (code, name string) {
	if id == uuid.Nil || !db.Migrator().HasTable("finance_accounts") {
		return "", ""
	}
	var row struct {
		Code string
		Name string
	}
	_ = db.WithContext(ctx).Table("finance_accounts").
		Select("code, name").
		Where("id = ? AND deleted_at IS NULL", id).
		Scan(&row).Error
	return row.Code, row.Name
}

func lookupAccountByCode(ctx context.Context, db *gorm.DB, code string) (*financeDomain.Account, error) {
	if !db.Migrator().HasTable("finance_accounts") {
		return nil, nil
	}
	var a financeDomain.Account
	err := tenantctx.Scope(ctx, db.WithContext(ctx)).Where("code = ? AND deleted_at IS NULL", strings.TrimSpace(code)).First(&a).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

func getOrCreateSystemAccount(ctx context.Context, db *gorm.DB, code, name, accType string) (*financeDomain.Account, error) {
	existing, err := lookupAccountByCode(ctx, db, code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	a := &financeDomain.Account{
		Code:     code,
		Name:     name,
		Type:     accType,
		IsActive: true,
		Currency: "IDR",
	}
	tenantctx.SetTenantID(ctx, &a.TenantID)
	if err := db.WithContext(ctx).Create(a).Error; err != nil {
		return nil, err
	}
	return a, nil
}

func lookupSourceDocCurrency(ctx context.Context, db *gorm.DB, sourceType string, sourceID *uuid.UUID) string {
	if sourceID == nil || *sourceID == uuid.Nil {
		return ""
	}
	var table string
	switch sourceType {
	case "sales_invoice":
		table = "sales_invoices"
	case "purchase_invoice":
		table = "procurement_purchase_invoices"
	case "sales_dp":
		table = "sales_down_payments"
	case "purchase_dp":
		table = "procurement_purchase_down_payments"
	case "payable", "receivable":
		return "IDR"
	default:
		return ""
	}
	if !db.Migrator().HasTable(table) {
		return ""
	}
	var curr string
	err := db.WithContext(ctx).Table(table).
		Select("COALESCE(NULLIF(currency, ''), 'IDR')").
		Where("id = ? AND deleted_at IS NULL", *sourceID).
		Limit(1).
		Scan(&curr).Error
	if err != nil {
		return ""
	}
	return normCurr(curr)
}

func scanImpactWithDB(ctx context.Context, db *gorm.DB, account *domain.BankAccount, targetCurrency string) (*domain.CurrencyImpactScan, error) {
	targetCurrency = normCurr(targetCurrency)
	acctCurr := normCurr(account.Currency)
	closedSet := loadClosedPeriods(ctx, db)

	var glCode string
	var glID uuid.UUID
	if account.LinkedGLAccountID != nil && *account.LinkedGLAccountID != uuid.Nil {
		glID = *account.LinkedGLAccountID
		glCode, _ = loadAccountMeta(ctx, db, glID)
	}

	coveredJournalIDs := make(map[uuid.UUID]bool)
	items := make([]domain.CurrencyImpactItem, 0)

	// 1. Opening Balance
	obSourceDoc := "opening-cashbank:" + account.ID.String()
	var obJE *financeDomain.JournalEntry
	if db.Migrator().HasTable("finance_journal_entries") {
		var found []financeDomain.JournalEntry
		if err := db.WithContext(ctx).Preload("Lines").
			Where("source_doc = ? AND deleted_at IS NULL", obSourceDoc).
			Limit(1).Find(&found).Error; err == nil && len(found) > 0 {
			obJE = &found[0]
			coveredJournalIDs[obJE.ID] = true
		}
	}
	hasOB := account.OpeningBalance != 0 || account.OpeningBalanceFC != 0 || (obJE != nil && obJE.Status != "void")
	if hasOB {
		date := strings.TrimSpace(account.OpeningDate)
		status := "posted"
		docNo := "OB-" + account.VoucherPrefix
		var updatedUnix int64 = account.UpdatedAt.Unix()
		if obJE != nil {
			if obJE.Date != "" {
				date = obJE.Date
			}
			status = obJE.Status
			if obJE.EntryNumber != "" {
				docNo = obJE.EntryNumber
			}
			if obJE.UpdatedAt.Unix() > updatedUnix {
				updatedUnix = obJE.UpdatedAt.Unix()
			}
		}
		if date == "" {
			date = "2026-12-01"
		}
		period := periodFromDate(date)
		obFC := account.OpeningBalanceFC
		if obFC == 0 {
			obFC = account.OpeningBalance
		}
		obRate := account.OpeningRate
		if obRate <= 0 {
			obRate = 1
		}
		items = append(items, domain.CurrencyImpactItem{
			Category:             domain.RevCatOpeningBalance,
			EntityID:             account.ID,
			DocumentNo:           docNo,
			Date:                 date,
			Period:               period,
			Status:               status,
			Title:                "Saldo Awal Rekening " + account.Name,
			CurrentCurrency:      acctCurr,
			CurrentRate:          obRate,
			AmountFC:             obFC,
			AmountIDR:            account.OpeningBalance,
			IsClosedPeriod:       status == "posted" && closedSet[period],
			CompatibleForConvert: true,
			AllowedActions:       []string{domain.RevActionConvert, domain.RevActionZeroOut},
			RecommendedAction:    domain.RevActionConvert,
			UpdatedAtUnix:        updatedUnix,
		})
	}

	// Preload finance account names for line enrichment
	accMetaByCode := make(map[string]struct {
		ID   uuid.UUID
		Name string
	})
	if db.Migrator().HasTable("finance_accounts") {
		var accRows []struct {
			ID   uuid.UUID
			Code string
			Name string
		}
		_ = tenantctx.Scope(ctx, db.WithContext(ctx).Table("finance_accounts")).
			Select("id, code, name").Where("deleted_at IS NULL").Scan(&accRows).Error
		for _, ar := range accRows {
			accMetaByCode[ar.Code] = struct {
				ID   uuid.UUID
				Name string
			}{ID: ar.ID, Name: ar.Name}
		}
	}

	// 2 & 3. Cash Vouchers (manual) & Invoice/DP Payments
	if db.Migrator().HasTable("finance_cash_vouchers") {
		var vouchers []financeDomain.CashVoucher
		q := tenantctx.Scope(ctx, db.WithContext(ctx).Preload("Lines")).
			Where("deleted_at IS NULL AND voided = ? AND status IN ('draft','posted')", false)
		if glCode != "" {
			q = q.Where("cash_bank_account_id = ? OR (cash_bank_account_id IS NULL AND cash_account_code = ?)", account.ID, glCode)
		} else {
			q = q.Where("cash_bank_account_id = ?", account.ID)
		}
		if err := q.Order("date asc, created_at asc").Find(&vouchers).Error; err != nil {
			return nil, err
		}

		for _, v := range vouchers {
			if v.JournalEntryID != nil && *v.JournalEntryID != uuid.Nil {
				coveredJournalIDs[*v.JournalEntryID] = true
			}
			// Also mark journal matched by source_doc
			if db.Migrator().HasTable("finance_journal_entries") {
				srcKey := v.SourceDoc
				if srcKey == "" {
					srcKey = financeApp.CashVoucherSourcePrefix + v.ID.String()
				}
				var jeIDs []uuid.UUID
				_ = db.WithContext(ctx).Table("finance_journal_entries").
					Where("source_doc = ? AND deleted_at IS NULL", srcKey).
					Pluck("id", &jeIDs).Error
				for _, jid := range jeIDs {
					coveredJournalIDs[jid] = true
				}
			}

			srcType := strings.TrimSpace(v.SourceType)
			isManual := srcType == "" || srcType == "manual"
			cat := domain.RevCatCashVoucher
			if !isManual {
				cat = domain.RevCatInvoicePayment
			}
			vCurr := normCurr(v.Currency)
			vRate := v.ExchangeRate
			if vRate <= 0 {
				vRate = 1
			}
			vFC := v.TotalFC
			if vFC == 0 {
				vFC = v.Total
			}
			period := periodFromDate(v.Date)
			counterCurr := ""
			compatible := true
			incompatReason := ""
			allowed := []string{domain.RevActionConvert, domain.RevActionReassign, domain.RevActionVoid}
			recommended := domain.RevActionConvert

			if !isManual {
				counterCurr = lookupSourceDocCurrency(ctx, db, srcType, v.SourceID)
				if targetCurrency != "IDR" && counterCurr != "" && counterCurr != targetCurrency {
					compatible = false
					incompatReason = fmt.Sprintf("Dokumen sumber bermata uang %s tidak kompatibel dengan rekening %s", counterCurr, targetCurrency)
					allowed = []string{domain.RevActionReassign, domain.RevActionVoid}
					recommended = domain.RevActionReassign
				}
			}

			lines := make([]domain.CurrencyImpactLine, 0, len(v.Lines))
			for _, l := range v.Lines {
				lFC := l.AmountFC
				if lFC == 0 {
					lFC = l.Amount
				}
				meta := accMetaByCode[l.AccountCode]
				lines = append(lines, domain.CurrencyImpactLine{
					LineID:      l.ID,
					AccountID:   meta.ID,
					AccountCode: l.AccountCode,
					AccountName: meta.Name,
					Description: l.Description,
					AmountFC:    lFC,
					AmountIDR:   l.Amount,
				})
			}

			title := v.Description
			if title == "" {
				if v.Type == "receipt" {
					title = "Penerimaan Kas/Bank"
				} else {
					title = "Pengeluaran Kas/Bank"
				}
			}
			cp := v.PartyName
			if cp == "" {
				cp = v.Counterparty
			}

			items = append(items, domain.CurrencyImpactItem{
				Category:              cat,
				EntityID:              v.ID,
				DocumentNo:            v.Number,
				Date:                  v.Date,
				Period:                period,
				Status:                v.Status,
				Title:                 title,
				Counterparty:          cp,
				SourceType:            srcType,
				SourceID:              v.SourceID,
				SourceNo:              v.SourceNo,
				CurrentCurrency:       vCurr,
				CurrentRate:           vRate,
				AmountFC:              vFC,
				AmountIDR:             v.Total,
				CounterCurrency:       counterCurr,
				IsClosedPeriod:        v.Status == "posted" && closedSet[period],
				CompatibleForConvert:  compatible,
				IncompatibilityReason: incompatReason,
				AllowedActions:        allowed,
				RecommendedAction:     recommended,
				Lines:                 lines,
				UpdatedAtUnix:         v.UpdatedAt.Unix(),
			})
		}
	}

	// 4. Cash/Bank Transfers
	if db.Migrator().HasTable("finance_cash_bank_transfers") {
		var transfers []financeDomain.CashBankTransfer
		if err := tenantctx.Scope(ctx, db.WithContext(ctx)).
			Where("(from_account_id = ? OR to_account_id = ?) AND deleted_at IS NULL AND status IN ('draft','posted')", account.ID, account.ID).
			Order("date asc, created_at asc").Find(&transfers).Error; err != nil {
			return nil, err
		}
		for _, t := range transfers {
			if t.JournalEntryID != nil && *t.JournalEntryID != uuid.Nil {
				coveredJournalIDs[*t.JournalEntryID] = true
			}
			if db.Migrator().HasTable("finance_journal_entries") {
				var jeIDs []uuid.UUID
				_ = db.WithContext(ctx).Table("finance_journal_entries").
					Where("source_doc = ? AND deleted_at IS NULL", financeApp.TransferSourcePrefix+t.ID.String()).
					Pluck("id", &jeIDs).Error
				for _, jid := range jeIDs {
					coveredJournalIDs[jid] = true
				}
			}

			side := "from"
			curCurr := normCurr(t.FromCurrency)
			curRate := t.FromRate
			amtFC := t.FromAmountFC
			amtIDR := t.FromAmountIDR
			counterpart := t.ToAccountName
			if t.ToAccountID == account.ID && t.FromAccountID != account.ID {
				side = "to"
				curCurr = normCurr(t.ToCurrency)
				curRate = t.ToRate
				amtFC = t.ToAmountFC
				amtIDR = t.ToAmountIDR
				counterpart = t.FromAccountName
			} else if t.ToAccountID == account.ID && t.FromAccountID == account.ID {
				side = "both"
			}
			if curRate <= 0 {
				curRate = 1
			}
			period := periodFromDate(t.Date)
			title := t.Description
			if title == "" {
				title = fmt.Sprintf("Transfer %s → %s", t.FromAccountName, t.ToAccountName)
			}
			items = append(items, domain.CurrencyImpactItem{
				Category:             domain.RevCatTransfer,
				EntityID:             t.ID,
				DocumentNo:           t.Number,
				Date:                 t.Date,
				Period:               period,
				Status:               t.Status,
				Title:                title,
				Counterparty:         counterpart,
				SourceType:           "transfer",
				Side:                 side,
				CurrentCurrency:      curCurr,
				CurrentRate:          curRate,
				AmountFC:             amtFC,
				AmountIDR:            amtIDR,
				IsClosedPeriod:       t.Status == "posted" && closedSet[period],
				CompatibleForConvert: true,
				AllowedActions:       []string{domain.RevActionConvert, domain.RevActionReassign, domain.RevActionVoid},
				RecommendedAction:    domain.RevActionConvert,
				UpdatedAtUnix:        t.UpdatedAt.Unix(),
			})
		}
	}

	// 5. Other Journals hitting LinkedGLAccountID (deduplicated against categories 1-4)
	if glID != uuid.Nil && db.Migrator().HasTable("finance_journal_entries") && db.Migrator().HasTable("finance_journal_lines") {
		var entries []financeDomain.JournalEntry
		q := tenantctx.Scope(ctx, db.WithContext(ctx).Preload("Lines")).
			Where("deleted_at IS NULL AND status IN ('draft','posted')").
			Where("EXISTS (SELECT 1 FROM finance_journal_lines l WHERE l.journal_entry_id = finance_journal_entries.id AND l.account_id = ? AND l.deleted_at IS NULL)", glID)
		if err := q.Order("date asc, created_at asc").Find(&entries).Error; err != nil {
			return nil, err
		}
		accMetaByID := make(map[uuid.UUID]struct{ Code, Name string })
		for code, m := range accMetaByCode {
			accMetaByID[m.ID] = struct{ Code, Name string }{Code: code, Name: m.Name}
		}
		for _, je := range entries {
			if coveredJournalIDs[je.ID] {
				continue
			}
			var netFC, netIDR float64
			curCurr := acctCurr
			curRate := 1.0
			lines := make([]domain.CurrencyImpactLine, 0, len(je.Lines))
			for _, l := range je.Lines {
				m := accMetaByID[l.AccountID]
				isCB := l.AccountID == glID
				lFC := l.DebitFC - l.CreditFC
				if lFC == 0 {
					lFC = l.Debit - l.Credit
				}
				lIDR := l.Debit - l.Credit
				if isCB {
					netFC += lFC
					netIDR += lIDR
					if l.Currency != "" {
						curCurr = normCurr(l.Currency)
					}
					if l.ExchangeRate > 0 {
						curRate = l.ExchangeRate
					}
				}
				lines = append(lines, domain.CurrencyImpactLine{
					LineID:      l.ID,
					AccountID:   l.AccountID,
					AccountCode: m.Code,
					AccountName: m.Name,
					Description: l.Description,
					Debit:       l.Debit,
					Credit:      l.Credit,
					AmountFC:    math.Abs(lFC),
					AmountIDR:   math.Abs(lIDR),
					IsCashBank:  isCB,
				})
			}
			period := periodFromDate(je.Date)
			title := je.Memo
			if title == "" {
				title = "Jurnal " + je.EntryNumber
			}
			items = append(items, domain.CurrencyImpactItem{
				Category:             domain.RevCatOtherJournal,
				EntityID:             je.ID,
				DocumentNo:           je.EntryNumber,
				Date:                 je.Date,
				Period:               period,
				Status:               je.Status,
				Title:                title,
				SourceType:           je.SourceType,
				SourceID:             je.SourceID,
				CurrentCurrency:      curCurr,
				CurrentRate:          curRate,
				AmountFC:             math.Abs(round2Rev(netFC)),
				AmountIDR:            math.Abs(round2Rev(netIDR)),
				IsClosedPeriod:       je.Status == "posted" && closedSet[period],
				CompatibleForConvert: true,
				AllowedActions:       []string{domain.RevActionConvert, domain.RevActionReassign},
				RecommendedAction:    domain.RevActionConvert,
				Lines:                lines,
				UpdatedAtUnix:        je.UpdatedAt.Unix(),
			})
		}
	}

	// 6. Bank Statement Lines
	if db.Migrator().HasTable("banking_bank_statement_lines") {
		var stLines []domain.BankStatementLine
		if err := db.WithContext(ctx).
			Where("bank_account_id = ? AND deleted_at IS NULL", account.ID).
			Order("transaction_date asc, created_at asc").Find(&stLines).Error; err != nil {
			return nil, err
		}
		for _, sl := range stLines {
			items = append(items, domain.CurrencyImpactItem{
				Category:             domain.RevCatStatementLine,
				EntityID:             sl.ID,
				DocumentNo:           "STM-" + sl.ID.String()[:8],
				Date:                 sl.TransactionDate,
				Period:               periodFromDate(sl.TransactionDate),
				Status:               map[bool]string{true: "reconciled", false: "unreconciled"}[sl.IsReconciled],
				Title:                sl.Description,
				CurrentCurrency:      acctCurr,
				CurrentRate:          1,
				AmountFC:             sl.Amount,
				AmountIDR:            sl.Amount,
				IsClosedPeriod:       false,
				IsReconciled:         sl.IsReconciled,
				CompatibleForConvert: true,
				AllowedActions:       []string{domain.RevActionConvert, domain.RevActionReassign, domain.RevActionDelete},
				RecommendedAction:    domain.RevActionDelete,
				UpdatedAtUnix:        sl.UpdatedAt.Unix(),
			})
		}
	}

	// 7a. Sales Invoices reference (bank_account_id)
	if db.Migrator().HasTable("sales_invoices") {
		var rows []struct {
			ID            uuid.UUID
			InvoiceNumber string
			IssueDate     string
			CustomerName  string
			Currency      string
			TotalAmount   float64
			BaseTotal     float64
			Status        string
			UpdatedAt     time.Time
		}
		_ = tenantctx.Scope(ctx, db.WithContext(ctx).Table("sales_invoices")).
			Select("id, invoice_number, issue_date, customer_name, COALESCE(NULLIF(currency,''),'IDR') AS currency, total_amount, base_total, status, updated_at").
			Where("bank_account_id = ? AND deleted_at IS NULL", account.ID).
			Scan(&rows).Error
		for _, row := range rows {
			docCurr := normCurr(row.Currency)
			rec := domain.RevActionKeep
			if docCurr != targetCurrency {
				rec = domain.RevActionReassign
			}
			idr := row.BaseTotal
			if idr == 0 {
				idr = row.TotalAmount
			}
			items = append(items, domain.CurrencyImpactItem{
				Category:             domain.RevCatSalesInvoiceRef,
				EntityID:             row.ID,
				DocumentNo:           row.InvoiceNumber,
				Date:                 row.IssueDate,
				Period:               periodFromDate(row.IssueDate),
				Status:               row.Status,
				Title:                "Faktur Penjualan " + row.InvoiceNumber,
				Counterparty:         row.CustomerName,
				CurrentCurrency:      docCurr,
				CurrentRate:          1,
				AmountFC:             row.TotalAmount,
				AmountIDR:            idr,
				CounterCurrency:      docCurr,
				IsClosedPeriod:       false,
				CompatibleForConvert: false,
				AllowedActions:       []string{domain.RevActionKeep, domain.RevActionReassign, domain.RevActionClear},
				RecommendedAction:    rec,
				UpdatedAtUnix:        row.UpdatedAt.Unix(),
			})
		}
	}

	// 7b. Sales Trade Invoices reference (PI / CI / SC)
	if db.Migrator().HasTable("sales_trade_invoices") {
		var rows []struct {
			ID           uuid.UUID
			Kind         string
			Number       string
			IssueDate    string
			CustomerName string
			Currency     string
			Total        float64
			BaseTotal    float64
			Status       string
			UpdatedAt    time.Time
		}
		_ = tenantctx.Scope(ctx, db.WithContext(ctx).Table("sales_trade_invoices")).
			Select("id, kind, number, issue_date, customer_name, COALESCE(NULLIF(currency,''),'IDR') AS currency, total, base_total, status, updated_at").
			Where("bank_account_id = ? AND deleted_at IS NULL", account.ID).
			Scan(&rows).Error
		for _, row := range rows {
			docCurr := normCurr(row.Currency)
			rec := domain.RevActionKeep
			if docCurr != targetCurrency {
				rec = domain.RevActionReassign
			}
			idr := row.BaseTotal
			if idr == 0 {
				idr = row.Total
			}
			items = append(items, domain.CurrencyImpactItem{
				Category:             domain.RevCatTradeInvoiceRef,
				EntityID:             row.ID,
				DocumentNo:           row.Number,
				Date:                 row.IssueDate,
				Period:               periodFromDate(row.IssueDate),
				Status:               row.Status,
				Title:                fmt.Sprintf("%s %s", row.Kind, row.Number),
				Counterparty:         row.CustomerName,
				CurrentCurrency:      docCurr,
				CurrentRate:          1,
				AmountFC:             row.Total,
				AmountIDR:            idr,
				CounterCurrency:      docCurr,
				IsClosedPeriod:       false,
				CompatibleForConvert: false,
				AllowedActions:       []string{domain.RevActionKeep, domain.RevActionReassign, domain.RevActionClear},
				RecommendedAction:    rec,
				UpdatedAtUnix:        row.UpdatedAt.Unix(),
			})
		}
	}

	// 7c. Companies default_bank_account_id reference
	if db.Migrator().HasTable("companies") {
		var rows []struct {
			ID        uuid.UUID
			Code      string
			Name      string
			Currency  string
			UpdatedAt time.Time
		}
		_ = db.WithContext(ctx).Table("companies").
			Select("id, code, name, COALESCE(NULLIF(currency,''),'IDR') AS currency, updated_at").
			Where("default_bank_account_id = ? AND deleted_at IS NULL", account.ID).
			Scan(&rows).Error
		for _, row := range rows {
			docCurr := normCurr(row.Currency)
			rec := domain.RevActionKeep
			if docCurr != targetCurrency {
				rec = domain.RevActionReassign
			}
			items = append(items, domain.CurrencyImpactItem{
				Category:             domain.RevCatCompanyDefaultRef,
				EntityID:             row.ID,
				DocumentNo:           row.Code,
				Date:                 "",
				Period:               "",
				Status:               "active",
				Title:                "Default Rekening Perusahaan: " + row.Name,
				CurrentCurrency:      docCurr,
				CurrentRate:          1,
				IsClosedPeriod:       false,
				CompatibleForConvert: false,
				AllowedActions:       []string{domain.RevActionKeep, domain.RevActionReassign, domain.RevActionClear},
				RecommendedAction:    rec,
				UpdatedAtUnix:        row.UpdatedAt.Unix(),
			})
		}
	}

	// Collect closed periods & deterministic snapshot hash
	closedPeriodMap := make(map[string]bool)
	closedCount := 0
	hashParts := make([]string, 0, len(items))
	for _, it := range items {
		if it.IsClosedPeriod {
			closedCount++
			if it.Period != "" {
				closedPeriodMap[it.Period] = true
			}
		}
		hashParts = append(hashParts, fmt.Sprintf("%s|%s|%d", it.Category, it.EntityID.String(), it.UpdatedAtUnix))
	}
	sort.Strings(hashParts)
	sum := sha256.Sum256([]byte(strings.Join(hashParts, "\n")))

	closedPeriods := make([]string, 0, len(closedPeriodMap))
	for p := range closedPeriodMap {
		closedPeriods = append(closedPeriods, p)
	}
	sort.Strings(closedPeriods)

	return &domain.CurrencyImpactScan{
		AccountID:           account.ID,
		GLAccountCode:       glCode,
		TotalCount:          len(items),
		ClosedPeriods:       closedPeriods,
		ClosedPeriodTxCount: closedCount,
		SnapshotHash:        hex.EncodeToString(sum[:]),
		Items:               items,
	}, nil
}

func (r *currencyRevisionRepository) ApplyRevisionTx(ctx context.Context, cmd domain.CurrencyRevisionCommand) (*domain.CurrencyRevisionApplyResult, error) {
	var result *domain.CurrencyRevisionApplyResult
	targetCurrency := normCurr(cmd.TargetCurrency)

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var acct domain.BankAccount
		if err := tenantctx.Scope(ctx, tx.Clauses(clause.Locking{Strength: "UPDATE"})).
			Where("id = ? AND deleted_at IS NULL", cmd.AccountID).
			First(&acct).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperrors.NewNotFound("Rekening tidak ditemukan")
			}
			return err
		}

		oldCurr := normCurr(acct.Currency)
		if oldCurr == targetCurrency {
			return apperrors.NewBadRequest("Mata uang tujuan sama dengan mata uang rekening saat ini")
		}

		scan, err := scanImpactWithDB(ctx, tx, &acct, targetCurrency)
		if err != nil {
			return err
		}
		if scan.ClosedPeriodTxCount > 0 {
			return apperrors.New(409, "CLOSED_PERIOD_LOCKED",
				fmt.Sprintf("Rekening memiliki %d transaksi pada periode Tutup Buku (%s) sehingga mata uang tidak dapat diubah. Nonaktifkan rekening ini dan buat rekening baru.",
					scan.ClosedPeriodTxCount, strings.Join(scan.ClosedPeriods, ", ")),
				map[string]any{"closedPeriods": scan.ClosedPeriods, "closedPeriodTxCount": scan.ClosedPeriodTxCount}, nil)
		}
		if strings.TrimSpace(cmd.SnapshotHash) != "" && scan.SnapshotHash != cmd.SnapshotHash {
			return apperrors.New(409, "REVISION_STALE",
				"Data transaksi rekening telah berubah sejak halaman revisi dibuka. Silakan muat ulang halaman.", nil, nil)
		}

		// Map user revisions by key
		revByKey := make(map[string]domain.CurrencyItemRevision, len(cmd.Items))
		for _, it := range cmd.Items {
			revByKey[revItemKey(it.Category, it.EntityID)] = it
		}
		for _, scanItem := range scan.Items {
			if _, ok := revByKey[revItemKey(scanItem.Category, scanItem.EntityID)]; !ok {
				return apperrors.NewBadRequest(fmt.Sprintf("Revisi belum dilengkapi untuk dokumen %s (%s)", scanItem.DocumentNo, scanItem.Category))
			}
		}

		// Preload replacement accounts referenced by any reassign action
		replIDs := make(map[uuid.UUID]bool)
		for _, rev := range cmd.Items {
			if rev.Action == domain.RevActionReassign && rev.TargetBankAccountID != nil && *rev.TargetBankAccountID != uuid.Nil {
				replIDs[*rev.TargetBankAccountID] = true
			}
		}
		type replInfo struct {
			Acct   domain.BankAccount
			GLCode string
		}
		replMap := make(map[uuid.UUID]replInfo, len(replIDs))
		for id := range replIDs {
			if id == acct.ID {
				return apperrors.NewBadRequest("Rekening pengganti tidak boleh sama dengan rekening yang sedang diubah")
			}
			var ra domain.BankAccount
			if err := tenantctx.Scope(ctx, tx).Where("id = ? AND deleted_at IS NULL", id).First(&ra).Error; err != nil {
				return apperrors.NewBadRequest("Rekening pengganti tidak ditemukan")
			}
			if !ra.IsActive || ra.Status != "active" {
				return apperrors.NewBadRequest("Rekening pengganti " + ra.Name + " sedang nonaktif")
			}
			if ra.LinkedGLAccountID == nil || *ra.LinkedGLAccountID == uuid.Nil {
				return apperrors.NewBadRequest("Rekening pengganti " + ra.Name + " belum terhubung ke akun GL")
			}
			code, _ := loadAccountMeta(ctx, tx, *ra.LinkedGLAccountID)
			replMap[id] = replInfo{Acct: ra, GLCode: code}
		}

		finRepo := financeInfra.NewFinanceRepository(tx)
		extJournal, _ := finRepo.(financeDomain.ExtendedJournalVoucherRepository)

		var finExtVoucher financeDomain.ExtendedCashVoucherRepository
		if ev, ok := finRepo.(financeDomain.ExtendedCashVoucherRepository); ok {
			finExtVoucher = ev
		}

		modifiedJournalIDs := make(map[uuid.UUID]bool)
		res := &domain.CurrencyRevisionApplyResult{}

		var acctGLID uuid.UUID
		if acct.LinkedGLAccountID != nil {
			acctGLID = *acct.LinkedGLAccountID
		}

		for _, scanItem := range scan.Items {
			rev := revByKey[revItemKey(scanItem.Category, scanItem.EntityID)]
			res.RevisedCount++

			switch scanItem.Category {
			case domain.RevCatOpeningBalance:
				if err := applyOpeningBalanceRevision(ctx, tx, extJournal, &acct, targetCurrency, rev, modifiedJournalIDs); err != nil {
					return err
				}
				if rev.Action == domain.RevActionZeroOut {
					res.ZeroedCount++
				} else {
					res.ConvertedCount++
				}

			case domain.RevCatCashVoucher, domain.RevCatInvoicePayment:
				var targetRepl *domain.BankAccount
				var targetGLCode string
				if rev.Action == domain.RevActionReassign {
					if rev.TargetBankAccountID == nil || *rev.TargetBankAccountID == uuid.Nil {
						return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk " + scanItem.DocumentNo)
					}
					ri, ok := replMap[*rev.TargetBankAccountID]
					if !ok {
						return apperrors.NewBadRequest("Rekening pengganti tidak valid untuk " + scanItem.DocumentNo)
					}
					targetRepl = &ri.Acct
					targetGLCode = ri.GLCode
				}
				if err := applyCashVoucherRevision(ctx, tx, finRepo, extJournal, finExtVoucher, &acct, acctGLID, targetCurrency, scanItem, rev, targetRepl, targetGLCode, cmd.Reason, modifiedJournalIDs); err != nil {
					return err
				}
				switch rev.Action {
				case domain.RevActionConvert:
					res.ConvertedCount++
				case domain.RevActionReassign:
					res.ReassignedCount++
				case domain.RevActionVoid:
					res.VoidedCount++
				}

			case domain.RevCatTransfer:
				var targetRepl *domain.BankAccount
				var targetGLCode string
				if rev.Action == domain.RevActionReassign {
					if rev.TargetBankAccountID == nil || *rev.TargetBankAccountID == uuid.Nil {
						return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk transfer " + scanItem.DocumentNo)
					}
					ri, ok := replMap[*rev.TargetBankAccountID]
					if !ok {
						return apperrors.NewBadRequest("Rekening pengganti tidak valid untuk transfer " + scanItem.DocumentNo)
					}
					targetRepl = &ri.Acct
					targetGLCode = ri.GLCode
				}
				if err := applyTransferRevision(ctx, tx, finRepo, extJournal, &acct, acctGLID, targetCurrency, scanItem, rev, targetRepl, targetGLCode, cmd.Reason, modifiedJournalIDs); err != nil {
					return err
				}
				switch rev.Action {
				case domain.RevActionConvert:
					res.ConvertedCount++
				case domain.RevActionReassign:
					res.ReassignedCount++
				case domain.RevActionVoid:
					res.VoidedCount++
				}

			case domain.RevCatOtherJournal:
				var targetRepl *domain.BankAccount
				var targetGLCode string
				if rev.Action == domain.RevActionReassign {
					if rev.TargetBankAccountID == nil || *rev.TargetBankAccountID == uuid.Nil {
						return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk jurnal " + scanItem.DocumentNo)
					}
					ri, ok := replMap[*rev.TargetBankAccountID]
					if !ok {
						return apperrors.NewBadRequest("Rekening pengganti tidak valid untuk jurnal " + scanItem.DocumentNo)
					}
					targetRepl = &ri.Acct
					targetGLCode = ri.GLCode
				}
				if err := applyOtherJournalRevision(ctx, tx, extJournal, &acct, acctGLID, scan.GLAccountCode, targetCurrency, scanItem, rev, targetRepl, targetGLCode, modifiedJournalIDs); err != nil {
					return err
				}
				if rev.Action == domain.RevActionReassign {
					res.ReassignedCount++
				} else {
					res.ConvertedCount++
				}

			case domain.RevCatStatementLine:
				switch rev.Action {
				case domain.RevActionConvert:
					if err := tx.Model(&domain.BankStatementLine{}).Where("id = ?", scanItem.EntityID).Updates(map[string]any{
						"amount":                  round2Rev(rev.AmountFC),
						"is_reconciled":           false,
						"reconciled_at":           nil,
						"matched_journal_line_id": nil,
					}).Error; err != nil {
						return err
					}
					res.ConvertedCount++
				case domain.RevActionReassign:
					if rev.TargetBankAccountID == nil || *rev.TargetBankAccountID == uuid.Nil {
						return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk mutasi rekening koran")
					}
					if err := tx.Model(&domain.BankStatementLine{}).Where("id = ?", scanItem.EntityID).Updates(map[string]any{
						"bank_account_id":         *rev.TargetBankAccountID,
						"is_reconciled":           false,
						"reconciled_at":           nil,
						"matched_journal_line_id": nil,
					}).Error; err != nil {
						return err
					}
					res.ReassignedCount++
				case domain.RevActionDelete:
					if err := tx.Where("id = ?", scanItem.EntityID).Delete(&domain.BankStatementLine{}).Error; err != nil {
						return err
					}
					res.DeletedCount++
				default:
					return apperrors.NewBadRequest("Aksi tidak valid untuk mutasi rekening koran: " + rev.Action)
				}

			case domain.RevCatSalesInvoiceRef:
				if err := applyBankRefRevision(tx, "sales_invoices", "bank_account_id", scanItem.EntityID, rev); err != nil {
					return err
				}
				countRefAction(rev.Action, res)

			case domain.RevCatTradeInvoiceRef:
				if err := applyBankRefRevision(tx, "sales_trade_invoices", "bank_account_id", scanItem.EntityID, rev); err != nil {
					return err
				}
				countRefAction(rev.Action, res)

			case domain.RevCatCompanyDefaultRef:
				if err := applyBankRefRevision(tx, "companies", "default_bank_account_id", scanItem.EntityID, rev); err != nil {
					return err
				}
				countRefAction(rev.Action, res)

			default:
				return apperrors.NewBadRequest("Kategori revisi tidak dikenal: " + scanItem.Category)
			}
		}

		// Final Invariant Check: every modified journal entry must be balanced
		for jeID := range modifiedJournalIDs {
			var sums struct {
				TotalDebit  float64
				TotalCredit float64
			}
			if err := tx.Table("finance_journal_lines").
				Select("COALESCE(SUM(debit),0) AS total_debit, COALESCE(SUM(credit),0) AS total_credit").
				Where("journal_entry_id = ? AND deleted_at IS NULL", jeID).
				Scan(&sums).Error; err != nil {
				return err
			}
			if math.Abs(sums.TotalDebit-sums.TotalCredit) >= 0.01 {
				return apperrors.NewBadRequest(fmt.Sprintf("Jurnal tidak seimbang setelah revisi (Debit %.2f vs Kredit %.2f)", sums.TotalDebit, sums.TotalCredit))
			}
		}

		// Update Master Rekening fields
		acct.Currency = targetCurrency
		if cmd.AccountUpdates != nil {
			u := cmd.AccountUpdates
			if u.Name != nil && strings.TrimSpace(*u.Name) != "" {
				acct.Name = strings.TrimSpace(*u.Name)
			}
			if u.Code != nil && strings.TrimSpace(*u.Code) != "" {
				acct.Code = strings.ToUpper(strings.TrimSpace(*u.Code))
			}
			if u.VoucherPrefix != nil && strings.TrimSpace(*u.VoucherPrefix) != "" {
				newPrefix := strings.ToUpper(strings.TrimSpace(*u.VoucherPrefix))
				if newPrefix != acct.VoucherPrefix {
					var cnt int64
					tenantctx.Scope(ctx, tx.Model(&domain.BankAccount{})).
						Where("UPPER(voucher_prefix) = ? AND id <> ? AND deleted_at IS NULL", newPrefix, acct.ID).
						Count(&cnt)
					if cnt > 0 {
						return apperrors.NewConflict("Prefix nomor bukti " + newPrefix + " sudah dipakai rekening lain")
					}
					acct.VoucherPrefix = newPrefix
				}
			}
			if u.AccountHolder != nil {
				acct.AccountHolder = strings.TrimSpace(*u.AccountHolder)
			}
			if u.Branch != nil {
				acct.Branch = strings.TrimSpace(*u.Branch)
			}
			if u.CreditLimit != nil {
				acct.CreditLimit = round2Rev(*u.CreditLimit)
			}
			if u.IsActive != nil {
				acct.IsActive = *u.IsActive
				if acct.IsActive {
					acct.Status = "active"
				} else {
					acct.Status = "inactive"
				}
			} else if u.Status != nil && *u.Status != "" {
				acct.Status = *u.Status
				acct.IsActive = *u.Status == "active"
			}
		}

		// Recompute current balance from posted GL
		if acctGLID != uuid.Nil {
			var glBal struct {
				TotalDebit  float64
				TotalCredit float64
			}
			_ = tx.Table("finance_journal_lines AS l").
				Select("COALESCE(SUM(l.debit),0) AS total_debit, COALESCE(SUM(l.credit),0) AS total_credit").
				Joins("JOIN finance_journal_entries AS e ON e.id = l.journal_entry_id").
				Where("e.status = ? AND e.deleted_at IS NULL AND l.deleted_at IS NULL AND l.account_id = ?", "posted", acctGLID).
				Scan(&glBal).Error
			acct.CurrentBalance = round2Rev(glBal.TotalDebit - glBal.TotalCredit)

			// Update linked GL account currency
			if err := tx.Table("finance_accounts").
				Where("id = ? AND deleted_at IS NULL", acctGLID).
				Update("currency", targetCurrency).Error; err != nil {
				return err
			}
		}

		if err := tx.Save(&acct).Error; err != nil {
			return err
		}

		// Record Activity Log
		writeCurrencyRevisionActivityLog(ctx, tx, &acct, oldCurr, targetCurrency, cmd.Reason, res)

		res.Account = &acct
		result = res
		return nil
	})

	return result, err
}

func countRefAction(action string, res *domain.CurrencyRevisionApplyResult) {
	switch action {
	case domain.RevActionKeep:
		res.KeptCount++
	case domain.RevActionReassign:
		res.ReassignedCount++
	case domain.RevActionClear:
		res.DeletedCount++
	}
}

func applyBankRefRevision(tx *gorm.DB, table, col string, entityID uuid.UUID, rev domain.CurrencyItemRevision) error {
	switch rev.Action {
	case domain.RevActionKeep:
		return nil
	case domain.RevActionClear:
		return tx.Table(table).Where("id = ? AND deleted_at IS NULL", entityID).Update(col, nil).Error
	case domain.RevActionReassign:
		if rev.TargetBankAccountID == nil || *rev.TargetBankAccountID == uuid.Nil {
			return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk memindahkan referensi")
		}
		return tx.Table(table).Where("id = ? AND deleted_at IS NULL", entityID).Update(col, *rev.TargetBankAccountID).Error
	default:
		return apperrors.NewBadRequest("Aksi referensi tidak valid: " + rev.Action)
	}
}

func applyOpeningBalanceRevision(
	ctx context.Context,
	tx *gorm.DB,
	extJournal financeDomain.ExtendedJournalVoucherRepository,
	acct *domain.BankAccount,
	targetCurrency string,
	rev domain.CurrencyItemRevision,
	modifiedJournalIDs map[uuid.UUID]bool,
) error {
	obSourceDoc := "opening-cashbank:" + acct.ID.String()
	var existingJE financeDomain.JournalEntry
	found := false
	if err := tx.Preload("Lines").Where("source_doc = ? AND deleted_at IS NULL", obSourceDoc).First(&existingJE).Error; err == nil {
		found = true
	}

	switch rev.Action {
	case domain.RevActionZeroOut:
		acct.OpeningBalance = 0
		acct.OpeningBalanceFC = 0
		acct.OpeningRate = 1
		if found {
			existingJE.Status = "draft"
			existingJE.Lines = nil
			if err := extJournal.ReplaceJournalEntryLines(ctx, &existingJE); err != nil {
				return err
			}
			modifiedJournalIDs[existingJE.ID] = true
		}
		return nil

	case domain.RevActionConvert:
		rate := rev.ExchangeRate
		if targetCurrency == "IDR" {
			rate = 1
		}
		if rate <= 0 {
			return apperrors.NewBadRequest("Kurs saldo awal harus lebih dari 0")
		}
		amtFC := round2Rev(rev.AmountFC)
		amtIDR := round2Rev(amtFC * rate)
		if targetCurrency == "IDR" {
			amtFC = amtIDR
		}
		acct.OpeningBalanceFC = amtFC
		acct.OpeningRate = rate
		acct.OpeningBalance = amtIDR

		if acct.LinkedGLAccountID == nil || *acct.LinkedGLAccountID == uuid.Nil {
			return nil
		}
		if amtIDR == 0 {
			if found {
				existingJE.Status = "draft"
				existingJE.Lines = nil
				if err := extJournal.ReplaceJournalEntryLines(ctx, &existingJE); err != nil {
					return err
				}
				modifiedJournalIDs[existingJE.ID] = true
			}
			return nil
		}
		eqAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountOpeningEquity, "Opening Balance Equity", "equity")
		if err != nil {
			return err
		}
		memo := "Saldo awal rekening " + acct.Name
		var lines []financeDomain.JournalLine
		if amtIDR > 0 {
			lines = []financeDomain.JournalLine{
				{AccountID: *acct.LinkedGLAccountID, Debit: amtIDR, Currency: targetCurrency, ExchangeRate: rate, DebitFC: amtFC, Description: memo},
				{AccountID: eqAcc.ID, Credit: amtIDR, Currency: "IDR", ExchangeRate: 1, CreditFC: amtIDR, Description: memo},
			}
		} else {
			lines = []financeDomain.JournalLine{
				{AccountID: eqAcc.ID, Debit: -amtIDR, Currency: "IDR", ExchangeRate: 1, DebitFC: -amtIDR, Description: memo},
				{AccountID: *acct.LinkedGLAccountID, Credit: -amtIDR, Currency: targetCurrency, ExchangeRate: rate, CreditFC: -amtFC, Description: memo},
			}
		}
		if found {
			existingJE.Status = "posted"
			existingJE.Lines = lines
			if err := extJournal.ReplaceJournalEntryLines(ctx, &existingJE); err != nil {
				return err
			}
			modifiedJournalIDs[existingJE.ID] = true
		} else {
			date := acct.OpeningDate
			if date == "" {
				date = "2026-12-01"
			}
			je := financeDomain.JournalEntry{
				EntryNumber: "OB-" + acct.VoucherPrefix,
				Date:        date,
				Period:      periodFromDate(date),
				JournalType: "OB",
				SourceDoc:   obSourceDoc,
				SourceType:  "opening_balance",
				Memo:        memo,
				Status:      "posted",
				Lines:       lines,
			}
			tenantctx.SetTenantID(ctx, &je.TenantID)
			if err := tx.Create(&je).Error; err != nil {
				return err
			}
			modifiedJournalIDs[je.ID] = true
		}
		return nil

	default:
		return apperrors.NewBadRequest("Aksi saldo awal tidak valid: " + rev.Action)
	}
}

func voucherKindForType(acctType, direction string) string {
	isCash := acctType == "cash"
	if direction == "receipt" {
		if isCash {
			return "cash_in"
		}
		return "bank_in"
	}
	if isCash {
		return "cash_out"
	}
	return "bank_out"
}

func applyCashVoucherRevision(
	ctx context.Context,
	tx *gorm.DB,
	finRepo financeDomain.FinanceRepository,
	extJournal financeDomain.ExtendedJournalVoucherRepository,
	finExtVoucher financeDomain.ExtendedCashVoucherRepository,
	acct *domain.BankAccount,
	acctGLID uuid.UUID,
	targetCurrency string,
	scanItem domain.CurrencyImpactItem,
	rev domain.CurrencyItemRevision,
	targetRepl *domain.BankAccount,
	targetGLCode string,
	globalReason string,
	modifiedJournalIDs map[uuid.UUID]bool,
) error {
	var v financeDomain.CashVoucher
	if err := tx.Preload("Lines").Where("id = ? AND deleted_at IS NULL", scanItem.EntityID).First(&v).Error; err != nil {
		return err
	}

	var je *financeDomain.JournalEntry
	if v.JournalEntryID != nil && *v.JournalEntryID != uuid.Nil {
		var j financeDomain.JournalEntry
		if err := tx.Preload("Lines").Where("id = ? AND deleted_at IS NULL", *v.JournalEntryID).First(&j).Error; err == nil {
			je = &j
		}
	}
	if je == nil {
		srcKey := v.SourceDoc
		if srcKey == "" {
			srcKey = financeApp.CashVoucherSourcePrefix + v.ID.String()
		}
		var j financeDomain.JournalEntry
		if err := tx.Preload("Lines").Where("source_doc = ? AND deleted_at IS NULL", srcKey).First(&j).Error; err == nil {
			je = &j
		}
	}

	srcType := strings.TrimSpace(v.SourceType)
	isManual := srcType == "" || srcType == "manual"

	switch rev.Action {
	case domain.RevActionConvert:
		if !isManual && !scanItem.CompatibleForConvert {
			return apperrors.NewBadRequest(fmt.Sprintf("%s: %s", v.Number, scanItem.IncompatibilityReason))
		}
		rate := rev.ExchangeRate
		if targetCurrency == "IDR" {
			rate = 1
		}
		if rate <= 0 {
			return apperrors.NewBadRequest("Kurs voucher " + v.Number + " harus lebih dari 0")
		}

		// Override line FC amounts if provided
		lineFCOverride := make(map[uuid.UUID]float64, len(rev.LineAmountsFC))
		for _, lo := range rev.LineAmountsFC {
			lineFCOverride[lo.LineID] = round2Rev(lo.AmountFC)
		}

		if isManual {
			var totalFC, totalIDR float64
			for i := range v.Lines {
				lFC := v.Lines[i].AmountFC
				if ov, ok := lineFCOverride[v.Lines[i].ID]; ok && ov > 0 {
					lFC = ov
				} else if rev.AmountFC > 0 && len(v.Lines) == 1 {
					lFC = round2Rev(rev.AmountFC)
				} else if rev.AmountFC > 0 && v.TotalFC > 0 {
					ratio := v.Lines[i].AmountFC / v.TotalFC
					lFC = round2Rev(rev.AmountFC * ratio)
				} else if targetCurrency == "IDR" {
					lFC = v.Lines[i].Amount
				}
				if lFC <= 0 {
					return apperrors.NewBadRequest("Nominal valas baris voucher " + v.Number + " harus positif")
				}
				lIDR := round2Rev(lFC * rate)
				if targetCurrency == "IDR" {
					lFC = lIDR
				}
				v.Lines[i].AmountFC = lFC
				v.Lines[i].Amount = lIDR
				totalFC = round2Rev(totalFC + lFC)
				totalIDR = round2Rev(totalIDR + lIDR)
			}
			v.Currency = targetCurrency
			v.ExchangeRate = rate
			v.TotalFC = totalFC
			v.Total = totalIDR
			if err := finExtVoucher.SaveCashVoucherFull(ctx, &v); err != nil {
				return err
			}
			if je != nil && v.Status == "posted" {
				lines, err := rebuildManualVoucherJournalLines(ctx, tx, acctGLID, &v)
				if err != nil {
					return err
				}
				je.Lines = lines
				if err := extJournal.ReplaceJournalEntryLines(ctx, je); err != nil {
					return err
				}
				modifiedJournalIDs[je.ID] = true
			}
		} else {
			// Invoice / DP payment: preserve AR/AP counter IDR and recalculate FX Gain/Loss
			amtFC := round2Rev(rev.AmountFC)
			if amtFC <= 0 {
				amtFC = v.TotalFC
			}
			if amtFC <= 0 {
				return apperrors.NewBadRequest("Nominal valas pembayaran " + v.Number + " harus positif")
			}
			amtIDR := round2Rev(amtFC * rate)
			if targetCurrency == "IDR" {
				amtFC = amtIDR
			}
			counterIDR := v.Total
			counterFC := amtFC
			counterCurr := scanItem.CounterCurrency
			if counterCurr == "" {
				counterCurr = targetCurrency
			}
			if len(v.Lines) > 0 {
				counterIDR = v.Lines[0].Amount
				if v.Lines[0].AmountFC > 0 {
					counterFC = v.Lines[0].AmountFC
				}
			}
			v.Currency = targetCurrency
			v.ExchangeRate = rate
			v.TotalFC = amtFC
			v.Total = amtIDR
			if err := finExtVoucher.SaveCashVoucherFull(ctx, &v); err != nil {
				return err
			}
			if je != nil && v.Status == "posted" {
				lines, err := rebuildSourceVoucherJournalLines(ctx, tx, acctGLID, &v, counterCurr, counterFC, counterIDR)
				if err != nil {
					return err
				}
				je.Lines = lines
				if err := extJournal.ReplaceJournalEntryLines(ctx, je); err != nil {
					return err
				}
				modifiedJournalIDs[je.ID] = true
			}
			// Sync DP currency if source is DP
			if v.SourceID != nil && *v.SourceID != uuid.Nil {
				if srcType == "sales_dp" && tx.Migrator().HasTable("sales_down_payments") {
					_ = tx.Table("sales_down_payments").Where("id = ?", *v.SourceID).Updates(map[string]any{
						"currency": targetCurrency, "exchange_rate": rate, "amount": amtFC, "base_amount": amtIDR,
					}).Error
				} else if srcType == "purchase_dp" && tx.Migrator().HasTable("procurement_purchase_down_payments") {
					_ = tx.Table("procurement_purchase_down_payments").Where("id = ?", *v.SourceID).Updates(map[string]any{
						"currency": targetCurrency, "exchange_rate": rate, "amount": amtFC, "base_amount": amtIDR,
					}).Error
				}
			}
		}
		return nil

	case domain.RevActionReassign:
		if targetRepl == nil || targetRepl.LinkedGLAccountID == nil {
			return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk " + v.Number)
		}
		// Check invoice payment compatibility with replacement account
		if !isManual {
			targetCurr := normCurr(targetRepl.Currency)
			if targetCurr != "IDR" && scanItem.CounterCurrency != "" && scanItem.CounterCurrency != targetCurr {
				return apperrors.NewBadRequest(fmt.Sprintf("Rekening tujuan (%s) tidak kompatibel dengan transaksi sumber %s (%s)", targetCurr, v.SourceNo, scanItem.CounterCurrency))
			}
		}
		v.CashBankAccountID = &targetRepl.ID
		v.CashAccountCode = targetGLCode
		v.Kind = voucherKindForType(targetRepl.Type, v.Type)
		if err := tx.Omit("Lines").Save(&v).Error; err != nil {
			return err
		}
		if je != nil && acctGLID != uuid.Nil {
			if err := tx.Table("finance_journal_lines").
				Where("journal_entry_id = ? AND account_id = ? AND deleted_at IS NULL", je.ID, acctGLID).
				Update("account_id", *targetRepl.LinkedGLAccountID).Error; err != nil {
				return err
			}
			modifiedJournalIDs[je.ID] = true
		}
		if v.SourceID != nil && *v.SourceID != uuid.Nil {
			if srcType == "sales_dp" && tx.Migrator().HasTable("sales_down_payments") {
				_ = tx.Table("sales_down_payments").Where("id = ?", *v.SourceID).Update("cash_bank_account_id", targetRepl.ID).Error
			} else if srcType == "purchase_dp" && tx.Migrator().HasTable("procurement_purchase_down_payments") {
				_ = tx.Table("procurement_purchase_down_payments").Where("id = ?", *v.SourceID).Update("cash_bank_account_id", targetRepl.ID).Error
			}
		}
		return nil

	case domain.RevActionVoid:
		reason := strings.TrimSpace(rev.VoidReason)
		if reason == "" {
			reason = strings.TrimSpace(globalReason)
		}
		if reason == "" {
			reason = "Dibatalkan saat revisi perubahan mata uang rekening"
		}
		now := time.Now()
		actorEmail := actor.EmailFrom(ctx)
		if v.Status == "posted" && je != nil {
			// Reverse entry using open-period date (the voucher's own date if open, else today)
			revDate := time.Now().Format("2006-01-02")
			if err := financeApp.EnsurePeriodOpen(ctx, finRepo, revDate); err != nil {
				return err
			}
			srcKey := v.SourceDoc
			if srcKey == "" {
				srcKey = financeApp.CashVoucherSourcePrefix + v.ID.String()
			}
			revKey := financeApp.CashVoucherVoidSourcePrefix + v.ID.String()
			_, err := financeApp.NewLedgerPoster(finRepo).ReverseEntry(ctx, srcKey, revKey, revDate, fmt.Sprintf("Batal %s: %s", v.Number, reason))
			if err != nil {
				return err
			}
			// Keep cash/bank account FC balance strictly clean after voiding
			if acctGLID != uuid.Nil {
				_ = tx.Table("finance_journal_lines").
					Where("journal_entry_id = ? AND account_id = ? AND deleted_at IS NULL", je.ID, acctGLID).
					Updates(map[string]any{"currency": targetCurrency, "exchange_rate": 1, "debit_fc": 0, "credit_fc": 0}).Error
				var revJE financeDomain.JournalEntry
				if err := tx.Where("source_doc = ? AND deleted_at IS NULL", revKey).First(&revJE).Error; err == nil && revJE.ID != uuid.Nil {
					_ = tx.Table("finance_journal_lines").
						Where("journal_entry_id = ? AND account_id = ? AND deleted_at IS NULL", revJE.ID, acctGLID).
						Updates(map[string]any{"currency": targetCurrency, "exchange_rate": 1, "debit_fc": 0, "credit_fc": 0}).Error
					modifiedJournalIDs[revJE.ID] = true
				}
			}
			modifiedJournalIDs[je.ID] = true
		}

		// Sync invoice paid_amount & AR/AP if source is sales_invoice / purchase_invoice
		if v.SourceID != nil && *v.SourceID != uuid.Nil && v.Status == "posted" {
			settledFC := v.TotalFC
			if len(v.Lines) > 0 && v.Lines[0].AmountFC > 0 {
				settledFC = v.Lines[0].AmountFC
			} else if settledFC <= 0 {
				settledFC = v.Total
			}
			if srcType == "sales_invoice" {
				if err := rollbackSalesInvoicePayment(tx, *v.SourceID, settledFC); err != nil {
					return err
				}
			} else if srcType == "purchase_invoice" {
				if err := rollbackPurchaseInvoicePayment(tx, *v.SourceID, settledFC); err != nil {
					return err
				}
			}
		}

		v.Voided = true
		v.Status = "void"
		v.VoidedAt = &now
		v.VoidedBy = actorEmail
		v.VoidReason = reason
		return tx.Omit("Lines").Save(&v).Error

	default:
		return apperrors.NewBadRequest("Aksi voucher tidak valid: " + rev.Action)
	}
}

func rebuildManualVoucherJournalLines(ctx context.Context, tx *gorm.DB, acctGLID uuid.UUID, v *financeDomain.CashVoucher) ([]financeDomain.JournalLine, error) {
	curr := normCurr(v.Currency)
	rate := v.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	lines := make([]financeDomain.JournalLine, 0, len(v.Lines)+1)
	if v.Type == "receipt" {
		lines = append(lines, financeDomain.JournalLine{
			AccountID: acctGLID, Debit: v.Total, Currency: curr, ExchangeRate: rate, DebitFC: v.TotalFC, Description: v.Number,
		})
		for _, l := range v.Lines {
			acc, err := lookupAccountByCode(ctx, tx, l.AccountCode)
			if err != nil || acc == nil {
				return nil, apperrors.NewBadRequest("Akun COA " + l.AccountCode + " tidak ditemukan")
			}
			pt, pid, pn := l.PartyType, l.PartyID, l.PartyName
			if pt == "" && v.PartyType != "" {
				pt, pid, pn = v.PartyType, v.PartyID, v.PartyName
			}
			lines = append(lines, financeDomain.JournalLine{
				AccountID: acc.ID, Credit: l.Amount, Currency: curr, ExchangeRate: rate, CreditFC: l.AmountFC,
				PartyType: pt, PartyID: pid, PartyName: pn, Description: l.Description,
			})
		}
	} else {
		for _, l := range v.Lines {
			acc, err := lookupAccountByCode(ctx, tx, l.AccountCode)
			if err != nil || acc == nil {
				return nil, apperrors.NewBadRequest("Akun COA " + l.AccountCode + " tidak ditemukan")
			}
			pt, pid, pn := l.PartyType, l.PartyID, l.PartyName
			if pt == "" && v.PartyType != "" {
				pt, pid, pn = v.PartyType, v.PartyID, v.PartyName
			}
			lines = append(lines, financeDomain.JournalLine{
				AccountID: acc.ID, Debit: l.Amount, Currency: curr, ExchangeRate: rate, DebitFC: l.AmountFC,
				PartyType: pt, PartyID: pid, PartyName: pn, Description: l.Description,
			})
		}
		lines = append(lines, financeDomain.JournalLine{
			AccountID: acctGLID, Credit: v.Total, Currency: curr, ExchangeRate: rate, CreditFC: v.TotalFC, Description: v.Number,
		})
	}
	return lines, nil
}

func rebuildSourceVoucherJournalLines(ctx context.Context, tx *gorm.DB, acctGLID uuid.UUID, v *financeDomain.CashVoucher, counterCurr string, counterFC, counterIDR float64) ([]financeDomain.JournalLine, error) {
	curr := normCurr(v.Currency)
	rate := v.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	counterRate := 1.0
	if counterCurr != "IDR" && counterFC > 0 {
		counterRate = counterIDR / counterFC
	}
	var counterCode string
	if len(v.Lines) > 0 {
		counterCode = v.Lines[0].AccountCode
	}
	counterAcc, err := lookupAccountByCode(ctx, tx, counterCode)
	if err != nil || counterAcc == nil {
		return nil, apperrors.NewBadRequest("Akun lawan " + counterCode + " tidak ditemukan")
	}

	var lines []financeDomain.JournalLine
	diff := round2Rev(v.Total - counterIDR)
	if v.Type == "receipt" {
		lines = append(lines, financeDomain.JournalLine{
			AccountID: acctGLID, Debit: v.Total, Currency: curr, ExchangeRate: rate, DebitFC: v.TotalFC, Description: v.Number + " " + v.Description,
		})
		lines = append(lines, financeDomain.JournalLine{
			AccountID: counterAcc.ID, Credit: counterIDR, Currency: counterCurr, ExchangeRate: counterRate, CreditFC: counterFC,
			PartyType: v.PartyType, PartyID: v.PartyID, PartyName: v.PartyName, Description: v.Description,
		})
		if diff > 0.005 {
			fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXGain, "FX Gain", "revenue")
			if err != nil {
				return nil, err
			}
			lines = append(lines, financeDomain.JournalLine{AccountID: fxAcc.ID, Credit: diff, Currency: "IDR", ExchangeRate: 1, CreditFC: diff, Description: "Selisih kurs " + v.SourceNo})
		} else if diff < -0.005 {
			fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXLoss, "FX Loss", "expense")
			if err != nil {
				return nil, err
			}
			lines = append(lines, financeDomain.JournalLine{AccountID: fxAcc.ID, Debit: -diff, Currency: "IDR", ExchangeRate: 1, DebitFC: -diff, Description: "Selisih kurs " + v.SourceNo})
		}
	} else {
		lines = append(lines, financeDomain.JournalLine{
			AccountID: counterAcc.ID, Debit: counterIDR, Currency: counterCurr, ExchangeRate: counterRate, DebitFC: counterFC,
			PartyType: v.PartyType, PartyID: v.PartyID, PartyName: v.PartyName, Description: v.Description,
		})
		lines = append(lines, financeDomain.JournalLine{
			AccountID: acctGLID, Credit: v.Total, Currency: curr, ExchangeRate: rate, CreditFC: v.TotalFC, Description: v.Number + " " + v.Description,
		})
		if diff > 0.005 {
			fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXLoss, "FX Loss", "expense")
			if err != nil {
				return nil, err
			}
			lines = append(lines, financeDomain.JournalLine{AccountID: fxAcc.ID, Debit: diff, Currency: "IDR", ExchangeRate: 1, DebitFC: diff, Description: "Selisih kurs " + v.SourceNo})
		} else if diff < -0.005 {
			fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXGain, "FX Gain", "revenue")
			if err != nil {
				return nil, err
			}
			lines = append(lines, financeDomain.JournalLine{AccountID: fxAcc.ID, Credit: -diff, Currency: "IDR", ExchangeRate: 1, CreditFC: -diff, Description: "Selisih kurs " + v.SourceNo})
		}
	}
	return lines, nil
}

func rollbackSalesInvoicePayment(tx *gorm.DB, invID uuid.UUID, settledFC float64) error {
	if !tx.Migrator().HasTable("sales_invoices") {
		return nil
	}
	var inv struct {
		ID             uuid.UUID
		TotalAmount    float64
		CreditedAmount float64
		PaidAmount     float64
		DueDate        string
	}
	if err := tx.Table("sales_invoices").Where("id = ? AND deleted_at IS NULL", invID).First(&inv).Error; err != nil {
		return nil
	}
	newPaid := round2Rev(math.Max(0, inv.PaidAmount-settledFC))
	owed := inv.TotalAmount - inv.CreditedAmount
	newStatus := "sent"
	if newPaid >= owed-0.005 && owed > 0 {
		newStatus = "paid"
	} else if newPaid > 0 {
		newStatus = "partial"
	}
	if err := tx.Table("sales_invoices").Where("id = ?", invID).Updates(map[string]any{
		"paid_amount": newPaid,
		"status":      newStatus,
	}).Error; err != nil {
		return err
	}
	if tx.Migrator().HasTable("finance_receivables") {
		recStatus := "pending"
		if newPaid >= owed-0.005 && owed > 0 {
			recStatus = "paid"
		} else if newPaid > 0 {
			recStatus = "partial"
		}
		_ = tx.Table("finance_receivables").
			Where("source_doc = ? AND deleted_at IS NULL", "sales-invoice:"+invID.String()).
			Updates(map[string]any{"paid_amount": newPaid, "status": recStatus}).Error
	}
	return nil
}

func rollbackPurchaseInvoicePayment(tx *gorm.DB, invID uuid.UUID, settledFC float64) error {
	if !tx.Migrator().HasTable("procurement_purchase_invoices") {
		return nil
	}
	var inv struct {
		ID             uuid.UUID
		TotalAmount    float64
		PPhAmount      float64
		CreditedAmount float64
		PaidAmount     float64
	}
	if err := tx.Table("procurement_purchase_invoices").Where("id = ? AND deleted_at IS NULL", invID).First(&inv).Error; err != nil {
		return nil
	}
	newPaid := round2Rev(math.Max(0, inv.PaidAmount-settledFC))
	owed := inv.TotalAmount - inv.PPhAmount - inv.CreditedAmount
	newStatus := "pending"
	if newPaid >= owed-0.005 && owed > 0 {
		newStatus = "paid"
	} else if newPaid > 0 {
		newStatus = "partial"
	}
	if err := tx.Table("procurement_purchase_invoices").Where("id = ?", invID).Updates(map[string]any{
		"paid_amount": newPaid,
		"status":      newStatus,
	}).Error; err != nil {
		return err
	}
	if tx.Migrator().HasTable("finance_payables") {
		payStatus := "pending"
		if newPaid >= owed-0.005 && owed > 0 {
			payStatus = "paid"
		} else if newPaid > 0 {
			payStatus = "partial"
		}
		_ = tx.Table("finance_payables").
			Where("source_doc = ? AND deleted_at IS NULL", "purchase-invoice:"+invID.String()).
			Updates(map[string]any{"paid_amount": newPaid, "status": payStatus}).Error
	}
	return nil
}

func applyTransferRevision(
	ctx context.Context,
	tx *gorm.DB,
	finRepo financeDomain.FinanceRepository,
	extJournal financeDomain.ExtendedJournalVoucherRepository,
	acct *domain.BankAccount,
	acctGLID uuid.UUID,
	targetCurrency string,
	scanItem domain.CurrencyImpactItem,
	rev domain.CurrencyItemRevision,
	targetRepl *domain.BankAccount,
	targetGLCode string,
	globalReason string,
	modifiedJournalIDs map[uuid.UUID]bool,
) error {
	var t financeDomain.CashBankTransfer
	if err := tx.Where("id = ? AND deleted_at IS NULL", scanItem.EntityID).First(&t).Error; err != nil {
		return err
	}
	var je *financeDomain.JournalEntry
	if t.JournalEntryID != nil && *t.JournalEntryID != uuid.Nil {
		var j financeDomain.JournalEntry
		if err := tx.Preload("Lines").Where("id = ? AND deleted_at IS NULL", *t.JournalEntryID).First(&j).Error; err == nil {
			je = &j
		}
	}
	if je == nil {
		var j financeDomain.JournalEntry
		if err := tx.Preload("Lines").Where("source_doc = ? AND deleted_at IS NULL", financeApp.TransferSourcePrefix+t.ID.String()).First(&j).Error; err == nil {
			je = &j
		}
	}

	switch rev.Action {
	case domain.RevActionConvert:
		rate := rev.ExchangeRate
		if targetCurrency == "IDR" {
			rate = 1
		}
		if rate <= 0 {
			return apperrors.NewBadRequest("Kurs transfer " + t.Number + " harus lebih dari 0")
		}
		amtFC := round2Rev(rev.AmountFC)
		if amtFC <= 0 {
			return apperrors.NewBadRequest("Nominal valas transfer " + t.Number + " harus positif")
		}
		amtIDR := round2Rev(amtFC * rate)
		if targetCurrency == "IDR" {
			amtFC = amtIDR
		}
		if t.FromAccountID == acct.ID {
			t.FromCurrency = targetCurrency
			t.FromRate = rate
			t.FromAmountFC = amtFC
			t.FromAmountIDR = amtIDR
		}
		if t.ToAccountID == acct.ID {
			t.ToCurrency = targetCurrency
			t.ToRate = rate
			t.ToAmountFC = amtFC
			t.ToAmountIDR = amtIDR
		}
		if err := tx.Save(&t).Error; err != nil {
			return err
		}
		if je != nil && t.Status == "posted" {
			fromAcc, err := lookupAccountByCode(ctx, tx, t.FromAccountCode)
			if err != nil || fromAcc == nil {
				return apperrors.NewBadRequest("Akun asal transfer tidak ditemukan: " + t.FromAccountCode)
			}
			toAcc, err := lookupAccountByCode(ctx, tx, t.ToAccountCode)
			if err != nil || toAcc == nil {
				return apperrors.NewBadRequest("Akun tujuan transfer tidak ditemukan: " + t.ToAccountCode)
			}
			memo := fmt.Sprintf("Transfer %s: %s -> %s", t.Number, t.FromAccountName, t.ToAccountName)
			if t.Description != "" {
				memo += " (" + t.Description + ")"
			}
			lines := []financeDomain.JournalLine{
				{AccountID: toAcc.ID, Debit: t.ToAmountIDR, Currency: t.ToCurrency, ExchangeRate: t.ToRate, DebitFC: t.ToAmountFC, Description: memo},
				{AccountID: fromAcc.ID, Credit: t.FromAmountIDR, Currency: t.FromCurrency, ExchangeRate: t.FromRate, CreditFC: t.FromAmountFC, Description: memo},
			}
			diff := round2Rev(t.ToAmountIDR - t.FromAmountIDR)
			if diff > 0.005 {
				fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXGain, "FX Gain", "revenue")
				if err != nil {
					return err
				}
				lines = append(lines, financeDomain.JournalLine{AccountID: fxAcc.ID, Credit: diff, Currency: "IDR", ExchangeRate: 1, CreditFC: diff, Description: "Selisih kurs transfer " + t.Number})
			} else if diff < -0.005 {
				fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXLoss, "FX Loss", "expense")
				if err != nil {
					return err
				}
				lines = append(lines, financeDomain.JournalLine{AccountID: fxAcc.ID, Debit: -diff, Currency: "IDR", ExchangeRate: 1, DebitFC: -diff, Description: "Selisih kurs transfer " + t.Number})
			}
			if t.BankFeeIDR > 0 {
				feeAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountBankFee, "Bank Charges", "expense")
				if err != nil {
					return err
				}
				feeFC := t.BankFeeIDR
				if t.FromCurrency != "IDR" && t.FromRate > 0 {
					feeFC = round2Rev(t.BankFeeIDR / t.FromRate)
				}
				lines = append(lines,
					financeDomain.JournalLine{AccountID: feeAcc.ID, Debit: t.BankFeeIDR, Currency: "IDR", ExchangeRate: 1, DebitFC: t.BankFeeIDR, Description: "Biaya admin transfer " + t.Number},
					financeDomain.JournalLine{AccountID: fromAcc.ID, Credit: t.BankFeeIDR, Currency: t.FromCurrency, ExchangeRate: t.FromRate, CreditFC: feeFC, Description: "Biaya admin transfer " + t.Number},
				)
			}
			je.Lines = lines
			if err := extJournal.ReplaceJournalEntryLines(ctx, je); err != nil {
				return err
			}
			modifiedJournalIDs[je.ID] = true
		}
		return nil

	case domain.RevActionReassign:
		if targetRepl == nil || targetRepl.LinkedGLAccountID == nil {
			return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk transfer " + t.Number)
		}
		if t.FromAccountID == acct.ID {
			if targetRepl.ID == t.ToAccountID {
				return apperrors.NewBadRequest("Rekening asal pengganti tidak boleh sama dengan rekening tujuan transfer")
			}
			t.FromAccountID = targetRepl.ID
			t.FromAccountCode = targetGLCode
			t.FromAccountName = targetRepl.Name
		}
		if t.ToAccountID == acct.ID {
			if targetRepl.ID == t.FromAccountID {
				return apperrors.NewBadRequest("Rekening tujuan pengganti tidak boleh sama dengan rekening asal transfer")
			}
			t.ToAccountID = targetRepl.ID
			t.ToAccountCode = targetGLCode
			t.ToAccountName = targetRepl.Name
		}
		if err := tx.Save(&t).Error; err != nil {
			return err
		}
		if je != nil && acctGLID != uuid.Nil {
			if err := tx.Table("finance_journal_lines").
				Where("journal_entry_id = ? AND account_id = ? AND deleted_at IS NULL", je.ID, acctGLID).
				Update("account_id", *targetRepl.LinkedGLAccountID).Error; err != nil {
				return err
			}
			modifiedJournalIDs[je.ID] = true
		}
		return nil

	case domain.RevActionVoid:
		reason := strings.TrimSpace(rev.VoidReason)
		if reason == "" {
			reason = strings.TrimSpace(globalReason)
		}
		if reason == "" {
			reason = "Dibatalkan saat revisi perubahan mata uang rekening"
		}
		now := time.Now()
		if t.Status == "posted" && je != nil {
			revDate := now.Format("2006-01-02")
			if err := financeApp.EnsurePeriodOpen(ctx, finRepo, revDate); err != nil {
				return err
			}
			revKey := financeApp.TransferVoidSourcePrefix + t.ID.String()
			_, err := financeApp.NewLedgerPoster(finRepo).ReverseEntry(ctx,
				financeApp.TransferSourcePrefix+t.ID.String(),
				revKey,
				revDate, "Batal transfer "+t.Number+": "+reason)
			if err != nil {
				return err
			}
			if acctGLID != uuid.Nil {
				_ = tx.Table("finance_journal_lines").
					Where("journal_entry_id = ? AND account_id = ? AND deleted_at IS NULL", je.ID, acctGLID).
					Updates(map[string]any{"currency": targetCurrency, "exchange_rate": 1, "debit_fc": 0, "credit_fc": 0}).Error
				var revJE financeDomain.JournalEntry
				if err := tx.Where("source_doc = ? AND deleted_at IS NULL", revKey).First(&revJE).Error; err == nil && revJE.ID != uuid.Nil {
					_ = tx.Table("finance_journal_lines").
						Where("journal_entry_id = ? AND account_id = ? AND deleted_at IS NULL", revJE.ID, acctGLID).
						Updates(map[string]any{"currency": targetCurrency, "exchange_rate": 1, "debit_fc": 0, "credit_fc": 0}).Error
					modifiedJournalIDs[revJE.ID] = true
				}
			}
			modifiedJournalIDs[je.ID] = true
		}
		t.Status = "void"
		t.VoidedAt = &now
		t.VoidedBy = actor.EmailFrom(ctx)
		t.VoidReason = reason
		return tx.Save(&t).Error

	default:
		return apperrors.NewBadRequest("Aksi transfer tidak valid: " + rev.Action)
	}
}

func applyOtherJournalRevision(
	ctx context.Context,
	tx *gorm.DB,
	extJournal financeDomain.ExtendedJournalVoucherRepository,
	acct *domain.BankAccount,
	acctGLID uuid.UUID,
	oldGLCode string,
	targetCurrency string,
	scanItem domain.CurrencyImpactItem,
	rev domain.CurrencyItemRevision,
	targetRepl *domain.BankAccount,
	targetGLCode string,
	modifiedJournalIDs map[uuid.UUID]bool,
) error {
	var je financeDomain.JournalEntry
	if err := tx.Preload("Lines").Where("id = ? AND deleted_at IS NULL", scanItem.EntityID).First(&je).Error; err != nil {
		return err
	}

	switch rev.Action {
	case domain.RevActionConvert:
		rate := rev.ExchangeRate
		if targetCurrency == "IDR" {
			rate = 1
		}
		if rate <= 0 {
			return apperrors.NewBadRequest("Kurs jurnal " + je.EntryNumber + " harus lebih dari 0")
		}
		lineFCOverride := make(map[uuid.UUID]float64, len(rev.LineAmountsFC))
		for _, lo := range rev.LineAmountsFC {
			lineFCOverride[lo.LineID] = round2Rev(lo.AmountFC)
		}
		var deltaIDR float64
		for i := range je.Lines {
			if je.Lines[i].AccountID != acctGLID {
				continue
			}
			oldDebit := je.Lines[i].Debit
			oldCredit := je.Lines[i].Credit
			isDebit := oldDebit > 0
			origIDR := oldDebit
			if !isDebit {
				origIDR = oldCredit
			}
			lFC := origIDR / rate
			if ov, ok := lineFCOverride[je.Lines[i].ID]; ok && ov > 0 {
				lFC = ov
			} else if rev.AmountFC > 0 {
				lFC = rev.AmountFC
			}
			lFC = round2Rev(lFC)
			lIDR := round2Rev(lFC * rate)
			if targetCurrency == "IDR" {
				lFC = lIDR
			}
			je.Lines[i].Currency = targetCurrency
			je.Lines[i].ExchangeRate = rate
			if isDebit {
				je.Lines[i].DebitFC = lFC
				je.Lines[i].CreditFC = 0
				je.Lines[i].Debit = lIDR
				je.Lines[i].Credit = 0
				deltaIDR += lIDR - oldDebit
			} else {
				je.Lines[i].CreditFC = lFC
				je.Lines[i].DebitFC = 0
				je.Lines[i].Credit = lIDR
				je.Lines[i].Debit = 0
				deltaIDR -= lIDR - oldCredit
			}
		}
		deltaIDR = round2Rev(deltaIDR)
		if math.Abs(deltaIDR) > 0.005 {
			if deltaIDR > 0 {
				fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXGain, "FX Gain", "revenue")
				if err != nil {
					return err
				}
				je.Lines = append(je.Lines, financeDomain.JournalLine{
					AccountID: fxAcc.ID, Credit: deltaIDR, Currency: "IDR", ExchangeRate: 1, CreditFC: deltaIDR,
					Description: "Penyesuaian selisih kurs revisi mata uang " + je.EntryNumber,
				})
			} else {
				fxAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountFXLoss, "FX Loss", "expense")
				if err != nil {
					return err
				}
				je.Lines = append(je.Lines, financeDomain.JournalLine{
					AccountID: fxAcc.ID, Debit: -deltaIDR, Currency: "IDR", ExchangeRate: 1, DebitFC: -deltaIDR,
					Description: "Penyesuaian selisih kurs revisi mata uang " + je.EntryNumber,
				})
			}
		}
		if err := extJournal.ReplaceJournalEntryLines(ctx, &je); err != nil {
			return err
		}
		modifiedJournalIDs[je.ID] = true
		return nil

	case domain.RevActionReassign:
		if targetRepl == nil || targetRepl.LinkedGLAccountID == nil {
			return apperrors.NewBadRequest("Rekening pengganti wajib dipilih untuk jurnal " + je.EntryNumber)
		}
		if err := tx.Table("finance_journal_lines").
			Where("journal_entry_id = ? AND account_id = ? AND deleted_at IS NULL", je.ID, acctGLID).
			Update("account_id", *targetRepl.LinkedGLAccountID).Error; err != nil {
			return err
		}
		// Sync account code on linked legacy finance source tables when matched
		if je.SourceID != nil && *je.SourceID != uuid.Nil && oldGLCode != "" && targetGLCode != "" {
			if tx.Migrator().HasTable("finance_capital_transactions") {
				_ = tx.Table("finance_capital_transactions").Where("id = ? AND payment_account_code = ?", *je.SourceID, oldGLCode).Update("payment_account_code", targetGLCode).Error
			}
			if tx.Migrator().HasTable("finance_other_income") {
				_ = tx.Table("finance_other_income").Where("id = ? AND payment_account_code = ?", *je.SourceID, oldGLCode).Update("payment_account_code", targetGLCode).Error
			}
			if tx.Migrator().HasTable("finance_temp_advances") {
				_ = tx.Table("finance_temp_advances").Where("id = ? AND cash_account_code = ?", *je.SourceID, oldGLCode).Update("cash_account_code", targetGLCode).Error
			}
			if tx.Migrator().HasTable("finance_cash_advances") {
				_ = tx.Table("finance_cash_advances").Where("id = ? AND disburse_cash_account_code = ?", *je.SourceID, oldGLCode).Update("disburse_cash_account_code", targetGLCode).Error
				_ = tx.Table("finance_cash_advances").Where("id = ? AND settlement_account_code = ?", *je.SourceID, oldGLCode).Update("settlement_account_code", targetGLCode).Error
			}
		}
		modifiedJournalIDs[je.ID] = true
		return nil

	default:
		return apperrors.NewBadRequest("Aksi jurnal tidak valid: " + rev.Action)
	}
}

func (r *currencyRevisionRepository) ReplaceAccountWithNewCurrencyTx(ctx context.Context, oldAccountID uuid.UUID, deactivateReason string, newAccount *domain.BankAccount) (*domain.BankAccount, *domain.BankAccount, error) {
	var oldOut, newOut *domain.BankAccount
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var oldAcct domain.BankAccount
		if err := tenantctx.Scope(ctx, tx.Clauses(clause.Locking{Strength: "UPDATE"})).
			Where("id = ? AND deleted_at IS NULL", oldAccountID).
			First(&oldAcct).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return apperrors.NewNotFound("Rekening lama tidak ditemukan")
			}
			return err
		}

		// Ensure voucher prefix unique
		var dupCount int64
		tenantctx.Scope(ctx, tx.Model(&domain.BankAccount{})).
			Where("UPPER(voucher_prefix) = ? AND deleted_at IS NULL", strings.ToUpper(strings.TrimSpace(newAccount.VoucherPrefix))).
			Count(&dupCount)
		if dupCount > 0 {
			return apperrors.NewConflict("Prefix nomor bukti " + newAccount.VoucherPrefix + " sudah digunakan rekening lain")
		}

		// Provision linked GL account inside the same transaction
		glID, glCode, err := provisionGLAccountTx(ctx, tx, newAccount.Type, newAccount.Currency, newAccount.Name)
		if err != nil {
			return apperrors.NewInternal(err, "Gagal membuat akun GL otomatis untuk rekening baru")
		}
		newAccount.LinkedGLAccountID = &glID
		tenantctx.SetTenantID(ctx, &newAccount.TenantID)

		// Deactivate old account
		oldAcct.IsActive = false
		oldAcct.Status = "inactive"
		if err := tx.Save(&oldAcct).Error; err != nil {
			return err
		}

		// Create new account
		if err := tx.Create(newAccount).Error; err != nil {
			return err
		}

		// Post opening balance journal if non-zero
		if newAccount.OpeningBalance != 0 {
			eqAcc, err := getOrCreateSystemAccount(ctx, tx, financeApp.AccountOpeningEquity, "Opening Balance Equity", "equity")
			if err != nil {
				return err
			}
			memo := "Saldo awal rekening " + newAccount.Name
			date := newAccount.OpeningDate
			if date == "" {
				date = "2026-12-01"
			}
			rate := newAccount.OpeningRate
			if rate <= 0 {
				rate = 1
			}
			curr := normCurr(newAccount.Currency)
			var lines []financeDomain.JournalLine
			if newAccount.OpeningBalance > 0 {
				lines = []financeDomain.JournalLine{
					{AccountID: glID, Debit: newAccount.OpeningBalance, Currency: curr, ExchangeRate: rate, DebitFC: newAccount.OpeningBalanceFC, Description: memo},
					{AccountID: eqAcc.ID, Credit: newAccount.OpeningBalance, Currency: "IDR", ExchangeRate: 1, CreditFC: newAccount.OpeningBalance, Description: memo},
				}
			} else {
				lines = []financeDomain.JournalLine{
					{AccountID: eqAcc.ID, Debit: -newAccount.OpeningBalance, Currency: "IDR", ExchangeRate: 1, DebitFC: -newAccount.OpeningBalance, Description: memo},
					{AccountID: glID, Credit: -newAccount.OpeningBalance, Currency: curr, ExchangeRate: rate, CreditFC: -newAccount.OpeningBalanceFC, Description: memo},
				}
			}
			je := financeDomain.JournalEntry{
				EntryNumber: "OB-" + newAccount.VoucherPrefix,
				Date:        date,
				Period:      periodFromDate(date),
				JournalType: "OB",
				SourceDoc:   "opening-cashbank:" + newAccount.ID.String(),
				SourceType:  "opening_balance",
				Memo:        memo,
				Status:      "posted",
				Lines:       lines,
			}
			tenantctx.SetTenantID(ctx, &je.TenantID)
			if err := tx.Create(&je).Error; err != nil {
				return err
			}
			_ = glCode
		}

		// Record activity log
		writeReplaceAccountActivityLog(ctx, tx, &oldAcct, newAccount, deactivateReason)

		oldOut = &oldAcct
		newOut = newAccount
		return nil
	})
	return oldOut, newOut, err
}

func provisionGLAccountTx(ctx context.Context, tx *gorm.DB, accType, currency, name string) (uuid.UUID, string, error) {
	var accounts []financeDomain.Account
	if err := tenantctx.Scope(ctx, tx).Where("deleted_at IS NULL").Find(&accounts).Error; err != nil {
		return uuid.Nil, "", err
	}
	used := make(map[string]bool, len(accounts))
	var parent1000 *financeDomain.Account
	for i := range accounts {
		used[accounts[i].Code] = true
		if accounts[i].Code == financeApp.AccountCash {
			parent1000 = &accounts[i]
		}
	}
	if parent1000 == nil {
		created := financeDomain.Account{
			Code:       financeApp.AccountCash,
			Name:       "Cash and Cash Equivalents",
			Type:       "asset",
			IsActive:   true,
			IsCashBank: true,
			Currency:   "IDR",
		}
		tenantctx.SetTenantID(ctx, &created.TenantID)
		if err := tx.Create(&created).Error; err != nil {
			return uuid.Nil, "", err
		}
		parent1000 = &created
		used[financeApp.AccountCash] = true
	}

	curr := normCurr(currency)
	start, end := 1030, 1069
	switch accType {
	case "cash":
		start, end = 1010, 1029
	case "credit_card":
		start, end = 1090, 1099
	default:
		if curr != "IDR" {
			start, end = 1070, 1089
		}
	}
	code := ""
	for n := start; n <= end; n++ {
		cand := strconv.Itoa(n)
		if !used[cand] {
			code = cand
			break
		}
	}
	if code == "" {
		for n := 10100; n <= 10999; n++ {
			cand := strconv.Itoa(n)
			if !used[cand] {
				code = cand
				break
			}
		}
	}
	if code == "" {
		return uuid.Nil, "", fmt.Errorf("no available cash/bank GL account code")
	}

	acc := financeDomain.Account{
		Code:       code,
		Name:       name,
		Type:       "asset",
		ParentID:   &parent1000.ID,
		IsActive:   true,
		IsCashBank: true,
		Currency:   curr,
	}
	tenantctx.SetTenantID(ctx, &acc.TenantID)
	if err := tx.Create(&acc).Error; err != nil {
		return uuid.Nil, "", err
	}
	return acc.ID, acc.Code, nil
}

func writeCurrencyRevisionActivityLog(ctx context.Context, tx *gorm.DB, acct *domain.BankAccount, oldCurr, newCurr, reason string, res *domain.CurrencyRevisionApplyResult) {
	if !tx.Migrator().HasTable("activity_logs") {
		return
	}
	summary := fmt.Sprintf("Revisi mata uang rekening %s (%s): %s → %s (%d data direvisi: %d konversi, %d pindah rekening, %d void, %d hapus/clear). Alasan: %s",
		acct.Name, acct.AccountNumber, oldCurr, newCurr, res.RevisedCount, res.ConvertedCount, res.ReassignedCount, res.VoidedCount, res.DeletedCount, strings.TrimSpace(reason))
	row := map[string]any{
		"id":            uuid.New(),
		"created_at":    time.Now(),
		"updated_at":    time.Now(),
		"user_id":       actor.UserIDFrom(ctx),
		"user_email":    actor.EmailFrom(ctx),
		"user_name":     actor.DisplayNameFrom(ctx),
		"method":        "POST",
		"path":          "/api/v1/banking/accounts/" + acct.ID.String() + "/currency-change/apply",
		"module":        "banking",
		"status_code":   200,
		"action":        "update",
		"entity_table":  "banking_bank_accounts",
		"entity_id":     acct.ID.String(),
		"entity_label":  acct.Name,
		"summary":       summary,
		"changed_count": res.RevisedCount + 1,
	}
	_ = tx.Table("activity_logs").Create(row).Error
}

func writeReplaceAccountActivityLog(ctx context.Context, tx *gorm.DB, oldAcct, newAcct *domain.BankAccount, reason string) {
	if !tx.Migrator().HasTable("activity_logs") {
		return
	}
	summary := fmt.Sprintf("Opsi 2 Tutup Buku: menonaktifkan rekening %s (%s, %s) dan membuat rekening baru %s (%s, %s). Alasan: %s",
		oldAcct.Name, oldAcct.AccountNumber, oldAcct.Currency, newAcct.Name, newAcct.AccountNumber, newAcct.Currency, strings.TrimSpace(reason))
	row := map[string]any{
		"id":            uuid.New(),
		"created_at":    time.Now(),
		"updated_at":    time.Now(),
		"user_id":       actor.UserIDFrom(ctx),
		"user_email":    actor.EmailFrom(ctx),
		"user_name":     actor.DisplayNameFrom(ctx),
		"method":        "POST",
		"path":          "/api/v1/banking/accounts/" + oldAcct.ID.String() + "/replace-currency",
		"module":        "banking",
		"status_code":   201,
		"action":        "create",
		"entity_table":  "banking_bank_accounts",
		"entity_id":     newAcct.ID.String(),
		"entity_label":  newAcct.Name,
		"summary":       summary,
		"changed_count": 2,
	}
	_ = tx.Table("activity_logs").Create(row).Error
}
