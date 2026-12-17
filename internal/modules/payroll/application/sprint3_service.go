package application

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	coopdomain "github.com/divinecoid/one-backend/internal/modules/cooperative/domain"
	hrmdomain "github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	leavedomain "github.com/divinecoid/one-backend/internal/modules/leave/domain"
	"github.com/divinecoid/one-backend/internal/modules/payroll/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/taxid"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// ── DTOs ─────────────────────────────────────────────────────────────────────

type EmployeeAllowanceInput struct {
	AllowanceType    string  `json:"allowanceType"`
	Name             string  `json:"name"`
	PayCycle         string  `json:"payCycle"`
	CalculationBasis string  `json:"calculationBasis"`
	Amount           float64 `json:"amount"`
	IsActive         bool    `json:"isActive"`
	Notes            string  `json:"notes"`
}

type EmployeeCompensationDTO struct {
	EmployeeID                  uuid.UUID                  `json:"employeeId"`
	NIP                         string                     `json:"nip"`
	Name                        string                     `json:"name"`
	Department                  string                     `json:"department"`
	Role                        string                     `json:"role"`
	ContractStatus              string                     `json:"contractStatus"`
	PayCycle                    string                     `json:"payCycle"`
	OriginCity                  string                     `json:"originCity,omitempty"`
	BaseSalary                  float64                    `json:"baseSalary"`
	WeeklyDailyRate             float64                    `json:"weeklyDailyRate"`
	IsAttendanceDeductionExempt bool                       `json:"isAttendanceDeductionExempt"`
	PTKPStatus                  string                     `json:"ptkpStatus"`
	HasNPWP                     bool                       `json:"hasNpwp"`
	NPWP                        string                     `json:"npwp,omitempty"`
	BankName                    string                     `json:"bankName,omitempty"`
	BankAccountNumber           string                     `json:"bankAccountNumber,omitempty"`
	Allowances                  []domain.EmployeeAllowance `json:"allowances"`
}

type UpdateEmployeeCompensationDTO struct {
	BaseSalary                  float64                  `json:"baseSalary"`
	WeeklyDailyRate             float64                  `json:"weeklyDailyRate"`
	PayCycle                    string                   `json:"payCycle"`
	IsAttendanceDeductionExempt bool                     `json:"isAttendanceDeductionExempt"`
	PTKPStatus                  string                   `json:"ptkpStatus"`
	HasNPWP                     *bool                    `json:"hasNpwp"`
	NPWP                        *string                  `json:"npwp"`
	BankName                    string                   `json:"bankName"`
	BankAccountNumber           string                   `json:"bankAccountNumber"`
	Allowances                  []EmployeeAllowanceInput `json:"allowances"`
}

type SaveShipmentBonusDTO struct {
	EmployeeID    uuid.UUID `json:"employeeId"`
	Period        string    `json:"period"`
	ShipmentDate  string    `json:"shipmentDate"`
	ReferenceNo   string    `json:"referenceNo"`
	BuyerName     string    `json:"buyerName"`
	IsNewBuyer    bool      `json:"isNewBuyer"`
	LoadType      string    `json:"loadType"`
	ShipmentCount int       `json:"shipmentCount"`
	Notes         string    `json:"notes"`
}

type EvaluateTeladanDTO struct {
	RewardType string `json:"rewardType"` // QUARTERLY_3M | SEMESTER_6M | ANNUAL_12M
	EndMonth   string `json:"endMonth"`   // YYYY-MM
}

type CalculateMonthlyRunDTO struct {
	Period    string `json:"period"` // YYYY-MM
	TaxMethod string `json:"taxMethod"`
}

type CalculateWeeklyRunDTO struct {
	PeriodStart string `json:"periodStart"` // YYYY-MM-DD
	PeriodEnd   string `json:"periodEnd"`   // YYYY-MM-DD
}

type SaveRegulationDTO struct {
	Title                string `json:"title"`
	Version              string `json:"version"`
	EffectiveDate        string `json:"effectiveDate"`
	Category             string `json:"category"`
	SummaryNotes         string `json:"summaryNotes"`
	SeveranceRulesJSON   string `json:"severanceRulesJson"`
	IsActive             *bool  `json:"isActive"`
	IsVisibleToEmployees *bool  `json:"isVisibleToEmployees"`
}

type TeladanBannerDTO struct {
	ID           uuid.UUID `json:"id"`
	RewardType   string    `json:"rewardType"`
	PeriodLabel  string    `json:"periodLabel"`
	StreakMonths int       `json:"streakMonths"`
	OnTimeDays   int       `json:"onTimeDays"`
	BonusAmount  float64   `json:"bonusAmount"`
	Message      string    `json:"message"`
}

// ── Service ──────────────────────────────────────────────────────────────────

type Sprint3PayrollService struct {
	repo       domain.PayrollRepository
	s3Repo     domain.Sprint3PayrollRepository
	hrmRepo    hrmdomain.HRMRepository
	hrisRepo   hrmdomain.HRISRepository
	leaveRepo  leavedomain.LeaveRepository
	coopRepo   coopdomain.CooperativeRepository
	overtime   OvertimeSource
	canteen    CanteenSource
	advances   AdvanceSource
	store      storage.Storage
}

func NewSprint3PayrollService(
	repo domain.PayrollRepository,
	s3Repo domain.Sprint3PayrollRepository,
	hrmRepo hrmdomain.HRMRepository,
	hrisRepo hrmdomain.HRISRepository,
	leaveRepo leavedomain.LeaveRepository,
	coopRepo coopdomain.CooperativeRepository,
	overtime OvertimeSource,
	canteen CanteenSource,
	advances AdvanceSource,
	store storage.Storage,
) *Sprint3PayrollService {
	return &Sprint3PayrollService{
		repo:      repo,
		s3Repo:    s3Repo,
		hrmRepo:   hrmRepo,
		hrisRepo:  hrisRepo,
		leaveRepo: leaveRepo,
		coopRepo:  coopRepo,
		overtime:  overtime,
		canteen:   canteen,
		advances:  advances,
		store:     store,
	}
}

// ── Dynamic Configuration ────────────────────────────────────────────────────

func (s *Sprint3PayrollService) SeedDefaultConfig(ctx context.Context) error {
	existing, err := s.s3Repo.GetConfig(ctx)
	if err != nil {
		return err
	}
	if existing != nil && existing.ID != uuid.Nil {
		return nil
	}
	def := domain.DefaultPayrollConfig()
	return s.s3Repo.SaveConfig(ctx, &def)
}

func (s *Sprint3PayrollService) GetConfig(ctx context.Context) (*domain.PayrollConfig, error) {
	cfg, err := s.s3Repo.GetConfig(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat konfigurasi payroll")
	}
	return cfg, nil
}

