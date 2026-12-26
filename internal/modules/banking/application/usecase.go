package application

import (
	"context"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type ProvisionGLInput struct {
	AccountType string // cash | bank | credit_card
	Currency    string
	Name        string
}

// GLAccountProvisioner provisions a linked sub-account under 1000 and posts
// opening balance journals without importing finance directly into banking/domain.
type GLAccountProvisioner interface {
	ProvisionCashBankGLAccount(ctx context.Context, req ProvisionGLInput) (accountID uuid.UUID, accountCode string, accountName string, err error)
	SyncCashBankGL(ctx context.Context, accountID uuid.UUID, name, currency string) error
	PostOpeningBalance(ctx context.Context, glAccountCode, currency string, openingFC, openingRate, openingIDR float64, date, sourceDoc, memo string) error
}

// CurrencyValidator checks active currencies and looks up exchange rates.
type CurrencyValidator interface {
	IsCurrencyActive(ctx context.Context, code string) (bool, error)
	GetLatestRate(ctx context.Context, code, asOfDate string) (float64, error)
}

type BankingOption func(*bankingUseCase)

func WithGLProvisioner(p GLAccountProvisioner) BankingOption {
	return func(uc *bankingUseCase) { uc.glProvisioner = p }
}

func WithCurrencyValidator(cv CurrencyValidator) BankingOption {
	return func(uc *bankingUseCase) { uc.currencyVal = cv }
}

type BankingUseCase interface {
	// Master Bank
	CreateBank(ctx context.Context, dto CreateBankDTO) (*BankResponseDTO, error)
	UpdateBank(ctx context.Context, id uuid.UUID, dto CreateBankDTO) (*BankResponseDTO, error)
	GetBankByID(ctx context.Context, id uuid.UUID) (*BankResponseDTO, error)
	ListBanks(ctx context.Context, search string, activeOnly bool) ([]BankResponseDTO, error)

	// Master Rekening (Cash / Bank / Credit Card)
	CreateBankAccount(ctx context.Context, dto CreateBankAccountDTO) (*BankAccountResponseDTO, error)
	UpdateBankAccount(ctx context.Context, id uuid.UUID, dto CreateBankAccountDTO) (*BankAccountResponseDTO, error)
	GetBankAccountByID(ctx context.Context, id uuid.UUID) (*BankAccountResponseDTO, error)
	ListBankAccounts(ctx context.Context, query types.PaginationQuery) ([]BankAccountResponseDTO, types.PaginationMeta, error)
	ListAccountOptions(ctx context.Context) ([]BankAccountOptionDTO, error)

	// Currency change warning & revision (Option 2: closed-period immutability)
	GetCurrencyChangeImpact(ctx context.Context, accountID uuid.UUID, targetCurrency string) (*CurrencyChangeImpactDTO, error)
	ValidateCurrencyRevision(ctx context.Context, accountID uuid.UUID, dto ApplyCurrencyRevisionDTO) (*CurrencyRevisionValidationDTO, error)
	ApplyCurrencyRevision(ctx context.Context, accountID uuid.UUID, dto ApplyCurrencyRevisionDTO) (*CurrencyRevisionResultDTO, error)
	ReplaceAccountWithNewCurrency(ctx context.Context, oldAccountID uuid.UUID, dto ReplaceCurrencyAccountDTO) (*ReplaceCurrencyAccountResultDTO, error)

	// Statement lines & Reconciliation
	ImportStatementLines(ctx context.Context, bankAccountID uuid.UUID, dto ImportStatementLinesDTO) ([]StatementLineResponseDTO, error)
	ListStatementLines(ctx context.Context, bankAccountID uuid.UUID, query types.PaginationQuery) ([]StatementLineResponseDTO, types.PaginationMeta, error)
	AutoReconcile(ctx context.Context, bankAccountID uuid.UUID) (*ReconcileSummaryDTO, error)
	ManualMatch(ctx context.Context, statementLineID uuid.UUID, dto ManualMatchDTO) (*StatementLineResponseDTO, error)

	// Rekap (Summaries & Mutations)
	GetAccountSummary(ctx context.Context, id uuid.UUID, from, to string) (*AccountSummaryDTO, error)
	GetAccountMutations(ctx context.Context, id uuid.UUID, from, to string) ([]AccountMutationDTO, error)
	GetBankSummary(ctx context.Context, bankID uuid.UUID, from, to string) (*BankSummaryDTO, error)
	GetOverviewSummary(ctx context.Context, from, to, groupBy string) (*OverviewSummaryDTO, error)

	SeedInitialData(ctx context.Context) error
}

type bankingUseCase struct {
	repo          domain.BankingRepository
	revRepo       domain.CurrencyRevisionRepository
	glProvisioner GLAccountProvisioner
	currencyVal   CurrencyValidator
}

func NewBankingUseCase(repo domain.BankingRepository, opts ...BankingOption) BankingUseCase {
	uc := &bankingUseCase{repo: repo}
	for _, opt := range opts {
		if opt != nil {
			opt(uc)
		}
	}
	return uc
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

var prefixCleanRe = regexp.MustCompile(`[^A-Z0-9]`)

func sanitizePrefix(s string) string {
	cleaned := prefixCleanRe.ReplaceAllString(strings.ToUpper(strings.TrimSpace(s)), "")
	if len(cleaned) > 12 {
		cleaned = cleaned[:12]
	}
	return cleaned
}

func firstNonZero(vals ...float64) float64 {
	for _, v := range vals {
		if v != 0 {
			return v
		}
	}
	return 0
}

// Master Bank

func (uc *bankingUseCase) CreateBank(ctx context.Context, dto CreateBankDTO) (*BankResponseDTO, error) {
	code := strings.ToUpper(strings.TrimSpace(dto.Code))
	name := strings.TrimSpace(dto.Name)
	if code == "" || name == "" {
		return nil, apperrors.NewBadRequest("Kode dan nama bank wajib diisi")
	}
	existing, err := uc.repo.GetBankByCode(ctx, code)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa kode bank")
	}
	if existing != nil {
		return nil, apperrors.NewConflict("Kode bank " + code + " sudah terdaftar")
	}
	short := strings.TrimSpace(dto.ShortName)
	if short == "" {
		short = code
	}
	isActive := true
	if dto.IsActive != nil {
		isActive = *dto.IsActive
	}
	b := &domain.Bank{
		Code:           code,
		Name:           name,
		ShortName:      short,
		SwiftCode:      strings.ToUpper(strings.TrimSpace(dto.SwiftCode)),
		BIClearingCode: strings.TrimSpace(dto.BIClearingCode),
		IsActive:       isActive,
	}
	if err := uc.repo.CreateBank(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan master bank")
	}
	return ToBankResponse(b), nil
}

func (uc *bankingUseCase) UpdateBank(ctx context.Context, id uuid.UUID, dto CreateBankDTO) (*BankResponseDTO, error) {
	b, err := uc.repo.GetBankByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat bank")
	}
	if b == nil {
		return nil, apperrors.NewNotFound("Bank tidak ditemukan")
	}
	if code := strings.ToUpper(strings.TrimSpace(dto.Code)); code != "" && code != b.Code {
		other, err := uc.repo.GetBankByCode(ctx, code)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memeriksa kode bank")
		}
		if other != nil && other.ID != b.ID {
			return nil, apperrors.NewConflict("Kode bank " + code + " sudah dipakai")
		}
		b.Code = code
	}
	if name := strings.TrimSpace(dto.Name); name != "" {
		b.Name = name
	}
	if dto.ShortName != "" {
		b.ShortName = strings.TrimSpace(dto.ShortName)
	}
	b.SwiftCode = strings.ToUpper(strings.TrimSpace(dto.SwiftCode))
	b.BIClearingCode = strings.TrimSpace(dto.BIClearingCode)
	if dto.IsActive != nil {
		b.IsActive = *dto.IsActive
	}
	if err := uc.repo.UpdateBank(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui master bank")
	}
	return ToBankResponse(b), nil
}

