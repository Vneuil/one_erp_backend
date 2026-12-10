package application

import (
	"time"

	"github.com/divinecoid/one-backend/internal/modules/payroll/domain"
	"github.com/google/uuid"
)

type CreatePayrollEntryDTO struct {
	Period string `json:"period"`
	// EmployeeID should reference a real employee (see modules/hrm). When
	// set, NIP/EmployeeName/Department are derived server-side, BaseSalary
	// is auto-filled from the employee's HRM record (still overridable by
	// passing a non-zero value), and DeductionCoop is auto-filled from the
	// sum of the employee's active cooperative loan MonthlyDeduction (see
	// modules/cooperative), also overridable.
	EmployeeID    *uuid.UUID `json:"employeeId,omitempty"`
	NIP           string     `json:"nip"`
	EmployeeName  string     `json:"employeeName"`
	Department    string     `json:"department"`
	BaseSalary    float64    `json:"baseSalary"`
	Allowance     float64    `json:"allowance"`
	OvertimePay   float64    `json:"overtimePay"`
	DeductionTax  float64    `json:"deductionTax"`
	DeductionCoop float64    `json:"deductionCoop"`
	PaymentBank   string     `json:"paymentBank"`
	BankAccount   string     `json:"bankAccount"`
	// TaxMethod is "manual" (default: use DeductionTax as given) or "auto"
	// (estimate PPh 21; DeductionTax is then ignored).
	TaxMethod string `json:"taxMethod"`
}

type CalculatePeriodDTO struct {
	Period string `json:"period"`
}

type UpdateStatusDTO struct {
	Status string `json:"status"`
}

type PayrollEntryResponseDTO struct {
	ID               uuid.UUID  `json:"id"`
	Period           string     `json:"period"`
	EmployeeID       *uuid.UUID `json:"employeeId,omitempty"`
	NIP              string     `json:"nip"`
	EmployeeName     string     `json:"employeeName"`
	Department       string     `json:"department"`
	BaseSalary       float64    `json:"baseSalary"`
	Allowance        float64    `json:"allowance"`
	OvertimePay      float64    `json:"overtimePay"`
	DeductionTax     float64    `json:"deductionTax"`
	DeductionCoop    float64    `json:"deductionCoop"`
	DeductionAbsence float64    `json:"deductionAbsence"`
	DeductionCanteen float64    `json:"deductionCanteen"`
	DeductionAdvance float64    `json:"deductionAdvance"`
	DeductionLate    float64    `json:"deductionLate"`
	UnpaidDays       int        `json:"unpaidDays"`
	LateCount        int        `json:"lateCount"`
	TakeHomePay      float64    `json:"takeHomePay"`
	Status           string     `json:"status"`
	PaymentBank      string     `json:"paymentBank"`
	BankAccount      string     `json:"bankAccount"`
	TaxMethod        string     `json:"taxMethod"`
	PTKPStatus       string     `json:"ptkpStatus,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`

	// Sprint 3 fields
	PayCycle                   string  `json:"payCycle"`
	PeriodStart                string  `json:"periodStart,omitempty"`
	PeriodEnd                  string  `json:"periodEnd,omitempty"`
	EntryCategory              string  `json:"entryCategory"`
	AttendedDays               int     `json:"attendedDays"`
	SickDays                   int     `json:"sickDays"`
	WorkDaysTarget             int     `json:"workDaysTarget"`
	IsAttendanceExemptSnapshot bool    `json:"isAttendanceExemptSnapshot"`
	AllowancePositionBase      float64 `json:"allowancePositionBase"`
	DeductionPositionAllowance float64 `json:"deductionPositionAllowance"`
	AllowancePosition          float64 `json:"allowancePosition"`
	AllowanceBbm               float64 `json:"allowanceBbm"`
	AllowanceKos               float64 `json:"allowanceKos"`
	AllowanceFlexible          float64 `json:"allowanceFlexible"`
	BonusShipment              float64 `json:"bonusShipment"`
	BonusTeladan               float64 `json:"bonusTeladan"`
	BreakdownJSON              string  `json:"breakdownJson,omitempty"`
}

func ToPayrollEntryResponse(e *domain.PayrollEntry) *PayrollEntryResponseDTO {
	if e == nil {
		return nil
	}
	pc := e.PayCycle
	if pc == "" {
		pc = domain.PayCycleMonthly
	}
	cat := e.EntryCategory
	if cat == "" {
		cat = domain.EntryCategoryRegular
	}
	return &PayrollEntryResponseDTO{
		ID:                         e.ID,
		Period:                     e.Period,
		EmployeeID:                 e.EmployeeID,
		NIP:                        e.NIP,
		EmployeeName:               e.EmployeeName,
		Department:                 e.Department,
		BaseSalary:                 e.BaseSalary,
		Allowance:                  e.Allowance,
		OvertimePay:                e.OvertimePay,
		DeductionTax:               e.DeductionTax,
		DeductionCoop:              e.DeductionCoop,
		DeductionAbsence:           e.DeductionAbsence,
		DeductionCanteen:           e.DeductionCanteen,
		DeductionAdvance:           e.DeductionAdvance,
		DeductionLate:              e.DeductionLate,
		UnpaidDays:                 e.UnpaidDays,
		LateCount:                  e.LateCount,
		TakeHomePay:                e.TakeHomePay,
		Status:                     e.Status,
		PaymentBank:                e.PaymentBank,
		BankAccount:                e.BankAccount,
		TaxMethod:                  e.TaxMethod,
		PTKPStatus:                 e.PTKPStatus,
		CreatedAt:                  e.CreatedAt,
		PayCycle:                   pc,
		PeriodStart:                e.PeriodStart,
		PeriodEnd:                  e.PeriodEnd,
		EntryCategory:              cat,
		AttendedDays:               e.AttendedDays,
		SickDays:                   e.SickDays,
		WorkDaysTarget:             e.WorkDaysTarget,
		IsAttendanceExemptSnapshot: e.IsAttendanceExemptSnapshot,
		AllowancePositionBase:      e.AllowancePositionBase,
		DeductionPositionAllowance: e.DeductionPositionAllowance,
		AllowancePosition:          e.AllowancePosition,
		AllowanceBbm:               e.AllowanceBbm,
		AllowanceKos:               e.AllowanceKos,
		AllowanceFlexible:          e.AllowanceFlexible,
		BonusShipment:              e.BonusShipment,
		BonusTeladan:               e.BonusTeladan,
		BreakdownJSON:              e.BreakdownJSON,
	}
}

func ToPayrollEntryResponseList(entries []domain.PayrollEntry) []PayrollEntryResponseDTO {
	result := make([]PayrollEntryResponseDTO, len(entries))
	for i, e := range entries {
		result[i] = *ToPayrollEntryResponse(&e)
	}
	return result
}

type UpdatePolicyDTO struct {
	WorkDaysPerMonth       int     `json:"workDaysPerMonth"`
	LatePenaltyPerIncident float64 `json:"latePenaltyPerIncident"`
	DeductUnpaidLeave      bool    `json:"deductUnpaidLeave"`
}
