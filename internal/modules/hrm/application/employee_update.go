package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// UpdateEmployeeDTO changes only the fields that are present. NIP is not
// editable: payroll and attendance are keyed by it.
type UpdateEmployeeDTO struct {
	Name         *string  `json:"name"`
	Email        *string  `json:"email"`
	Phone        *string  `json:"phone"`
	Department   *string  `json:"department"`
	Role         *string  `json:"role"`
	ContractType *string  `json:"contractType"`
	JoinDate     *string  `json:"joinDate"`
	Status       *string  `json:"status"`
	BaseSalary   *float64 `json:"baseSalary"`
	PTKPStatus   *string  `json:"ptkpStatus"`
	HasNPWP      *bool    `json:"hasNpwp"`
	// ManagerID sets the direct supervisor; an empty string clears it.
	ManagerID *string `json:"managerId"`

	// Sprint 3 fields
	NIK                   *string  `json:"nik"`
	BirthPlace            *string  `json:"birthPlace"`
	BirthDate             *string  `json:"birthDate"`
	Gender                *string  `json:"gender"`
	MaritalStatus         *string  `json:"maritalStatus"`
	Address               *string  `json:"address"`
	OriginCity            *string  `json:"originCity"`
	EmergencyContactName  *string  `json:"emergencyContactName"`
	EmergencyContactPhone *string  `json:"emergencyContactPhone"`
	BankName              *string  `json:"bankName"`
	BankAccountNumber     *string  `json:"bankAccountNumber"`
	BankAccountHolder     *string  `json:"bankAccountHolder"`
	ContractStatus        *string  `json:"contractStatus"`
	ContractStartDate     *string  `json:"contractStartDate"`
	ContractEndDate       *string  `json:"contractEndDate"`
	PayCycle              *string  `json:"payCycle"`
	WeeklyDailyRate       *float64 `json:"weeklyDailyRate"`
	LastEducation         *string  `json:"lastEducation"`
	EducationMajor        *string  `json:"educationMajor"`
	EducationInstitution  *string  `json:"educationInstitution"`
	Facilities            []string `json:"facilities"`
	HasFacilities         bool     `json:"hasFacilities"`
	Skills                []string `json:"skills"`
	HasSkills             bool     `json:"hasSkills"`
	JobDescription        *string  `json:"jobDescription"`
	RequireJobdescReAck   bool     `json:"requireJobdescReAck"`
	IsAttendanceExempt    *bool    `json:"isAttendanceDeductionExempt"`
}