func (uc *bankingUseCase) GetBankByID(ctx context.Context, id uuid.UUID) (*BankResponseDTO, error) {
	b, err := uc.repo.GetBankByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat bank")
	}
	if b == nil {
		return nil, apperrors.NewNotFound("Bank tidak ditemukan")
	}
	return ToBankResponse(b), nil
}

func (uc *bankingUseCase) ListBanks(ctx context.Context, search string, activeOnly bool) ([]BankResponseDTO, error) {
	items, err := uc.repo.ListBanks(ctx, strings.TrimSpace(search), activeOnly)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar bank")
	}
	out := make([]BankResponseDTO, len(items))
	for i := range items {
		out[i] = *ToBankResponse(&items[i])
	}
	return out, nil
}

// Master Rekening

func (uc *bankingUseCase) CreateBankAccount(ctx context.Context, dto CreateBankAccountDTO) (*BankAccountResponseDTO, error) {
	typ := strings.ToLower(strings.TrimSpace(dto.Type))
	if typ == "" {
		typ = "bank"
	}
	if typ != "cash" && typ != "bank" && typ != "credit_card" {
		return nil, apperrors.NewBadRequest("Tipe rekening harus cash, bank, atau credit_card")
	}

	bankName := strings.TrimSpace(dto.BankName)
	var bankCode string
	if dto.BankID != nil && *dto.BankID != uuid.Nil {
		bank, err := uc.repo.GetBankByID(ctx, *dto.BankID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat master bank")
		}
		if bank == nil {
			return nil, apperrors.NewBadRequest("Bank yang dipilih tidak ditemukan")
		}
		if !bank.IsActive {
			return nil, apperrors.NewBadRequest("Bank yang dipilih sedang nonaktif")
		}
		bankName = bank.Name
		bankCode = bank.Code
	} else if (typ == "bank" || typ == "credit_card") && bankName == "" {
		return nil, apperrors.NewBadRequest("Bank wajib dipilih untuk rekening bank atau kartu kredit")
	}
	if typ == "cash" && bankName == "" {
		bankName = "Kas Tunai"
	}

	name := strings.TrimSpace(dto.Name)
	if name == "" {
		name = bankName
		if dto.AccountNumber != "" {
			name = bankName + " - " + strings.TrimSpace(dto.AccountNumber)
		}
	}
	accNum := strings.TrimSpace(dto.AccountNumber)
	if (typ == "bank" || typ == "credit_card") && accNum == "" {
		return nil, apperrors.NewBadRequest("Nomor rekening wajib diisi untuk rekening bank / kartu kredit")
	}

	currency := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if currency == "" {
		currency = "IDR"
	}
	if uc.currencyVal != nil && currency != "IDR" {
		ok, err := uc.currencyVal.IsCurrencyActive(ctx, currency)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memvalidasi mata uang")
		}
		if !ok {
			return nil, apperrors.NewBadRequest("Mata uang " + currency + " belum diaktifkan di modul Mata Uang")
		}
	}

	code := strings.ToUpper(strings.TrimSpace(dto.Code))
	prefix := sanitizePrefix(dto.VoucherPrefix)
	if prefix == "" {
		prefix = sanitizePrefix(code)
	}
	if prefix == "" {
		base := sanitizePrefix(bankCode)
		if base == "" {
			base = sanitizePrefix(name)
		}
		if base == "" {
			base = "ACC"
		}
		if len(base) > 8 {
			base = base[:8]
		}
		if currency != "IDR" {
			prefix = sanitizePrefix(base + currency)
		} else {
			prefix = base
		}
	}
	if prefix == "" {
		return nil, apperrors.NewBadRequest("Prefix nomor bukti rekening wajib diisi")
	}
	if dup, err := uc.repo.GetBankAccountByVoucherPrefix(ctx, prefix); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa prefix nomor bukti")
	} else if dup != nil {
		return nil, apperrors.NewConflict("Prefix nomor bukti " + prefix + " sudah digunakan rekening lain")
	}
	if code == "" {
		code = prefix
	}

	openDate, openFC, openIDR, openRate, err := uc.resolveOpeningBalance(ctx, currency, dto)
	if err != nil {
		return nil, err
	}

	isActive := true
	if dto.IsActive != nil {
		isActive = *dto.IsActive
	}
	status := strings.TrimSpace(dto.Status)
	if status == "" {
		if isActive {
			status = "active"
		} else {
			status = "inactive"
		}
	}

	glID := dto.LinkedGLAccountID
	var glCode string
	if glID == nil && uc.glProvisioner != nil {
		id, provisionedCode, _, err := uc.glProvisioner.ProvisionCashBankGLAccount(ctx, ProvisionGLInput{
			AccountType: typ,
			Currency:    currency,
			Name:        name,
		})
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal membuat akun GL otomatis untuk rekening")
		}
		glID = &id
		glCode = provisionedCode
	}

	a := &domain.BankAccount{
		Type:              typ,
		BankID:            dto.BankID,
		BankName:          bankName,
		Code:              code,
		Name:              name,
		AccountNumber:     accNum,
		AccountHolder:     strings.TrimSpace(dto.AccountHolder),
		Currency:          currency,
		VoucherPrefix:     prefix,
		Branch:            strings.TrimSpace(dto.Branch),
		LinkedGLAccountID: glID,
		Status:            status,
		IsActive:          isActive,
		CurrentBalance:    openIDR,
		OpeningBalance:    openIDR,
		OpeningBalanceFC:  openFC,
		OpeningRate:       openRate,
		OpeningDate:       openDate,
		CreditLimit:       round2(dto.CreditLimit),
	}
	if err := uc.repo.CreateBankAccount(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create bank account")
	}

	if openIDR != 0 && uc.glProvisioner != nil && glCode != "" {
		if err := uc.glProvisioner.PostOpeningBalance(ctx, glCode, currency, openFC, openRate, openIDR, openDate, "opening-cashbank:"+a.ID.String(), "Saldo awal rekening "+name); err != nil {
			return nil, apperrors.NewInternal(err, "Rekening tersimpan tetapi gagal memposting jurnal saldo awal")
		}
	}

	return uc.enrichBankAccount(ctx, a)
}

