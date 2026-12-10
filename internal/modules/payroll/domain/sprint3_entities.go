package domain

import (
	"context"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

const (
	PayCycleMonthly = "MONTHLY"
	PayCycleWeekly  = "WEEKLY"

	EntryCategoryRegular             = "REGULAR_PAYROLL"
	EntryCategoryWeeklyBbmRelocation = "WEEKLY_BBM_RELOCATION"
)

const (
	AllowancePosition             = "POSITION"
	AllowanceBbmWeeklyRelocation  = "BBM_WEEKLY_RELOCATION"
	AllowanceBbmMonthlyCanvassing = "BBM_MONTHLY_CANVASSING"
	AllowanceBoardingKos          = "BOARDING_KOS"
	AllowanceFlexible             = "FLEXIBLE"
)

const (
	LoadType40Ft = "CONTAINER_40FT"
	LoadType20Ft = "CONTAINER_20FT"
	LoadTypeLCL  = "LCL_PALLET"
)

const (
	TeladanQuarterly = "QUARTERLY_3M"
	TeladanSemester  = "SEMESTER_6M"
	TeladanAnnual    = "ANNUAL_12M"
)

// PayrollConfig holds all UI-editable rates, divisors, and formula parameters
// so admin can adjust pending client templates without changing code.
type PayrollConfig struct {
	types.BaseEntity
	TenantID *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`

	// Work calendar & attendance rules
	MonthlyWorkDays      int     `gorm:"not null;default:26" json:"monthlyWorkDays"`
	WeeklyWorkDays       int     `gorm:"not null;default:6" json:"weeklyWorkDays"`
	WorkStartTime        string  `gorm:"type:varchar(10);not null;default:'08:00'" json:"workStartTime"`
	LateToleranceMinutes int     `gorm:"not null;default:0" json:"lateToleranceMinutes"`

	// Base salary deductions
	LateDeductionMode       string  `gorm:"type:varchar(30);not null;default:'PER_INCIDENT'" json:"lateDeductionMode"` // PER_INCIDENT | PERCENT_OF_DAILY | NONE
	LatePenaltyPerIncident  float64 `gorm:"type:decimal(15,2);not null;default:25000" json:"latePenaltyPerIncident"`
	AbsentDeductionMode     string  `gorm:"type:varchar(30);not null;default:'DAILY_PRORATA'" json:"absentDeductionMode"` // DAILY_PRORATA | FIXED_PER_DAY | NONE
	AbsentFixedPenaltyPerDay float64 `gorm:"type:decimal(15,2);not null;default:0" json:"absentFixedPenaltyPerDay"`

	// Position Allowance (Tunjangan Jabatan): paid 100% if clean; cut on late & sick & absent
	PosAllowanceFormulaMode string  `gorm:"type:varchar(40);not null;default:'PROPORTIONAL_CLEAN_DAYS'" json:"posAllowanceFormulaMode"` // PROPORTIONAL_CLEAN_DAYS | PERCENT_PER_EVENT | FIXED_PER_EVENT
	PosAllowLateWeight      float64 `gorm:"type:decimal(6,2);not null;default:0.5" json:"posAllowLateWeight"`
	PosAllowSickWeight      float64 `gorm:"type:decimal(6,2);not null;default:1.0" json:"posAllowSickWeight"`
	PosAllowAbsentWeight    float64 `gorm:"type:decimal(6,2);not null;default:1.0" json:"posAllowAbsentWeight"`
	PosAllowLatePct         float64 `gorm:"type:decimal(6,2);not null;default:5" json:"posAllowLatePct"`
	PosAllowSickPct         float64 `gorm:"type:decimal(6,2);not null;default:10" json:"posAllowSickPct"`
	PosAllowAbsentPct       float64 `gorm:"type:decimal(6,2);not null;default:10" json:"posAllowAbsentPct"`
	PosAllowLateFixed       float64 `gorm:"type:decimal(15,2);not null;default:50000" json:"posAllowLateFixed"`
	PosAllowSickFixed       float64 `gorm:"type:decimal(15,2);not null;default:100000" json:"posAllowSickFixed"`
	PosAllowAbsentFixed     float64 `gorm:"type:decimal(15,2);not null;default:100000" json:"posAllowAbsentFixed"`

	// BBM Allowances (2 schemes)
	BbmWeeklyDailyRate       float64 `gorm:"type:decimal(15,2);not null;default:15000" json:"bbmWeeklyDailyRate"`
	BbmMonthlySalesDailyRate float64 `gorm:"type:decimal(15,2);not null;default:25000" json:"bbmMonthlySalesDailyRate"`

	// Sales Shipment Bonuses
	ShipmentRate40Ft      float64 `gorm:"type:decimal(15,2);not null;default:200000" json:"shipmentRate40Ft"`
	ShipmentRate20Ft      float64 `gorm:"type:decimal(15,2);not null;default:100000" json:"shipmentRate20Ft"`
	ShipmentRateLcl       float64 `gorm:"type:decimal(15,2);not null;default:50000" json:"shipmentRateLcl"`
	NewBuyerBonusMode     string  `gorm:"type:varchar(30);not null;default:'PERCENTAGE_MULTIPLIER'" json:"newBuyerBonusMode"` // PERCENTAGE_MULTIPLIER | CUSTOM_RATES
	NewBuyerMultiplierPct float64 `gorm:"type:decimal(6,2);not null;default:150" json:"newBuyerMultiplierPct"`
	NewBuyerRate40Ft      float64 `gorm:"type:decimal(15,2);not null;default:300000" json:"newBuyerRate40Ft"`
	NewBuyerRate20Ft      float64 `gorm:"type:decimal(15,2);not null;default:150000" json:"newBuyerRate20Ft"`
	NewBuyerRateLcl       float64 `gorm:"type:decimal(15,2);not null;default:75000" json:"newBuyerRateLcl"`

	// Teladan Attendance Rewards
	TeladanSelectionMode      string  `gorm:"type:varchar(30);not null;default:'ALL_ZERO_LATE'" json:"teladanSelectionMode"` // ALL_ZERO_LATE | TOP_3
	TeladanQuarterlyMonths    int     `gorm:"not null;default:3" json:"teladanQuarterlyMonths"`
	TeladanQuarterlyBonus     float64 `gorm:"type:decimal(15,2);not null;default:50000" json:"teladanQuarterlyBonus"`
	TeladanSemesterMonths     int     `gorm:"not null;default:6" json:"teladanSemesterMonths"`
	TeladanSemesterBonus      float64 `gorm:"type:decimal(15,2);not null;default:150000" json:"teladanSemesterBonus"`
	TeladanAnnualMonths       int     `gorm:"not null;default:12" json:"teladanAnnualMonths"`
	TeladanAnnualBonus        float64 `gorm:"type:decimal(15,2);not null;default:300000" json:"teladanAnnualBonus"`
	TeladanRequireZeroAbsence bool    `gorm:"not null;default:true" json:"teladanRequireZeroAbsence"`
}

func (PayrollConfig) TableName() string { return "payroll_configs" }

func DefaultPayrollConfig() PayrollConfig {
	return PayrollConfig{
		MonthlyWorkDays:           26,
		WeeklyWorkDays:            6,
		WorkStartTime:             "08:00",
		LateToleranceMinutes:      0,
		LateDeductionMode:         "PER_INCIDENT",
		LatePenaltyPerIncident:    25000,
		AbsentDeductionMode:       "DAILY_PRORATA",
		AbsentFixedPenaltyPerDay:  0,
		PosAllowanceFormulaMode:   "PROPORTIONAL_CLEAN_DAYS",
		PosAllowLateWeight:        0.5,
		PosAllowSickWeight:        1.0,
		PosAllowAbsentWeight:      1.0,
		PosAllowLatePct:           5,
		PosAllowSickPct:           10,
		PosAllowAbsentPct:         10,
		PosAllowLateFixed:         50000,
		PosAllowSickFixed:         100000,
		PosAllowAbsentFixed:       100000,
		BbmWeeklyDailyRate:        15000,
		BbmMonthlySalesDailyRate:  25000,
		ShipmentRate40Ft:          200000,
		ShipmentRate20Ft:          100000,
		ShipmentRateLcl:           50000,
		NewBuyerBonusMode:         "PERCENTAGE_MULTIPLIER",
		NewBuyerMultiplierPct:     150,
		NewBuyerRate40Ft:          300000,
		NewBuyerRate20Ft:          150000,
		NewBuyerRateLcl:           75000,
		TeladanSelectionMode:      "ALL_ZERO_LATE",
		TeladanQuarterlyMonths:    3,
		TeladanQuarterlyBonus:     50000,
		TeladanSemesterMonths:     6,
		TeladanSemesterBonus:      150000,
		TeladanAnnualMonths:       12,
		TeladanAnnualBonus:        300000,
		TeladanRequireZeroAbsence: true,
	}
}

type EmployeeAllowance struct {
	types.BaseEntity
	TenantID         *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EmployeeID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"employeeId"`
	AllowanceType    string     `gorm:"type:varchar(40);not null" json:"allowanceType"`
	Name             string     `gorm:"type:varchar(150);not null" json:"name"`
	PayCycle         string     `gorm:"type:varchar(20);not null;default:'MONTHLY'" json:"payCycle"`
	CalculationBasis string     `gorm:"type:varchar(30);not null;default:'FIXED_MONTHLY'" json:"calculationBasis"` // FIXED_MONTHLY | DAILY_ATTENDED | PROPORTIONAL_ATTENDANCE
	Amount           float64    `gorm:"type:decimal(15,2);not null;default:0" json:"amount"`
	IsActive         bool       `gorm:"not null;default:true" json:"isActive"`
	Notes            string     `gorm:"type:text" json:"notes,omitempty"`
}

func (EmployeeAllowance) TableName() string { return "employee_allowances" }

type ShipmentBonus struct {
	types.BaseEntity
	TenantID        *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EmployeeID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"employeeId"`
	EmployeeName    string     `gorm:"type:varchar(255)" json:"employeeName"`
	Period          string     `gorm:"type:varchar(20);not null;index" json:"period"` // YYYY-MM
	ShipmentDate    string     `gorm:"type:varchar(20);not null" json:"shipmentDate"`
	ReferenceNo     string     `gorm:"type:varchar(100)" json:"referenceNo,omitempty"`
	BuyerName       string     `gorm:"type:varchar(200);not null" json:"buyerName"`
	IsNewBuyer      bool       `gorm:"not null;default:false" json:"isNewBuyer"`
	LoadType        string     `gorm:"type:varchar(30);not null" json:"loadType"` // CONTAINER_40FT | CONTAINER_20FT | LCL_PALLET
	ShipmentCount   int        `gorm:"not null;default:1" json:"shipmentCount"`
	AppliedUnitRate float64    `gorm:"type:decimal(15,2);not null;default:0" json:"appliedUnitRate"`
	TotalBonus      float64    `gorm:"type:decimal(15,2);not null;default:0" json:"totalBonusAmount"`
	Status          string     `gorm:"type:varchar(30);not null;default:'DRAFT'" json:"status"` // DRAFT | APPROVED | INCLUDED_IN_PAYROLL
	PayrollEntryID  *uuid.UUID `gorm:"type:uuid;index" json:"payrollEntryId,omitempty"`
	Notes           string     `gorm:"type:text" json:"notes,omitempty"`
}

func (ShipmentBonus) TableName() string { return "shipment_bonuses" }

type TeladanReward struct {
	types.BaseEntity
	TenantID       *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	EmployeeID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"employeeId"`
	EmployeeName   string     `gorm:"type:varchar(255)" json:"employeeName"`
	Department     string     `gorm:"type:varchar(100)" json:"department"`
	RewardType     string     `gorm:"type:varchar(30);not null" json:"rewardType"` // QUARTERLY_3M | SEMESTER_6M | ANNUAL_12M
	PeriodLabel    string     `gorm:"type:varchar(40);not null;index" json:"periodLabel"`
	StartMonth     string     `gorm:"type:varchar(10);not null" json:"startMonth"`
	EndMonth       string     `gorm:"type:varchar(10);not null" json:"endMonth"`
	StreakMonths   int        `gorm:"not null;default:3" json:"streakMonths"`
	OnTimeDays     int        `gorm:"not null;default:0" json:"onTimeDays"`
	LateCount      int        `gorm:"not null;default:0" json:"lateCount"`
	AbsentCount    int        `gorm:"not null;default:0" json:"absentCount"`
	BonusAmount    float64    `gorm:"type:decimal(15,2);not null;default:0" json:"bonusAmount"`
	Status         string     `gorm:"type:varchar(30);not null;default:'ELIGIBLE'" json:"status"` // ELIGIBLE | APPROVED | PAID_IN_PAYROLL
	PayrollEntryID *uuid.UUID `gorm:"type:uuid;index" json:"payrollEntryId,omitempty"`
	IsPopupActive  bool       `gorm:"not null;default:false" json:"isPopupActive"`
	PopupSeenAt    *time.Time `json:"popupSeenAt,omitempty"`
}

func (TeladanReward) TableName() string { return "teladan_rewards" }

type CompanyRegulation struct {
	types.BaseEntity
	TenantID             *uuid.UUID `gorm:"type:uuid;index" json:"tenantId,omitempty"`
	Title                string     `gorm:"type:varchar(255);not null" json:"title"`
	Version              string     `gorm:"type:varchar(40);not null;default:'1.0'" json:"version"`
	EffectiveDate        string     `gorm:"type:varchar(20)" json:"effectiveDate"`
	Category             string     `gorm:"type:varchar(80);not null;default:'PP & Pesangon'" json:"category"`
	SummaryNotes         string     `gorm:"type:text" json:"summaryNotes,omitempty"`
	SeveranceRulesJSON   string     `gorm:"type:text;not null;default:'[]'" json:"severanceRulesJson"`
	FileName             string     `gorm:"type:varchar(255)" json:"fileName"`
	ContentType          string     `gorm:"type:varchar(100)" json:"contentType"`
	FileSize             int64      `json:"fileSize"`
	StorageKey           string     `gorm:"type:varchar(500)" json:"-"`
	IsActive             bool       `gorm:"not null;default:true" json:"isActive"`
	IsVisibleToEmployees bool       `gorm:"not null;default:false" json:"isVisibleToEmployees"`
	UploadedBy           string     `gorm:"type:varchar(255)" json:"uploadedBy,omitempty"`
}

func (CompanyRegulation) TableName() string { return "company_regulations" }

// Sprint3PayrollRepository isolates Sprint 3 data access from PayrollRepository
// so existing payroll unit test stubs stay intact.
type Sprint3PayrollRepository interface {
	GetConfig(ctx context.Context) (*PayrollConfig, error)
	SaveConfig(ctx context.Context, cfg *PayrollConfig) error

	ListAllowances(ctx context.Context, employeeID *uuid.UUID) ([]EmployeeAllowance, error)
	ReplaceEmployeeAllowances(ctx context.Context, employeeID uuid.UUID, items []EmployeeAllowance) error

	CreateShipmentBonus(ctx context.Context, b *ShipmentBonus) error
	GetShipmentBonusByID(ctx context.Context, id uuid.UUID) (*ShipmentBonus, error)
	ListShipmentBonuses(ctx context.Context, period string, employeeID *uuid.UUID) ([]ShipmentBonus, error)
	UpdateShipmentBonus(ctx context.Context, b *ShipmentBonus) error
	DeleteShipmentBonus(ctx context.Context, id uuid.UUID) error

	UpsertTeladanReward(ctx context.Context, r *TeladanReward) error
	GetTeladanRewardByID(ctx context.Context, id uuid.UUID) (*TeladanReward, error)
	ListTeladanRewards(ctx context.Context, periodLabel string, employeeID *uuid.UUID) ([]TeladanReward, error)
	ListActiveTeladanBanners(ctx context.Context, employeeID uuid.UUID) ([]TeladanReward, error)
	UpdateTeladanReward(ctx context.Context, r *TeladanReward) error

	CreateRegulation(ctx context.Context, reg *CompanyRegulation) error
	GetRegulationByID(ctx context.Context, id uuid.UUID) (*CompanyRegulation, error)
	ListRegulations(ctx context.Context, visibleToEmployeesOnly bool) ([]CompanyRegulation, error)
	UpdateRegulation(ctx context.Context, reg *CompanyRegulation) error
	DeleteRegulation(ctx context.Context, id uuid.UUID) error

	ListEntriesFiltered(ctx context.Context, period, payCycle, entryCategory, search string, page, perPage int) ([]PayrollEntry, int64, error)
	FindEntryByEmpPeriodCategory(ctx context.Context, employeeID uuid.UUID, period, payCycle, entryCategory string) (*PayrollEntry, error)
}
