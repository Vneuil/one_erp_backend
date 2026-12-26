package http

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/banking/application"
	"github.com/divinecoid/one-backend/internal/modules/banking/infrastructure"
	currencyInfra "github.com/divinecoid/one-backend/internal/modules/currency/infrastructure"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeDomain "github.com/divinecoid/one-backend/internal/modules/finance/domain"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

func parseID(c *fiber.Ctx, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(param))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid " + param + " format")
	}
	return id, nil
}

type glProvisionerAdapter struct {
	finRepo financeDomain.FinanceRepository
	poster  financeApp.LedgerPoster
}

func (a *glProvisionerAdapter) ProvisionCashBankGLAccount(ctx context.Context, req application.ProvisionGLInput) (uuid.UUID, string, string, error) {
	accounts, err := a.finRepo.ListAllAccounts(ctx)
	if err != nil {
		return uuid.Nil, "", "", err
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
		if err := a.finRepo.CreateAccount(ctx, &created); err != nil {
			return uuid.Nil, "", "", err
		}
		parent1000 = &created
		used[financeApp.AccountCash] = true
	}

	curr := strings.ToUpper(strings.TrimSpace(req.Currency))
	if curr == "" {
		curr = "IDR"
	}
	start, end := 1030, 1069
	switch req.AccountType {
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
		return uuid.Nil, "", "", fmt.Errorf("no available cash/bank GL account code")
	}

	acc := financeDomain.Account{
		Code:       code,
		Name:       req.Name,
		Type:       "asset",
		ParentID:   &parent1000.ID,
		IsActive:   true,
		IsCashBank: true,
		Currency:   curr,
	}
	if err := a.finRepo.CreateAccount(ctx, &acc); err != nil {
		return uuid.Nil, "", "", err
	}
	return acc.ID, acc.Code, acc.Name, nil
}

func (a *glProvisionerAdapter) SyncCashBankGL(ctx context.Context, accountID uuid.UUID, name, currency string) error {
	acc, err := a.finRepo.GetAccountByID(ctx, accountID)
	if err != nil || acc == nil {
		return err
	}
	// 1000 adalah akun induk kas, namanya tidak boleh ikut rekening.
	if acc.Code == financeApp.AccountCash {
		return nil
	}
	if name != "" {
		acc.Name = name
	}
	acc.Currency = currency
	return a.finRepo.UpdateAccount(ctx, acc)
}

func (a *glProvisionerAdapter) PostOpeningBalance(ctx context.Context, glAccountCode, currency string, openingFC, openingRate, openingIDR float64, date, sourceDoc, memo string) error {
	if openingIDR == 0 {
		return nil
	}
	dp, ok := a.poster.(financeApp.DetailedLedgerPoster)
	if !ok {
		var lines []financeApp.LedgerLine
		if openingIDR > 0 {
			lines = []financeApp.LedgerLine{
				{AccountCode: glAccountCode, Debit: openingIDR, Description: memo},
				{AccountCode: financeApp.AccountOpeningEquity, Credit: openingIDR, Description: memo},
			}
		} else {
			lines = []financeApp.LedgerLine{
				{AccountCode: financeApp.AccountOpeningEquity, Debit: -openingIDR, Description: memo},
				{AccountCode: glAccountCode, Credit: -openingIDR, Description: memo},
			}
		}
		return a.poster.PostEntryOn(ctx, date, sourceDoc, memo, lines)
	}
	var lines []financeApp.LedgerLine
	if openingIDR > 0 {
		lines = []financeApp.LedgerLine{
			{AccountCode: glAccountCode, Debit: openingIDR, Currency: currency, ExchangeRate: openingRate, DebitFC: openingFC, Description: memo},
			{AccountCode: financeApp.AccountOpeningEquity, Credit: openingIDR, Currency: "IDR", ExchangeRate: 1, CreditFC: openingIDR, Description: memo},
		}
	} else {
		lines = []financeApp.LedgerLine{
			{AccountCode: financeApp.AccountOpeningEquity, Debit: -openingIDR, Currency: "IDR", ExchangeRate: 1, DebitFC: -openingIDR, Description: memo},
			{AccountCode: glAccountCode, Credit: -openingIDR, Currency: currency, ExchangeRate: openingRate, CreditFC: -openingFC, Description: memo},
		}
	}
	_, err := dp.PostDetailedEntry(ctx, financeApp.DetailedLedgerEntry{
		Date:        date,
		EntryPrefix: "OB",
		JournalType: "OB",
		SourceDoc:   sourceDoc,
		SourceType:  "opening_balance",
		Memo:        memo,
		Lines:       lines,
	})
	return err
}