// resolveOpeningBalance menghitung saldo awal (valas, kurs, dan nilai IDR) dari input form.
func (uc *bankingUseCase) resolveOpeningBalance(ctx context.Context, currency string, dto CreateBankAccountDTO) (openDate string, openFC, openIDR, openRate float64, err error) {
	openDate = strings.TrimSpace(dto.OpeningDate)
	if openDate == "" {
		openDate = "2026-12-01"
	}
	if currency == "IDR" {
		openFC = round2(firstNonZero(dto.OpeningBalance, dto.OpeningBalanceFC, dto.InitialBalance))
		return openDate, openFC, openFC, 1, nil
	}
	openFC = round2(firstNonZero(dto.OpeningBalanceFC, dto.OpeningBalance, dto.InitialBalance))
	openRate = dto.OpeningRate
	if openFC != 0 && openRate <= 0 && uc.currencyVal != nil {
		r, rateErr := uc.currencyVal.GetLatestRate(ctx, currency, openDate)
		if rateErr == nil && r > 0 {
			openRate = r
		}
	}
	if openFC != 0 && openRate <= 0 {
		return "", 0, 0, 0, apperrors.NewBadRequest("Kurs saldo awal wajib diisi untuk rekening " + currency)
	}
	if openRate <= 0 {
		openRate = 1
	}
	return openDate, openFC, round2(openFC * openRate), openRate, nil
}