func (s *Sprint3PayrollService) UpdateConfig(ctx context.Context, in domain.PayrollConfig) (*domain.PayrollConfig, error) {
	if in.MonthlyWorkDays <= 0 || in.WeeklyWorkDays <= 0 {
		return nil, apperrors.NewBadRequest("Jumlah hari kerja bulanan dan mingguan harus lebih dari 0")
	}
	if in.BbmWeeklyDailyRate < 0 || in.BbmMonthlySalesDailyRate < 0 ||
		in.ShipmentRate40Ft < 0 || in.ShipmentRate20Ft < 0 || in.ShipmentRateLcl < 0 ||
		in.TeladanQuarterlyBonus < 0 || in.TeladanSemesterBonus < 0 || in.TeladanAnnualBonus < 0 {
		return nil, apperrors.NewBadRequest("Tarif dan nominal bonus tidak boleh bernilai negatif")
	}
	existing, err := s.s3Repo.GetConfig(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat konfigurasi payroll")
	}
	if existing != nil && existing.ID != uuid.Nil {
		in.ID = existing.ID
		in.CreatedAt = existing.CreatedAt
		in.TenantID = existing.TenantID
	}
	if err := s.s3Repo.SaveConfig(ctx, &in); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan konfigurasi payroll")
	}
	return &in, nil
}

// ── Employee Compensation & Allowances ───────────────────────────────────────

func (s *Sprint3PayrollService) ListEmployeeCompensation(ctx context.Context) ([]EmployeeCompensationDTO, error) {
	emps, _, err := s.hrmRepo.ListEmployees(ctx, types.PaginationQuery{Page: 1, PerPage: 1000})
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar karyawan")
	}
	allowances, err := s.s3Repo.ListAllowances(ctx, nil)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar tunjangan")
	}
	byEmp := make(map[uuid.UUID][]domain.EmployeeAllowance)
	for _, a := range allowances {
		byEmp[a.EmployeeID] = append(byEmp[a.EmployeeID], a)
	}
	out := make([]EmployeeCompensationDTO, 0, len(emps))
	for _, e := range emps {
		items := byEmp[e.ID]
		if items == nil {
			items = []domain.EmployeeAllowance{}
		}
		pc := e.PayCycle
		if pc == "" {
			pc = domain.PayCycleMonthly
		}
		cs := e.ContractStatus
		if cs == "" {
			cs = "PERMANENT"
		}
		out = append(out, EmployeeCompensationDTO{
			EmployeeID:                  e.ID,
			NIP:                         e.NIP,
			Name:                        e.Name,
			Department:                  e.Department,
			Role:                        e.Role,
			ContractStatus:              cs,
			PayCycle:                    pc,
			OriginCity:                  e.OriginCity,
			BaseSalary:                  e.BaseSalary,
			WeeklyDailyRate:             e.WeeklyDailyRate,
			IsAttendanceDeductionExempt: e.IsAttendanceDeductionExempt,
			PTKPStatus:                  e.PTKPStatus,
			HasNPWP:                     !e.NoNPWP,
			NPWP:                        e.NPWP,
			BankName:                    e.BankName,
			BankAccountNumber:           e.BankAccountNumber,
			Allowances:                  items,
		})
	}
	return out, nil
}

func (s *Sprint3PayrollService) UpdateEmployeeCompensation(ctx context.Context, employeeID uuid.UUID, dto UpdateEmployeeCompensationDTO) (*EmployeeCompensationDTO, error) {
	if dto.BaseSalary < 0 || dto.WeeklyDailyRate < 0 {
		return nil, apperrors.NewBadRequest("Gaji pokok dan tarif harian tidak boleh negatif")
	}
	emp, err := s.hrmRepo.GetEmployeeByID(ctx, employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat data karyawan")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Karyawan tidak ditemukan")
	}
	emp.BaseSalary = dto.BaseSalary
	emp.WeeklyDailyRate = dto.WeeklyDailyRate
	emp.IsAttendanceDeductionExempt = dto.IsAttendanceDeductionExempt
	if pc := strings.ToUpper(strings.TrimSpace(dto.PayCycle)); pc == domain.PayCycleMonthly || pc == domain.PayCycleWeekly {
		emp.PayCycle = pc
	}
	if ptkp, ok := NormalizePTKPStatus(dto.PTKPStatus); ok {
		emp.PTKPStatus = ptkp
	}
	if dto.NPWP != nil {
		normNPWP, err := taxid.NPWP(*dto.NPWP)
		if err != nil {
			return nil, err
		}
		emp.NPWP = normNPWP
		if normNPWP != "" && dto.HasNPWP == nil {
			emp.NoNPWP = false
		}
	}
	if dto.HasNPWP != nil {
		emp.NoNPWP = !*dto.HasNPWP
	}
	if strings.TrimSpace(dto.BankName) != "" {
		emp.BankName = strings.TrimSpace(dto.BankName)
	}
	if strings.TrimSpace(dto.BankAccountNumber) != "" {
		emp.BankAccountNumber = strings.TrimSpace(dto.BankAccountNumber)
	}
	if err := s.hrmRepo.UpdateEmployee(ctx, emp); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui profil gaji karyawan")
	}

	items := make([]domain.EmployeeAllowance, 0, len(dto.Allowances))
	for _, in := range dto.Allowances {
		if in.Amount < 0 {
			return nil, apperrors.NewBadRequest("Nominal tunjangan tidak boleh negatif")
		}
		at := strings.ToUpper(strings.TrimSpace(in.AllowanceType))
		if at == "" {
			at = domain.AllowanceFlexible
		}
		pc := strings.ToUpper(strings.TrimSpace(in.PayCycle))
		if pc == "" {
			if at == domain.AllowanceBbmWeeklyRelocation {
				pc = domain.PayCycleWeekly
			} else {
				pc = domain.PayCycleMonthly
			}
		}
		basis := strings.ToUpper(strings.TrimSpace(in.CalculationBasis))
		if basis == "" {
			switch at {
			case domain.AllowancePosition:
				basis = "PROPORTIONAL_ATTENDANCE"
			case domain.AllowanceBbmWeeklyRelocation, domain.AllowanceBbmMonthlyCanvassing:
				basis = "DAILY_ATTENDED"
			default:
				basis = "FIXED_MONTHLY"
			}
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = at
		}
		items = append(items, domain.EmployeeAllowance{
			EmployeeID:       employeeID,
			AllowanceType:    at,
			Name:             name,
			PayCycle:         pc,
			CalculationBasis: basis,
			Amount:           in.Amount,
			IsActive:         in.IsActive,
			Notes:            strings.TrimSpace(in.Notes),
		})
	}
	if err := s.s3Repo.ReplaceEmployeeAllowances(ctx, employeeID, items); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyimpan daftar tunjangan karyawan")
	}
	saved, _ := s.s3Repo.ListAllowances(ctx, &employeeID)
	return &EmployeeCompensationDTO{
		EmployeeID:                  emp.ID,
		NIP:                         emp.NIP,
		Name:                        emp.Name,
		Department:                  emp.Department,
		Role:                        emp.Role,
		ContractStatus:              emp.ContractStatus,
		PayCycle:                    emp.PayCycle,
		OriginCity:                  emp.OriginCity,
		BaseSalary:                  emp.BaseSalary,
		WeeklyDailyRate:             emp.WeeklyDailyRate,
		IsAttendanceDeductionExempt: emp.IsAttendanceDeductionExempt,
		PTKPStatus:                  emp.PTKPStatus,
		HasNPWP:                     !emp.NoNPWP,
		NPWP:                        emp.NPWP,
		BankName:                    emp.BankName,
		BankAccountNumber:           emp.BankAccountNumber,
		Allowances:                  saved,
	}, nil
}