func (a *glProvisionerAdapter) UpdateOpeningBalance(ctx context.Context, glAccountID uuid.UUID, currency string, openingFC, openingRate, openingIDR float64, date, sourceDoc, memo string) error {
	existing, err := a.finRepo.GetJournalEntryBySourceDoc(ctx, sourceDoc)
	if err != nil {
		return err
	}
	acc, err := a.finRepo.GetAccountByID(ctx, glAccountID)
	if err != nil || acc == nil {
		return err
	}
	if existing == nil {
		return a.PostOpeningBalance(ctx, acc.Code, currency, openingFC, openingRate, openingIDR, date, sourceDoc, memo)
	}
	ext, ok := a.finRepo.(financeDomain.ExtendedJournalVoucherRepository)
	if !ok {
		return nil
	}
	equityAcc, err := a.finRepo.(financeDomain.AccountLookupRepository).GetAccountByCode(ctx, financeApp.AccountOpeningEquity)
	if err != nil || equityAcc == nil {
		return err
	}
	if date != "" {
		existing.Date = date
		if len(date) >= 7 {
			existing.Period = date[:7]
		}
	}
	existing.Memo = memo
	if openingIDR == 0 {
		existing.Status = "draft"
		existing.Lines = nil
		return ext.ReplaceJournalEntryLines(ctx, existing)
	}
	existing.Status = "posted"
	if openingIDR > 0 {
		existing.Lines = []financeDomain.JournalLine{
			{AccountID: acc.ID, Debit: openingIDR, Currency: currency, ExchangeRate: openingRate, DebitFC: openingFC, Description: memo},
			{AccountID: equityAcc.ID, Credit: openingIDR, Currency: "IDR", ExchangeRate: 1, CreditFC: openingIDR, Description: memo},
		}
	} else {
		existing.Lines = []financeDomain.JournalLine{
			{AccountID: equityAcc.ID, Debit: -openingIDR, Currency: "IDR", ExchangeRate: 1, DebitFC: -openingIDR, Description: memo},
			{AccountID: acc.ID, Credit: -openingIDR, Currency: currency, ExchangeRate: openingRate, CreditFC: -openingFC, Description: memo},
		}
	}
	return ext.ReplaceJournalEntryLines(ctx, existing)
}

type currencyValidatorAdapter struct {
	db *gorm.DB
}

func (v *currencyValidatorAdapter) IsCurrencyActive(ctx context.Context, code string) (bool, error) {
	if strings.EqualFold(code, "IDR") {
		return true, nil
	}
	repo := currencyInfra.NewCurrencyRepository(v.db)
	c, err := repo.GetCurrencyByCode(ctx, strings.ToUpper(code))
	if err != nil {
		return false, err
	}
	return c != nil && c.IsActive, nil
}

func (v *currencyValidatorAdapter) GetLatestRate(ctx context.Context, code, asOfDate string) (float64, error) {
	if strings.EqualFold(code, "IDR") {
		return 1, nil
	}
	repo := currencyInfra.NewCurrencyRepository(v.db)
	r, err := repo.GetLatestRate(ctx, strings.ToUpper(code), asOfDate)
	if err != nil || r == nil {
		return 0, err
	}
	return r.RateToBase, nil
}

func (h *Handler) resolve(c *fiber.Ctx) (application.BankingUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewBankingRepository(tenantDB)
	revRepo := infrastructure.NewCurrencyRevisionRepository(tenantDB)
	finRepo := financeInfra.NewFinanceRepository(tenantDB)
	prov := &glProvisionerAdapter{finRepo: finRepo, poster: financeApp.NewLedgerPoster(finRepo)}
	cv := &currencyValidatorAdapter{db: tenantDB}
	return application.NewBankingUseCase(repo,
		application.WithCurrencyRevisionRepo(revRepo),
		application.WithGLProvisioner(prov),
		application.WithCurrencyValidator(cv)), nil
}

func (h *Handler) ctx(c *fiber.Ctx) context.Context {
	return tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
}