func (uc *bankingUseCase) UpdateBankAccount(ctx context.Context, id uuid.UUID, dto CreateBankAccountDTO) (*BankAccountResponseDTO, error) {
	a, err := uc.repo.GetBankAccountByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Rekening tidak ditemukan")
	}

	hasTx := false
	if a.LinkedGLAccountID != nil {
		sums, _ := uc.repo.SumPostedByGLAccountIDs(ctx, []uuid.UUID{*a.LinkedGLAccountID}, "", "")
		if s, ok := sums[*a.LinkedGLAccountID]; ok && s.LineCount > 0 {
			hasTx = true
		}
	}

	if newCurr := strings.ToUpper(strings.TrimSpace(dto.Currency)); newCurr != "" && newCurr != a.Currency {
		if uc.revRepo != nil {
			scan, scanErr := uc.revRepo.ScanImpact(ctx, a, newCurr)
			if scanErr != nil {
				return nil, apperrors.NewInternal(scanErr, "Gagal memindai dampak perubahan mata uang")
			}
			if scan.ClosedPeriodTxCount > 0 {
				return nil, apperrors.New(409, "CLOSED_PERIOD_LOCKED",
					"Mata uang tidak dapat diubah karena terdapat transaksi pada periode Tutup Buku. Nonaktifkan rekening ini dan buat rekening baru.",
					map[string]any{
						"totalCount":          scan.TotalCount,
						"closedPeriodTxCount": scan.ClosedPeriodTxCount,
						"closedPeriods":       scan.ClosedPeriods,
					}, nil)
			}
			if scan.TotalCount > 0 {
				return nil, apperrors.New(409, "CURRENCY_IN_USE",
					"Data rekening ini dipakai di beberapa data lain. Gunakan halaman revisi perubahan mata uang.",
					map[string]any{
						"totalCount": scan.TotalCount,
					}, nil)
			}
		}
		if uc.currencyVal != nil && newCurr != "IDR" {
			ok, err := uc.currencyVal.IsCurrencyActive(ctx, newCurr)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal memvalidasi mata uang")
			}
			if !ok {
				return nil, apperrors.NewBadRequest("Mata uang " + newCurr + " belum diaktifkan di modul Mata Uang")
			}
		}
		a.Currency = newCurr
	}
	if newTyp := strings.ToLower(strings.TrimSpace(dto.Type)); newTyp != "" && newTyp != a.Type {
		if newTyp != "cash" && newTyp != "bank" && newTyp != "credit_card" {
			return nil, apperrors.NewBadRequest("Tipe rekening tidak valid")
		}
		a.Type = newTyp
	}
	if dto.BankID != nil && *dto.BankID != uuid.Nil {
		bank, err := uc.repo.GetBankByID(ctx, *dto.BankID)
		if err != nil || bank == nil {
			return nil, apperrors.NewBadRequest("Master bank tidak ditemukan")
		}
		a.BankID = dto.BankID
		a.BankName = bank.Name
	} else if strings.TrimSpace(dto.BankName) != "" {
		a.BankName = strings.TrimSpace(dto.BankName)
	}
	if a.Type == "cash" {
		a.BankID = nil
	}
	if strings.TrimSpace(dto.Name) != "" {
		a.Name = strings.TrimSpace(dto.Name)
	}
	if strings.TrimSpace(dto.Code) != "" {
		a.Code = strings.ToUpper(strings.TrimSpace(dto.Code))
	}
	if dto.AccountNumber != "" {
		a.AccountNumber = strings.TrimSpace(dto.AccountNumber)
	}
	a.AccountHolder = strings.TrimSpace(dto.AccountHolder)
	a.Branch = strings.TrimSpace(dto.Branch)
	a.CreditLimit = round2(dto.CreditLimit)

	if newPrefix := sanitizePrefix(dto.VoucherPrefix); newPrefix != "" && newPrefix != a.VoucherPrefix {
		dup, err := uc.repo.GetBankAccountByVoucherPrefix(ctx, newPrefix)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memeriksa prefix nomor bukti")
		}
		if dup != nil && dup.ID != a.ID {
			return nil, apperrors.NewConflict("Prefix nomor bukti " + newPrefix + " sudah dipakai rekening lain")
		}
		a.VoucherPrefix = newPrefix
	}
	if dto.IsActive != nil {
		a.IsActive = *dto.IsActive
		if a.IsActive {
			a.Status = "active"
		} else {
			a.Status = "inactive"
		}
	} else if dto.Status != "" {
		a.Status = dto.Status
		a.IsActive = dto.Status == "active"
	}

	// Saldo awal diposting sekali saat rekening belum punya transaksi. Jika rekening
	// sudah punya transaksi, perubahan saldo awal hanya diizinkan bila glProvisioner
	// mendukung sinkronisasi jurnal Saldo Awal (UpdateOpeningBalance, S3-10);
	// jika tidak, saldo awal tetap terkunci agar konsisten dengan Buku Besar.
	sentOpening := strings.TrimSpace(dto.OpeningDate) != "" || firstNonZero(dto.OpeningBalance, dto.OpeningBalanceFC, dto.InitialBalance) != 0
	if sentOpening {
		if !hasTx {
			currency := a.Currency
			if currency == "" {
				currency = "IDR"
			}
			openDate, openFC, openIDR, openRate, err := uc.resolveOpeningBalance(ctx, currency, dto)
			if err != nil {
				return nil, err
			}
			a.OpeningDate, a.OpeningBalanceFC, a.OpeningBalance, a.OpeningRate = openDate, openFC, openIDR, openRate
			a.CurrentBalance = openIDR
			if openIDR != 0 && a.LinkedGLAccountID != nil && uc.glProvisioner != nil {
				infos, err := uc.repo.GetGLAccountsByIDs(ctx, []uuid.UUID{*a.LinkedGLAccountID})
				if err != nil {
					return nil, apperrors.NewInternal(err, "Gagal memuat akun GL rekening")
				}
				info, ok := infos[*a.LinkedGLAccountID]
				if !ok {
					return nil, apperrors.NewBadRequest("Rekening belum terhubung ke akun GL")
				}
				if err := uc.glProvisioner.PostOpeningBalance(ctx, info.Code, currency, openFC, openRate, openIDR, openDate, "opening-cashbank:"+a.ID.String(), "Saldo awal rekening "+a.Name); err != nil {
					return nil, err
				}
			}
		} else if updater, ok := uc.glProvisioner.(interface {
			UpdateOpeningBalance(ctx context.Context, glAccountID uuid.UUID, currency string, openingFC, openingRate, openingIDR float64, date, sourceDoc, memo string) error
		}); ok && a.LinkedGLAccountID != nil {
			oldIDR := a.OpeningBalance
			newFC := firstNonZero(dto.OpeningBalanceFC, dto.OpeningBalance, dto.InitialBalance)
			newRate := dto.OpeningRate
			if newRate <= 0 {
				newRate = a.OpeningRate
			}
			if newRate <= 0 || strings.EqualFold(a.Currency, "IDR") {
				newRate = 1
			}
			newIDR := round2(newFC * newRate)
			if strings.EqualFold(a.Currency, "IDR") && dto.OpeningBalance != 0 {
				newIDR = round2(dto.OpeningBalance)
				newFC = newIDR
			}
			newDate := strings.TrimSpace(dto.OpeningDate)
			if newDate == "" {
				newDate = a.OpeningDate
			}
			if newDate == "" {
				newDate = "2027-01-01"
			}
			if err := updater.UpdateOpeningBalance(ctx, *a.LinkedGLAccountID, a.Currency, round2(newFC), newRate, newIDR, newDate, "opening-cashbank:"+a.ID.String(), "Saldo awal rekening "+a.Name); err != nil {
				return nil, apperrors.NewInternal(err, "Gagal memperbarui jurnal saldo awal rekening")
			}
			delta := round2(newIDR - oldIDR)
			a.OpeningBalance = newIDR
			a.OpeningBalanceFC = round2(newFC)
			a.OpeningRate = newRate
			a.OpeningDate = newDate
			a.CurrentBalance = round2(a.CurrentBalance + delta)
		}
	}

	if err := uc.repo.UpdateBankAccount(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui rekening")
	}
	if err := uc.syncLinkedGL(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Rekening tersimpan tetapi gagal memperbarui akun GL")
	}
	return uc.enrichBankAccount(ctx, a)
}