// ── Sales Shipment Bonuses ───────────────────────────────────────────────────

func (s *Sprint3PayrollService) CreateShipmentBonus(ctx context.Context, dto SaveShipmentBonusDTO) (*domain.ShipmentBonus, error) {
	emp, err := s.hrmRepo.GetEmployeeByID(ctx, dto.EmployeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat data sales")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Karyawan sales tidak ditemukan")
	}
	if dto.ShipmentCount <= 0 {
		dto.ShipmentCount = 1
	}
	loadType := strings.ToUpper(strings.TrimSpace(dto.LoadType))
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	unitRate := ComputeShipmentUnitRate(loadType, dto.IsNewBuyer, *cfg)
	if unitRate <= 0 {
		return nil, apperrors.NewBadRequest("loadType harus CONTAINER_40FT, CONTAINER_20FT, atau LCL_PALLET")
	}
	period := strings.TrimSpace(dto.Period)
	if period == "" && len(dto.ShipmentDate) >= 7 {
		period = dto.ShipmentDate[:7]
	}
	if period == "" {
		period = time.Now().Format("2006-01")
	}
	shipDate := strings.TrimSpace(dto.ShipmentDate)
	if shipDate == "" {
		shipDate = time.Now().Format("2006-01-02")
	}
	buyer := strings.TrimSpace(dto.BuyerName)
	if buyer == "" {
		return nil, apperrors.NewBadRequest("Nama buyer/klien wajib diisi")
	}

	b := &domain.ShipmentBonus{
		EmployeeID:      emp.ID,
		EmployeeName:    emp.Name,
		Period:          period,
		ShipmentDate:    shipDate,
		ReferenceNo:     strings.TrimSpace(dto.ReferenceNo),
		BuyerName:       buyer,
		IsNewBuyer:      dto.IsNewBuyer,
		LoadType:        loadType,
		ShipmentCount:   dto.ShipmentCount,
		AppliedUnitRate: unitRate,
		TotalBonus:      math.Round(unitRate * float64(dto.ShipmentCount)),
		Status:          "DRAFT",
		Notes:           strings.TrimSpace(dto.Notes),
	}
	if err := s.s3Repo.CreateShipmentBonus(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal mencatat bonus pengiriman")
	}
	return b, nil
}

func (s *Sprint3PayrollService) UpdateShipmentBonus(ctx context.Context, id uuid.UUID, dto SaveShipmentBonusDTO) (*domain.ShipmentBonus, error) {
	b, err := s.s3Repo.GetShipmentBonusByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat data bonus pengiriman")
	}
	if b == nil {
		return nil, apperrors.NewNotFound("Data bonus pengiriman tidak ditemukan")
	}
	if b.Status == "INCLUDED_IN_PAYROLL" {
		return nil, apperrors.NewBadRequest("Bonus pengiriman yang sudah masuk payroll tidak dapat diubah")
	}
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	loadType := strings.ToUpper(strings.TrimSpace(dto.LoadType))
	if loadType == "" {
		loadType = b.LoadType
	}
	cnt := dto.ShipmentCount
	if cnt <= 0 {
		cnt = b.ShipmentCount
	}
	unitRate := ComputeShipmentUnitRate(loadType, dto.IsNewBuyer, *cfg)
	if unitRate <= 0 {
		return nil, apperrors.NewBadRequest("loadType tidak valid")
	}
	if strings.TrimSpace(dto.Period) != "" {
		b.Period = strings.TrimSpace(dto.Period)
	}
	if strings.TrimSpace(dto.ShipmentDate) != "" {
		b.ShipmentDate = strings.TrimSpace(dto.ShipmentDate)
	}
	if strings.TrimSpace(dto.BuyerName) != "" {
		b.BuyerName = strings.TrimSpace(dto.BuyerName)
	}
	b.ReferenceNo = strings.TrimSpace(dto.ReferenceNo)
	b.IsNewBuyer = dto.IsNewBuyer
	b.LoadType = loadType
	b.ShipmentCount = cnt
	b.AppliedUnitRate = unitRate
	b.TotalBonus = math.Round(unitRate * float64(cnt))
	b.Notes = strings.TrimSpace(dto.Notes)
	if err := s.s3Repo.UpdateShipmentBonus(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui bonus pengiriman")
	}
	return b, nil
}

func (s *Sprint3PayrollService) ApproveShipmentBonus(ctx context.Context, id uuid.UUID) (*domain.ShipmentBonus, error) {
	b, err := s.s3Repo.GetShipmentBonusByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat bonus pengiriman")
	}
	if b == nil {
		return nil, apperrors.NewNotFound("Data bonus pengiriman tidak ditemukan")
	}
	b.Status = "APPROVED"
	if err := s.s3Repo.UpdateShipmentBonus(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyetujui bonus pengiriman")
	}
	return b, nil
}

func (s *Sprint3PayrollService) DeleteShipmentBonus(ctx context.Context, id uuid.UUID) error {
	b, err := s.s3Repo.GetShipmentBonusByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memuat bonus pengiriman")
	}
	if b == nil {
		return apperrors.NewNotFound("Data bonus pengiriman tidak ditemukan")
	}
	if b.Status == "INCLUDED_IN_PAYROLL" {
		return apperrors.NewBadRequest("Bonus yang sudah masuk payroll tidak dapat dihapus")
	}
	return s.s3Repo.DeleteShipmentBonus(ctx, id)
}

func (s *Sprint3PayrollService) ListShipmentBonuses(ctx context.Context, period string, employeeID *uuid.UUID) ([]domain.ShipmentBonus, error) {
	items, err := s.s3Repo.ListShipmentBonuses(ctx, strings.TrimSpace(period), employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar bonus pengiriman")
	}
	return items, nil
}

// ── Teladan Rewards & Streak Checker ─────────────────────────────────────────

