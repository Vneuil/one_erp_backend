package application

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/assets/domain"
	"github.com/google/uuid"
)

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func monthIndex(ym string) (int, error) {
	parts := strings.Split(ym, "-")
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid YYYY-MM: %s", ym)
	}
	y, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || m < 1 || m > 12 {
		return 0, fmt.Errorf("invalid YYYY-MM: %s", ym)
	}
	return y*12 + (m - 1), nil
}

func ymFromIndex(idx int) string {
	y := idx / 12
	m := idx%12 + 1
	return fmt.Sprintf("%04d-%02d", y, m)
}

func frequencyMultiplier(freq string) int {
	switch freq {
	case domain.FrequencyQuarterly:
		return 3
	case domain.FrequencyAnnually:
		return 12
	default:
		return 1
	}
}

func effectiveBookForAsset(a domain.FixedAsset, book *domain.AssetDepreciationBook) domain.AssetDepreciationBook {
	if book != nil {
		b := *book
		if b.DepreciationMethod == "" {
			b.DepreciationMethod = domain.MethodStraightLine
		}
		if b.DepreciationFrequency == "" {
			b.DepreciationFrequency = domain.FrequencyMonthly
		}
		if b.DepreciationStartDate == "" {
			b.DepreciationStartDate = a.PurchaseDate
		}
		if b.ResidualValueBasis == "" {
			if b.ResidualValue > 0 {
				b.ResidualValueBasis = domain.ResidualBasisEstimatedResale
			} else {
				b.ResidualValueBasis = domain.ResidualBasisZeroValue
			}
		}
		return b
	}
	months := a.UsefulLifeYears * 12
	return domain.AssetDepreciationBook{
		AssetID:               a.ID,
		BookType:              domain.BookTypeCommercial,
		DepreciationMethod:    domain.MethodStraightLine,
		UsefulLifeMonths:      months,
		ResidualValue:         0,
		ResidualValueBasis:    domain.ResidualBasisZeroValue,
		DepreciationStartDate: a.PurchaseDate,
		DepreciationFrequency: domain.FrequencyMonthly,
		PostToGL:              true,
		CurrentBookValue:      a.PurchasePrice,
	}
}

type policySegment struct {
	fromIdx        int
	residualValue  float64
	usefulLifeMos  int
	frequency      string
	monthlyCharge  float64
	reassessmentID *uuid.UUID
}

// buildPolicySegments constructs chronological Straight-Line segments from the
// asset's start month through any approved reassessments. Historical postings
// before each reassessment's effective month determine the carrying amount for
// prospective recalculation.
func buildPolicySegments(
	a domain.FixedAsset,
	book domain.AssetDepreciationBook,
	postings []domain.DepreciationPosting,
	approvedReassessments []domain.AssetReassessment,
) ([]policySegment, error) {
	if len(book.DepreciationStartDate) < 7 {
		return nil, fmt.Errorf("invalid depreciation start date")
	}
	startIdx, err := monthIndex(book.DepreciationStartDate[:7])
	if err != nil {
		return nil, err
	}

	sorted := append([]domain.AssetReassessment(nil), approvedReassessments...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].EffectiveDate != sorted[j].EffectiveDate {
			return sorted[i].EffectiveDate < sorted[j].EffectiveDate
		}
		return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
	})

	initResidual := book.ResidualValue
	initLife := book.UsefulLifeMonths
	initFreq := book.DepreciationFrequency
	if len(sorted) > 0 {
		initResidual = sorted[0].OldResidualValue
		initLife = sorted[0].OldUsefulLifeMonths
		if sorted[0].OldDepreciationFrequency != "" {
			initFreq = sorted[0].OldDepreciationFrequency
		}
	}
	if initLife <= 0 {
		return nil, fmt.Errorf("useful life must be positive")
	}

	initMonthly := 0.0
	if a.PurchasePrice > initResidual {
		initMonthly = round2((a.PurchasePrice - initResidual) / float64(initLife))
	}

	segments := []policySegment{
		{
			fromIdx:       startIdx,
			residualValue: initResidual,
			usefulLifeMos: initLife,
			frequency:     initFreq,
			monthlyCharge: initMonthly,
		},
	}

	for i := range sorted {
		r := sorted[i]
		if len(r.EffectiveDate) < 7 {
			continue
		}
		effIdx, err := monthIndex(r.EffectiveDate[:7])
		if err != nil {
			continue
		}
		effYM := ymFromIndex(effIdx)
		var accumBefore float64
		for _, p := range postings {
			if p.Period < effYM {
				accumBefore += p.Amount
			}
		}
		nbvEff := round2(a.PurchasePrice - accumBefore)
		elapsed := effIdx - startIdx
		if elapsed < 0 {
			elapsed = 0
		}
		remMonths := r.NewUsefulLifeMonths - elapsed
		if remMonths < 1 {
			remMonths = 1
		}
		newMonthly := 0.0
		if nbvEff > r.NewResidualValue {
			newMonthly = round2((nbvEff - r.NewResidualValue) / float64(remMonths))
		}
		freq := r.NewDepreciationFrequency
		if freq == "" {
			freq = initFreq
		}
		rid := r.ID
		segments = append(segments, policySegment{
			fromIdx:        effIdx,
			residualValue:  r.NewResidualValue,
			usefulLifeMos:  r.NewUsefulLifeMonths,
			frequency:      freq,
			monthlyCharge:  newMonthly,
			reassessmentID: &rid,
		})
	}
	return segments, nil
}