// syncLinkedGL menyamakan nama dan mata uang akun GL dengan rekeningnya. Akun GL
// yang dipakai lebih dari satu rekening dibiarkan apa adanya.
func (uc *bankingUseCase) syncLinkedGL(ctx context.Context, a *domain.BankAccount) error {
	if a.LinkedGLAccountID == nil || uc.glProvisioner == nil {
		return nil
	}
	all, err := uc.repo.ListAllBankAccounts(ctx, false)
	if err != nil {
		return err
	}
	for _, other := range all {
		if other.ID != a.ID && other.LinkedGLAccountID != nil && *other.LinkedGLAccountID == *a.LinkedGLAccountID {
			return nil
		}
	}
	currency := a.Currency
	if currency == "" {
		currency = "IDR"
	}
	return uc.glProvisioner.SyncCashBankGL(ctx, *a.LinkedGLAccountID, a.Name, currency)
}

func (uc *bankingUseCase) enrichBankAccount(ctx context.Context, a *domain.BankAccount) (*BankAccountResponseDTO, error) {
	count, err := uc.repo.CountUnreconciledStatementLines(ctx, a.ID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to count unreconciled statement lines")
	}
	dto := ToBankAccountResponse(a, count)
	if a.BankID != nil && *a.BankID != uuid.Nil {
		if bank, err := uc.repo.GetBankByID(ctx, *a.BankID); err == nil && bank != nil {
			dto.SwiftCode = bank.SwiftCode
		}
	}
	if a.LinkedGLAccountID != nil {
		infos, _ := uc.repo.GetGLAccountsByIDs(ctx, []uuid.UUID{*a.LinkedGLAccountID})
		if info, ok := infos[*a.LinkedGLAccountID]; ok {
			dto.GLAccountCode = info.Code
			dto.GLAccountName = info.Name
		}
		sums, _ := uc.repo.SumPostedByGLAccountIDs(ctx, []uuid.UUID{*a.LinkedGLAccountID}, "", "")
		if s, ok := sums[*a.LinkedGLAccountID]; ok {
			dto.HasTransactions = s.LineCount > 0
			dto.CurrentBalance = round2(s.TotalDebit - s.TotalCredit)
			if a.Currency != "" && a.Currency != "IDR" {
				dto.CurrentBalanceFC = round2(s.DebitFC - s.CreditFC)
			} else {
				dto.CurrentBalanceFC = dto.CurrentBalance
			}
		} else {
			dto.CurrentBalance = 0
			dto.CurrentBalanceFC = 0
		}
	}
	return dto, nil
}

