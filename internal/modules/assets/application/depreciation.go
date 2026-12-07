package application

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

const periodLayout = "2006-01"

type DepreciationPostedItemDTO struct {
	AssetID   uuid.UUID `json:"assetId"`
	AssetCode string    `json:"assetCode"`
	Name      string    `json:"name"`
	BookType  string    `json:"bookType"`
	Period    string    `json:"period"`
	Amount    float64   `json:"amount"`
}

type DepreciationPostResultDTO struct {
	BookType    string                      `json:"bookType"`
	Period      string                      `json:"period"`
	PostedCount int                         `json:"postedCount"`
	TotalAmount float64                     `json:"totalAmount"`
	AlreadyDone int                         `json:"alreadyPosted"`
	Items       []DepreciationPostedItemDTO `json:"items"`
}

type DepreciationReportLineDTO struct {
	AssetID               uuid.UUID `json:"assetId"`
	AssetCode             string    `json:"assetCode"`
	Name                  string    `json:"name"`
	Category              string    `json:"category"`
	PurchaseDate          string    `json:"purchaseDate"`
	Status                string    `json:"status"`
	BookType              string    `json:"bookType"`
	Cost                  float64   `json:"cost"`
	ResidualValue         float64   `json:"residualValue"`
	DepreciableBase       float64   `json:"depreciableBase"`
	UsefulLifeYears       int       `json:"usefulLifeYears"`
	UsefulLifeMonths      int       `json:"usefulLifeMonths"`
	DepreciationMethod    string    `json:"depreciationMethod"`
	DepreciationFrequency string    `json:"depreciationFrequency"`
	DepreciationStartDate string    `json:"depreciationStartDate"`
	MonthlyDepr           float64   `json:"monthlyDepreciation"`
	PeriodicDepr          float64   `json:"periodicDepreciation"`
	PostedInPeriod        float64   `json:"postedInPeriod"`
	AccumulatedPosted     float64   `json:"accumulatedPosted"`
	BookValue             float64   `json:"bookValue"`
	// UnpostedMonths counts eligible unposted periods from start up to the report period.
	UnpostedMonths  int `json:"unpostedMonths"`
	UnpostedPeriods int `json:"unpostedPeriods"`
}

type DepreciationReportDTO struct {
	BookType           string                      `json:"bookType"`
	Period             string                      `json:"period"`
	Lines              []DepreciationReportLineDTO `json:"lines"`
	TotalCost          float64                     `json:"totalCost"`
	TotalResidualValue float64                     `json:"totalResidualValue"`
	TotalPostedPeriod  float64                     `json:"totalPostedInPeriod"`
	TotalAccumulated   float64                     `json:"totalAccumulated"`
	TotalBookValue     float64                     `json:"totalBookValue"`
}

func normalizeBookType(bookType string) (string, error) {
	b := strings.ToLower(strings.TrimSpace(bookType))
	if b == "" {
		return domain.BookTypeCommercial, nil
	}
	if b != domain.BookTypeCommercial && b != domain.BookTypeFiscal {
		return "", apperrors.NewBadRequest("bookType must be commercial or fiscal")
	}
	return b, nil
}

func resolvePeriod(period string) (string, error) {
	current := time.Now().Format(periodLayout)
	if period == "" {
		return current, nil
	}
	if _, err := time.Parse(periodLayout, period); err != nil {
		return "", apperrors.NewBadRequest("period must be YYYY-MM")
	}
	return period, nil
}

// entryDate is the last day of the period, capped at today so a posting for
// the running month is not dated in the future.
func entryDate(period string) string {
	m, _ := time.Parse(periodLayout, period)
	end := m.AddDate(0, 1, -1).Format("2006-01-02")
	if today := time.Now().Format("2006-01-02"); end > today {
		return today
	}
	return end
}

func groupPostingsByAsset(ps []domain.DepreciationPosting) map[uuid.UUID][]domain.DepreciationPosting {
	out := make(map[uuid.UUID][]domain.DepreciationPosting)
	for _, p := range ps {
		out[p.AssetID] = append(out[p.AssetID], p)
	}
	for id := range out {
		sort.Slice(out[id], func(i, j int) bool {
			return out[id][i].Period < out[id][j].Period
		})
	}
	return out
}