// Master Bank

func (h *Handler) CreateBank(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateBankDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	b, err := uc.CreateBank(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Master bank berhasil dibuat", b)
}

func (h *Handler) UpdateBank(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.CreateBankDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	b, err := uc.UpdateBank(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Master bank berhasil diperbarui", b)
}

func (h *Handler) GetBankByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	b, err := uc.GetBankByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Master bank retrieved", b)
}

func (h *Handler) ListBanks(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	activeOnly := c.Query("activeOnly") == "true"
	items, err := uc.ListBanks(h.ctx(c), c.Query("search"), activeOnly)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar bank berhasil dimuat", items)
}

func (h *Handler) GetBankSummary(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	sum, err := uc.GetBankSummary(h.ctx(c), id, c.Query("from"), c.Query("to"))
	if err != nil {
		return err
	}
	return response.OK(c, "Rekap bank berhasil dimuat", sum)
}

// Master Rekening

func (h *Handler) CreateBankAccount(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateBankAccountDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	a, err := uc.CreateBankAccount(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Bank account created successfully", a)
}

func (h *Handler) UpdateBankAccount(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.CreateBankAccountDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	a, err := uc.UpdateBankAccount(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Rekening berhasil diperbarui", a)
}

func (h *Handler) GetBankAccountByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	a, err := uc.GetBankAccountByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Bank account retrieved successfully", a)
}

func (h *Handler) ListBankAccounts(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListBankAccounts(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Bank accounts retrieved successfully", items, meta)
}

func (h *Handler) ListAccountOptions(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	items, err := uc.ListAccountOptions(h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, "Opsi rekening berhasil dimuat", items)
}

func (h *Handler) GetAccountSummary(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	sum, err := uc.GetAccountSummary(h.ctx(c), id, c.Query("from"), c.Query("to"))
	if err != nil {
		return err
	}
	return response.OK(c, "Rekap rekening berhasil dimuat", sum)
}

func (h *Handler) GetAccountMutations(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	items, err := uc.GetAccountMutations(h.ctx(c), id, c.Query("from"), c.Query("to"))
	if err != nil {
		return err
	}
	return response.OK(c, "Mutasi rekening berhasil dimuat", items)
}

func (h *Handler) GetOverviewSummary(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	sum, err := uc.GetOverviewSummary(h.ctx(c), c.Query("from"), c.Query("to"), c.Query("groupBy"))
	if err != nil {
		return err
	}
	return response.OK(c, "Rekap kas/bank berhasil dimuat", sum)
}

// Statement lines

func (h *Handler) ImportStatementLines(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.ImportStatementLinesDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	lines, err := uc.ImportStatementLines(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Statement lines imported successfully", lines)
}

func (h *Handler) ListStatementLines(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListStatementLines(h.ctx(c), id, query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Statement lines retrieved successfully", items, meta)
}

// Reconciliation

func (h *Handler) AutoReconcile(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	summary, err := uc.AutoReconcile(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Auto-reconciliation completed successfully", summary)
}

func (h *Handler) ManualMatch(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.ManualMatchDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	line, err := uc.ManualMatch(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Statement line matched successfully", line)
}

// Currency change impact, revision & Option 2 replacement

func (h *Handler) GetCurrencyChangeImpact(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	targetCurrency := c.Query("targetCurrency")
	if targetCurrency == "" {
		targetCurrency = c.Query("to")
	}
	impact, err := uc.GetCurrencyChangeImpact(h.ctx(c), id, targetCurrency)
	if err != nil {
		return err
	}
	return response.OK(c, "Dampak perubahan mata uang berhasil dimuat", impact)
}

func (h *Handler) ValidateCurrencyRevision(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.ApplyCurrencyRevisionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.ValidateCurrencyRevision(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Validasi revisi mata uang selesai", res)
}

func (h *Handler) ApplyCurrencyRevision(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.ApplyCurrencyRevisionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.ApplyCurrencyRevision(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Seluruh revisi berhasil diterapkan dan mata uang rekening diperbarui", res)
}

func (h *Handler) ReplaceAccountWithNewCurrency(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.ReplaceCurrencyAccountDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.ReplaceAccountWithNewCurrency(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Rekening lama dinonaktifkan dan rekening baru berhasil dibuat", res)
}