func segmentForMonth(segments []policySegment, mIdx int) policySegment {
	active := segments[0]
	for _, s := range segments[1:] {
		if mIdx >= s.fromIdx {
			active = s
		} else {
			break
		}
	}
	return active
}

func isPeriodMatchForFrequency(mIdx int, endIdx int, freq string) bool {
	if mIdx == endIdx {
		return true
	}
	switch freq {
	case domain.FrequencyQuarterly:
		return mIdx%3 == 2
	case domain.FrequencyAnnually:
		return mIdx%12 == 11
	default:
		return true
	}
}

func periodWindowStart(mIdx int, freq string) int {
	switch freq {
	case domain.FrequencyQuarterly:
		return mIdx - (mIdx % 3)
	case domain.FrequencyAnnually:
		return mIdx - (mIdx % 12)
	default:
		return mIdx
	}
}

// eligiblePostingPeriods returns YYYY-MM periods from startIdx up to min(endIdx, limitIdx)
// that align with each active segment's depreciation frequency.
func eligiblePostingPeriods(startIdx int, limitIdx int, segments []policySegment) []string {
	var out []string
	maxEnd := startIdx + segments[len(segments)-1].usefulLifeMos - 1
	if limitIdx < maxEnd {
		maxEnd = limitIdx
	}
	for mIdx := startIdx; mIdx <= maxEnd; mIdx++ {
		seg := segmentForMonth(segments, mIdx)
		segEnd := startIdx + seg.usefulLifeMos - 1
		if mIdx > segEnd {
			continue
		}
		if isPeriodMatchForFrequency(mIdx, segEnd, seg.frequency) {
			out = append(out, ymFromIndex(mIdx))
		}
	}
	return out
}

// computePeriodCharge calculates the charge for periodYM across all unposted
// months in that period's frequency window, applying the ResidualValue floor guard.
func computePeriodCharge(
	cost float64,
	startIdx int,
	periodYM string,
	segments []policySegment,
	postedPeriods map[string]bool,
	accumSoFar float64,
) (amount float64, seg policySegment, ok bool) {
	pIdx, err := monthIndex(periodYM)
	if err != nil {
		return 0, policySegment{}, false
	}
	seg = segmentForMonth(segments, pIdx)
	segEnd := startIdx + seg.usefulLifeMos - 1
	if pIdx < startIdx || pIdx > segEnd {
		return 0, seg, false
	}
	if !isPeriodMatchForFrequency(pIdx, segEnd, seg.frequency) {
		return 0, seg, false
	}

	winStart := periodWindowStart(pIdx, seg.frequency)
	if winStart < startIdx {
		winStart = startIdx
	}

	var rawCharge float64
	for m := winStart; m <= pIdx; m++ {
		mYM := ymFromIndex(m)
		if postedPeriods[mYM] {
			continue
		}
		mSeg := segmentForMonth(segments, m)
		rawCharge += mSeg.monthlyCharge
	}
	rawCharge = round2(rawCharge)

	maxAccumulated := math.Max(0, cost-seg.residualValue)
	remaining := round2(maxAccumulated - accumSoFar)
	if remaining <= 0.005 || rawCharge <= 0 {
		return 0, seg, false
	}
	return round2(math.Min(rawCharge, remaining)), seg, true
}

