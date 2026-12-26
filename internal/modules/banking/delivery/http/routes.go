package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	banking := router.Group("/banking", protected, tenantCtx)

	banks := banking.Group("/banks")
	banks.Post("/", h.CreateBank)
	banks.Get("/", h.ListBanks)
	banks.Get("/:id", h.GetBankByID)
	banks.Put("/:id", h.UpdateBank)
	banks.Get("/:id/summary", h.GetBankSummary)

	banking.Get("/summary", h.GetOverviewSummary)

	accounts := banking.Group("/accounts")
	accounts.Post("/", h.CreateBankAccount)
	accounts.Get("/", h.ListBankAccounts)
	accounts.Get("/options", h.ListAccountOptions)
	accounts.Get("/:id", h.GetBankAccountByID)
	accounts.Put("/:id", h.UpdateBankAccount)
	accounts.Get("/:id/currency-change/impact", h.GetCurrencyChangeImpact)
	accounts.Post("/:id/currency-change/validate", h.ValidateCurrencyRevision)
	accounts.Post("/:id/currency-change/apply", h.ApplyCurrencyRevision)
	accounts.Post("/:id/replace-currency", h.ReplaceAccountWithNewCurrency)
	accounts.Get("/:id/summary", h.GetAccountSummary)
	accounts.Get("/:id/mutations", h.GetAccountMutations)
	accounts.Get("/:id/statement-lines", h.ListStatementLines)
	accounts.Post("/:id/statement-lines/import", h.ImportStatementLines)
	accounts.Post("/:id/reconcile", h.AutoReconcile)

	statementLines := banking.Group("/statement-lines")
	statementLines.Post("/:id/match", h.ManualMatch)
}
