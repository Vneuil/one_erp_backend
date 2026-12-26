package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

func WithCurrencyRevisionRepo(r domain.CurrencyRevisionRepository) BankingOption {
	return func(uc *bankingUseCase) { uc.revRepo = r }
}

func (uc *bankingUseCase) GetCurrencyChangeImpact(ctx context.Context, accountID uuid.UUID, targetCurrency string) (*CurrencyChangeImpactDTO, error) {
	if uc.revRepo == nil {
		return nil, apperrors.NewInternal(nil, "CurrencyRevisionRepository tidak tersedia")
	}
	targetCurrency = strings.ToUpper(strings.TrimSpace(targetCurrency))
	if targetCurrency == "" {
		return nil, apperrors.NewBadRequest("Mata uang tujuan wajib diisi")
	}
	if uc.currencyVal != nil && targetCurrency != "IDR" {
		ok, err := uc.currencyVal.IsCurrencyActive(ctx, targetCurrency)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memvalidasi mata uang")
		}
		if !ok {
			return nil, apperrors.NewBadRequest("Mata uang " + targetCurrency + " belum diaktifkan di modul Mata Uang")
		}
	}

	a, err := uc.repo.GetBankAccountByID(ctx, accountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Rekening tidak ditemukan")
	}
	currentCurr := strings.ToUpper(strings.TrimSpace(a.Currency))
	if currentCurr == "" {
		currentCurr = "IDR"
	}
	if currentCurr == targetCurrency {
		return nil, apperrors.NewBadRequest("Mata uang tujuan sama dengan mata uang rekening saat ini")
	}

	scan, err := uc.revRepo.ScanImpact(ctx, a, targetCurrency)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memindai dampak perubahan mata uang")
	}

	enriched, err := uc.enrichBankAccount(ctx, a)
	if err != nil {
		return nil, err
	}

	// Cache exchange rate lookups by date
	rateCache := make(map[string]float64)
	getRate := func(date string) float64 {
		if targetCurrency == "IDR" {
			return 1
		}
		if r, ok := rateCache[date]; ok {
			return r
		}
		var r float64
		if uc.currencyVal != nil {
			r, _ = uc.currencyVal.GetLatestRate(ctx, targetCurrency, date)
		}
		if r <= 0 {
			if targetCurrency == "USD" {
				r = 16000
			} else {
				r = 1
			}
		}
		rateCache[date] = r
		return r
	}

	summaryOrder := []string{
		domain.RevCatOpeningBalance,
		domain.RevCatCashVoucher,
		domain.RevCatInvoicePayment,
		domain.RevCatTransfer,
		domain.RevCatOtherJournal,
		domain.RevCatStatementLine,
		domain.RevCatSalesInvoiceRef,
		domain.RevCatTradeInvoiceRef,
		domain.RevCatCompanyDefaultRef,
	}
	catCount := make(map[string]int)
	catClosed := make(map[string]int)

	itemsDTO := make([]CurrencyImpactItemDTO, len(scan.Items))
	for i, it := range scan.Items {
		catCount[it.Category]++
		if it.IsClosedPeriod {
			catClosed[it.Category]++
		}
		linesDTO := make([]CurrencyImpactLineDTO, len(it.Lines))
		for j, l := range it.Lines {
			linesDTO[j] = CurrencyImpactLineDTO{
				LineID:      l.LineID,
				AccountID:   l.AccountID,
				AccountCode: l.AccountCode,
				AccountName: l.AccountName,
				Description: l.Description,
				Debit:       l.Debit,
				Credit:      l.Credit,
				AmountFC:    l.AmountFC,
				AmountIDR:   l.AmountIDR,
				IsCashBank:  l.IsCashBank,
			}
		}
		itemsDTO[i] = CurrencyImpactItemDTO{
			Category:              it.Category,
			EntityID:              it.EntityID,
			DocumentNo:            it.DocumentNo,
			Date:                  it.Date,
			Period:                it.Period,
			Status:                it.Status,
			Title:                 it.Title,
			Counterparty:          it.Counterparty,
			SourceType:            it.SourceType,
			SourceID:              it.SourceID,
			SourceNo:              it.SourceNo,
			Side:                  it.Side,
			CurrentCurrency:       it.CurrentCurrency,
			CurrentRate:           it.CurrentRate,
			AmountFC:              it.AmountFC,
			AmountIDR:             it.AmountIDR,
			CounterCurrency:       it.CounterCurrency,
			IsClosedPeriod:        it.IsClosedPeriod,
			IsReconciled:          it.IsReconciled,
			CompatibleForConvert:  it.CompatibleForConvert,
			IncompatibilityReason: it.IncompatibilityReason,
			AllowedActions:        it.AllowedActions,
			RecommendedAction:     it.RecommendedAction,
			SuggestedRate:         getRate(it.Date),
			Lines:                 linesDTO,
		}
	}

	summaries := make([]CategoryCountDTO, 0)
	for _, cat := range summaryOrder {
		if catCount[cat] > 0 {
			summaries = append(summaries, CategoryCountDTO{
				Category:    cat,
				Label:       categoryLabelID(cat),
				Count:       catCount[cat],
				ClosedCount: catClosed[cat],
			})
		}
	}

	allOptions, err := uc.ListAccountOptions(ctx)
	if err != nil {
		return nil, err
	}
	replOptions := make([]BankAccountOptionDTO, 0, len(allOptions))
	for _, opt := range allOptions {
		if opt.ID != accountID {
			replOptions = append(replOptions, opt)
		}
	}

	canRevise := scan.ClosedPeriodTxCount == 0
	blockReason := ""
	if !canRevise {
		blockReason = "CLOSED_PERIOD_TRANSACTIONS"
	}

	return &CurrencyChangeImpactDTO{
		AccountID:           a.ID,
		AccountName:         a.Name,
		AccountNumber:       a.AccountNumber,
		CurrentCurrency:     currentCurr,
		TargetCurrency:      targetCurrency,
		GLAccountCode:       scan.GLAccountCode,
		TotalCount:          scan.TotalCount,
		CanRevise:           canRevise,
		BlockReason:         blockReason,
		ClosedPeriods:       scan.ClosedPeriods,
		ClosedPeriodTxCount: scan.ClosedPeriodTxCount,
		SnapshotHash:        scan.SnapshotHash,
		CurrentBalanceIDR:   enriched.CurrentBalance,
		CurrentBalanceFC:    enriched.CurrentBalanceFC,
		SummaryByCategory:   summaries,
		ReplacementAccounts: replOptions,
		Items:               itemsDTO,
	}, nil
}

