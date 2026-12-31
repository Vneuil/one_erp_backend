package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/taxid"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type HRMUseCase interface {
	CreateEmployee(ctx context.Context, dto CreateEmployeeDTO) (*EmployeeResponseDTO, error)
	UpdateEmployee(ctx context.Context, id uuid.UUID, dto UpdateEmployeeDTO) (*EmployeeResponseDTO, error)
	DeleteEmployee(ctx context.Context, id uuid.UUID) error
	Organization(ctx context.Context) (*Organization, error)
	GetEmployeeByID(ctx context.Context, id uuid.UUID) (*EmployeeResponseDTO, error)
	ListEmployees(ctx context.Context, query types.PaginationQuery) ([]EmployeeResponseDTO, types.PaginationMeta, error)

	RecordClockIn(ctx context.Context, dto ClockInDTO) (*AttendanceResponseDTO, error)
	RecordClockOut(ctx context.Context, dto ClockOutDTO) (*AttendanceResponseDTO, error)
	ListAttendance(ctx context.Context, query types.PaginationQuery) ([]AttendanceResponseDTO, types.PaginationMeta, error)

	CreateAttendanceLocation(ctx context.Context, dto CreateAttendanceLocationDTO) (*AttendanceLocationResponseDTO, error)
	ListAttendanceLocations(ctx context.Context) ([]AttendanceLocationResponseDTO, error)
	DeleteAttendanceLocation(ctx context.Context, id uuid.UUID) error

	SeedInitialData(ctx context.Context) error
}

type hrmUseCase struct {
	repo        domain.HRMRepository
	provisioner AccountProvisioner
	companyID   *uuid.UUID
	now         func() time.Time // injectable clock for tests
}

func NewHRMUseCase(repo domain.HRMRepository) HRMUseCase {
	return &hrmUseCase{repo: repo, now: time.Now}
}

func NewHRMUseCaseWithProvisioner(repo domain.HRMRepository, provisioner AccountProvisioner, companyID *uuid.UUID) HRMUseCase {
	return &hrmUseCase{
		repo:        repo,
		provisioner: provisioner,
		companyID:   companyID,
		now:         time.Now,
	}
}