func groupBooksByAsset(books []domain.AssetDepreciationBook) map[uuid.UUID]map[string]domain.AssetDepreciationBook {
	out := make(map[uuid.UUID]map[string]domain.AssetDepreciationBook)
	for _, b := range books {
		if out[b.AssetID] == nil {
			out[b.AssetID] = make(map[string]domain.AssetDepreciationBook)
		}
		out[b.AssetID][b.BookType] = b
	}
	return out
}

func groupReassessmentsByAsset(rs []domain.AssetReassessment) map[uuid.UUID]map[string][]domain.AssetReassessment {
	out := make(map[uuid.UUID]map[string][]domain.AssetReassessment)
	for _, r := range rs {
		if out[r.AssetID] == nil {
			out[r.AssetID] = make(map[string][]domain.AssetReassessment)
		}
		out[r.AssetID][r.BookType] = append(out[r.AssetID][r.BookType], r)
	}
	return out
}

func (uc *assetsUseCase) PostDepreciation(ctx context.Context, period string, catchUp bool) (*DepreciationPostResultDTO, error) {
	return uc.PostDepreciationForBook(ctx, domain.BookTypeCommercial, period, catchUp)
}

// PostDepreciationForBook posts straight-line depreciation for the requested
// book ("commercial" or "fiscal"). Commercial posts Dr Depreciation Expense /
// Cr Accumulated Depreciation to the GL; Fiscal records non-GL memo postings.
func (uc *assetsUseCase) PostDepreciationForBook(ctx context.Context, bookType string, period string, catchUp bool) (*DepreciationPostResultDTO, error) {
	bt, err := normalizeBookType(bookType)
	if err != nil {
		return nil, err
	}
	period, err = resolvePeriod(period)
	if err != nil {
		return nil, err
	}
	if period > time.Now().Format(periodLayout) {
		return nil, apperrors.NewBadRequest("Cannot post depreciation for a future period")
	}
	if bt == domain.BookTypeCommercial && uc.ledger == nil {
		return nil, apperrors.NewInternal(fmt.Errorf("assets: ledger not configured"), "Ledger posting is not available")
	}

	assets, err := uc.repo.ListAllAssets(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list assets")
	}
	books, err := uc.repo.ListAllBooks(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load asset books")
	}
	existing, err := uc.repo.ListDepreciationPostingsByBook(ctx, nil, bt, "")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load depreciation postings")
	}
	approvedReass, err := uc.repo.ListApprovedReassessments(ctx, nil, bt)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load approved reassessments")
	}

	booksByAsset := groupBooksByAsset(books)
	postingsByAsset := groupPostingsByAsset(existing)
	reassByAsset := groupReassessmentsByAsset(approvedReass)

	endIdx, err := monthIndex(period)
	if err != nil {
		return nil, apperrors.NewBadRequest("period must be YYYY-MM")
	}

	res := &DepreciationPostResultDTO{BookType: bt, Period: period, Items: []DepreciationPostedItemDTO{}}
	sort.Slice(assets, func(i, j int) bool { return assets[i].AssetCode < assets[j].AssetCode })

	for i := range assets {
		a := &assets[i]
		if a.Status == "Disposed" || a.PurchasePrice <= 0 {
			continue
		}

		var bookPtr *domain.AssetDepreciationBook
		if m, ok := booksByAsset[a.ID]; ok {
			if b, found := m[bt]; found {
				bCopy := b
				bookPtr = &bCopy
			}
		}
		if bt == domain.BookTypeFiscal && bookPtr == nil {
			continue
		}
		book := effectiveBookForAsset(*a, bookPtr)
		if book.UsefulLifeMonths <= 0 || len(book.DepreciationStartDate) < 7 {
			continue
		}
		startIdx, err := monthIndex(book.DepreciationStartDate[:7])
		if err != nil || startIdx > endIdx {
			continue
		}

		assetPostings := postingsByAsset[a.ID]
		var assetReass []domain.AssetReassessment
		if rm := reassByAsset[a.ID]; rm != nil {
			assetReass = rm[bt]
		}
		segs, err := buildPolicySegments(*a, book, assetPostings, assetReass)
		if err != nil {
			continue
		}

		postedSet := map[string]bool{}
		var accum float64
		for _, p := range assetPostings {
			postedSet[p.Period] = true
			accum += p.Amount
		}
		accum = round2(accum)

		periods := []string{period}
		if catchUp {
			periods = eligiblePostingPeriods(startIdx, endIdx, segs)
		}

		assetPostedNow := 0
		for _, m := range periods {
			if postedSet[m] {
				res.AlreadyDone++
				continue
			}
			amt, seg, ok := computePeriodCharge(a.PurchasePrice, startIdx, m, segs, postedSet, accum)
			if !ok || amt <= 0 {
				continue
			}

			doc := ""
			if bt == domain.BookTypeCommercial && book.PostToGL {
				doc = fmt.Sprintf("depreciation:%s:%s", a.ID, m)
				desc := a.AssetCode + " " + a.Name
				if err := uc.ledger.PostEntryOn(ctx, entryDate(m), doc, "Depreciation "+m+" - "+desc, []financeApp.LedgerLine{
					{AccountCode: financeApp.AccountDepreciationExpense, Debit: amt, Description: desc},
					{AccountCode: financeApp.AccountAccumDepreciation, Credit: amt, Description: desc},
				}); err != nil {
					return res, apperrors.NewInternal(err, "Failed to post depreciation for "+a.AssetCode)
				}
			}

			p := &domain.DepreciationPosting{
				AssetID:                  a.ID,
				BookType:                 bt,
				Period:                   m,
				Frequency:                seg.frequency,
				Amount:                   amt,
				JournalSourceDoc:         doc,
				MethodSnapshot:           domain.MethodStraightLine,
				ResidualValueSnapshot:    seg.residualValue,
				UsefulLifeMonthsSnapshot: seg.usefulLifeMos,
				ReassessmentID:           seg.reassessmentID,
			}
			if err := uc.repo.CreateDepreciationPosting(ctx, p); err != nil {
				return res, apperrors.NewInternal(err, "Recorded ledger/depreciation but failed to save posting for "+a.AssetCode)
			}

			postedSet[m] = true
			accum = round2(accum + amt)
			assetPostings = append(assetPostings, *p)
			// Rebuild policy segments only if there are future approved reassessments
			if len(assetReass) > 0 {
				if nextSegs, sErr := buildPolicySegments(*a, book, assetPostings, assetReass); sErr == nil {
					segs = nextSegs
				}
			}

			assetPostedNow++
			res.PostedCount++
			res.TotalAmount += amt
			res.Items = append(res.Items, DepreciationPostedItemDTO{
				AssetID: a.ID, AssetCode: a.AssetCode, Name: a.Name, BookType: bt, Period: m, Amount: amt,
			})
		}

		if assetPostedNow > 0 && bookPtr != nil {
			bookPtr.AccumulatedDepreciation = accum
			bookPtr.CurrentBookValue = round2(math.Max(0, a.PurchasePrice-accum))
			_ = uc.repo.UpdateBook(ctx, bookPtr)
			if bt == domain.BookTypeCommercial {
				a.AccumulatedDepreciation = bookPtr.AccumulatedDepreciation
				a.CurrentBookValue = bookPtr.CurrentBookValue
				_ = uc.repo.UpdateAsset(ctx, a)
			}
		}
	}
	res.TotalAmount = round2(res.TotalAmount)
	return res, nil
}

