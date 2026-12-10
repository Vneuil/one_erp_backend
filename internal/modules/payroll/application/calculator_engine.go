package application

import (
	"fmt"
	"math"
	"strings"
	"time"

	hrmdomain "github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	leavedomain "github.com/divinecoid/one-backend/internal/modules/leave/domain"
	"github.com/divinecoid/one-backend/internal/modules/payroll/domain"
)

func isSickLeaveType(t string) bool {
	lower := strings.ToLower(t)
	return strings.Contains(lower, "sakit") || strings.Contains(lower, "sick")
}

// LeaveDaysInRange counts approved leave days matching predicate inside [startDate, endDate] (YYYY-MM-DD).
// When countWeekends is true (e.g. 6-day work week), Saturday is included; Sunday is always skipped.
func LeaveDaysInRange(leaves []leavedomain.LeaveRequest, startDate, endDate string, includeSaturday bool, pred func(string) bool) int {
	rs, err1 := time.Parse("2006-01-02", startDate)
	re, err2 := time.Parse("2006-01-02", endDate)
	if err1 != nil || err2 != nil || re.Before(rs) {
		return 0
	}
	total := 0
	for _, l := range leaves {
		if !strings.EqualFold(l.Status, "approved") {
			continue
		}
		if !pred(l.Type) {
			continue
		}
		ls, errA := time.Parse("2006-01-02", l.StartDate)
		le, errB := time.Parse("2006-01-02", l.EndDate)
		if errA != nil || errB != nil || le.Before(ls) {
			continue
		}
		for d := ls; !d.After(le); d = d.AddDate(0, 0, 1) {
			if d.Before(rs) || d.After(re) {
				continue
			}
			wd := d.Weekday()
			if wd == time.Sunday || (!includeSaturday && wd == time.Saturday) {
				continue
			}
			total++
		}
	}
	return total
}

func IsLateAttendance(a hrmdomain.Attendance, cfg domain.PayrollConfig) bool {
	if a.ClockInAt != nil && strings.TrimSpace(cfg.WorkStartTime) != "" {
		if tStart, err := time.Parse("15:04", strings.TrimSpace(cfg.WorkStartTime)); err == nil {
			loc := a.ClockInAt.Location()
			if wib, errLoc := time.LoadLocation("Asia/Jakarta"); errLoc == nil {
				loc = wib
			}
			localIn := a.ClockInAt.In(loc)
			deadline := time.Date(localIn.Year(), localIn.Month(), localIn.Day(), tStart.Hour(), tStart.Minute(), 0, 0, loc).
				Add(time.Duration(cfg.LateToleranceMinutes) * time.Minute)
			return localIn.After(deadline)
		}
	}
	return strings.EqualFold(strings.TrimSpace(a.Status), "Late")
}

// SummarizeAttendanceInRange returns (attendedDays, lateCount, avgClockInMinutes).
func SummarizeAttendanceInRange(records []hrmdomain.Attendance, cfg domain.PayrollConfig) (int, int, float64) {
	seenDates := make(map[string]bool)
	lateCount := 0
	var totalInMins int
	var inSamples int
	for _, r := range records {
		if strings.TrimSpace(r.Date) == "" {
			continue
		}
		if !seenDates[r.Date] {
			seenDates[r.Date] = true
			if IsLateAttendance(r, cfg) {
				lateCount++
			}
			if r.ClockInAt != nil {
				loc := r.ClockInAt.Location()
				if wib, errLoc := time.LoadLocation("Asia/Jakarta"); errLoc == nil {
					loc = wib
				}
				lt := r.ClockInAt.In(loc)
				totalInMins += lt.Hour()*60 + lt.Minute()
				inSamples++
			}
		}
	}
	avgMins := 9999.0
	if inSamples > 0 {
		avgMins = float64(totalInMins) / float64(inSamples)
	}
	return len(seenDates), lateCount, avgMins
}

// ComputeAttendanceDeductions calculates base-salary deductions for absent and late incidents.
// When isExempt is true, both deductions are strictly 0.
func ComputeAttendanceDeductions(baseSalary float64, cfg domain.PayrollConfig, workDays, absentDays, lateCount int, isExempt bool) (deductAbsent, deductLate float64) {
	if isExempt || baseSalary <= 0 {
		return 0, 0
	}
	if workDays <= 0 {
		workDays = 26
	}
	if absentDays > 0 {
		switch strings.ToUpper(cfg.AbsentDeductionMode) {
		case "FIXED_PER_DAY":
			deductAbsent = math.Round(cfg.AbsentFixedPenaltyPerDay * float64(absentDays))
		case "NONE":
			deductAbsent = 0
		default: // DAILY_PRORATA
			deductAbsent = math.Round((baseSalary / float64(workDays)) * float64(absentDays))
		}
		deductAbsent = math.Min(baseSalary, math.Max(0, deductAbsent))
	}
	if lateCount > 0 {
		switch strings.ToUpper(cfg.LateDeductionMode) {
		case "PERCENT_OF_DAILY":
			daily := baseSalary / float64(workDays)
			deductLate = math.Round(daily * (cfg.PosAllowLatePct / 100.0) * float64(lateCount))
		case "NONE":
			deductLate = 0
		default: // PER_INCIDENT
			deductLate = math.Round(cfg.LatePenaltyPerIncident * float64(lateCount))
		}
		deductLate = math.Min(math.Max(0, baseSalary-deductAbsent), math.Max(0, deductLate))
	}
	return deductAbsent, deductLate
}