func (s *Sprint3PayrollService) EvaluateTeladanCandidates(ctx context.Context, dto EvaluateTeladanDTO) ([]domain.TeladanReward, error) {
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	rewardType := strings.ToUpper(strings.TrimSpace(dto.RewardType))
	if rewardType == "" {
		rewardType = domain.TeladanQuarterly
	}
	endMonth := strings.TrimSpace(dto.EndMonth)
	if endMonth == "" {
		endMonth = time.Now().Format("2006-01")
	}
	endT, err := time.Parse("2006-01", endMonth)
	if err != nil {
		return nil, apperrors.NewBadRequest("endMonth harus berformat YYYY-MM")
	}

	var monthsNeeded int
	var bonusAmt float64
	switch rewardType {
	case domain.TeladanQuarterly:
		monthsNeeded = maxIntVal(1, cfg.TeladanQuarterlyMonths)
		bonusAmt = cfg.TeladanQuarterlyBonus
	case domain.TeladanSemester:
		monthsNeeded = maxIntVal(1, cfg.TeladanSemesterMonths)
		bonusAmt = cfg.TeladanSemesterBonus
	case domain.TeladanAnnual:
		monthsNeeded = maxIntVal(1, cfg.TeladanAnnualMonths)
		bonusAmt = cfg.TeladanAnnualBonus
	default:
		return nil, apperrors.NewBadRequest("rewardType harus QUARTERLY_3M, SEMESTER_6M, atau ANNUAL_12M")
	}

	startT := endT.AddDate(0, -(monthsNeeded - 1), 0)
	startMonth := startT.Format("2006-01")
	periodLabel := fmt.Sprintf("%s_%s..%s", rewardType, startMonth, endMonth)

	emps, err := s.hrisRepo.ListAllActiveEmployees(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat karyawan aktif")
	}

	type candidate struct {
		reward  domain.TeladanReward
		avgMins float64
	}
	var eligible []candidate

	for _, emp := range emps {
		if emp.PayCycle == domain.PayCycleWeekly || emp.ContractStatus == hrmdomain.ContractFreelance {
			continue
		}
		allMonthsClean := true
		totalOnTime := 0
		totalLate := 0
		totalAbsent := 0
		var avgSum float64
		var avgCount int

		for m := 0; m < monthsNeeded; m++ {
			cur := startT.AddDate(0, m, 0)
			ym := cur.Format("2006-01")
			mStart, mEnd, _ := monthDateBounds(ym)
			recs, err := s.hrisRepo.ListAttendanceByDateRange(ctx, emp.NIP, mStart, mEnd)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal membaca data absensi")
			}
			attended, late, avgMins := SummarizeAttendanceInRange(recs, *cfg)
			var unpaid int
			if s.leaveRepo != nil {
				leaves, _ := s.leaveRepo.FindOverlapping(ctx, emp.ID, mStart, mEnd)
				unpaid = LeaveDaysInRange(leaves, mStart, mEnd, true, isUnpaidLeaveType)
			}
			if attended == 0 || late > 0 || (cfg.TeladanRequireZeroAbsence && unpaid > 0) {
				allMonthsClean = false
			}
			totalOnTime += attended - late
			totalLate += late
			totalAbsent += unpaid
			if avgMins < 9000 {
				avgSum += avgMins
				avgCount++
			}
		}

		if !allMonthsClean {
			continue
		}
		avgClockIn := 9999.0
		if avgCount > 0 {
			avgClockIn = avgSum / float64(avgCount)
		}
		eligible = append(eligible, candidate{
			avgMins: avgClockIn,
			reward: domain.TeladanReward{
				EmployeeID:    emp.ID,
				EmployeeName:  emp.Name,
				Department:    emp.Department,
				RewardType:    rewardType,
				PeriodLabel:   periodLabel,
				StartMonth:    startMonth,
				EndMonth:      endMonth,
				StreakMonths:  monthsNeeded,
				OnTimeDays:    totalOnTime,
				LateCount:     totalLate,
				AbsentCount:   totalAbsent,
				BonusAmount:   bonusAmt,
				Status:        "ELIGIBLE",
				IsPopupActive: true,
			},
		})
	}

	sort.SliceStable(eligible, func(i, j int) bool {
		if eligible[i].reward.OnTimeDays != eligible[j].reward.OnTimeDays {
			return eligible[i].reward.OnTimeDays > eligible[j].reward.OnTimeDays
		}
		return eligible[i].avgMins < eligible[j].avgMins
	})
	if strings.EqualFold(cfg.TeladanSelectionMode, "TOP_3") && len(eligible) > 3 {
		eligible = eligible[:3]
	}

	out := make([]domain.TeladanReward, 0, len(eligible))
	for i := range eligible {
		if err := s.s3Repo.UpsertTeladanReward(ctx, &eligible[i].reward); err != nil {
			return nil, apperrors.NewInternal(err, "Gagal menyimpan kandidat karyawan teladan")
		}
		out = append(out, eligible[i].reward)
	}
	return out, nil
}

func (s *Sprint3PayrollService) ApproveTeladanReward(ctx context.Context, id uuid.UUID) (*domain.TeladanReward, error) {
	r, err := s.s3Repo.GetTeladanRewardByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat reward teladan")
	}
	if r == nil {
		return nil, apperrors.NewNotFound("Reward teladan tidak ditemukan")
	}
	r.Status = "APPROVED"
	r.IsPopupActive = true
	if err := s.s3Repo.UpdateTeladanReward(ctx, r); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal menyetujui reward teladan")
	}
	return r, nil
}

func (s *Sprint3PayrollService) ListTeladanRewards(ctx context.Context, periodLabel string, employeeID *uuid.UUID) ([]domain.TeladanReward, error) {
	items, err := s.s3Repo.ListTeladanRewards(ctx, periodLabel, employeeID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar karyawan teladan")
	}
	return items, nil
}

func (s *Sprint3PayrollService) GetMyTeladanBanner(ctx context.Context, userID uuid.UUID, email string) (*TeladanBannerDTO, error) {
	emp, err := s.hrisRepo.FindEmployeeByEmailOrUser(ctx, userID, email)
	if err != nil || emp == nil {
		return nil, nil
	}
	banners, err := s.s3Repo.ListActiveTeladanBanners(ctx, emp.ID)
	if err != nil || len(banners) == 0 {
		return nil, nil
	}
	top := banners[0]
	label := "3 Bulanan"
	switch top.RewardType {
	case domain.TeladanSemester:
		label = "Semester"
	case domain.TeladanAnnual:
		label = "Akhir Tahun"
	}
	return &TeladanBannerDTO{
		ID:           top.ID,
		RewardType:   top.RewardType,
		PeriodLabel:  top.PeriodLabel,
		StreakMonths: top.StreakMonths,
		OnTimeDays:   top.OnTimeDays,
		BonusAmount:  top.BonusAmount,
		Message:      fmt.Sprintf("Selamat %s! Anda terpilih sebagai Karyawan Teladan (%s) dengan %d bulan berturut-turut tanpa keterlambatan.", emp.Name, label, top.StreakMonths),
	}, nil
}

