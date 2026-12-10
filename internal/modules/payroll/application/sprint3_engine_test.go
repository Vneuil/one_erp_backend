package application

import (
	"context"
	"math"
	"testing"

	coopdomain "github.com/divinecoid/one-backend/internal/modules/cooperative/domain"
	hrmdomain "github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/modules/payroll/domain"
	"github.com/google/uuid"
)

func TestSprint3AttendanceExemptAndPositionAllowance(t *testing.T) {
	cfg := domain.DefaultPayrollConfig()

	// Exempt employee: 0 deductions even with absences and lates
	absEx, lateEx := ComputeAttendanceDeductions(10_000_000, cfg, 26, 3, 4, true)
	if absEx != 0 || lateEx != 0 {
		t.Fatalf("exempt employee must have 0 deductions, got abs=%.0f late=%.0f", absEx, lateEx)
	}

	// Non-exempt employee: prorata absent + per-incident late
	absNorm, lateNorm := ComputeAttendanceDeductions(13_000_000, cfg, 26, 2, 3, false)
	if absNorm != 1_000_000 || lateNorm != 75_000 {
		t.Fatalf("unexpected non-exempt deductions: abs=%.0f late=%.0f", absNorm, lateNorm)
	}

	// Position Allowance: 100% when clean
	netClean, dedClean := ComputePositionAllowance(2_600_000, cfg, 26, 0, 0, 0)
	if netClean != 2_600_000 || dedClean != 0 {
		t.Fatalf("clean attendance should pay 100%% position allowance, got net=%.0f ded=%.0f", netClean, dedClean)
	}

	// Position Allowance: sick leave + late cut proportionally (2 sick * 1.0 + 2 late * 0.5 = 3 units out of 26 -> 23/26 * 2.6M = 2.3M)
	netCut, dedCut := ComputePositionAllowance(2_600_000, cfg, 26, 2, 2, 0)
	if netCut != 2_300_000 || dedCut != 300_000 {
		t.Fatalf("sick+late proportional cut expected 2,300,000 / 300,000, got net=%.0f ded=%.0f", netCut, dedCut)
	}

	// Alternative mode: PERCENT_PER_EVENT
	cfgPct := cfg
	cfgPct.PosAllowanceFormulaMode = "PERCENT_PER_EVENT"
	netPct, dedPct := ComputePositionAllowance(1_000_000, cfgPct, 26, 1, 1, 0) // 5% + 10% = 15%
	if netPct != 850_000 || dedPct != 150_000 {
		t.Fatalf("percent mode expected 850,000 / 150,000, got net=%.0f ded=%.0f", netPct, dedPct)
	}
}

func TestSprint3BbmAndShipmentBonuses(t *testing.T) {
	cfg := domain.DefaultPayrollConfig()

	// BBM Weekly Relocation: 6 full days = Rp90,000; 1 sick day (5 days) = Rp75,000
	if got := ComputeBbmWeekly(6, cfg.BbmWeeklyDailyRate); got != 90_000 {
		t.Fatalf("6 days weekly BBM expected 90,000, got %.0f", got)
	}
	if got := ComputeBbmWeekly(5, cfg.BbmWeeklyDailyRate); got != 75_000 {
		t.Fatalf("5 days weekly BBM expected 75,000, got %.0f", got)
	}

	// BBM Monthly Sales Canvassing: 22 days * 25,000 = 550,000
	if got := ComputeBbmMonthlySales(22, cfg.BbmMonthlySalesDailyRate); got != 550_000 {
		t.Fatalf("22 days sales BBM expected 550,000, got %.0f", got)
	}

	// Shipment Bonus normal vs New Buyer (150% multiplier)
	if got := ComputeShipmentUnitRate(domain.LoadType40Ft, false, cfg); got != 200_000 {
		t.Fatalf("40ft normal expected 200,000, got %.0f", got)
	}
	if got := ComputeShipmentUnitRate(domain.LoadType20Ft, false, cfg); got != 100_000 {
		t.Fatalf("20ft normal expected 100,000, got %.0f", got)
	}
	if got := ComputeShipmentUnitRate(domain.LoadTypeLCL, false, cfg); got != 50_000 {
		t.Fatalf("LCL normal expected 50,000, got %.0f", got)
	}
	if got := ComputeShipmentUnitRate(domain.LoadType40Ft, true, cfg); got != 300_000 {
		t.Fatalf("40ft new buyer expected 300,000, got %.0f", got)
	}
}