func (uc *assetsUseCase) DepreciationReport(ctx context.Context, period string) (*DepreciationReportDTO, error) {
	return uc.DepreciationReportForBook(ctx, domain.BookTypeCommercial, period)
}

// DepreciationReportForBook builds the depreciation report for one book ("commercial" or "fiscal").
func (uc *assetsUseCase) DepreciationReportForBook(ctx context.Context, bookType string, period string) (*DepreciationReportDTO, error) {
	bt, err := normalizeBookType(bookType)
	if err != nil {
		return nil, err
	}
	period, err = resolvePeriod(period)
	if err != nil {
		return nil, err
	}
	assets, err := uc.repo.ListAllAssets(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list assets")
	}
	books, err := uc.repo.ListAllBooks(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load asset books")
	}
	postings, err := uc.repo.ListDepreciationPostingsByBook(ctx, nil, bt, "")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load depreciation postings")
	}
	approvedReass, err := uc.repo.ListApprovedReassessments(ctx, nil, bt)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load approved reassessments")
	}

	booksByAsset := groupBooksByAsset(books)
	reassByAsset := groupReassessmentsByAsset(approvedReass)

	type agg struct {
		inPeriod, accumulated float64
		postedSet             map[string]bool
		postings              []domain.DepreciationPosting
	}
	byAsset := map[uuid.UUID]*agg{}
	for _, p := range postings {
		if p.Period > period {
			continue
		}
		g := byAsset[p.AssetID]
		if g == nil {
			g = &agg{postedSet: map[string]bool{}}
			byAsset[p.AssetID] = g
		}
		g.accumulated += p.Amount
		g.postedSet[p.Period] = true
		g.postings = append(g.postings, p)
		if p.Period == period {
			g.inPeriod += p.Amount
		}
	}
	endIdx, _ := monthIndex(period)

	out := &DepreciationReportDTO{BookType: bt, Period: period, Lines: []DepreciationReportLineDTO{}}
	sort.Slice(assets, func(i, j int) bool { return assets[i].AssetCode < assets[j].AssetCode })

	for _, a := range assets {
		var bookPtr *domain.AssetDepreciationBook
		if m, ok := booksByAsset[a.ID]; ok {
			if b, found := m[bt]; found {
				bCopy := b
				bookPtr = &bCopy
			}
		}
		if bt == domain.BookTypeFiscal && bookPtr == nil {
			continue
		}
		book := effectiveBookForAsset(a, bookPtr)

		g := byAsset[a.ID]
		if g == nil {
			g = &agg{postedSet: map[string]bool{}}
		}
		var assetReass []domain.AssetReassessment
		if rm := reassByAsset[a.ID]; rm != nil {
			assetReass = rm[bt]
		}

		monthly, periodic := currentRatesForBook(a, book, g.postings, assetReass)
		line := DepreciationReportLineDTO{
			AssetID:               a.ID,
			AssetCode:             a.AssetCode,
			Name:                  a.Name,
			Category:              a.Category,
			PurchaseDate:          a.PurchaseDate,
			Status:                a.Status,
			BookType:              bt,
			Cost:                  a.PurchasePrice,
			ResidualValue:         book.ResidualValue,
			DepreciableBase:       round2(math.Max(0, a.PurchasePrice-book.ResidualValue)),
			UsefulLifeYears:       int(math.Max(1, math.Round(float64(book.UsefulLifeMonths)/12.0))),
			UsefulLifeMonths:      book.UsefulLifeMonths,
			DepreciationMethod:    book.DepreciationMethod,
			DepreciationFrequency: book.DepreciationFrequency,
			DepreciationStartDate: book.DepreciationStartDate,
			MonthlyDepr:           monthly,
			PeriodicDepr:          periodic,
			PostedInPeriod:        round2(g.inPeriod),
			AccumulatedPosted:     round2(g.accumulated),
			BookValue:             round2(a.PurchasePrice - g.accumulated),
		}

		if a.Status != "Disposed" && a.PurchasePrice > 0 && book.UsefulLifeMonths > 0 && len(book.DepreciationStartDate) >= 7 {
			if startIdx, err := monthIndex(book.DepreciationStartDate[:7]); err == nil && startIdx <= endIdx {
				if segs, err := buildPolicySegments(a, book, g.postings, assetReass); err == nil {
					eligible := eligiblePostingPeriods(startIdx, endIdx, segs)
					simAccum := round2(g.accumulated)
					simPosted := map[string]bool{}
					for k, v := range g.postedSet {
						simPosted[k] = v
					}
					unposted := 0
					for _, ep := range eligible {
						if simPosted[ep] {
							continue
						}
						amt, _, ok := computePeriodCharge(a.PurchasePrice, startIdx, ep, segs, simPosted, simAccum)
						if ok && amt > 0 {
							unposted++
							simAccum = round2(simAccum + amt)
							simPosted[ep] = true
						}
					}
					line.UnpostedMonths = unposted
					line.UnpostedPeriods = unposted
				}
			}
		}

		out.Lines = append(out.Lines, line)
		out.TotalCost += line.Cost
		out.TotalResidualValue += line.ResidualValue
		out.TotalPostedPeriod += line.PostedInPeriod
		out.TotalAccumulated += line.AccumulatedPosted
		out.TotalBookValue += line.BookValue
	}
	out.TotalCost = round2(out.TotalCost)
	out.TotalResidualValue = round2(out.TotalResidualValue)
	out.TotalPostedPeriod = round2(out.TotalPostedPeriod)
	out.TotalAccumulated = round2(out.TotalAccumulated)
	out.TotalBookValue = round2(out.TotalBookValue)
	return out, nil
}

