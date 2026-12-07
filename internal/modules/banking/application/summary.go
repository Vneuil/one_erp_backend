package application

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/banking/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type AccountMutationDTO struct {
	JournalEntryID uuid.UUID  `json:"journalEntryId"`
	Date           string     `json:"date"`
	EntryNumber    string     `json:"entryNumber"`
	JournalType    string     `json:"journalType"`
	Memo           string     `json:"memo"`
	Description    string     `json:"description"`
	SourceDoc      string     `json:"sourceDoc"`
	SourceType     string     `json:"sourceType"`
	SourceID       *uuid.UUID `json:"sourceId,omitempty"`
	Currency       string     `json:"currency"`
	ExchangeRate   float64    `json:"exchangeRate"`
	InflowFC       float64    `json:"inflowFc"`
	OutflowFC      float64    `json:"outflowFc"`
	BalanceFC      float64    `json:"balanceFc"`
	InflowIDR      float64    `json:"inflowIdr"`
	OutflowIDR     float64    `json:"outflowIdr"`
	BalanceIDR     float64    `json:"balanceIdr"`
	PartyType      string     `json:"partyType,omitempty"`
	PartyID        *uuid.UUID `json:"partyId,omitempty"`
	PartyName      string     `json:"partyName,omitempty"`
}

type SummaryBreakdownDTO struct {
	SourceType string  `json:"sourceType"`
	Count      int     `json:"count"`
	TotalInFC  float64 `json:"totalInFc"`
	TotalOutFC float64 `json:"totalOutFc"`
	TotalInIDR float64 `json:"totalInIdr"`
	TotalOutIDR float64 `json:"totalOutIdr"`
}

type MonthlyCashTrendDTO struct {
	Month  string  `json:"month"`
	InFC   float64 `json:"inFc"`
	OutFC  float64 `json:"outFc"`
	InIDR  float64 `json:"inIdr"`
	OutIDR float64 `json:"outIdr"`
}

