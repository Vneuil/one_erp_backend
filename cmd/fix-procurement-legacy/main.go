// fix-procurement-legacy repairs historical procurement data after deploying
// PO Loco freight calculation and Purchase Down Payment limits:
//  1. Loco POs whose TotalAmount only equals lines subtotal (+ AdditionalCost)
//     have FreightCost added to TotalAmount (and BaseAmount scaled if foreign
//     currency). VATAmount is left untouched (DPP = items subtotal).
//  2. Franco POs carrying a stale non-zero FreightCost have FreightCost zeroed
//     (TotalAmount unchanged).
//  3. Purchase Down Payments exceeding their PO's remaining limit (running
//     total > PO TotalAmount) are voided atomically with cash-voucher / GL
//     reversal when AppliedAmount == 0, or flagged for manual review when
//     AppliedAmount > 0.
//
// Default mode is a dry run. Pass -apply to write changes.
//
//	go run ./cmd/fix-procurement-legacy                  # dry run
//	go run ./cmd/fix-procurement-legacy -apply           # apply across all tenants
//	go run ./cmd/fix-procurement-legacy -tenant-db <db> -apply
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeDomain "github.com/divinecoid/one-backend/internal/modules/finance/domain"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	procApp "github.com/divinecoid/one-backend/internal/modules/procurement/application"
	procDomain "github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ledgerReverser interface {
	ReverseEntry(ctx context.Context, sourceDoc, reversalDoc, date, memo string) (bool, error)
}

type summary struct {
	locoFixed      int
	francoCleaned  int
	dpVoided       int
	dpManualReview int
	failed         int
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func formatAmount(v float64) string {
	r := round2(v)
	if r == math.Trunc(r) {
		return fmt.Sprintf("%.0f", r)
	}
	return fmt.Sprintf("%.2f", r)
}

func dsnFor(dbName string) string {
	pass := os.Getenv("DB_PASSWORD")
	if strings.ContainsAny(pass, " '") {
		pass = "'" + strings.ReplaceAll(pass, "'", "\\'") + "'"
	}
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_PORT"),
		os.Getenv("DB_USER"),
		pass,
		dbName,
		os.Getenv("DB_SSLMODE"),
	)
}

func main() {
	apply := flag.Bool("apply", false, "write changes to database (default: dry run)")
	tenantDB := flag.String("tenant-db", "", "optional single tenant database name")
	flag.Parse()

	db, err := gorm.Open(postgres.Open(dsnFor(os.Getenv("DB_NAME"))), &gorm.Config{})
	if err != nil {
		log.Fatalf("connect control-plane db: %v", err)
	}

	var companyDBs []string
	q := "SELECT database_name FROM tenant_databases WHERE database_name IS NOT NULL AND database_name <> ''"
	if strings.TrimSpace(*tenantDB) != "" {
		q += " AND database_name = ?"
		if err := db.Raw(q, strings.TrimSpace(*tenantDB)).Scan(&companyDBs).Error; err != nil {
			log.Fatalf("list company dbs: %v", err)
		}
	} else {
		if err := db.Raw(q).Scan(&companyDBs).Error; err != nil {
			log.Fatalf("list company dbs: %v", err)
		}
	}

	mode := "DRY RUN"
	if *apply {
		mode = "APPLY"
	}
	today := time.Now().Format("2006-01-02")
	log.Printf("fix-procurement-legacy [%s] across %d tenant database(s)", mode, len(companyDBs))

	var total summary
	for _, dbName := range companyDBs {
		s := processTenantDB(dbName, *apply, today)
		total.locoFixed += s.locoFixed
		total.francoCleaned += s.francoCleaned
		total.dpVoided += s.dpVoided
		total.dpManualReview += s.dpManualReview
		total.failed += s.failed
	}

	log.Printf("=== SUMMARY [%s] ===", mode)
	log.Printf("PO Loco diperbaiki      : %d", total.locoFixed)
	log.Printf("PO Franco dibersihkan   : %d", total.francoCleaned)
	log.Printf("DP di-void              : %d", total.dpVoided)
	log.Printf("DP perlu manual review  : %d", total.dpManualReview)
	log.Printf("Gagal                   : %d", total.failed)
}