// ApplyEmployeeUpdate validates dto and writes it onto emp.
func ApplyEmployeeUpdate(emp *domain.Employee, dto UpdateEmployeeDTO) error {
	if dto.Name != nil {
		n := strings.TrimSpace(*dto.Name)
		if n == "" {
			return apperrors.NewBadRequest("Employee name cannot be empty")
		}
		emp.Name = n
	}
	if dto.BaseSalary != nil {
		if *dto.BaseSalary < 0 {
			return apperrors.NewBadRequest("Base salary cannot be negative")
		}
		emp.BaseSalary = *dto.BaseSalary
	}
	if dto.WeeklyDailyRate != nil {
		if *dto.WeeklyDailyRate < 0 {
			return apperrors.NewBadRequest("Weekly daily rate cannot be negative")
		}
		emp.WeeklyDailyRate = *dto.WeeklyDailyRate
	}
	if dto.PTKPStatus != nil {
		p := strings.ToUpper(strings.TrimSpace(*dto.PTKPStatus))
		if !validPTKPStatus(p) {
			return apperrors.NewBadRequest("PTKP status must be one of TK/0-TK/3 or K/0-K/3")
		}
		emp.PTKPStatus = p
	}
	if dto.Email != nil {
		emp.Email = strings.TrimSpace(*dto.Email)
	}
	if dto.Phone != nil {
		emp.Phone = strings.TrimSpace(*dto.Phone)
	}
	for _, f := range []struct {
		in  *string
		out *string
	}{{dto.Department, &emp.Department}, {dto.Role, &emp.Role}, {dto.ContractType, &emp.ContractType}, {dto.JoinDate, &emp.JoinDate}, {dto.Status, &emp.Status}} {
		if f.in != nil {
			v := strings.TrimSpace(*f.in)
			if v == "" {
				return apperrors.NewBadRequest("Fields cannot be set to empty")
			}
			*f.out = v
		}
	}
	if dto.HasNPWP != nil {
		emp.NoNPWP = !*dto.HasNPWP
	}

	// Optional Sprint 3 string fields (may be empty string to clear)
	for _, f := range []struct {
		in  *string
		out *string
	}{
		{dto.NIK, &emp.NIK},
		{dto.BirthPlace, &emp.BirthPlace},
		{dto.BirthDate, &emp.BirthDate},
		{dto.Gender, &emp.Gender},
		{dto.MaritalStatus, &emp.MaritalStatus},
		{dto.Address, &emp.Address},
		{dto.OriginCity, &emp.OriginCity},
		{dto.EmergencyContactName, &emp.EmergencyContactName},
		{dto.EmergencyContactPhone, &emp.EmergencyContactPhone},
		{dto.BankName, &emp.BankName},
		{dto.BankAccountNumber, &emp.BankAccountNumber},
		{dto.BankAccountHolder, &emp.BankAccountHolder},
		{dto.ContractStartDate, &emp.ContractStartDate},
		{dto.ContractEndDate, &emp.ContractEndDate},
		{dto.LastEducation, &emp.LastEducation},
		{dto.EducationMajor, &emp.EducationMajor},
		{dto.EducationInstitution, &emp.EducationInstitution},
	} {
		if f.in != nil {
			*f.out = strings.TrimSpace(*f.in)
		}
	}

	if dto.ContractStatus != nil {
		cs := strings.ToUpper(strings.TrimSpace(*dto.ContractStatus))
		if cs != "" {
			if !validContractStatus(cs) {
				return apperrors.NewBadRequest("contractStatus must be PROBATION_3M, CONTRACT_1Y, PERMANENT, or FREELANCE")
			}
			emp.ContractStatus = cs
			emp.ContractType = contractLabelForStatus(cs)
			if dto.PayCycle == nil {
				if cs == domain.ContractFreelance {
					emp.PayCycle = domain.PayCycleWeekly
				} else if emp.PayCycle == "" || emp.PayCycle == domain.PayCycleWeekly {
					emp.PayCycle = domain.PayCycleMonthly
				}
			}
		}
	}
	if dto.PayCycle != nil {
		pc := strings.ToUpper(strings.TrimSpace(*dto.PayCycle))
		if pc != "" {
			if pc != domain.PayCycleMonthly && pc != domain.PayCycleWeekly {
				return apperrors.NewBadRequest("payCycle must be MONTHLY or WEEKLY")
			}
			emp.PayCycle = pc
		}
	}
	if dto.Facilities != nil || dto.HasFacilities {
		emp.FacilitiesJSON = encodeStringArrayJSON(dto.Facilities)
	}
	if dto.Skills != nil || dto.HasSkills {
		emp.SkillsJSON = encodeStringArrayJSON(dto.Skills)
	}
	if dto.JobDescription != nil {
		jd := strings.TrimSpace(*dto.JobDescription)
		if jd != emp.JobDescription {
			emp.JobDescription = jd
			if emp.JobdescVersion <= 0 {
				emp.JobdescVersion = 1
			} else {
				emp.JobdescVersion++
			}
			if dto.RequireJobdescReAck {
				emp.IsJobdescAcknowledged = false
				emp.JobdescAcknowledgedAt = nil
			}
		}
	}
	if dto.IsAttendanceExempt != nil {
		emp.IsAttendanceDeductionExempt = *dto.IsAttendanceExempt
	}
	return nil
}

func (uc *hrmUseCase) UpdateEmployee(ctx context.Context, id uuid.UUID, dto UpdateEmployeeDTO) (*EmployeeResponseDTO, error) {
	if !actor.CanEditPayroll(ctx) && (dto.BaseSalary != nil || dto.WeeklyDailyRate != nil) {
		return nil, apperrors.NewForbidden("Role Anda (HRIS_GENERAL) tidak diizinkan melihat atau mengubah nominal gaji karyawan.")
	}
	emp, err := uc.repo.GetEmployeeByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get employee")
	}
	if emp == nil {
		return nil, apperrors.NewNotFound("Employee not found")
	}
	if err := ApplyEmployeeUpdate(emp, dto); err != nil {
		return nil, err
	}
	if dto.ManagerID != nil {
		if err := uc.applyManager(ctx, emp, *dto.ManagerID); err != nil {
			return nil, err
		}
	}
	if err := uc.repo.UpdateEmployee(ctx, emp); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update employee")
	}
	return MaskEmployeeSalary(ctx, ToEmployeeResponse(emp)), nil
}

func (uc *hrmUseCase) DeleteEmployee(ctx context.Context, id uuid.UUID) error {
	ok, err := uc.repo.DeleteEmployee(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to delete employee")
	}
	if !ok {
		return apperrors.NewNotFound("Employee not found")
	}
	return nil
}