func (uc *hrmUseCase) CreateEmployee(ctx context.Context, dto CreateEmployeeDTO) (*EmployeeResponseDTO, error) {
	if !actor.CanEditPayroll(ctx) && (dto.BaseSalary > 0 || dto.WeeklyDailyRate > 0) {
		return nil, apperrors.NewForbidden("Role Anda tidak memiliki izin pada modul Payroll untuk mengisi nominal gaji karyawan.")
	}

	name := strings.TrimSpace(dto.Name)
	nip := strings.TrimSpace(dto.NIP)

	if name == "" || nip == "" {
		return nil, apperrors.NewBadRequest("Employee Name and NIP are required")
	}

	dept := dto.Department
	if dept == "" {
		dept = "General"
	}
	role := dto.Role
	if role == "" {
		role = "Staff"
	}

	contractStatus := strings.ToUpper(strings.TrimSpace(dto.ContractStatus))
	if contractStatus == "" {
		contractStatus = inferContractStatus(dto.ContractType)
	}
	if !validContractStatus(contractStatus) {
		return nil, apperrors.NewBadRequest("contractStatus must be PROBATION_3M, CONTRACT_1Y, PERMANENT, or FREELANCE")
	}

	contractType := strings.TrimSpace(dto.ContractType)
	if contractType == "" {
		contractType = contractLabelForStatus(contractStatus)
	}

	payCycle := strings.ToUpper(strings.TrimSpace(dto.PayCycle))
	if payCycle == "" {
		if contractStatus == domain.ContractFreelance {
			payCycle = domain.PayCycleWeekly
		} else {
			payCycle = domain.PayCycleMonthly
		}
	}
	if payCycle != domain.PayCycleMonthly && payCycle != domain.PayCycleWeekly {
		return nil, apperrors.NewBadRequest("payCycle must be MONTHLY or WEEKLY")
	}

	joinDate := dto.JoinDate
	if joinDate == "" {
		joinDate = time.Now().Format("2006-01-02")
	}
	status := dto.Status
	if status == "" {
		status = "Active"
	}

	ptkp := strings.ToUpper(strings.TrimSpace(dto.PTKPStatus))
	if ptkp == "" {
		ptkp = "TK/0"
	}
	if !validPTKPStatus(ptkp) {
		return nil, apperrors.NewBadRequest("PTKP status must be one of TK/0-TK/3 or K/0-K/3")
	}

	normNPWP, err := taxid.NPWP(dto.NPWP)
	if err != nil {
		return nil, err
	}
	normNIK, err := taxid.NIK(dto.NIK)
	if err != nil {
		return nil, err
	}
	noNPWP := dto.HasNPWP != nil && !*dto.HasNPWP
	if normNPWP != "" && dto.HasNPWP == nil {
		noNPWP = false
	}

	// Checked before the login account is provisioned, so a rejected code leaves nothing behind.
	taken, err := uc.repo.EmployeeNIPExists(ctx, nip)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Gagal memeriksa kode karyawan")
	}
	if taken {
		return nil, apperrors.NewBadRequest(fmt.Sprintf("Kode karyawan %s sudah dipakai (termasuk oleh karyawan yang sudah dihapus). %s", nip, uc.suggestNIP(ctx, nip)))
	}

	email := strings.TrimSpace(dto.Email)
	var provisioned *ProvisionedAccountDTO
	var userID *uuid.UUID
	jobDesc := strings.TrimSpace(dto.JobDescription)
	if uc.provisioner != nil && uc.companyID != nil && email != "" {
		if err := ensureAccountUnclaimed(ctx, uc.provisioner, uc.repo, email); err != nil {
			return nil, err
		}
		var acc *ProvisionedAccountDTO
		var err error
		if mp, ok := uc.provisioner.(MultiRoleAccountProvisioner); ok && len(dto.RbacRoleIDs) > 0 {
			acc, err = mp.ProvisionEmployeeAccountMulti(ctx, *uc.companyID, name, email, dto.RbacRoleIDs)
		} else {
			acc, err = uc.provisioner.ProvisionEmployeeAccount(ctx, *uc.companyID, name, email, dto.RbacRoleID)
		}
		if err != nil {
			var appErr *apperrors.AppError
			if errors.As(err, &appErr) {
				return nil, err
			}
			return nil, apperrors.NewInternal(err, "Gagal membuat akun login otomatis untuk karyawan")
		}
		if acc != nil {
			provisioned = acc
			uid := acc.UserID
			userID = &uid
			if jobDesc == "" && strings.TrimSpace(acc.RoleJobDescription) != "" {
				jobDesc = strings.TrimSpace(acc.RoleJobDescription)
			}
		}
	}

	emp := &domain.Employee{
		CompanyID:                   uc.companyID,
		UserID:                      userID,
		NIP:                         nip,
		Name:                        name,
		Email:                       email,
		Phone:                       strings.TrimSpace(dto.Phone),
		Department:                  dept,
		Role:                        role,
		ContractType:                contractType,
		ContractStatus:              contractStatus,
		ContractStartDate:           strings.TrimSpace(dto.ContractStartDate),
		ContractEndDate:             strings.TrimSpace(dto.ContractEndDate),
		PayCycle:                    payCycle,
		JoinDate:                    joinDate,
		Status:                      status,
		BaseSalary:                  dto.BaseSalary,
		WeeklyDailyRate:             dto.WeeklyDailyRate,
		LeaveQuotaDays:              12,
		PTKPStatus:                  ptkp,
		NoNPWP:                      noNPWP,
		NPWP:                        normNPWP,
		NIK:                         normNIK,
		BirthPlace:                  strings.TrimSpace(dto.BirthPlace),
		BirthDate:                   strings.TrimSpace(dto.BirthDate),
		Gender:                      strings.TrimSpace(dto.Gender),
		MaritalStatus:               strings.TrimSpace(dto.MaritalStatus),
		Address:                     strings.TrimSpace(dto.Address),
		OriginCity:                  strings.TrimSpace(dto.OriginCity),
		EmergencyContactName:        strings.TrimSpace(dto.EmergencyContactName),
		EmergencyContactPhone:       strings.TrimSpace(dto.EmergencyContactPhone),
		BankName:                    strings.TrimSpace(dto.BankName),
		BankAccountNumber:           strings.TrimSpace(dto.BankAccountNumber),
		BankAccountHolder:           strings.TrimSpace(dto.BankAccountHolder),
		LastEducation:               strings.TrimSpace(dto.LastEducation),
		EducationMajor:              strings.TrimSpace(dto.EducationMajor),
		EducationInstitution:        strings.TrimSpace(dto.EducationInstitution),
		FacilitiesJSON:              encodeStringArrayJSON(dto.Facilities),
		SkillsJSON:                  encodeStringArrayJSON(dto.Skills),
		JobDescription:              jobDesc,
		JobdescVersion:              1,
		IsJobdescAcknowledged:       false,
		IsAttendanceDeductionExempt: dto.IsAttendanceExempt,
	}

	if err := uc.repo.CreateEmployee(ctx, emp); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create employee")
	}

	res := MaskEmployeeSalary(ctx, ToEmployeeResponse(emp))
	res.ProvisionedAccount = provisioned
	if provisioned != nil {
		res.RbacRoleID = provisioned.RbacRoleID
		res.RbacRoleIDs = provisioned.RbacRoleIDs
		res.RbacRoleName = provisioned.RbacRoleName
		res.RbacRoleNames = provisioned.RbacRoleNames
		active := true
		res.AccountActive = &active
		loggedIn := false
		res.HasLoggedIn = &loggedIn
	}
	return res, nil
}