func currentRatesForBook(
	a domain.FixedAsset,
	b domain.AssetDepreciationBook,
	postings []domain.DepreciationPosting,
	approvedReassessments []domain.AssetReassessment,
) (monthly float64, periodic float64) {
	if a.Status == "Disposed" || a.PurchasePrice <= 0 || b.UsefulLifeMonths <= 0 {
		return 0, 0
	}
	segs, err := buildPolicySegments(a, b, postings, approvedReassessments)
	if err != nil || len(segs) == 0 {
		return 0, 0
	}
	active := segs[len(segs)-1]
	var accum float64
	for _, p := range postings {
		accum += p.Amount
	}
	if round2(a.PurchasePrice-accum) <= active.residualValue+0.005 {
		return 0, 0
	}
	monthly = active.monthlyCharge
	periodic = round2(monthly * float64(frequencyMultiplier(active.frequency)))
	return monthly, periodic
}

// SimulateReassessmentMath computes before/after depreciation impact for a proposed reassessment.
func SimulateReassessmentMath(
	a domain.FixedAsset,
	b domain.AssetDepreciationBook,
	postings []domain.DepreciationPosting,
	approvedReassessments []domain.AssetReassessment,
	effectiveDate string,
	newResidual float64,
	newUsefulLifeMonths int,
	newFrequency string,
) (ReassessmentSimulationDTO, error) {
	startIdx, err := monthIndex(b.DepreciationStartDate[:7])
	if err != nil {
		return ReassessmentSimulationDTO{}, err
	}
	effIdx, err := monthIndex(effectiveDate[:7])
	if err != nil {
		return ReassessmentSimulationDTO{}, err
	}
	effYM := ymFromIndex(effIdx)

	var accumBefore float64
	for _, p := range postings {
		if p.Period < effYM {
			accumBefore += p.Amount
		}
	}
	accumBefore = round2(accumBefore)
	nbvEff := round2(a.PurchasePrice - accumBefore)

	oldMonthly, oldPeriodic := currentRatesForBook(a, b, postings, approvedReassessments)

	elapsed := effIdx - startIdx
	if elapsed < 0 {
		elapsed = 0
	}
	remainingMonths := newUsefulLifeMonths - elapsed
	if remainingMonths < 1 {
		remainingMonths = 1
	}

	paused := nbvEff <= newResidual
	newMonthly := 0.0
	if !paused {
		newMonthly = round2((nbvEff - newResidual) / float64(remainingMonths))
	}
	if newFrequency == "" {
		newFrequency = b.DepreciationFrequency
	}
	newPeriodic := round2(newMonthly * float64(frequencyMultiplier(newFrequency)))

	return ReassessmentSimulationDTO{
		AssetID:                 a.ID,
		BookType:                b.BookType,
		EffectiveDate:           effectiveDate,
		AcquisitionCost:         a.PurchasePrice,
		AccumulatedBefore:       accumBefore,
		NBVAtEffectiveDate:      nbvEff,
		OldResidualValue:        b.ResidualValue,
		NewResidualValue:        newResidual,
		OldUsefulLifeMonths:     b.UsefulLifeMonths,
		NewUsefulLifeMonths:     newUsefulLifeMonths,
		RemainingMonths:         remainingMonths,
		OldFrequency:            b.DepreciationFrequency,
		NewFrequency:            newFrequency,
		OldMonthlyDepreciation:  oldMonthly,
		NewMonthlyDepreciation:  newMonthly,
		OldPeriodicDepreciation: oldPeriodic,
		NewPeriodicDepreciation: newPeriodic,
		PausedByResidualFloor:   paused,
	}, nil
}