func TestSprint3LedgerBalanceAndWeeklyCoopGuard(t *testing.T) {
	e := &domain.PayrollEntry{
		BaseEntity:                 domain.PayrollEntry{}.BaseEntity,
		Period:                     "2026-12",
		EmployeeName:               "Rizky",
		PayCycle:                   domain.PayCycleMonthly,
		EntryCategory:              domain.EntryCategoryRegular,
		BaseSalary:                 8_000_000,
		AllowancePosition:          1_800_000,
		AllowanceBbm:               550_000,
		AllowanceKos:               500_000,
		AllowanceFlexible:          150_000,
		Allowance:                  3_000_000, // 1.8M + 550k + 500k + 150k
		BonusShipment:              600_000,
		BonusTeladan:               50_000,
		OvertimePay:                200_000,
		DeductionAbsence:           100_000,
		DeductionLate:              50_000,
		DeductionTax:               250_000,
		DeductionCoop:              400_000,
		DeductionCanteen:           120_000,
		DeductionAdvance:           300_000,
	}
	e.ID = uuid.New()
	computeTakeHomePay(e)

	accrual, ok := PayrollAccrualLedgerEntry(e)
	if !ok {
		t.Fatal("expected accrual ledger entry to be valid")
	}
	var debits, credits float64
	for _, l := range accrual.Lines {
		debits += l.Debit
		credits += l.Credit
	}
	if math.Abs(debits-credits) > 0.005 {
		t.Fatalf("accrual ledger entry must balance: debit=%.2f credit=%.2f", debits, credits)
	}

	pay := PayrollPaymentLedgerEntry(e)
	var pDeb, pCred float64
	for _, l := range pay.Lines {
		pDeb += l.Debit
		pCred += l.Credit
	}
	if math.Abs(pDeb-pCred) > 0.005 {
		t.Fatalf("payment ledger entry must balance: debit=%.2f credit=%.2f", pDeb, pCred)
	}

	// Weekly BBM Relocation entry paid status must NOT decrement cooperative loan!
	empID := uuid.New()
	weeklyEntry := &domain.PayrollEntry{
		Period:        "2026-12-01..2026-12-06",
		EmployeeID:    &empID,
		NIP:           "EMP-010",
		EmployeeName:  "Budi",
		PayCycle:      domain.PayCycleWeekly,
		EntryCategory: domain.EntryCategoryWeeklyBbmRelocation,
		Allowance:     90_000,
		AllowanceBbm:  90_000,
		DeductionCoop: 500_000, // even if nonzero, weekly BBM payout must NOT trigger loan reduction
		Status:        "approved",
		TakeHomePay:   90_000,
	}
	weeklyEntry.ID = uuid.New()

	coopStub := &stubCoopRepo{
		loans: []coopdomain.CooperativeLoan{
			{EmployeeID: &empID, MonthlyDeduction: 500_000, RemainingBalance: 2_000_000, Status: "active"},
		},
	}
	payRepo := &stubPayrollEntryRepo{entry: weeklyEntry}
	hrmStub := &stubHRMEmpLookup{emp: &hrmdomain.Employee{ID: empID, Email: "budi@x.com"}}
	uc := NewPayrollUseCase(payRepo, hrmStub, coopStub)

	if _, err := uc.UpdateStatus(context.Background(), weeklyEntry.ID, "paid"); err != nil {
		t.Fatalf("UpdateStatus paid failed: %v", err)
	}
	if coopStub.loans[0].RemainingBalance != 2_000_000 {
		t.Fatalf("weekly BBM payout must NOT decrement coop loan balance, got %.0f", coopStub.loans[0].RemainingBalance)
	}
}

type stubPayrollEntryRepo struct {
	domain.PayrollRepository
	entry *domain.PayrollEntry
}

func (r *stubPayrollEntryRepo) GetEntryByID(_ context.Context, _ uuid.UUID) (*domain.PayrollEntry, error) {
	cp := *r.entry
	return &cp, nil
}
func (r *stubPayrollEntryRepo) UpdateEntry(_ context.Context, e *domain.PayrollEntry) error {
	cp := *e
	r.entry = &cp
	return nil
}

type stubHRMEmpLookup struct {
	hrmdomain.HRMRepository
	emp *hrmdomain.Employee
}

func (r *stubHRMEmpLookup) GetEmployeeByID(_ context.Context, _ uuid.UUID) (*hrmdomain.Employee, error) {
	return r.emp, nil
}

type stubCoopRepo struct {
	coopdomain.CooperativeRepository
	loans []coopdomain.CooperativeLoan
}

func (r *stubCoopRepo) ListActiveLoansByEmployeeID(_ context.Context, _ uuid.UUID) ([]coopdomain.CooperativeLoan, error) {
	return r.loans, nil
}
func (r *stubCoopRepo) UpdateLoan(_ context.Context, l *coopdomain.CooperativeLoan) error {
	r.loans[0] = *l
	return nil
}