func (uc *bankingUseCase) GetBankAccountByID(ctx context.Context, id uuid.UUID) (*BankAccountResponseDTO, error) {
	a, err := uc.repo.GetBankAccountByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get bank account")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Bank account not found")
	}
	return uc.enrichBankAccount(ctx, a)
}

func (uc *bankingUseCase) ListBankAccounts(ctx context.Context, query types.PaginationQuery) ([]BankAccountResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	accounts, total, err := uc.repo.ListBankAccounts(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list bank accounts")
	}
	glIDs := make([]uuid.UUID, 0, len(accounts))
	for _, a := range accounts {
		if a.LinkedGLAccountID != nil {
			glIDs = append(glIDs, *a.LinkedGLAccountID)
		}
	}
	infos, _ := uc.repo.GetGLAccountsByIDs(ctx, glIDs)
	sums, _ := uc.repo.SumPostedByGLAccountIDs(ctx, glIDs, "", "")
	banks, _ := uc.repo.ListBanks(ctx, "", false)
	bankSwiftByID := make(map[uuid.UUID]string, len(banks))
	for _, b := range banks {
		if b.SwiftCode != "" {
			bankSwiftByID[b.ID] = b.SwiftCode
		}
	}

	result := make([]BankAccountResponseDTO, len(accounts))
	for i, a := range accounts {
		count, err := uc.repo.CountUnreconciledStatementLines(ctx, a.ID)
		if err != nil {
			return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to count unreconciled statement lines")
		}
		dto := ToBankAccountResponse(&a, count)
		if a.BankID != nil {
			dto.SwiftCode = bankSwiftByID[*a.BankID]
		}
		if a.LinkedGLAccountID != nil {
			if info, ok := infos[*a.LinkedGLAccountID]; ok {
				dto.GLAccountCode = info.Code
				dto.GLAccountName = info.Name
			}
			if s, ok := sums[*a.LinkedGLAccountID]; ok {
				dto.HasTransactions = s.LineCount > 0
				dto.CurrentBalance = round2(s.TotalDebit - s.TotalCredit)
				if a.Currency != "" && a.Currency != "IDR" {
					dto.CurrentBalanceFC = round2(s.DebitFC - s.CreditFC)
				} else {
					dto.CurrentBalanceFC = dto.CurrentBalance
				}
			} else {
				dto.CurrentBalance = 0
				dto.CurrentBalanceFC = 0
			}
		}
		result[i] = *dto
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return result, meta, nil
}

func (uc *bankingUseCase) ListAccountOptions(ctx context.Context) ([]BankAccountOptionDTO, error) {
	accounts, err := uc.repo.ListAllBankAccounts(ctx, true)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat pilihan rekening")
	}
	glIDs := make([]uuid.UUID, 0, len(accounts))
	for _, a := range accounts {
		if a.LinkedGLAccountID != nil {
			glIDs = append(glIDs, *a.LinkedGLAccountID)
		}
	}
	infos, _ := uc.repo.GetGLAccountsByIDs(ctx, glIDs)
	sums, _ := uc.repo.SumPostedByGLAccountIDs(ctx, glIDs, "", "")

	out := make([]BankAccountOptionDTO, 0, len(accounts))
	for _, a := range accounts {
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
		var glCode string
		var balIDR, balFC float64
		if a.LinkedGLAccountID != nil {
			if info, ok := infos[*a.LinkedGLAccountID]; ok {
				glCode = info.Code
			}
			if s, ok := sums[*a.LinkedGLAccountID]; ok {
				balIDR = round2(s.TotalDebit - s.TotalCredit)
				if curr != "IDR" {
					balFC = round2(s.DebitFC - s.CreditFC)
				} else {
					balFC = balIDR
				}
			}
		}
		out = append(out, BankAccountOptionDTO{
			ID:            a.ID,
			Type:          typ,
			BankID:        a.BankID,
			BankName:      a.BankName,
			Code:          a.Code,
			Name:          name,
			AccountNumber: a.AccountNumber,
			Currency:      curr,
			VoucherPrefix: a.VoucherPrefix,
			GLAccountID:   a.LinkedGLAccountID,
			GLAccountCode: glCode,
			BalanceIDR:    balIDR,
			BalanceFC:     balFC,
			CreditLimit:   a.CreditLimit,
		})
	}
	return out, nil
}