// GenerateDepreciationSchedule produces the complete timeline (historical posted
// entries followed by projected future entries) up to the asset's end of life.
func GenerateDepreciationSchedule(
	a domain.FixedAsset,
	b domain.AssetDepreciationBook,
	postings []domain.DepreciationPosting,
	approvedReassessments []domain.AssetReassessment,
) ([]DepreciationScheduleItemDTO, error) {
	if a.PurchasePrice <= 0 || b.UsefulLifeMonths <= 0 || len(b.DepreciationStartDate) < 7 {
		return []DepreciationScheduleItemDTO{}, nil
	}
	startIdx, err := monthIndex(b.DepreciationStartDate[:7])
	if err != nil {
		return nil, err
	}
	segs, err := buildPolicySegments(a, b, postings, approvedReassessments)
	if err != nil {
		return nil, err
	}

	postedByPeriod := make(map[string]domain.DepreciationPosting, len(postings))
	postedSet := make(map[string]bool, len(postings))
	for _, p := range postings {
		postedByPeriod[p.Period] = p
		postedSet[p.Period] = true
	}

	maxEndIdx := startIdx + segs[len(segs)-1].usefulLifeMos - 1
	if a.Status == "Disposed" && len(a.DisposedAt) >= 7 {
		if dIdx, err := monthIndex(a.DisposedAt[:7]); err == nil && dIdx < maxEndIdx {
			maxEndIdx = dIdx
		}
	}

	// Build simulated postings incrementally so future reassessments (if any) or
	// future periods track accurate cumulative amounts.
	var items []DepreciationScheduleItemDTO
	var accum float64
	simPosted := make(map[string]bool, len(postedSet))
	for k, v := range postedSet {
		simPosted[k] = v
	}

	// Collect union of posted periods and eligible scheduled periods in order.
	periodMap := map[string]bool{}
	for _, p := range postings {
		periodMap[p.Period] = true
	}
	for _, p := range eligiblePostingPeriods(startIdx, maxEndIdx, segs) {
		periodMap[p] = true
	}
	periods := make([]string, 0, len(periodMap))
	for p := range periodMap {
		periods = append(periods, p)
	}
	sort.Strings(periods)

	for _, ym := range periods {
		if p, ok := postedByPeriod[ym]; ok {
			accum = round2(accum + p.Amount)
			items = append(items, DepreciationScheduleItemDTO{
				Period:           ym,
				Status:           "posted",
				Amount:           p.Amount,
				Accumulated:      accum,
				BookValue:        round2(a.PurchasePrice - accum),
				ResidualValue:    p.ResidualValueSnapshot,
				UsefulLifeMonths: p.UsefulLifeMonthsSnapshot,
				Frequency:        p.Frequency,
				ReassessmentID:   p.ReassessmentID,
				JournalSourceDoc: p.JournalSourceDoc,
			})
			continue
		}
		if a.Status == "Disposed" {
			continue
		}
		pIdx, err := monthIndex(ym)
		if err != nil {
			continue
		}
		seg := segmentForMonth(segs, pIdx)
		amt, _, canCharge := computePeriodCharge(a.PurchasePrice, startIdx, ym, segs, simPosted, accum)
		status := "scheduled"
		if !canCharge {
			status = "paused"
		}
		accum = round2(accum + amt)
		simPosted[ym] = true
		items = append(items, DepreciationScheduleItemDTO{
			Period:           ym,
			Status:           status,
			Amount:           amt,
			Accumulated:      accum,
			BookValue:        round2(a.PurchasePrice - accum),
			ResidualValue:    seg.residualValue,
			UsefulLifeMonths: seg.usefulLifeMos,
			Frequency:        seg.frequency,
			ReassessmentID:   seg.reassessmentID,
		})
	}
	return items, nil
}

// depreciable reports whether an asset takes part in depreciation for the
// given book and returns its start month index and current monthly charge.
func depreciable(a domain.FixedAsset, book domain.AssetDepreciationBook, postings []domain.DepreciationPosting, approvedReassessments []domain.AssetReassessment) (start time.Time, monthly float64, ok bool) {
	if a.Status == "Disposed" || book.UsefulLifeMonths <= 0 || a.PurchasePrice <= 0 {
		return time.Time{}, 0, false
	}
	t, err := time.Parse("2006-01-02", book.DepreciationStartDate)
	if err != nil {
		return time.Time{}, 0, false
	}
	m, _ := currentRatesForBook(a, book, postings, approvedReassessments)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC), m, true
}