func (uc *bankingUseCase) ValidateCurrencyRevision(ctx context.Context, accountID uuid.UUID, dto ApplyCurrencyRevisionDTO) (*CurrencyRevisionValidationDTO, error) {
	if uc.revRepo == nil {
		return nil, apperrors.NewInternal(nil, "CurrencyRevisionRepository tidak tersedia")
	}
	targetCurrency := strings.ToUpper(strings.TrimSpace(dto.TargetCurrency))
	res := &CurrencyRevisionValidationDTO{
		ItemErrors:   make(map[string]string),
		GlobalErrors: []string{},
	}

	a, err := uc.repo.GetBankAccountByID(ctx, accountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Rekening tidak ditemukan")
	}
	if targetCurrency == "" {
		res.GlobalErrors = append(res.GlobalErrors, "Mata uang tujuan wajib diisi")
		return res, nil
	}
	currentCurr := strings.ToUpper(strings.TrimSpace(a.Currency))
	if currentCurr == "" {
		currentCurr = "IDR"
	}
	if currentCurr == targetCurrency {
		res.GlobalErrors = append(res.GlobalErrors, "Mata uang tujuan sama dengan mata uang rekening saat ini")
		return res, nil
	}
	if uc.currencyVal != nil && targetCurrency != "IDR" {
		ok, err := uc.currencyVal.IsCurrencyActive(ctx, targetCurrency)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memvalidasi mata uang")
		}
		if !ok {
			res.GlobalErrors = append(res.GlobalErrors, "Mata uang "+targetCurrency+" belum aktif")
			return res, nil
		}
	}

	scan, err := uc.revRepo.ScanImpact(ctx, a, targetCurrency)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memindai dampak perubahan mata uang")
	}
	if scan.ClosedPeriodTxCount > 0 {
		res.ClosedPeriodBlocked = true
		res.GlobalErrors = append(res.GlobalErrors, fmt.Sprintf("Terdapat %d transaksi pada periode Tutup Buku (%s). Nonaktifkan rekening ini dan buat rekening baru.", scan.ClosedPeriodTxCount, strings.Join(scan.ClosedPeriods, ", ")))
	}
	if strings.TrimSpace(dto.SnapshotHash) != "" && scan.SnapshotHash != dto.SnapshotHash {
		res.SnapshotStale = true
		res.GlobalErrors = append(res.GlobalErrors, "Data transaksi rekening berubah sejak halaman dibuka. Silakan muat ulang halaman.")
	}

	// Build replacement account lookup
	allOpts, _ := uc.ListAccountOptions(ctx)
	replByID := make(map[uuid.UUID]BankAccountOptionDTO, len(allOpts))
	for _, opt := range allOpts {
		if opt.ID != accountID {
			replByID[opt.ID] = opt
		}
	}

	revByKey := make(map[string]CurrencyItemRevisionDTO, len(dto.Items))
	for _, it := range dto.Items {
		revByKey[it.Category+":"+it.EntityID.String()] = it
	}

	for _, si := range scan.Items {
		key := si.Category + ":" + si.EntityID.String()
		rev, ok := revByKey[key]
		if !ok {
			res.ItemErrors[key] = "Aksi revisi belum dipilih"
			continue
		}
		allowed := false
		for _, aAct := range si.AllowedActions {
			if aAct == rev.Action {
				allowed = true
				break
			}
		}
		if !allowed {
			res.ItemErrors[key] = "Aksi '" + rev.Action + "' tidak diizinkan untuk item ini"
			continue
		}
		switch rev.Action {
		case domain.RevActionConvert:
			if targetCurrency != "IDR" && rev.ExchangeRate <= 0 {
				res.ItemErrors[key] = "Kurs " + targetCurrency + " wajib diisi dan > 0"
				continue
			}
			rate := rev.ExchangeRate
			if targetCurrency == "IDR" {
				rate = 1
			}
			if si.Category != domain.RevCatStatementLine && rev.AmountFC <= 0 && si.AmountIDR != 0 {
				res.ItemErrors[key] = "Nominal valas (" + targetCurrency + ") wajib diisi dan > 0"
				continue
			}
			if si.Category == domain.RevCatOpeningBalance {
				idr := round2(rev.AmountFC * rate)
				fc := rev.AmountFC
				if targetCurrency == "IDR" {
					fc = idr
				}
				res.ProjectedBalanceIDR = round2(res.ProjectedBalanceIDR + idr)
				res.ProjectedBalanceFC = round2(res.ProjectedBalanceFC + fc)
			}
			// Estimate balance contribution for posted vouchers / transfers / journals
			if si.Status == "posted" {
				if si.Category == domain.RevCatCashVoucher || si.Category == domain.RevCatInvoicePayment || si.Category == domain.RevCatTransfer || si.Category == domain.RevCatOtherJournal {
					fc := rev.AmountFC
					if fc == 0 {
						fc = si.AmountFC
					}
					idr := round2(fc * rate)
					if targetCurrency == "IDR" {
						fc = idr
					}
					if si.Side == "from" {
						res.ProjectedBalanceIDR = round2(res.ProjectedBalanceIDR - idr)
						res.ProjectedBalanceFC = round2(res.ProjectedBalanceFC - fc)
					} else if si.Side == "to" {
						res.ProjectedBalanceIDR = round2(res.ProjectedBalanceIDR + idr)
						res.ProjectedBalanceFC = round2(res.ProjectedBalanceFC + fc)
					} else {
						res.ProjectedBalanceIDR = round2(res.ProjectedBalanceIDR + idr)
						res.ProjectedBalanceFC = round2(res.ProjectedBalanceFC + fc)
					}
				}
			}

		case domain.RevActionReassign:
			if rev.TargetBankAccountID == nil || *rev.TargetBankAccountID == uuid.Nil {
				res.ItemErrors[key] = "Rekening pengganti wajib dipilih"
				continue
			}
			repl, exists := replByID[*rev.TargetBankAccountID]
			if !exists {
				res.ItemErrors[key] = "Rekening pengganti tidak ditemukan atau nonaktif"
				continue
			}
			if si.Category == domain.RevCatInvoicePayment && repl.Currency != "IDR" && si.CounterCurrency != "" && si.CounterCurrency != repl.Currency {
				res.ItemErrors[key] = fmt.Sprintf("Rekening %s (%s) tidak cocok dengan transaksi sumber %s", repl.Name, repl.Currency, si.CounterCurrency)
				continue
			}
		}
	}

	res.Valid = len(res.ItemErrors) == 0 && len(res.GlobalErrors) == 0
	res.CanApply = res.Valid && !res.ClosedPeriodBlocked && !res.SnapshotStale
	return res, nil
}