type AccountSummaryItemDTO struct {
	AccountID      uuid.UUID  `json:"accountId"`
	Type           string     `json:"type"`
	BankID         *uuid.UUID `json:"bankId,omitempty"`
	BankName       string     `json:"bankName"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	AccountNumber  string     `json:"accountNumber"`
	Currency       string     `json:"currency"`
	VoucherPrefix  string     `json:"voucherPrefix"`
	GLAccountCode  string     `json:"glAccountCode"`
	CreditLimit    float64    `json:"creditLimit"`
	AvailableLimit float64    `json:"availableLimit,omitempty"`
	OpeningFC      float64    `json:"openingFc"`
	TotalInFC      float64    `json:"totalInFc"`
	TotalOutFC     float64    `json:"totalOutFc"`
	ClosingFC      float64    `json:"closingFc"`
	OpeningIDR     float64    `json:"openingIdr"`
	TotalInIDR     float64    `json:"totalInIdr"`
	TotalOutIDR    float64    `json:"totalOutIdr"`
	ClosingIDR     float64    `json:"closingIdr"`
	MutationCount  int        `json:"mutationCount"`
}

type AccountSummaryDTO struct {
	AccountSummaryItemDTO
	From              string                `json:"from"`
	To                string                `json:"to"`
	BreakdownBySource []SummaryBreakdownDTO `json:"breakdownBySource"`
	MonthlyTrend      []MonthlyCashTrendDTO `json:"monthlyTrend"`
	Mutations         []AccountMutationDTO  `json:"mutations"`
}

type CurrencyBalanceSummaryDTO struct {
	Currency    string  `json:"currency"`
	OpeningFC   float64 `json:"openingFc"`
	TotalInFC   float64 `json:"totalInFc"`
	TotalOutFC  float64 `json:"totalOutFc"`
	ClosingFC   float64 `json:"closingFc"`
	OpeningIDR  float64 `json:"openingIdr"`
	TotalInIDR  float64 `json:"totalInIdr"`
	TotalOutIDR float64 `json:"totalOutIdr"`
	ClosingIDR  float64 `json:"closingIdr"`
}

type BankSummaryDTO struct {
	BankID           uuid.UUID                   `json:"bankId"`
	BankCode         string                      `json:"bankCode"`
	BankName         string                      `json:"bankName"`
	From             string                      `json:"from"`
	To               string                      `json:"to"`
	TotalsByCurrency []CurrencyBalanceSummaryDTO `json:"totalsByCurrency"`
	TotalOpeningIDR  float64                     `json:"totalOpeningIdr"`
	TotalInIDR       float64                     `json:"totalInIdr"`
	TotalOutIDR      float64                     `json:"totalOutIdr"`
	TotalClosingIDR  float64                     `json:"totalClosingIdr"`
	Accounts         []AccountSummaryItemDTO     `json:"accounts"`
}

type TypeSummaryDTO struct {
	Type        string  `json:"type"`
	Count       int     `json:"count"`
	OpeningIDR  float64 `json:"openingIdr"`
	TotalInIDR  float64 `json:"totalInIdr"`
	TotalOutIDR float64 `json:"totalOutIdr"`
	ClosingIDR  float64 `json:"closingIdr"`
}

type BankSummaryGroupDTO struct {
	BankID           *uuid.UUID                  `json:"bankId,omitempty"`
	BankName         string                      `json:"bankName"`
	AccountCount     int                         `json:"accountCount"`
	TotalsByCurrency []CurrencyBalanceSummaryDTO `json:"totalsByCurrency"`
	TotalOpeningIDR  float64                     `json:"totalOpeningIdr"`
	TotalInIDR       float64                     `json:"totalInIdr"`
	TotalOutIDR      float64                     `json:"totalOutIdr"`
	TotalClosingIDR  float64                     `json:"totalClosingIdr"`
}

type OverviewSummaryDTO struct {
	From            string                      `json:"from"`
	To              string                      `json:"to"`
	GroupBy         string                      `json:"groupBy"`
	TotalOpeningIDR float64                     `json:"totalOpeningIdr"`
	TotalInIDR      float64                     `json:"totalInIdr"`
	TotalOutIDR     float64                     `json:"totalOutIdr"`
	TotalClosingIDR float64                     `json:"totalClosingIdr"`
	ByCurrency      []CurrencyBalanceSummaryDTO `json:"byCurrency"`
	ByType          []TypeSummaryDTO            `json:"byType"`
	ByBank          []BankSummaryGroupDTO       `json:"byBank"`
	ByAccount       []AccountSummaryItemDTO     `json:"byAccount"`
}

func prevDayStr(dateStr string) string {
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return dateStr
	}
	return t.AddDate(0, 0, -1).Format("2006-01-02")
}

func normalizeRange(from, to string) (string, string, error) {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			return "", "", apperrors.NewBadRequest("from harus format YYYY-MM-DD")
		}
	}
	if to != "" {
		if _, err := time.Parse("2006-01-02", to); err != nil {
			return "", "", apperrors.NewBadRequest("to harus format YYYY-MM-DD")
		}
	}
	if from != "" && to != "" && from > to {
		return "", "", apperrors.NewBadRequest("from tidak boleh setelah to")
	}
	return from, to, nil
}

func fcVal(fc, idr float64, acctCurrency string) float64 {
	if acctCurrency == "" || acctCurrency == "IDR" {
		return idr
	}
	if fc != 0 {
		return fc
	}
	return idr
}

func buildAccountSummaryItem(a domain.BankAccount, glInfo domain.GLAccountInfo, openTotals, periodTotals domain.GLAccountTotals, mutationCount int) AccountSummaryItemDTO {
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

	openIDR := round2(openTotals.TotalDebit - openTotals.TotalCredit)
	inIDR := round2(periodTotals.TotalDebit)
	outIDR := round2(periodTotals.TotalCredit)
	closeIDR := round2(openIDR + inIDR - outIDR)

	var openFC, inFC, outFC, closeFC float64
	if curr == "IDR" {
		openFC, inFC, outFC, closeFC = openIDR, inIDR, outIDR, closeIDR
	} else {
		openFC = round2(openTotals.DebitFC - openTotals.CreditFC)
		inFC = round2(periodTotals.DebitFC)
		outFC = round2(periodTotals.CreditFC)
		closeFC = round2(openFC + inFC - outFC)
	}

	avail := 0.0
	if typ == "credit_card" && a.CreditLimit > 0 {
		avail = round2(a.CreditLimit + closeIDR)
	}

	return AccountSummaryItemDTO{
		AccountID:      a.ID,
		Type:           typ,
		BankID:         a.BankID,
		BankName:       a.BankName,
		Code:           a.Code,
		Name:           name,
		AccountNumber:  a.AccountNumber,
		Currency:       curr,
		VoucherPrefix:  a.VoucherPrefix,
		GLAccountCode:  glInfo.Code,
		CreditLimit:    a.CreditLimit,
		AvailableLimit: avail,
		OpeningFC:      openFC,
		TotalInFC:      inFC,
		TotalOutFC:     outFC,
		ClosingFC:      closeFC,
		OpeningIDR:     openIDR,
		TotalInIDR:     inIDR,
		TotalOutIDR:    outIDR,
		ClosingIDR:     closeIDR,
		MutationCount:  mutationCount,
	}
}

func (uc *bankingUseCase) GetAccountMutations(ctx context.Context, id uuid.UUID, from, to string) ([]AccountMutationDTO, error) {
	sum, err := uc.GetAccountSummary(ctx, id, from, to)
	if err != nil {
		return nil, err
	}
	return sum.Mutations, nil
}

func (uc *bankingUseCase) GetAccountSummary(ctx context.Context, id uuid.UUID, from, to string) (*AccountSummaryDTO, error) {
	from, to, err := normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	a, err := uc.repo.GetBankAccountByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Rekening tidak ditemukan")
	}

	curr := a.Currency
	if curr == "" {
		curr = "IDR"
	}

	var glInfo domain.GLAccountInfo
	var openTotals, periodTotals domain.GLAccountTotals
	var rawLines []domain.GLMutationLine

	if a.LinkedGLAccountID != nil {
		glIDs := []uuid.UUID{*a.LinkedGLAccountID}
		infos, err := uc.repo.GetGLAccountsByIDs(ctx, glIDs)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat akun GL")
		}
		glInfo = infos[*a.LinkedGLAccountID]

		if from != "" {
			openMap, err := uc.repo.SumPostedByGLAccountIDs(ctx, glIDs, "", prevDayStr(from))
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal menghitung saldo awal rekening")
			}
			openTotals = openMap[*a.LinkedGLAccountID]
		}
		periodMap, err := uc.repo.SumPostedByGLAccountIDs(ctx, glIDs, from, to)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menghitung mutasi rekening")
		}
		periodTotals = periodMap[*a.LinkedGLAccountID]

		rawLines, err = uc.repo.ListGLMutations(ctx, glIDs, from, to)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat detail mutasi rekening")
		}
	}

	item := buildAccountSummaryItem(*a, glInfo, openTotals, periodTotals, len(rawLines))
	runningIDR := item.OpeningIDR
	runningFC := item.OpeningFC

	breakdownMap := make(map[string]*SummaryBreakdownDTO)
	trendMap := make(map[string]*MonthlyCashTrendDTO)
	mutations := make([]AccountMutationDTO, 0, len(rawLines))

	for _, l := range rawLines {
		inIDR := round2(l.Debit)
		outIDR := round2(l.Credit)
		inFC := round2(fcVal(l.DebitFC, l.Debit, curr))
		outFC := round2(fcVal(l.CreditFC, l.Credit, curr))

		runningIDR = round2(runningIDR + inIDR - outIDR)
		runningFC = round2(runningFC + inFC - outFC)

		rate := l.ExchangeRate
		if rate <= 0 {
			rate = 1
		}
		lineCurr := l.Currency
		if lineCurr == "" {
			lineCurr = curr
		}

		mutations = append(mutations, AccountMutationDTO{
			JournalEntryID: l.JournalEntryID,
			Date:           l.Date,
			EntryNumber:    l.EntryNumber,
			JournalType:    l.JournalType,
			Memo:           l.Memo,
			Description:    l.Description,
			SourceDoc:      l.SourceDoc,
			SourceType:     l.SourceType,
			SourceID:       l.SourceID,
			Currency:       lineCurr,
			ExchangeRate:   rate,
			InflowFC:       inFC,
			OutflowFC:      outFC,
			BalanceFC:      runningFC,
			InflowIDR:      inIDR,
			OutflowIDR:     outIDR,
			BalanceIDR:     runningIDR,
			PartyType:      l.PartyType,
			PartyID:        l.PartyID,
			PartyName:      l.PartyName,
		})

		src := l.SourceType
		if src == "" {
			src = l.JournalType
		}
		if src == "" {
			src = "manual"
		}
		b, ok := breakdownMap[src]
		if !ok {
			b = &SummaryBreakdownDTO{SourceType: src}
			breakdownMap[src] = b
		}
		b.Count++
		b.TotalInFC = round2(b.TotalInFC + inFC)
		b.TotalOutFC = round2(b.TotalOutFC + outFC)
		b.TotalInIDR = round2(b.TotalInIDR + inIDR)
		b.TotalOutIDR = round2(b.TotalOutIDR + outIDR)

		if len(l.Date) >= 7 {
			mo := l.Date[:7]
			tr, ok := trendMap[mo]
			if !ok {
				tr = &MonthlyCashTrendDTO{Month: mo}
				trendMap[mo] = tr
			}
			tr.InFC = round2(tr.InFC + inFC)
			tr.OutFC = round2(tr.OutFC + outFC)
			tr.InIDR = round2(tr.InIDR + inIDR)
			tr.OutIDR = round2(tr.OutIDR + outIDR)
		}
	}

	breakdowns := make([]SummaryBreakdownDTO, 0, len(breakdownMap))
	for _, b := range breakdownMap {
		breakdowns = append(breakdowns, *b)
	}
	sort.Slice(breakdowns, func(i, j int) bool { return breakdowns[i].SourceType < breakdowns[j].SourceType })

	trends := make([]MonthlyCashTrendDTO, 0, len(trendMap))
	for _, tr := range trendMap {
		trends = append(trends, *tr)
	}
	sort.Slice(trends, func(i, j int) bool { return trends[i].Month < trends[j].Month })

	return &AccountSummaryDTO{
		AccountSummaryItemDTO: item,
		From:                  from,
		To:                    to,
		BreakdownBySource:     breakdowns,
		MonthlyTrend:          trends,
		Mutations:             mutations,
	}, nil
}

func (uc *bankingUseCase) buildAllAccountItems(ctx context.Context, accounts []domain.BankAccount, from, to string) ([]AccountSummaryItemDTO, error) {
	glIDs := make([]uuid.UUID, 0, len(accounts))
	for _, a := range accounts {
		if a.LinkedGLAccountID != nil {
			glIDs = append(glIDs, *a.LinkedGLAccountID)
		}
	}
	infos, err := uc.repo.GetGLAccountsByIDs(ctx, glIDs)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat akun GL")
	}
	var openMap map[uuid.UUID]domain.GLAccountTotals
	if from != "" {
		openMap, err = uc.repo.SumPostedByGLAccountIDs(ctx, glIDs, "", prevDayStr(from))
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menghitung saldo awal")
		}
	}
	periodMap, err := uc.repo.SumPostedByGLAccountIDs(ctx, glIDs, from, to)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menghitung mutasi rekening")
	}

	items := make([]AccountSummaryItemDTO, 0, len(accounts))
	for _, a := range accounts {
		var glInfo domain.GLAccountInfo
		var openT, periodT domain.GLAccountTotals
		if a.LinkedGLAccountID != nil {
			glInfo = infos[*a.LinkedGLAccountID]
			if openMap != nil {
				openT = openMap[*a.LinkedGLAccountID]
			}
			periodT = periodMap[*a.LinkedGLAccountID]
		}
		items = append(items, buildAccountSummaryItem(a, glInfo, openT, periodT, int(periodT.LineCount)))
	}
	return items, nil
}

func aggregateByCurrency(items []AccountSummaryItemDTO) []CurrencyBalanceSummaryDTO {
	byCurr := make(map[string]*CurrencyBalanceSummaryDTO)
	for _, it := range items {
		c, ok := byCurr[it.Currency]
		if !ok {
			c = &CurrencyBalanceSummaryDTO{Currency: it.Currency}
			byCurr[it.Currency] = c
		}
		c.OpeningFC = round2(c.OpeningFC + it.OpeningFC)
		c.TotalInFC = round2(c.TotalInFC + it.TotalInFC)
		c.TotalOutFC = round2(c.TotalOutFC + it.TotalOutFC)
		c.ClosingFC = round2(c.ClosingFC + it.ClosingFC)
		c.OpeningIDR = round2(c.OpeningIDR + it.OpeningIDR)
		c.TotalInIDR = round2(c.TotalInIDR + it.TotalInIDR)
		c.TotalOutIDR = round2(c.TotalOutIDR + it.TotalOutIDR)
		c.ClosingIDR = round2(c.ClosingIDR + it.ClosingIDR)
	}
	out := make([]CurrencyBalanceSummaryDTO, 0, len(byCurr))
	for _, v := range byCurr {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

func (uc *bankingUseCase) GetBankSummary(ctx context.Context, bankID uuid.UUID, from, to string) (*BankSummaryDTO, error) {
	from, to, err := normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	bank, err := uc.repo.GetBankByID(ctx, bankID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat master bank")
	}
	if bank == nil {
		return nil, apperrors.NewNotFound("Bank tidak ditemukan")
	}
	all, err := uc.repo.ListAllBankAccounts(ctx, false)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat rekening")
	}
	filtered := make([]domain.BankAccount, 0)
	for _, a := range all {
		if a.BankID != nil && *a.BankID == bankID {
			filtered = append(filtered, a)
		}
	}
	items, err := uc.buildAllAccountItems(ctx, filtered, from, to)
	if err != nil {
		return nil, err
	}
	var openIDR, inIDR, outIDR, closeIDR float64
	for _, it := range items {
		openIDR += it.OpeningIDR
		inIDR += it.TotalInIDR
		outIDR += it.TotalOutIDR
		closeIDR += it.ClosingIDR
	}
	return &BankSummaryDTO{
		BankID:           bank.ID,
		BankCode:         bank.Code,
		BankName:         bank.Name,
		From:             from,
		To:               to,
		TotalsByCurrency: aggregateByCurrency(items),
		TotalOpeningIDR:  round2(openIDR),
		TotalInIDR:       round2(inIDR),
		TotalOutIDR:      round2(outIDR),
		TotalClosingIDR:  round2(closeIDR),
		Accounts:         items,
	}, nil
}

func (uc *bankingUseCase) GetOverviewSummary(ctx context.Context, from, to, groupBy string) (*OverviewSummaryDTO, error) {
	from, to, err := normalizeRange(from, to)
	if err != nil {
		return nil, err
	}
	if groupBy == "" {
		groupBy = "account"
	}
	all, err := uc.repo.ListAllBankAccounts(ctx, false)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar rekening")
	}
	items, err := uc.buildAllAccountItems(ctx, all, from, to)
	if err != nil {
		return nil, err
	}

	var totOpen, totIn, totOut, totClose float64
	byTypeMap := make(map[string]*TypeSummaryDTO)
	type bankKey struct {
		id   string
		name string
	}
	byBankItems := make(map[bankKey][]AccountSummaryItemDTO)
	byBankIDRef := make(map[bankKey]*uuid.UUID)

	for _, it := range items {
		totOpen += it.OpeningIDR
		totIn += it.TotalInIDR
		totOut += it.TotalOutIDR
		totClose += it.ClosingIDR

		ts, ok := byTypeMap[it.Type]
		if !ok {
			ts = &TypeSummaryDTO{Type: it.Type}
			byTypeMap[it.Type] = ts
		}
		ts.Count++
		ts.OpeningIDR = round2(ts.OpeningIDR + it.OpeningIDR)
		ts.TotalInIDR = round2(ts.TotalInIDR + it.TotalInIDR)
		ts.TotalOutIDR = round2(ts.TotalOutIDR + it.TotalOutIDR)
		ts.ClosingIDR = round2(ts.ClosingIDR + it.ClosingIDR)

		bName := it.BankName
		if bName == "" {
			if it.Type == "cash" {
				bName = "Kas Tunai"
			} else {
				bName = "Tanpa Bank"
			}
		}
		var bKey bankKey
		if it.BankID != nil {
			bKey = bankKey{id: it.BankID.String(), name: bName}
		} else {
			bKey = bankKey{id: "none:" + bName, name: bName}
		}
		byBankItems[bKey] = append(byBankItems[bKey], it)
		byBankIDRef[bKey] = it.BankID
	}

	byType := make([]TypeSummaryDTO, 0, len(byTypeMap))
	for _, v := range byTypeMap {
		byType = append(byType, *v)
	}
	sort.Slice(byType, func(i, j int) bool { return byType[i].Type < byType[j].Type })

	byBank := make([]BankSummaryGroupDTO, 0, len(byBankItems))
	for k, grp := range byBankItems {
		var o, in, out, cl float64
		for _, it := range grp {
			o += it.OpeningIDR
			in += it.TotalInIDR
			out += it.TotalOutIDR
			cl += it.ClosingIDR
		}
		byBank = append(byBank, BankSummaryGroupDTO{
			BankID:           byBankIDRef[k],
			BankName:         k.name,
			AccountCount:     len(grp),
			TotalsByCurrency: aggregateByCurrency(grp),
			TotalOpeningIDR:  round2(o),
			TotalInIDR:       round2(in),
			TotalOutIDR:      round2(out),
			TotalClosingIDR:  round2(cl),
		})
	}
	sort.Slice(byBank, func(i, j int) bool { return byBank[i].BankName < byBank[j].BankName })

	return &OverviewSummaryDTO{
		From:            from,
		To:              to,
		GroupBy:         groupBy,
		TotalOpeningIDR: round2(totOpen),
		TotalInIDR:      round2(totIn),
		TotalOutIDR:     round2(totOut),
		TotalClosingIDR: round2(totClose),
		ByCurrency:      aggregateByCurrency(items),
		ByType:          byType,
		ByBank:          byBank,
		ByAccount:       items,
	}, nil
}