func (uc *assetsUseCase) DepreciationComparisonReport(ctx context.Context, period string) (*DepreciationComparisonReportDTO, error) {
	period, err := resolvePeriod(period)
	if err != nil {
		return nil, err
	}
	commRep, err := uc.DepreciationReportForBook(ctx, domain.BookTypeCommercial, period)
	if err != nil {
		return nil, err
	}
	fiscRep, err := uc.DepreciationReportForBook(ctx, domain.BookTypeFiscal, period)
	if err != nil {
		return nil, err
	}

	fiscalByID := make(map[uuid.UUID]DepreciationReportLineDTO, len(fiscRep.Lines))
	for _, fl := range fiscRep.Lines {
		fiscalByID[fl.AssetID] = fl
	}

	out := &DepreciationComparisonReportDTO{
		Period: period,
		Lines:  make([]DepreciationComparisonLineDTO, 0, len(commRep.Lines)),
	}
	for _, cl := range commRep.Lines {
		fl, hasFiscal := fiscalByID[cl.AssetID]
		line := DepreciationComparisonLineDTO{
			AssetID:               cl.AssetID,
			AssetCode:             cl.AssetCode,
			Name:                  cl.Name,
			Category:              cl.Category,
			PurchaseDate:          cl.PurchaseDate,
			Status:                cl.Status,
			Cost:                  cl.Cost,
			HasFiscalBook:         hasFiscal,
			CommercialPeriod:      cl.PostedInPeriod,
			FiscalPeriod:          fl.PostedInPeriod,
			PeriodDifference:      round2(cl.PostedInPeriod - fl.PostedInPeriod),
			CommercialAccumulated: cl.AccumulatedPosted,
			FiscalAccumulated:     fl.AccumulatedPosted,
			CommercialBookValue:   cl.BookValue,
			FiscalBookValue:       fl.BookValue,
			BookValueDifference:   round2(cl.BookValue - fl.BookValue),
		}
		if !hasFiscal {
			line.FiscalBookValue = cl.Cost
			line.BookValueDifference = round2(cl.BookValue - cl.Cost)
		}
		out.Lines = append(out.Lines, line)
		out.TotalCost += line.Cost
		out.TotalCommercialPeriod += line.CommercialPeriod
		out.TotalFiscalPeriod += line.FiscalPeriod
		out.TotalCommercialAccum += line.CommercialAccumulated
		out.TotalFiscalAccum += line.FiscalAccumulated
		out.TotalCommercialBookValue += line.CommercialBookValue
		out.TotalFiscalBookValue += line.FiscalBookValue
	}
	out.TotalCost = round2(out.TotalCost)
	out.TotalCommercialPeriod = round2(out.TotalCommercialPeriod)
	out.TotalFiscalPeriod = round2(out.TotalFiscalPeriod)
	out.TotalPeriodDifference = round2(out.TotalCommercialPeriod - out.TotalFiscalPeriod)
	out.TotalCommercialAccum = round2(out.TotalCommercialAccum)
	out.TotalFiscalAccum = round2(out.TotalFiscalAccum)
	out.TotalCommercialBookValue = round2(out.TotalCommercialBookValue)
	out.TotalFiscalBookValue = round2(out.TotalFiscalBookValue)
	out.TotalBookValueDifference = round2(out.TotalCommercialBookValue - out.TotalFiscalBookValue)
	return out, nil
}

func (uc *assetsUseCase) GetDepreciationSchedule(ctx context.Context, assetID uuid.UUID, bookType string) ([]DepreciationScheduleItemDTO, error) {
	bt, err := normalizeBookType(bookType)
	if err != nil {
		return nil, err
	}
	a, err := uc.repo.GetAssetByID(ctx, assetID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get asset")
	}
	if a == nil {
		return nil, apperrors.NewNotFound("Asset not found")
	}
	bookPtr, err := uc.repo.GetBook(ctx, assetID, bt)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load depreciation book")
	}
	if bt == domain.BookTypeFiscal && bookPtr == nil {
		return []DepreciationScheduleItemDTO{}, nil
	}
	book := effectiveBookForAsset(*a, bookPtr)
	postings, err := uc.repo.ListDepreciationPostingsByBook(ctx, &assetID, bt, "")
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load depreciation postings")
	}
	approvedReass, err := uc.repo.ListApprovedReassessments(ctx, &assetID, bt)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load reassessments")
	}
	items, err := GenerateDepreciationSchedule(*a, book, postings, approvedReass)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate depreciation schedule")
	}
	return items, nil
}