func (uc *bankingUseCase) ApplyCurrencyRevision(ctx context.Context, accountID uuid.UUID, dto ApplyCurrencyRevisionDTO) (*CurrencyRevisionResultDTO, error) {
	if uc.revRepo == nil {
		return nil, apperrors.NewInternal(nil, "CurrencyRevisionRepository tidak tersedia")
	}
	reason := strings.TrimSpace(dto.Reason)
	if reason == "" {
		return nil, apperrors.NewBadRequest("Alasan perubahan mata uang wajib diisi untuk jejak audit")
	}
	val, err := uc.ValidateCurrencyRevision(ctx, accountID, dto)
	if err != nil {
		return nil, err
	}
	if val.ClosedPeriodBlocked {
		return nil, apperrors.New(409, "CLOSED_PERIOD_LOCKED", strings.Join(val.GlobalErrors, " "), val, nil)
	}
	if val.SnapshotStale {
		return nil, apperrors.New(409, "REVISION_STALE", strings.Join(val.GlobalErrors, " "), val, nil)
	}
	if !val.Valid {
		return nil, apperrors.NewValidation(val, "Terdapat data revisi yang belum valid atau belum lengkap")
	}

	cmdItems := make([]domain.CurrencyItemRevision, len(dto.Items))
	for i, it := range dto.Items {
		lines := make([]domain.LineAmountRevision, len(it.LineAmountsFC))
		for j, l := range it.LineAmountsFC {
			lines[j] = domain.LineAmountRevision{LineID: l.LineID, AmountFC: l.AmountFC}
		}
		cmdItems[i] = domain.CurrencyItemRevision{
			Category:            it.Category,
			EntityID:            it.EntityID,
			Action:              it.Action,
			TargetBankAccountID: it.TargetBankAccountID,
			ExchangeRate:        it.ExchangeRate,
			AmountFC:            it.AmountFC,
			LineAmountsFC:       lines,
			VoidReason:          it.VoidReason,
		}
	}

	var updates *domain.AccountMasterUpdates
	if dto.AccountUpdates != nil {
		u := dto.AccountUpdates
		updates = &domain.AccountMasterUpdates{
			CreditLimit: &u.CreditLimit,
		}
		if s := strings.TrimSpace(u.Name); s != "" {
			updates.Name = &s
		}
		if s := strings.TrimSpace(u.Code); s != "" {
			updates.Code = &s
		}
		if s := sanitizePrefix(u.VoucherPrefix); s != "" {
			updates.VoucherPrefix = &s
		}
		ah := strings.TrimSpace(u.AccountHolder)
		updates.AccountHolder = &ah
		br := strings.TrimSpace(u.Branch)
		updates.Branch = &br
		if u.IsActive != nil {
			updates.IsActive = u.IsActive
		}
		if strings.TrimSpace(u.Status) != "" {
			st := strings.TrimSpace(u.Status)
			updates.Status = &st
		}
	}

	res, err := uc.revRepo.ApplyRevisionTx(ctx, domain.CurrencyRevisionCommand{
		AccountID:      accountID,
		TargetCurrency: strings.ToUpper(strings.TrimSpace(dto.TargetCurrency)),
		Reason:         reason,
		SnapshotHash:   dto.SnapshotHash,
		AccountUpdates: updates,
		Items:          cmdItems,
	})
	if err != nil {
		return nil, err
	}
	enriched, err := uc.enrichBankAccount(ctx, res.Account)
	if err != nil {
		return nil, err
	}
	return &CurrencyRevisionResultDTO{
		Account:         enriched,
		RevisedCount:    res.RevisedCount,
		ConvertedCount:  res.ConvertedCount,
		ReassignedCount: res.ReassignedCount,
		VoidedCount:     res.VoidedCount,
		DeletedCount:    res.DeletedCount,
		KeptCount:       res.KeptCount,
		ZeroedCount:     res.ZeroedCount,
	}, nil
}