func processTenantDB(dbName string, apply bool, today string) summary {
	var s summary
	tdb, err := gorm.Open(postgres.Open(dsnFor(dbName)), &gorm.Config{})
	if err != nil {
		log.Printf("[%s] SKIP: connect failed: %v", dbName, err)
		s.failed++
		return s
	}
	if !tdb.Migrator().HasTable(&procDomain.PurchaseOrder{}) {
		log.Printf("[%s] SKIP: procurement_purchase_orders table not found", dbName)
		return s
	}

	if apply {
		if err := tdb.AutoMigrate(&procDomain.PurchaseOrder{}); err != nil {
			log.Printf("[%s] ERROR: AutoMigrate PurchaseOrder failed: %v", dbName, err)
			s.failed++
			return s
		}
	}

	hasAdditionalCol := tdb.Migrator().HasColumn(&procDomain.PurchaseOrder{}, "additional_cost")
	poByID := make(map[uuid.UUID]*procDomain.PurchaseOrder)

	// Stage 1: Loco POs whose TotalAmount does not yet include FreightCost.
	var locoPOs []procDomain.PurchaseOrder
	locoQuery := tdb.Preload("Lines").Where("LOWER(freight_scheme) = 'loco' AND freight_cost > 0 AND LOWER(status) <> 'cancelled'")
	if err := locoQuery.Find(&locoPOs).Error; err != nil {
		log.Printf("[%s] ERROR: query loco POs failed: %v", dbName, err)
		s.failed++
		return s
	}

	for i := range locoPOs {
		po := &locoPOs[i]
		poByID[po.ID] = po

		var linesSub float64
		for _, l := range po.Lines {
			linesSub += l.Quantity * l.UnitPrice
		}
		linesSub = round2(linesSub)
		addCost := 0.0
		if hasAdditionalCol {
			addCost = round2(po.AdditionalCost)
		}

		// Idempotency check: only fix when TotalAmount still equals items subtotal (+ additionalCost).
		if math.Abs(round2(po.TotalAmount)-round2(linesSub+addCost)) > 0.01 {
			continue
		}

		oldTotal := po.TotalAmount
		newTotal := round2(linesSub + po.FreightCost + addCost)
		newBase := newTotal
		curr := strings.ToUpper(strings.TrimSpace(po.Currency))
		if curr != "" && curr != "IDR" && oldTotal > 0 && po.BaseAmount > 0 {
			newBase = round2(newTotal * (po.BaseAmount / oldTotal))
		}

		status := strings.ToLower(strings.TrimSpace(po.Status))
		reviewTag := ""
		if status == "approved" || status == "partially_received" || status == "completed" {
			reviewTag = " [PERLU REVIEW: PO sudah disetujui]"
		}

		log.Printf("[%s] PO LOCO %s (status=%s): total %s -> %s (ongkir %s, base %s -> %s, VAT tidak diubah)%s",
			dbName, po.OrderNo, po.Status,
			formatAmount(oldTotal), formatAmount(newTotal),
			formatAmount(po.FreightCost),
			formatAmount(po.BaseAmount), formatAmount(newBase),
			reviewTag,
		)

		if apply {
			if err := tdb.Model(po).Updates(map[string]any{
				"total_amount": newTotal,
				"base_amount":  newBase,
			}).Error; err != nil {
				log.Printf("[%s] ERROR: update PO %s failed: %v", dbName, po.OrderNo, err)
				s.failed++
				continue
			}
		}
		po.TotalAmount = newTotal
		po.BaseAmount = newBase
		s.locoFixed++
	}

	// Stage 2: Franco POs with stale non-zero FreightCost.
	var francoPOs []procDomain.PurchaseOrder
	if err := tdb.Where("(LOWER(freight_scheme) = 'franco' OR freight_scheme = '' OR freight_scheme IS NULL) AND freight_cost > 0").Find(&francoPOs).Error; err != nil {
		log.Printf("[%s] ERROR: query franco POs failed: %v", dbName, err)
		s.failed++
		return s
	}
	for i := range francoPOs {
		po := &francoPOs[i]
		log.Printf("[%s] PO FRANCO %s: freight_cost %s -> 0 (total tetap %s)",
			dbName, po.OrderNo, formatAmount(po.FreightCost), formatAmount(po.TotalAmount))
		if apply {
			if err := tdb.Model(po).Update("freight_cost", 0).Error; err != nil {
				log.Printf("[%s] ERROR: clean franco PO %s failed: %v", dbName, po.OrderNo, err)
				s.failed++
				continue
			}
		}
		s.francoCleaned++
	}

	// Stage 3: Purchase Down Payments exceeding PO TotalAmount.
	if !tdb.Migrator().HasTable(&procDomain.PurchaseDownPayment{}) {
		return s
	}
	var dps []procDomain.PurchaseDownPayment
	if err := tdb.Where("LOWER(status) <> 'voided'").Order("purchase_order_id asc, created_at asc").Find(&dps).Error; err != nil {
		log.Printf("[%s] ERROR: query down payments failed: %v", dbName, err)
		s.failed++
		return s
	}

	hasJournalTable := tdb.Migrator().HasTable(&financeDomain.JournalEntry{})
	hasVoucherTable := tdb.Migrator().HasTable(&financeDomain.CashVoucher{})
	var finRepo financeDomain.FinanceRepository
	if hasJournalTable || hasVoucherTable {
		finRepo = financeInfra.NewFinanceRepository(tdb)
	}

	grouped := make(map[uuid.UUID][]*procDomain.PurchaseDownPayment)
	var poOrder []uuid.UUID
	for i := range dps {
		dp := &dps[i]
		if _, seen := grouped[dp.PurchaseOrderID]; !seen {
			poOrder = append(poOrder, dp.PurchaseOrderID)
		}
		grouped[dp.PurchaseOrderID] = append(grouped[dp.PurchaseOrderID], dp)
	}

	for _, poID := range poOrder {
		po, ok := poByID[poID]
		if !ok {
			var fetched procDomain.PurchaseOrder
			if err := tdb.Where("id = ?", poID).First(&fetched).Error; err != nil {
				log.Printf("[%s] SKIP DP group for PO %s: PO not found (%v)", dbName, poID, err)
				continue
			}
			po = &fetched
			poByID[poID] = po
		}

		poCurr := strings.ToUpper(strings.TrimSpace(po.Currency))
		if poCurr == "" {
			poCurr = "IDR"
		}
		group := grouped[poID]
		sameCurrency := true
		for _, dp := range group {
			dCurr := strings.ToUpper(strings.TrimSpace(dp.Currency))
			if dCurr == "" {
				dCurr = poCurr
			}
			if dCurr != poCurr {
				sameCurrency = false
				break
			}
		}

		poLimit := po.TotalAmount
		unitLabel := poCurr
		if !sameCurrency {
			poLimit = po.BaseAmount
			if poLimit <= 0 {
				poLimit = po.TotalAmount
			}
			unitLabel = "IDR"
		}

		var running float64
		for _, dp := range group {
			dpVal := dp.Amount
			if !sameCurrency {
				dpVal = dp.BaseAmount
				if dpVal <= 0 {
					dpVal = dp.Amount
				}
			}

			remaining := math.Max(round2(poLimit-running), 0)
			if round2(running+dpVal) <= round2(poLimit)+0.01 {
				running = round2(running + dpVal)
				continue
			}

			if dp.AppliedAmount > 0 {
				log.Printf("[%s] DP %s (PO %s): %s %s melebihi sisa %s %s (total PO %s %s), applied=%s [PERLU PENANGANAN MANUAL]",
					dbName, dp.DPNumber, po.OrderNo,
					formatAmount(dpVal), unitLabel,
					formatAmount(remaining), unitLabel,
					formatAmount(poLimit), unitLabel,
					formatAmount(dp.AppliedAmount),
				)
				s.dpManualReview++
				continue
			}

			log.Printf("[%s] DP %s (PO %s): %s %s melebihi sisa %s %s (total PO %s %s) -> VOID",
				dbName, dp.DPNumber, po.OrderNo,
				formatAmount(dpVal), unitLabel,
				formatAmount(remaining), unitLabel,
				formatAmount(poLimit), unitLabel,
			)

			if apply {
				ctx := tenantctx.WithTenantID(context.Background(), dp.TenantID)
				voidReason := fmt.Sprintf("Perbaikan data: DP melebihi total PO %s", po.OrderNo)

				var voucher financeDomain.CashVoucher
				hasActiveVoucher := false
				if hasVoucherTable {
					err := tdb.Where("source_type = ? AND source_id = ? AND voided = false", "purchase_dp", dp.ID).First(&voucher).Error
					if err == nil {
						hasActiveVoucher = true
					}
				}

				if hasActiveVoucher {
					cbSvc := financeApp.NewCashBankService(finRepo, nil, nil)
					if _, err := cbSvc.CancelFromSource(ctx, "purchase_dp", dp.ID, voucher.ID, voidReason); err != nil {
						log.Printf("[%s] ERROR: gagal membatalkan voucher %s untuk DP %s: %v", dbName, voucher.Number, dp.DPNumber, err)
						s.failed++
						continue
					}
				} else if hasJournalTable {
					poster := financeApp.NewLedgerPoster(finRepo)
					rev, ok := poster.(ledgerReverser)
					if !ok {
						log.Printf("[%s] ERROR: LedgerPoster tidak mengimplementasikan ReverseEntry", dbName)
						s.failed++
						continue
					}
					srcDoc := procApp.PurchaseDownPaymentSourcePrefix + dp.ID.String()
					revDoc := "purchase-dp-void:" + dp.ID.String()
					if _, err := rev.ReverseEntry(ctx, srcDoc, revDoc, today, fmt.Sprintf("Batal DP %s: melebihi total PO %s", dp.DPNumber, po.OrderNo)); err != nil {
						log.Printf("[%s] ERROR: gagal membalik jurnal DP %s: %v", dbName, dp.DPNumber, err)
						s.failed++
						continue
					}
				}

				noteTag := fmt.Sprintf("[VOID otomatis %s: melebihi total PO %s (maks %s %s)]", today, po.OrderNo, formatAmount(remaining), unitLabel)
				newNotes := noteTag
				if strings.TrimSpace(dp.Notes) != "" {
					newNotes = strings.TrimSpace(dp.Notes) + " " + noteTag
				}
				if err := tdb.Model(dp).Updates(map[string]any{
					"status": "voided",
					"notes":  newNotes,
				}).Error; err != nil {
					log.Printf("[%s] ERROR: gagal menandai DP %s voided: %v", dbName, dp.DPNumber, err)
					s.failed++
					continue
				}
			}
			s.dpVoided++
		}
	}

	return s
}