// suggestNIP names the next unused code after a taken "EMP-nnn" one. Deleted
// employees keep their code but are not listed, so the form cannot work it out.
func (uc *hrmUseCase) suggestNIP(ctx context.Context, taken string) string {
	var n int
	if _, err := fmt.Sscanf(strings.ToUpper(taken), "EMP-%d", &n); err == nil {
		for i := n + 1; i <= n+100; i++ {
			candidate := fmt.Sprintf("EMP-%03d", i)
			if used, err := uc.repo.EmployeeNIPExists(ctx, candidate); err == nil && !used {
				return "Gunakan " + candidate + "."
			}
		}
	}
	return "Gunakan kode lain."
}

func (uc *hrmUseCase) enrichEmployeeAccounts(ctx context.Context, list []EmployeeResponseDTO) {
	if uc.provisioner == nil || len(list) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(list))
	for i := range list {
		if list[i].UserID != nil && *list[i].UserID != uuid.Nil {
			ids = append(ids, *list[i].UserID)
		}
	}
	if len(ids) == 0 {
		return
	}
	accounts, err := uc.provisioner.LookupAccountsByUserIDs(ctx, ids)
	if err != nil || len(accounts) == 0 {
		return
	}
	for i := range list {
		if list[i].UserID == nil {
			continue
		}
		if info, ok := accounts[*list[i].UserID]; ok {
			list[i].RbacRoleID = info.RbacRoleID
			list[i].RbacRoleIDs = info.RbacRoleIDs
			list[i].RbacRoleName = info.RbacRoleName
			list[i].RbacRoleNames = info.RbacRoleNames
			active := info.IsActive
			loggedIn := info.HasLoggedIn
			list[i].AccountActive = &active
			list[i].HasLoggedIn = &loggedIn
		}
	}
}

func (uc *hrmUseCase) GetEmployeeByID(ctx context.Context, id uuid.UUID) (*EmployeeResponseDTO, error) {
	emp, err := uc.repo.GetEmployeeByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get employee")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Employee not found")
	}
	res := MaskEmployeeSalary(ctx, ToEmployeeResponse(emp))
	if uc.provisioner != nil && res.UserID != nil {
		slice := []EmployeeResponseDTO{*res}
		uc.enrichEmployeeAccounts(ctx, slice)
		res = &slice[0]
	}
	return res, nil
}