func (s *Sprint3PayrollService) DismissMyTeladanBanner(ctx context.Context, userID uuid.UUID, email string, rewardID uuid.UUID) error {
	emp, err := s.hrisRepo.FindEmployeeByEmailOrUser(ctx, userID, email)
	if err != nil || emp == nil {
		return apperrors.NewNotFound("Profil karyawan tidak ditemukan")
	}
	r, err := s.s3Repo.GetTeladanRewardByID(ctx, rewardID)
	if err != nil || r == nil || r.EmployeeID != emp.ID {
		return apperrors.NewNotFound("Notifikasi reward teladan tidak ditemukan")
	}
	now := time.Now().UTC()
	r.IsPopupActive = false
	r.PopupSeenAt = &now
	return s.s3Repo.UpdateTeladanReward(ctx, r)
}

// ── Monthly & Weekly Payroll Runs ────────────────────────────────────────────

func (s *Sprint3PayrollService) CalculateMonthlyRun(ctx context.Context, dto CalculateMonthlyRunDTO) ([]PayrollEntryResponseDTO, error) {
	period := strings.TrimSpace(dto.Period)
	pStart, pEnd, err := monthDateBounds(period)
	if err != nil {
		return nil, apperrors.NewBadRequest(err.Error())
	}
	taxMethod := strings.ToLower(strings.TrimSpace(dto.TaxMethod))
	if taxMethod == "" {
		taxMethod = "auto"
	}

	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	emps, err := s.hrisRepo.ListAllActiveEmployees(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat karyawan aktif")
	}
	allAllowances, err := s.s3Repo.ListAllowances(ctx, nil)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat data tunjangan")
	}
	allowByEmp := make(map[uuid.UUID][]domain.EmployeeAllowance)
	for _, a := range allAllowances {
		if a.IsActive {
			allowByEmp[a.EmployeeID] = append(allowByEmp[a.EmployeeID], a)
		}
	}

	allShipments, _ := s.s3Repo.ListShipmentBonuses(ctx, period, nil)
	shipByEmp := make(map[uuid.UUID][]domain.ShipmentBonus)
	for _, sb := range allShipments {
		if sb.Status == "APPROVED" || sb.Status == "INCLUDED_IN_PAYROLL" {
			shipByEmp[sb.EmployeeID] = append(shipByEmp[sb.EmployeeID], sb)
		}
	}

	allTeladan, _ := s.s3Repo.ListTeladanRewards(ctx, "", nil)
	teladanByEmp := make(map[uuid.UUID][]domain.TeladanReward)
	for _, tr := range allTeladan {
		if tr.EndMonth == period && (tr.Status == "APPROVED" || tr.Status == "PAID_IN_PAYROLL") {
			teladanByEmp[tr.EmployeeID] = append(teladanByEmp[tr.EmployeeID], tr)
		}
	}

	workDays := maxIntVal(1, cfg.MonthlyWorkDays)
	includeSat := workDays >= 24

	results := make([]PayrollEntryResponseDTO, 0)
	for _, emp := range emps {
		if emp.PayCycle == domain.PayCycleWeekly || emp.ContractStatus == hrmdomain.ContractFreelance {
			continue
		}
		existing, err := s.s3Repo.FindEntryByEmpPeriodCategory(ctx, emp.ID, period, domain.PayCycleMonthly, domain.EntryCategoryRegular)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memeriksa data payroll")
		}
		if existing != nil && (existing.Status == "approved" || existing.Status == "paid") {
			results = append(results, *ToPayrollEntryResponse(existing))
			continue
		}

		recs, err := s.hrisRepo.ListAttendanceByDateRange(ctx, emp.NIP, pStart, pEnd)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat data absensi")
		}
		attendedDays, lateCount, _ := SummarizeAttendanceInRange(recs, *cfg)

		var unpaidDays, sickDays int
		if s.leaveRepo != nil {
			leaves, err := s.leaveRepo.FindOverlapping(ctx, emp.ID, pStart, pEnd)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal memuat data cuti/izin")
			}
			unpaidDays = LeaveDaysInRange(leaves, pStart, pEnd, includeSat, isUnpaidLeaveType)
			sickDays = LeaveDaysInRange(leaves, pStart, pEnd, includeSat, isSickLeaveType)
		}
		if len(recs) == 0 {
			attendedDays = maxIntVal(0, workDays-unpaidDays-sickDays)
		}

		// Attendance deduction on base salary (0 if exempt!)
		deductAbs, deductLate := ComputeAttendanceDeductions(emp.BaseSalary, *cfg, workDays, unpaidDays, lateCount, emp.IsAttendanceDeductionExempt)

		// Allowances (Monthly items only; BBM_WEEKLY_RELOCATION is excluded from monthly)
		var posBase, bbmMonthly, kosAmt, flexAmt float64
		for _, a := range allowByEmp[emp.ID] {
			if a.PayCycle == domain.PayCycleWeekly || a.AllowanceType == domain.AllowanceBbmWeeklyRelocation {
				continue
			}
			switch a.AllowanceType {
			case domain.AllowancePosition:
				posBase += a.Amount
			case domain.AllowanceBbmMonthlyCanvassing:
				rate := a.Amount
				if rate <= 0 {
					rate = cfg.BbmMonthlySalesDailyRate
				}
				bbmMonthly += ComputeBbmMonthlySales(attendedDays, rate)
			case domain.AllowanceBoardingKos:
				kosAmt += a.Amount
			default:
				flexAmt += a.Amount
			}
		}
		posNet, posDeduct := ComputePositionAllowance(posBase, *cfg, workDays, lateCount, sickDays, unpaidDays)
		totalAllowance := round2(posNet + bbmMonthly + kosAmt + flexAmt)

		// Shipment & Teladan bonuses
		var bonusShip, bonusTel float64
		for _, sb := range shipByEmp[emp.ID] {
			bonusShip += sb.TotalBonus
		}
		for _, tr := range teladanByEmp[emp.ID] {
			bonusTel += tr.BonusAmount
		}

		// Overtime, canteen, advance, cooperative (monthly-only!)
		var overtimePay, deductCanteen, deductAdvance, deductCoop float64
		if s.overtime != nil && emp.NIP != "" {
			if mins, err := s.overtime.ApprovedOvertimeMinutes(ctx, emp.NIP, period); err == nil && len(mins) > 0 {
				overtimePay = OvertimePayFor(emp.BaseSalary, mins)
			}
		}
		grossBeforeMonthlyDed := emp.BaseSalary + totalAllowance + bonusShip + bonusTel + overtimePay
		if s.canteen != nil && emp.NIP != "" {
			if amt, err := s.canteen.CanteenAmountFor(ctx, emp.NIP, period); err == nil {
				deductCanteen = math.Min(round2(amt), math.Max(0, grossBeforeMonthlyDed))
			}
		}
		if s.advances != nil && emp.NIP != "" {
			if amt, err := s.advances.AdvanceAmountFor(ctx, emp.NIP, period); err == nil {
				deductAdvance = math.Min(round2(amt), math.Max(0, grossBeforeMonthlyDed-deductCanteen))
			}
		}
		if s.coopRepo != nil {
			if loans, err := s.coopRepo.ListActiveLoansByEmployeeID(ctx, emp.ID); err == nil {
				for _, l := range loans {
					deductCoop += l.MonthlyDeduction
				}
			}
		}

		ptkpStatus := emp.PTKPStatus
		if s, ok := NormalizePTKPStatus(ptkpStatus); ok {
			ptkpStatus = s
		} else {
			ptkpStatus = DefaultPTKPStatus
		}
		var deductTax float64
		if taxMethod == "auto" {
			grossTaxable := emp.BaseSalary + totalAllowance + bonusShip + bonusTel + overtimePay - deductAbs - deductLate
			deductTax = EstimateMonthlyPPh21(grossTaxable, ptkpStatus, !emp.NoNPWP)
		}

		bdBytes, _ := json.Marshal(map[string]any{
			"workDaysTarget":             workDays,
			"attendedDays":               attendedDays,
			"sickDays":                   sickDays,
			"unpaidDays":                 unpaidDays,
			"lateCount":                  lateCount,
			"isAttendanceExempt":         emp.IsAttendanceDeductionExempt,
			"positionAllowanceBase":      posBase,
			"positionAllowanceDeduction": posDeduct,
			"positionAllowanceNet":       posNet,
			"bbmMonthly":                 bbmMonthly,
			"kos":                        kosAmt,
			"flexible":                   flexAmt,
			"shipmentBonus":              bonusShip,
			"teladanBonus":               bonusTel,
		})

		entry := existing
		if entry == nil {
			entry = &domain.PayrollEntry{
				Period:        period,
				EmployeeID:    &emp.ID,
				PayCycle:      domain.PayCycleMonthly,
				EntryCategory: domain.EntryCategoryRegular,
			}
		}
		entry.PeriodStart = pStart
		entry.PeriodEnd = pEnd
		entry.NIP = emp.NIP
		entry.EmployeeName = emp.Name
		entry.Department = emp.Department
		entry.BaseSalary = emp.BaseSalary
		entry.Allowance = totalAllowance
		entry.AllowancePositionBase = posBase
		entry.DeductionPositionAllowance = posDeduct
		entry.AllowancePosition = posNet
		entry.AllowanceBbm = bbmMonthly
		entry.AllowanceKos = kosAmt
		entry.AllowanceFlexible = flexAmt
		entry.BonusShipment = bonusShip
		entry.BonusTeladan = bonusTel
		entry.OvertimePay = overtimePay
		entry.DeductionAbsence = deductAbs
		entry.DeductionLate = deductLate
		entry.DeductionCanteen = deductCanteen
		entry.DeductionAdvance = deductAdvance
		entry.DeductionCoop = deductCoop
		entry.DeductionTax = deductTax
		entry.TaxMethod = taxMethod
		entry.PTKPStatus = ptkpStatus
		entry.PaymentBank = emp.BankName
		entry.BankAccount = emp.BankAccountNumber
		entry.AttendedDays = attendedDays
		entry.SickDays = sickDays
		entry.UnpaidDays = unpaidDays
		entry.LateCount = lateCount
		entry.WorkDaysTarget = workDays
		entry.IsAttendanceExemptSnapshot = emp.IsAttendanceDeductionExempt
		entry.BreakdownJSON = string(bdBytes)
		entry.Status = "calculated"
		computeTakeHomePay(entry)

		if entry.ID == uuid.Nil {
			if err := s.repo.CreateEntry(ctx, entry); err != nil {
				return nil, apperrors.NewInternal(err, "Gagal membuat entri payroll bulanan")
			}
		} else {
			if err := s.repo.UpdateEntry(ctx, entry); err != nil {
				return nil, apperrors.NewInternal(err, "Gagal memperbarui entri payroll bulanan")
			}
		}

		// Link bonuses back to payroll entry
		for i := range shipByEmp[emp.ID] {
			sb := shipByEmp[emp.ID][i]
			sb.Status = "INCLUDED_IN_PAYROLL"
			sb.PayrollEntryID = &entry.ID
			_ = s.s3Repo.UpdateShipmentBonus(ctx, &sb)
		}
		for i := range teladanByEmp[emp.ID] {
			tr := teladanByEmp[emp.ID][i]
			tr.Status = "PAID_IN_PAYROLL"
			tr.PayrollEntryID = &entry.ID
			_ = s.s3Repo.UpdateTeladanReward(ctx, &tr)
		}

		results = append(results, *ToPayrollEntryResponse(entry))
	}
	return results, nil
}