func (uc *bankingUseCase) ReplaceAccountWithNewCurrency(ctx context.Context, oldAccountID uuid.UUID, dto ReplaceCurrencyAccountDTO) (*ReplaceCurrencyAccountResultDTO, error) {
	if uc.revRepo == nil {
		return nil, apperrors.NewInternal(nil, "CurrencyRevisionRepository tidak tersedia")
	}
	oldAcct, err := uc.repo.GetBankAccountByID(ctx, oldAccountID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening lama")
	}
	if oldAcct == nil {
		return nil, apperrors.NewNotFound("Rekening lama tidak ditemukan")
	}

	currency := strings.ToUpper(strings.TrimSpace(dto.Currency))
	if currency == "" {
		return nil, apperrors.NewBadRequest("Mata uang rekening baru wajib diisi")
	}
	if strings.EqualFold(currency, oldAcct.Currency) {
		return nil, apperrors.NewBadRequest("Mata uang rekening baru harus berbeda dengan rekening lama")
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

	typ := strings.ToLower(strings.TrimSpace(dto.Type))
	if typ == "" {
		typ = oldAcct.Type
	}
	bankID := dto.BankID
	if bankID == nil && typ != "cash" {
		bankID = oldAcct.BankID
	}
	bankName := strings.TrimSpace(dto.BankName)
	if bankName == "" {
		bankName = oldAcct.BankName
	}
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		name = fmt.Sprintf("%s (%s)", oldAcct.Name, currency)
	}
	accNum := strings.TrimSpace(dto.AccountNumber)
	if accNum == "" {
		accNum = oldAcct.AccountNumber
	}
	accHolder := strings.TrimSpace(dto.AccountHolder)
	if accHolder == "" {
		accHolder = oldAcct.AccountHolder
	}
	branch := strings.TrimSpace(dto.Branch)
	if branch == "" {
		branch = oldAcct.Branch
	}
	prefix := sanitizePrefix(dto.VoucherPrefix)
	if prefix == "" {
		base := sanitizePrefix(oldAcct.VoucherPrefix)
		if len(base) > 8 {
			base = base[:8]
		}
		prefix = sanitizePrefix(base + currency)
	}
	if prefix == "" {
		return nil, apperrors.NewBadRequest("Prefix nomor bukti rekening baru wajib diisi")
	}
	code := strings.ToUpper(strings.TrimSpace(dto.Code))
	if code == "" {
		code = prefix
	}

	openDate, openFC, openIDR, openRate, err := uc.resolveOpeningBalance(ctx, currency, dto.CreateBankAccountDTO)
	if err != nil {
		return nil, err
	}

	newAcct := &domain.BankAccount{
		Type:             typ,
		BankID:           bankID,
		BankName:         bankName,
		Code:             code,
		Name:             name,
		AccountNumber:    accNum,
		AccountHolder:    accHolder,
		Currency:         currency,
		VoucherPrefix:    prefix,
		Branch:           branch,
		Status:           "active",
		IsActive:         true,
		CurrentBalance:   openIDR,
		OpeningBalance:   openIDR,
		OpeningBalanceFC: openFC,
		OpeningRate:      openRate,
		OpeningDate:      openDate,
		CreditLimit:      round2(dto.CreditLimit),
	}

	oldOut, newOut, err := uc.revRepo.ReplaceAccountWithNewCurrencyTx(ctx, oldAccountID, dto.DeactivateReason, newAcct)
	if err != nil {
		return nil, err
	}
	oldDTO, err := uc.enrichBankAccount(ctx, oldOut)
	if err != nil {
		return nil, err
	}
	newDTO, err := uc.enrichBankAccount(ctx, newOut)
	if err != nil {
		return nil, err
	}
	return &ReplaceCurrencyAccountResultDTO{
		OldAccount: oldDTO,
		NewAccount: newDTO,
	}, nil
}
