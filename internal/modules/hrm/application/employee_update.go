package application

import (
	"context"
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/taxid"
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
	NPWP         *string  `json:"npwp"`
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
	JobDescription        *string    `json:"jobDescription"`
	RequireJobdescReAck   bool       `json:"requireJobdescReAck"`
	IsAttendanceExempt    *bool        `json:"isAttendanceDeductionExempt"`
	RbacRoleID            *uuid.UUID   `json:"rbacRoleId,omitempty"`
	RbacRoleIDs           *[]uuid.UUID `json:"rbacRoleIds,omitempty"`
	AccountActive         *bool        `json:"accountActive,omitempty"`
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
	if dto.NPWP != nil {
		normNPWP, err := taxid.NPWP(*dto.NPWP)
		if err != nil {
			return err
		}
		emp.NPWP = normNPWP
		if normNPWP != "" && dto.HasNPWP == nil {
			emp.NoNPWP = false
		}
	}
	if dto.NIK != nil {
		normNIK, err := taxid.NIK(*dto.NIK)
		if err != nil {
			return err
		}
		emp.NIK = normNIK
	}
	if dto.HasNPWP != nil {
		emp.NoNPWP = !*dto.HasNPWP
	}

	// Optional Sprint 3 string fields (may be empty string to clear)
	for _, f := range []struct {
		in  *string
		out *string
	}{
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

func isInactiveEmployeeStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "inactive", "terminated", "resigned", "nonaktif":
		return true
	}
	return false
}

func (uc *hrmUseCase) UpdateEmployee(ctx context.Context, id uuid.UUID, dto UpdateEmployeeDTO) (*EmployeeResponseDTO, error) {
	if !actor.CanEditPayroll(ctx) && (dto.BaseSalary != nil || dto.WeeklyDailyRate != nil) {
		return nil, apperrors.NewForbidden("Role Anda tidak memiliki izin pada modul Payroll untuk melihat atau mengubah nominal gaji karyawan.")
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

	var syncedInfo *LinkedAccountInfo
	var provisioned *ProvisionedAccountDTO
	if uc.provisioner != nil && uc.companyID != nil {
		hasRoleUpdate := dto.RbacRoleID != nil || dto.RbacRoleIDs != nil
		var reqRoleIDs []uuid.UUID
		if dto.RbacRoleIDs != nil {
			reqRoleIDs = *dto.RbacRoleIDs
		} else if dto.RbacRoleID != nil && *dto.RbacRoleID != uuid.Nil {
			reqRoleIDs = []uuid.UUID{*dto.RbacRoleID}
		}
		primaryReqRoleID := dto.RbacRoleID
		if len(reqRoleIDs) > 0 {
			tmp := reqRoleIDs[0]
			primaryReqRoleID = &tmp
		}
		if emp.UserID != nil {
			needsSync := dto.Name != nil || dto.Email != nil || dto.Status != nil || hasRoleUpdate || dto.AccountActive != nil
			if needsSync {
				var activePtr *bool
				if dto.AccountActive != nil {
					v := *dto.AccountActive
					activePtr = &v
				} else if dto.Status != nil {
					v := !isInactiveEmployeeStatus(emp.Status)
					activePtr = &v
				}
				patch := SyncUserAccountPatch{
					Name:        dto.Name,
					Email:       dto.Email,
					RbacRoleID:  primaryReqRoleID,
					RbacRoleIDs: reqRoleIDs,
					HasRoleID:   hasRoleUpdate,
					IsActive:    activePtr,
				}
				info, err := uc.provisioner.SyncEmployeeAccount(ctx, *uc.companyID, *emp.UserID, patch)
				if err != nil {
					var appErr *apperrors.AppError
					if errors.As(err, &appErr) {
						return nil, err
					}
					return nil, apperrors.NewInternal(err, "Gagal menyinkronkan perubahan ke akun pengguna")
				}
				syncedInfo = info
				if info != nil && strings.TrimSpace(emp.JobDescription) == "" && strings.TrimSpace(info.RoleJobDescription) != "" {
					emp.JobDescription = strings.TrimSpace(info.RoleJobDescription)
				}
			}
		} else if strings.TrimSpace(emp.Email) != "" && hasRoleUpdate {
			var acc *ProvisionedAccountDTO
			var err error
			if mp, ok := uc.provisioner.(MultiRoleAccountProvisioner); ok && dto.RbacRoleIDs != nil {
				acc, err = mp.ProvisionEmployeeAccountMulti(ctx, *uc.companyID, emp.Name, emp.Email, reqRoleIDs)
			} else {
				acc, err = uc.provisioner.ProvisionEmployeeAccount(ctx, *uc.companyID, emp.Name, emp.Email, primaryReqRoleID)
			}
			if err != nil {
				var appErr *apperrors.AppError
				if errors.As(err, &appErr) {
					return nil, err
				}
				return nil, apperrors.NewInternal(err, "Gagal membuat akun pengguna untuk karyawan")
			}
			if acc != nil {
				provisioned = acc
				uid := acc.UserID
				emp.UserID = &uid
				if strings.TrimSpace(emp.JobDescription) == "" && strings.TrimSpace(acc.RoleJobDescription) != "" {
					emp.JobDescription = strings.TrimSpace(acc.RoleJobDescription)
				}
			}
		}
	}

	if err := uc.repo.UpdateEmployee(ctx, emp); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update employee")
	}

	res := MaskEmployeeSalary(ctx, ToEmployeeResponse(emp))
	if syncedInfo != nil {
		res.RbacRoleID = syncedInfo.RbacRoleID
		res.RbacRoleIDs = syncedInfo.RbacRoleIDs
		res.RbacRoleName = syncedInfo.RbacRoleName
		res.RbacRoleNames = syncedInfo.RbacRoleNames
		active := syncedInfo.IsActive
		loggedIn := syncedInfo.HasLoggedIn
		res.AccountActive = &active
		res.HasLoggedIn = &loggedIn
	} else if provisioned != nil {
		res.ProvisionedAccount = provisioned
		res.RbacRoleID = provisioned.RbacRoleID
		res.RbacRoleIDs = provisioned.RbacRoleIDs
		res.RbacRoleName = provisioned.RbacRoleName
		res.RbacRoleNames = provisioned.RbacRoleNames
		active := true
		res.AccountActive = &active
	} else if uc.provisioner != nil && res.UserID != nil {
		slice := []EmployeeResponseDTO{*res}
		uc.enrichEmployeeAccounts(ctx, slice)
		res = &slice[0]
	}
	return res, nil
}

func (uc *hrmUseCase) DeleteEmployee(ctx context.Context, id uuid.UUID) error {
	emp, err := uc.repo.GetEmployeeByID(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to get employee")
	}
	if emp == nil {
		return apperrors.NewNotFound("Employee not found")
	}
	if emp.UserID != nil && uc.provisioner != nil {
		if err := uc.provisioner.DeactivateEmployeeAccount(ctx, *emp.UserID); err != nil {
			var appErr *apperrors.AppError
			if errors.As(err, &appErr) {
				return err
			}
			return apperrors.NewInternal(err, "Gagal menonaktifkan akun login karyawan")
		}
	}
	ok, err := uc.repo.DeleteEmployee(ctx, id)
	if err != nil {
		return apperrors.NewInternal(err, "Failed to delete employee")
	}
	if !ok {
		return apperrors.NewNotFound("Employee not found")
	}
	return nil
}