func (s *Sprint3PayrollService) CalculateWeeklyRun(ctx context.Context, dto CalculateWeeklyRunDTO) ([]PayrollEntryResponseDTO, error) {
	pStart := strings.TrimSpace(dto.PeriodStart)
	pEnd := strings.TrimSpace(dto.PeriodEnd)
	if _, err := time.Parse("2006-01-02", pStart); err != nil {
		return nil, apperrors.NewBadRequest("periodStart harus berformat YYYY-MM-DD")
	}
	if _, err := time.Parse("2006-01-02", pEnd); err != nil || pEnd < pStart {
		return nil, apperrors.NewBadRequest("periodEnd harus berformat YYYY-MM-DD dan >= periodStart")
	}
	periodKey := pStart + ".." + pEnd

	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	emps, err := s.hrisRepo.ListAllActiveEmployees(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat karyawan aktif")
	}
	allAllowances, err := s.s3Repo.ListAllowances(ctx, nil)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar tunjangan")
	}
	allowByEmp := make(map[uuid.UUID][]domain.EmployeeAllowance)
	for _, a := range allAllowances {
		if a.IsActive {
			allowByEmp[a.EmployeeID] = append(allowByEmp[a.EmployeeID], a)
		}
	}

	weeklyTarget := maxIntVal(1, cfg.WeeklyWorkDays)
	includeSat := weeklyTarget >= 6
	results := make([]PayrollEntryResponseDTO, 0)

	for _, emp := range emps {
		recs, err := s.hrisRepo.ListAttendanceByDateRange(ctx, emp.NIP, pStart, pEnd)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal membaca absensi mingguan")
		}
		attendedDays, lateCount, _ := SummarizeAttendanceInRange(recs, *cfg)
		var unpaidDays, sickDays int
		if s.leaveRepo != nil {
			leaves, err := s.leaveRepo.FindOverlapping(ctx, emp.ID, pStart, pEnd)
			if err != nil {
				return nil, apperrors.NewInternal(err, "Gagal membaca data cuti/sakit mingguan")
			}
			unpaidDays = LeaveDaysInRange(leaves, pStart, pEnd, includeSat, isUnpaidLeaveType)
			sickDays = LeaveDaysInRange(leaves, pStart, pEnd, includeSat, isSickLeaveType)
		}
		if len(recs) == 0 {
			attendedDays = maxIntVal(0, weeklyTarget-unpaidDays-sickDays)
		}
		if attendedDays > weeklyTarget {
			attendedDays = weeklyTarget
		}

		// Part A: Freelance Weekly Payroll
		if emp.PayCycle == domain.PayCycleWeekly || emp.ContractStatus == hrmdomain.ContractFreelance {
			existing, _ := s.s3Repo.FindEntryByEmpPeriodCategory(ctx, emp.ID, periodKey, domain.PayCycleWeekly, domain.EntryCategoryRegular)
			if existing != nil && (existing.Status == "approved" || existing.Status == "paid") {
				results = append(results, *ToPayrollEntryResponse(existing))
			} else {
				weeklyGross := 0.0
				if emp.WeeklyDailyRate > 0 {
					weeklyGross = math.Round(float64(attendedDays) * emp.WeeklyDailyRate)
				} else if emp.BaseSalary > 0 {
					weeklyGross = math.Round(emp.BaseSalary)
				}
				var flexWeekly float64
				for _, a := range allowByEmp[emp.ID] {
					if a.PayCycle == domain.PayCycleWeekly {
						if a.AllowanceType == domain.AllowanceBbmWeeklyRelocation {
							rate := a.Amount
							if rate <= 0 {
								rate = cfg.BbmWeeklyDailyRate
							}
							flexWeekly += ComputeBbmWeekly(attendedDays, rate)
						} else {
							flexWeekly += a.Amount
						}
					}
				}
				_, deductLate := ComputeAttendanceDeductions(weeklyGross, *cfg, weeklyTarget, 0, lateCount, emp.IsAttendanceDeductionExempt)

				entry := existing
				if entry == nil {
					entry = &domain.PayrollEntry{
						Period:        periodKey,
						EmployeeID:    &emp.ID,
						PayCycle:      domain.PayCycleWeekly,
						EntryCategory: domain.EntryCategoryRegular,
					}
				}
				entry.PeriodStart = pStart
				entry.PeriodEnd = pEnd
				entry.NIP = emp.NIP
				entry.EmployeeName = emp.Name
				entry.Department = emp.Department
				entry.BaseSalary = weeklyGross
				entry.Allowance = flexWeekly
				entry.AllowanceFlexible = flexWeekly
				entry.DeductionLate = deductLate
				entry.AttendedDays = attendedDays
				entry.SickDays = sickDays
				entry.UnpaidDays = unpaidDays
				entry.LateCount = lateCount
				entry.WorkDaysTarget = weeklyTarget
				entry.IsAttendanceExemptSnapshot = emp.IsAttendanceDeductionExempt
				entry.PaymentBank = emp.BankName
				entry.BankAccount = emp.BankAccountNumber
				entry.TaxMethod = "manual"
				entry.Status = "calculated"
				computeTakeHomePay(entry)

				if entry.ID == uuid.Nil {
					_ = s.repo.CreateEntry(ctx, entry)
				} else {
					_ = s.repo.UpdateEntry(ctx, entry)
				}
				results = append(results, *ToPayrollEntryResponse(entry))
			}
		}

		// Part B: Weekly Relocation BBM Allowance (outside monthly salary for legacy employees)
		var bbmRelocRate float64
		hasWeeklyBbm := false
		for _, a := range allowByEmp[emp.ID] {
			if a.AllowanceType == domain.AllowanceBbmWeeklyRelocation {
				hasWeeklyBbm = true
				if a.Amount > 0 {
					bbmRelocRate = a.Amount
				} else {
					bbmRelocRate = cfg.BbmWeeklyDailyRate
				}
				break
			}
		}
		if hasWeeklyBbm && emp.PayCycle != domain.PayCycleWeekly {
			existing, _ := s.s3Repo.FindEntryByEmpPeriodCategory(ctx, emp.ID, periodKey, domain.PayCycleWeekly, domain.EntryCategoryWeeklyBbmRelocation)
			if existing != nil && (existing.Status == "approved" || existing.Status == "paid") {
				results = append(results, *ToPayrollEntryResponse(existing))
				continue
			}
			bbmAmt := ComputeBbmWeekly(attendedDays, bbmRelocRate)
			bdBytes, _ := json.Marshal(map[string]any{
				"scheme":       "BBM_WEEKLY_RELOCATION",
				"dailyRate":    bbmRelocRate,
				"attendedDays": attendedDays,
				"sickDays":     sickDays,
				"unpaidDays":   unpaidDays,
				"targetDays":   weeklyTarget,
			})
			entry := existing
			if entry == nil {
				entry = &domain.PayrollEntry{
					Period:        periodKey,
					EmployeeID:    &emp.ID,
					PayCycle:      domain.PayCycleWeekly,
					EntryCategory: domain.EntryCategoryWeeklyBbmRelocation,
				}
			}
			entry.PeriodStart = pStart
			entry.PeriodEnd = pEnd
			entry.NIP = emp.NIP
			entry.EmployeeName = emp.Name
			entry.Department = emp.Department
			entry.BaseSalary = 0
			entry.Allowance = bbmAmt
			entry.AllowanceBbm = bbmAmt
			entry.AttendedDays = attendedDays
			entry.SickDays = sickDays
			entry.UnpaidDays = unpaidDays
			entry.LateCount = lateCount
			entry.WorkDaysTarget = weeklyTarget
			entry.PaymentBank = emp.BankName
			entry.BankAccount = emp.BankAccountNumber
			entry.TaxMethod = "manual"
			entry.BreakdownJSON = string(bdBytes)
			entry.Status = "calculated"
			computeTakeHomePay(entry)

			if entry.ID == uuid.Nil {
				_ = s.repo.CreateEntry(ctx, entry)
			} else {
				_ = s.repo.UpdateEntry(ctx, entry)
			}
			results = append(results, *ToPayrollEntryResponse(entry))
		}
	}
	return results, nil
}