// Statement lines

func (uc *bankingUseCase) ImportStatementLines(ctx context.Context, bankAccountID uuid.UUID, dto ImportStatementLinesDTO) ([]StatementLineResponseDTO, error) {
	a, err := uc.repo.GetBankAccountByID(ctx, bankAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get bank account")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Bank account not found")
	}
	if len(dto.Lines) == 0 {
		return nil, apperrors.NewBadRequest("At least one statement line is required")
	}

	lines := make([]domain.BankStatementLine, len(dto.Lines))
	for i, l := range dto.Lines {
		if l.Amount == 0 {
			return nil, apperrors.NewBadRequest("Statement line amount cannot be zero")
		}
		date := l.TransactionDate
		if date == "" {
			date = time.Now().Format("2006-01-02")
		}
		lines[i] = domain.BankStatementLine{
			BankAccountID:   bankAccountID,
			TransactionDate: date,
			Description:     l.Description,
			Amount:          l.Amount,
			IsReconciled:    false,
		}
	}

	if err := uc.repo.CreateBankStatementLines(ctx, lines); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to import statement lines")
	}

	var delta float64
	for _, l := range lines {
		delta += l.Amount
	}
	a.CurrentBalance += delta
	if err := uc.repo.UpdateBankAccount(ctx, a); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update bank account balance")
	}

	return ToStatementLineResponseList(lines), nil
}