func (uc *hrmUseCase) ListEmployees(ctx context.Context, query types.PaginationQuery) ([]EmployeeResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	employees, total, err := uc.repo.ListEmployees(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list employees")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	list := ToEmployeeResponseListForContext(ctx, employees)
	uc.enrichEmployeeAccounts(ctx, list)
	return list, meta, nil
}

func (uc *hrmUseCase) ListAttendance(ctx context.Context, query types.PaginationQuery) ([]AttendanceResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	records, total, err := uc.repo.ListAttendance(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list attendance")
	}

	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return ToAttendanceResponseList(records), meta, nil
}

func (uc *hrmUseCase) SeedInitialData(ctx context.Context) error {
	count, err := uc.repo.CountEmployees(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	employees := []CreateEmployeeDTO{
		{
			NIP:            "EMP-001",
			Name:           "Nicholas Tantra",
			Email:          "nicholas@one-erp.com",
			Phone:          "+62 812-3456-7890",
			Department:     "Management",
			Role:           "Managing Director",
			ContractType:   "PKWTT Tetap",
			ContractStatus: domain.ContractPermanent,
			PayCycle:       domain.PayCycleMonthly,
			JoinDate:       "2024-01-15",
			Status:         "Active",
			BaseSalary:     25000000,
		},
		{
			NIP:            "EMP-002",
			Name:           "Budi Santoso",
			Email:          "budi.santoso@one-erp.com",
			Phone:          "+62 813-2233-4455",
			Department:     "Warehouse & Logistics",
			Role:           "Head of Warehouse Cikarang",
			ContractType:   "PKWTT Tetap",
			ContractStatus: domain.ContractPermanent,
			PayCycle:       domain.PayCycleMonthly,
			JoinDate:       "2024-03-01",
			Status:         "Active",
			BaseSalary:     12500000,
		},
		{
			NIP:            "EMP-003",
			Name:           "Dewi Lestari",
			Email:          "dewi.lestari@one-erp.com",
			Phone:          "+62 811-9988-7766",
			Department:     "Finance & Accounting",
			Role:           "Senior Tax & General Ledger",
			ContractType:   "PKWTT Tetap",
			ContractStatus: domain.ContractPermanent,
			PayCycle:       domain.PayCycleMonthly,
			JoinDate:       "2024-06-10",
			Status:         "Active",
			BaseSalary:     11000000,
		},
		{
			NIP:            "EMP-004",
			Name:           "Rizky Ramadhan",
			Email:          "rizky.r@one-erp.com",
			Phone:          "+62 818-4455-6677",
			Department:     "Sales & Marketing",
			Role:           "Key Account Executive B2B",
			ContractType:   "PKWT Kontrak",
			ContractStatus: domain.Contract1Y,
			PayCycle:       domain.PayCycleMonthly,
			JoinDate:       "2025-02-01",
			Status:         "Active",
			BaseSalary:     8500000,
		},
	}

	for _, item := range employees {
		_, _ = uc.CreateEmployee(ctx, item)
	}

	_ = uc.repo.RecordAttendance(context.Background(), &domain.Attendance{
		EmployeeName: "Nicholas Tantra",
		NIP:          "EMP-001",
		Date:         time.Now().Format("2006-01-02"),
		ClockIn:      "07:54 WIB",
		ClockOut:     "--:--",
		Location:     "Head Office Cikarang (Radius 12m)",
		Method:       "GPS Geofence Mobile",
		Status:       "On Time",
	})
	_ = uc.repo.RecordAttendance(context.Background(), &domain.Attendance{
		EmployeeName: "Budi Santoso",
		NIP:          "EMP-002",
		Date:         time.Now().Format("2006-01-02"),
		ClockIn:      "07:48 WIB",
		ClockOut:     "--:--",
		Location:     "Gudang Utama Cikarang Dock 2",
		Method:       "Terminal Fingerprint NFC",
		Status:       "On Time",
	})

	return nil
}

// validPTKPStatus reports whether s is a PPh 21 tax status: TK/0-TK/3 or K/0-K/3.
func validPTKPStatus(s string) bool {
	switch s {
	case "TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3":
		return true
	}
	return false
}

func validContractStatus(s string) bool {
	switch s {
	case domain.ContractProbation3M, domain.Contract1Y, domain.ContractPermanent, domain.ContractFreelance:
		return true
	}
	return false
}

func inferContractStatus(contractType string) string {
	lower := strings.ToLower(strings.TrimSpace(contractType))
	switch {
	case strings.Contains(lower, "freelance"), strings.Contains(lower, "harian"), strings.Contains(lower, "lepas"):
		return domain.ContractFreelance
	case strings.Contains(lower, "probation"), strings.Contains(lower, "percobaan"):
		return domain.ContractProbation3M
	case strings.Contains(lower, "pkwt") && !strings.Contains(lower, "pkwtt"), strings.Contains(lower, "kontrak"):
		return domain.Contract1Y
	default:
		return domain.ContractPermanent
	}
}

func contractLabelForStatus(status string) string {
	switch status {
	case domain.ContractProbation3M:
		return "Probation 3 Bulan"
	case domain.Contract1Y:
		return "PKWT Kontrak 1 Tahun"
	case domain.ContractFreelance:
		return "Freelance Produksi"
	default:
		return "PKWTT Tetap"
	}
}