func (s *Sprint3PayrollService) ListEntriesFiltered(ctx context.Context, period, payCycle, entryCategory, search string, page, perPage int) ([]PayrollEntryResponseDTO, types.PaginationMeta, error) {
	items, total, err := s.s3Repo.ListEntriesFiltered(ctx, period, payCycle, entryCategory, search, page, perPage)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Gagal memuat rekap payroll")
	}
	return ToPayrollEntryResponseList(items), types.NewPaginationMeta(total, page, perPage), nil
}

// ── Company Regulations (PP) & Severance Reference ───────────────────────────

func defaultSeveranceRulesJSON() string {
	rules := []map[string]any{
		{"minYears": 0, "maxYears": 1, "label": "< 1 Tahun", "severanceMonths": 1, "serviceAwardMonths": 0},
		{"minYears": 1, "maxYears": 2, "label": "1 s/d < 2 Tahun", "severanceMonths": 2, "serviceAwardMonths": 0},
		{"minYears": 2, "maxYears": 3, "label": "2 s/d < 3 Tahun", "severanceMonths": 3, "serviceAwardMonths": 0},
		{"minYears": 3, "maxYears": 4, "label": "3 s/d < 4 Tahun", "severanceMonths": 4, "serviceAwardMonths": 2},
		{"minYears": 4, "maxYears": 5, "label": "4 s/d < 5 Tahun", "severanceMonths": 5, "serviceAwardMonths": 2},
		{"minYears": 5, "maxYears": 6, "label": "5 s/d < 6 Tahun", "severanceMonths": 6, "serviceAwardMonths": 2},
		{"minYears": 6, "maxYears": 7, "label": "6 s/d < 7 Tahun", "severanceMonths": 7, "serviceAwardMonths": 3},
		{"minYears": 7, "maxYears": 8, "label": "7 s/d < 8 Tahun", "severanceMonths": 8, "serviceAwardMonths": 3},
		{"minYears": 8, "maxYears": 99, "label": ">= 8 Tahun", "severanceMonths": 9, "serviceAwardMonths": 3},
	}
	b, _ := json.Marshal(rules)
	return string(b)
}

