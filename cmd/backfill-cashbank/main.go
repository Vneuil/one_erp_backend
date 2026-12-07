// backfill-cashbank migrates legacy cash/bank accounts, COA flags, cash vouchers,
// journal entries, and sales/purchase invoices to the new Finance & Accounting v3
// structure. It is safe to re-run and defaults to dry-run; pass -apply to write.
//
//	go run ./cmd/backfill-cashbank          # dry run
//	go run ./cmd/backfill-cashbank -apply   # apply changes
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	bankingDomain "github.com/divinecoid/one-backend/internal/modules/banking/domain"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeDomain "github.com/divinecoid/one-backend/internal/modules/finance/domain"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	procDomain "github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	salesDomain "github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var cleanPrefixRe = regexp.MustCompile(`[^A-Z0-9]`)

func makePrefix(s string) string {
	p := cleanPrefixRe.ReplaceAllString(strings.ToUpper(strings.TrimSpace(s)), "")
	if len(p) > 10 {
		p = p[:10]
	}
	if p == "" {
		return "BANK"
	}
	return p
}

func main() {
	apply := flag.Bool("apply", false, "persist changes to the database (default is dry-run)")
	flag.Parse()

	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}

	if *apply {
		if err := db.AutoMigrate(
			&financeDomain.Account{},
			&financeDomain.JournalEntry{},
			&financeDomain.JournalLine{},
			&financeDomain.CashVoucher{},
			&financeDomain.CashVoucherLine{},
			&financeDomain.AccountingPeriod{},
			&financeDomain.AccountingPeriodLog{},
			&bankingDomain.Bank{},
			&bankingDomain.BankAccount{},
			&salesDomain.Invoice{},
			&salesDomain.SalesDownPayment{},
			&procDomain.PurchaseInvoice{},
			&procDomain.PurchaseDownPayment{},
		); err != nil {
			log.Fatalf("automigrate: %v", err)
		}
	}

	ctx := context.Background()
	finRepo := financeInfra.NewFinanceRepository(db)

	// 1. Mark 10xx asset accounts as IsCashBank and fill empty Currency = IDR.
	var accounts []financeDomain.Account
	if err := db.WithContext(ctx).Find(&accounts).Error; err != nil {
		log.Fatalf("list accounts: %v", err)
	}
	coaUpdated := 0
	var cash1000 *financeDomain.Account
	for i := range accounts {
		a := &accounts[i]
		if a.Code == financeApp.AccountCash {
			cash1000 = a
		}
		changed := false
		if a.Type == "asset" && strings.HasPrefix(a.Code, "10") && !a.IsCashBank {
			a.IsCashBank = true
			changed = true
		}
		if strings.TrimSpace(a.Currency) == "" {
			a.Currency = "IDR"
			changed = true
		}
		if changed {
			coaUpdated++
			if *apply {
				if err := db.WithContext(ctx).Save(a).Error; err != nil {
					log.Printf("! update account %s: %v", a.Code, err)
				}
			}
		}
	}
	fmt.Printf("COA accounts flagged IsCashBank/Currency: %d\n", coaUpdated)

	// 2. Backfill existing BankAccounts (ensure Bank, VoucherPrefix, Type, LinkedGLAccountID).
	var bankAccounts []bankingDomain.BankAccount
	if err := db.WithContext(ctx).Find(&bankAccounts).Error; err != nil {
		log.Fatalf("list bank accounts: %v", err)
	}
	baUpdated := 0
	hasCash1000Account := false
	for i := range bankAccounts {
		ba := &bankAccounts[i]
		if cash1000 != nil && ba.LinkedGLAccountID != nil && *ba.LinkedGLAccountID == cash1000.ID {
			hasCash1000Account = true
		}
		changed := false
		if ba.Type == "" {
			ba.Type = "bank"
			changed = true
		}
		if ba.Currency == "" {
			ba.Currency = "IDR"
			changed = true
		}
		if ba.Name == "" {
			ba.Name = ba.BankName
			changed = true
		}
		if ba.VoucherPrefix == "" {
			ba.VoucherPrefix = makePrefix(ba.BankName + ba.AccountNumber)
			changed = true
		}
		if ba.BankID == nil && ba.Type != "cash" && strings.TrimSpace(ba.BankName) != "" {
			bCode := makePrefix(ba.BankName)
			var bank bankingDomain.Bank
			if err := db.WithContext(ctx).Where("UPPER(code) = ?", bCode).First(&bank).Error; err != nil {
				bank = bankingDomain.Bank{Code: bCode, Name: ba.BankName, ShortName: bCode, IsActive: true}
				if *apply {
					_ = db.WithContext(ctx).Create(&bank).Error
				} else {
					bank.ID = uuid.New()
				}
			}
			ba.BankID = &bank.ID
			changed = true
		}
		if changed {
			baUpdated++
			if *apply {
				_ = db.WithContext(ctx).Save(ba).Error
			}
		}
	}
	fmt.Printf("Bank accounts backfilled: %d\n", baUpdated)

	if cash1000 != nil && !hasCash1000Account {
		fmt.Println("Creating default 'Kas (1000)' Master Rekening linked to GL 1000")
		if *apply {
			defKas := bankingDomain.BankAccount{
				Type:              "cash",
				BankName:          "Kas Tunai",
				Code:              "KAS",
				Name:              "Kas (Default 1000)",
				Currency:          "IDR",
				VoucherPrefix:     "KAS",
				LinkedGLAccountID: &cash1000.ID,
				Status:            "active",
				IsActive:          true,
				OpeningDate:       "2026-12-01",
			}
			_ = db.WithContext(ctx).Create(&defKas).Error
		}
	}

	// 3. Backfill legacy CashVouchers Status & Kind & Currency.
	var vouchers []financeDomain.CashVoucher
	_ = db.WithContext(ctx).Find(&vouchers).Error
	vUpdated := 0
	for i := range vouchers {
		v := &vouchers[i]
		changed := false
		if v.Status == "" {
			if v.Voided {
				v.Status = "void"
			} else if v.Posted {
				v.Status = "posted"
			} else {
				v.Status = "draft"
			}
			changed = true
		}
		if v.Kind == "" {
			if v.Type == "payment" {
				v.Kind = "cash_out"
			} else {
				v.Kind = "cash_in"
			}
			changed = true
		}
		if v.Currency == "" {
			v.Currency = "IDR"
			v.ExchangeRate = 1
			v.TotalFC = v.Total
			changed = true
		}
		if v.SourceType == "" {
			v.SourceType = "manual"
			changed = true
		}
		if changed {
			vUpdated++
			if *apply {
				_ = db.WithContext(ctx).Save(v).Error
			}
		}
	}
	fmt.Printf("Cash vouchers backfilled: %d\n", vUpdated)

	// 4. Backfill JournalEntry Period/JournalType and Invoice Currency/ExchangeRate.
	if *apply {
		_ = db.WithContext(ctx).Exec(`UPDATE finance_journal_entries SET period = SUBSTRING(date, 1, 7) WHERE (period IS NULL OR period = '') AND LENGTH(date) >= 7`).Error
		_ = db.WithContext(ctx).Exec(`UPDATE finance_journal_entries SET journal_type = 'JM' WHERE (journal_type IS NULL OR journal_type = '') AND entry_number NOT LIKE 'AUTO-%'`).Error
		_ = db.WithContext(ctx).Exec(`UPDATE finance_journal_entries SET journal_type = 'AUTO' WHERE (journal_type IS NULL OR journal_type = '') AND entry_number LIKE 'AUTO-%'`).Error
		_ = db.WithContext(ctx).Exec(`UPDATE sales_invoices SET currency = 'IDR', exchange_rate = 1, base_total = total_amount WHERE currency IS NULL OR currency = ''`).Error
		_ = db.WithContext(ctx).Exec(`UPDATE procurement_purchase_invoices SET currency = 'IDR', exchange_rate = 1, base_total = total_amount WHERE currency IS NULL OR currency = ''`).Error

		// Ensure 2026-12 period exists with cut-off active
		if periodRepo, ok := finRepo.(financeDomain.PeriodRepository); ok {
			p, _ := periodRepo.GetAccountingPeriod(tenantctx.WithTenantID(ctx, nil), financeApp.DefaultCutoffPeriod)
			if p == nil {
				_ = periodRepo.UpsertAccountingPeriod(ctx, &financeDomain.AccountingPeriod{
					Period:        financeApp.DefaultCutoffPeriod,
					FiscalYear:    2026,
					Status:        "open",
					IsCutoffStart: true,
				})
				fmt.Println("Activated cut-off period 2026-12 (2026-12-01)")
			}
		}
	}

	if !*apply {
		fmt.Println("Dry-run complete. Re-run with -apply to write changes.")
	} else {
		fmt.Println("Backfill applied successfully.")
	}
}