// ComputePositionAllowance calculates net Tunjangan Jabatan after proportional deductions
// for late arrivals, sick leave (MoM B.4.1), and absences.
func ComputePositionAllowance(base float64, cfg domain.PayrollConfig, workDays, lateCount, sickDays, absentDays int) (net, deduction float64) {
	if base <= 0 {
		return 0, 0
	}
	if workDays <= 0 {
		workDays = 26
	}
	if lateCount == 0 && sickDays == 0 && absentDays == 0 {
		return math.Round(base), 0
	}
	switch strings.ToUpper(cfg.PosAllowanceFormulaMode) {
	case "PERCENT_PER_EVENT":
		cutPct := (float64(lateCount) * cfg.PosAllowLatePct) +
			(float64(sickDays) * cfg.PosAllowSickPct) +
			(float64(absentDays) * cfg.PosAllowAbsentPct)
		if cutPct > 100 {
			cutPct = 100
		}
		deduction = math.Round(base * (cutPct / 100.0))
		net = math.Max(0, math.Round(base-deduction))
		return net, deduction
	case "FIXED_PER_EVENT":
		deduction = math.Round((float64(lateCount) * cfg.PosAllowLateFixed) +
			(float64(sickDays) * cfg.PosAllowSickFixed) +
			(float64(absentDays) * cfg.PosAllowAbsentFixed))
		deduction = math.Min(base, math.Max(0, deduction))
		net = math.Max(0, math.Round(base-deduction))
		return net, deduction
	default: // PROPORTIONAL_CLEAN_DAYS
		penaltyUnits := (float64(absentDays) * cfg.PosAllowAbsentWeight) +
			(float64(sickDays) * cfg.PosAllowSickWeight) +
			(float64(lateCount) * cfg.PosAllowLateWeight)
		cleanDays := math.Max(0, float64(workDays)-penaltyUnits)
		net = math.Round(base * (cleanDays / float64(workDays)))
		if net > base {
			net = base
		}
		deduction = math.Max(0, math.Round(base-net))
		return net, deduction
	}
}

func ComputeBbmWeekly(attendedDays int, dailyRate float64) float64 {
	if attendedDays <= 0 || dailyRate <= 0 {
		return 0
	}
	return math.Round(float64(attendedDays) * dailyRate)
}

func ComputeBbmMonthlySales(attendedDays int, dailyRate float64) float64 {
	if attendedDays <= 0 || dailyRate <= 0 {
		return 0
	}
	return math.Round(float64(attendedDays) * dailyRate)
}

// ComputeShipmentUnitRate computes the unit bonus for 40ft, 20ft, or LCL/Paletan shipments,
// applying the higher New Buyer rate/multiplier when isNewBuyer is true.
func ComputeShipmentUnitRate(loadType string, isNewBuyer bool, cfg domain.PayrollConfig) float64 {
	var baseRate, customNewRate float64
	switch strings.ToUpper(strings.TrimSpace(loadType)) {
	case domain.LoadType40Ft:
		baseRate = cfg.ShipmentRate40Ft
		customNewRate = cfg.NewBuyerRate40Ft
	case domain.LoadType20Ft:
		baseRate = cfg.ShipmentRate20Ft
		customNewRate = cfg.NewBuyerRate20Ft
	case domain.LoadTypeLCL:
		baseRate = cfg.ShipmentRateLcl
		customNewRate = cfg.NewBuyerRateLcl
	default:
		return 0
	}
	if !isNewBuyer {
		return math.Round(baseRate)
	}
	if strings.EqualFold(cfg.NewBuyerBonusMode, "CUSTOM_RATES") && customNewRate > 0 {
		return math.Round(customNewRate)
	}
	mult := cfg.NewBuyerMultiplierPct
	if mult <= 0 {
		mult = 150
	}
	return math.Round(baseRate * (mult / 100.0))
}

func monthDateBounds(period string) (string, string, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(period))
	if err != nil {
		return "", "", fmt.Errorf("period must be YYYY-MM")
	}
	start := t.Format("2006-01-02")
	end := t.AddDate(0, 1, -1).Format("2006-01-02")
	return start, end, nil
}