func (s *Sprint3PayrollService) UploadRegulation(ctx context.Context, dto SaveRegulationDTO, filename string, data []byte) (*domain.CompanyRegulation, error) {
	title := strings.TrimSpace(dto.Title)
	if title == "" {
		return nil, apperrors.NewBadRequest("Judul Peraturan Perusahaan (PP) wajib diisi")
	}
	var fileName, contentType, storageKey string
	var fileSize int64
	if len(data) > 0 {
		stored, err := attachment.Save(ctx, s.store, "payroll/regulations", filename, data)
		if err != nil {
			return nil, err
		}
		fileName = stored.Name
		contentType = stored.ContentType
		fileSize = stored.Size
		storageKey = stored.Key
	}

	ver := strings.TrimSpace(dto.Version)
	if ver == "" {
		ver = "1.0"
	}
	cat := strings.TrimSpace(dto.Category)
	if cat == "" {
		cat = "PP & Pesangon"
	}
	rulesJSON := strings.TrimSpace(dto.SeveranceRulesJSON)
	if rulesJSON == "" {
		rulesJSON = defaultSeveranceRulesJSON()
	}
	active := true
	if dto.IsActive != nil {
		active = *dto.IsActive
	}
	vis := false
	if dto.IsVisibleToEmployees != nil {
		vis = *dto.IsVisibleToEmployees
	}

	reg := &domain.CompanyRegulation{
		Title:                title,
		Version:              ver,
		EffectiveDate:        strings.TrimSpace(dto.EffectiveDate),
		Category:             cat,
		SummaryNotes:         strings.TrimSpace(dto.SummaryNotes),
		SeveranceRulesJSON:   rulesJSON,
		FileName:             fileName,
		ContentType:          contentType,
		FileSize:             fileSize,
		StorageKey:           storageKey,
		IsActive:             active,
		IsVisibleToEmployees: vis,
		UploadedBy:           actor.DisplayNameFrom(ctx),
	}
	if err := s.s3Repo.CreateRegulation(ctx, reg); err != nil {
		if storageKey != "" {
			attachment.Discard(ctx, s.store, storageKey)
		}
		return nil, apperrors.NewInternal(err, "Gagal menyimpan dokumen Peraturan Perusahaan")
	}
	return reg, nil
}

func (s *Sprint3PayrollService) UpdateRegulation(ctx context.Context, id uuid.UUID, dto SaveRegulationDTO) (*domain.CompanyRegulation, error) {
	reg, err := s.s3Repo.GetRegulationByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat Peraturan Perusahaan")
	}
	if reg == nil {
		return nil, apperrors.NewNotFound("Dokumen Peraturan Perusahaan tidak ditemukan")
	}
	if strings.TrimSpace(dto.Title) != "" {
		reg.Title = strings.TrimSpace(dto.Title)
	}
	if strings.TrimSpace(dto.Version) != "" {
		reg.Version = strings.TrimSpace(dto.Version)
	}
	reg.EffectiveDate = strings.TrimSpace(dto.EffectiveDate)
	if strings.TrimSpace(dto.Category) != "" {
		reg.Category = strings.TrimSpace(dto.Category)
	}
	reg.SummaryNotes = strings.TrimSpace(dto.SummaryNotes)
	if strings.TrimSpace(dto.SeveranceRulesJSON) != "" {
		reg.SeveranceRulesJSON = strings.TrimSpace(dto.SeveranceRulesJSON)
	}
	if dto.IsActive != nil {
		reg.IsActive = *dto.IsActive
	}
	if dto.IsVisibleToEmployees != nil {
		reg.IsVisibleToEmployees = *dto.IsVisibleToEmployees
	}
	if err := s.s3Repo.UpdateRegulation(ctx, reg); err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memperbarui Peraturan Perusahaan")
	}
	return reg, nil
}

func (s *Sprint3PayrollService) DeleteRegulation(ctx context.Context, id uuid.UUID) error {
	reg, err := s.s3Repo.GetRegulationByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Gagal memuat Peraturan Perusahaan")
	}
	if reg == nil {
		return apperrors.NewNotFound("Dokumen Peraturan Perusahaan tidak ditemukan")
	}
	if err := s.s3Repo.DeleteRegulation(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Gagal menghapus dokumen")
	}
	if reg.StorageKey != "" {
		attachment.Discard(ctx, s.store, reg.StorageKey)
	}
	return nil
}

func (s *Sprint3PayrollService) ListRegulations(ctx context.Context, visibleToEmployeesOnly bool) ([]domain.CompanyRegulation, error) {
	items, err := s.s3Repo.ListRegulations(ctx, visibleToEmployeesOnly)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memuat daftar Peraturan Perusahaan")
	}
	return items, nil
}

func (s *Sprint3PayrollService) GetRegulationFile(ctx context.Context, id uuid.UUID, publicOnly bool) (*domain.CompanyRegulation, []byte, error) {
	reg, err := s.s3Repo.GetRegulationByID(ctx, id)
	if err != nil {
		return nil, nil, apperrors.NewInternal(err, "Gagal memuat Peraturan Perusahaan")
	}
	if reg == nil || (publicOnly && (!reg.IsActive || !reg.IsVisibleToEmployees)) {
		return nil, nil, apperrors.NewNotFound("Dokumen Peraturan Perusahaan tidak ditemukan")
	}
	if reg.StorageKey == "" {
		return nil, nil, apperrors.NewNotFound("Dokumen tidak memiliki berkas terlampir")
	}
	data, err := attachment.Load(ctx, s.store, reg.StorageKey)
	if err != nil {
		return nil, nil, err
	}
	return reg, data, nil
}

func maxIntVal(a, b int) int {
	if a > b {
		return a
	}
	return b
}