func (uc *bankingUseCase) ListStatementLines(ctx context.Context, bankAccountID uuid.UUID, query types.PaginationQuery) ([]StatementLineResponseDTO, types.PaginationMeta, error) {
	a, err := uc.repo.GetBankAccountByID(ctx, bankAccountID)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to get bank account")
	}
	if a == nil {
		return nil, types.PaginationMeta{}, apperrors.NewNotFound("Bank account not found")
	}
	query.SetDefaults()
	lines, total, err := uc.repo.ListBankStatementLines(ctx, bankAccountID, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list statement lines")
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToStatementLineResponseList(lines), meta, nil
}

// Reconciliation

func (uc *bankingUseCase) AutoReconcile(ctx context.Context, bankAccountID uuid.UUID) (*ReconcileSummaryDTO, error) {
	a, err := uc.repo.GetBankAccountByID(ctx, bankAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get bank account")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Bank account not found")
	}
	if a.LinkedGLAccountID == nil {
		return nil, apperrors.NewBadRequest("Bank account has no linked GL account to reconcile against")
	}

	unreconciled, err := uc.repo.ListUnreconciledStatementLines(ctx, bankAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list unreconciled statement lines")
	}

	candidates, err := uc.repo.FindCandidateJournalLines(ctx, *a.LinkedGLAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to find candidate journal lines")
	}

	usedJournalLines := make(map[uuid.UUID]bool)
	matched := 0

	for i := range unreconciled {
		line := &unreconciled[i]
		best := findBestCandidate(line, candidates, usedJournalLines)
		if best == nil {
			continue
		}
		usedJournalLines[best.ID] = true
		now := time.Now().Format("2006-01-02")
		line.IsReconciled = true
		line.ReconciledAt = &now
		matchedID := best.ID
		line.MatchedJournalLineID = &matchedID
		if err := uc.repo.UpdateBankStatementLine(ctx, line); err != nil {
			return nil, apperrors.NewInternal(err, "Failed to update statement line")
		}
		matched++
	}

	remaining, err := uc.repo.CountUnreconciledStatementLines(ctx, bankAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to count remaining unreconciled statement lines")
	}

	return &ReconcileSummaryDTO{MatchedCount: matched, UnreconciledCount: int(remaining)}, nil
}

func findBestCandidate(line *domain.BankStatementLine, candidates []domain.JournalLineCandidate, used map[uuid.UUID]bool) *domain.JournalLineCandidate {
	lineDate, err := time.Parse("2006-01-02", line.TransactionDate)
	if err != nil {
		return nil
	}
	var expectedAmount float64
	if line.Amount >= 0 {
		expectedAmount = line.Amount
	} else {
		expectedAmount = -line.Amount
	}

	for i := range candidates {
		c := &candidates[i]
		if used[c.ID] {
			continue
		}
		var candidateAmount float64
		if line.Amount >= 0 {
			candidateAmount = c.Debit
		} else {
			candidateAmount = c.Credit
		}
		if candidateAmount != expectedAmount {
			continue
		}
		cDate, err := time.Parse("2006-01-02", c.Date)
		if err != nil {
			continue
		}
		diff := lineDate.Sub(cDate).Hours() / 24
		if diff < -3 || diff > 3 {
			continue
		}
		return c
	}
	return nil
}

func (uc *bankingUseCase) ManualMatch(ctx context.Context, statementLineID uuid.UUID, dto ManualMatchDTO) (*StatementLineResponseDTO, error) {
	if dto.JournalLineID == uuid.Nil {
		return nil, apperrors.NewBadRequest("journalLineId is required")
	}
	line, err := uc.repo.GetBankStatementLineByID(ctx, statementLineID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get statement line")
	}
	if line == nil {
		return nil, apperrors.NewNotFound("Statement line not found")
	}
	if line.IsReconciled {
		return nil, apperrors.NewConflict("Statement line is already reconciled")
	}
	jl, err := uc.repo.GetJournalLineByID(ctx, dto.JournalLineID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get journal line")
	}
	if jl == nil {
		return nil, apperrors.NewNotFound("Journal line not found")
	}

	now := time.Now().Format("2006-01-02")
	line.IsReconciled = true
	line.ReconciledAt = &now
	matchedID := jl.ID
	line.MatchedJournalLineID = &matchedID
	if err := uc.repo.UpdateBankStatementLine(ctx, line); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update statement line")
	}
	return ToStatementLineResponse(line), nil
}

// SeedInitialData is intentionally a no-op: Master Bank and Master Rekening
// are populated manually by the user (see approved implementation plan).
func (uc *bankingUseCase) SeedInitialData(ctx context.Context) error {
	return nil
}
