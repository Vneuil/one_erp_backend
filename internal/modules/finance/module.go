package finance

import (
	"context"
	"log/slog"

	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"

	"github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/finance/delivery/http"
	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	"github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct {
	Handler *http.Handler
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name: "finance",
		Migrate: func(tenantDB *gorm.DB) error {
			if err := tenantDB.AutoMigrate(
				&domain.Account{},
				&domain.JournalEntry{},
				&domain.JournalLine{},
				&domain.Payable{},
				&domain.Receivable{},
				&domain.CapitalTransaction{},
				&domain.OtherIncome{},
				&domain.PettyCashFund{},
				&domain.PettyCashTransaction{},
				&domain.Budget{},
				&domain.CashVoucher{},
				&domain.CashVoucherLine{},
				&domain.CashAdvance{},
				&domain.CashAdvancePlanLine{},
				&domain.CashAdvanceSettlementLine{},
				&domain.TempAdvance{},
				&domain.TempAdvanceLine{},
				&domain.AccountingPeriod{},
				&domain.AccountingPeriodLog{},
				&domain.CashBankTransfer{},
				&domain.OtherParty{},
				&domain.DebitCreditNote{},
				&domain.DebitCreditNoteLine{},
				&domain.OpeningBalance{},
			); err != nil {
				return err
			}
			// Self-heal voucher lines that were soft-deleted by the previous SaveCashVoucherFull bug.
			if err := tenantDB.Exec(`
				UPDATE finance_cash_voucher_lines AS l
				SET deleted_at = NULL
				FROM (
					SELECT l2.voucher_id, MAX(l2.deleted_at) AS max_del
					FROM finance_cash_voucher_lines AS l2
					JOIN finance_cash_vouchers AS v ON v.id = l2.voucher_id
					WHERE v.deleted_at IS NULL
					  AND l2.deleted_at IS NOT NULL
					  AND NOT EXISTS (
						  SELECT 1 FROM finance_cash_voucher_lines AS active
						  WHERE active.voucher_id = v.id AND active.deleted_at IS NULL
					  )
					GROUP BY l2.voucher_id
				) AS target
				WHERE l.voucher_id = target.voucher_id
				  AND l.deleted_at >= target.max_del - INTERVAL '2 seconds'
			`).Error; err != nil {
				slog.Warn("finance: failed to restore soft-deleted cash voucher lines", "error", err)
			}
			return nil
		},
		SeedKind: tenantMgr.SeedReference, // the default chart of accounts is needed by every company
		Seed: func(tenantDB *gorm.DB) error {
			repo := infrastructure.NewFinanceRepository(tenantDB)
			uc := application.NewFinanceUseCase(repo)
			return uc.SeedInitialData(docseq.WithDB(context.Background(), tenantDB))
		},
	})

	handler := http.NewHandler()
	handler.RegisterRoutes(router, jwtSecret, manager)

	slog.Info("finance module initialized (tenant-scoped)")

	return &Module{
		Handler: handler,
	}
}
