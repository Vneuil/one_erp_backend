package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type ProvisionedAccountDTO struct {
	UserID             uuid.UUID   `json:"userId"`
	Email              string      `json:"email"`
	TemporaryPassword  string      `json:"temporaryPassword,omitempty"`
	IsNewAccount       bool        `json:"isNewAccount"`
	RbacRoleID         *uuid.UUID  `json:"rbacRoleId,omitempty"`
	RbacRoleIDs        []uuid.UUID `json:"rbacRoleIds,omitempty"`
	RbacRoleName       string      `json:"rbacRoleName,omitempty"`
	RbacRoleNames      []string    `json:"rbacRoleNames,omitempty"`
	RoleJobDescription string      `json:"-"`
}

type CreateEmployeeDTO struct {
	NIP          string  `json:"nip"`
	Name         string  `json:"name"`
	Email        string  `json:"email"`
	Phone        string  `json:"phone"`
	Department   string  `json:"department"`
	Role         string  `json:"role"`
	ContractType string  `json:"contractType"`
	JoinDate     string  `json:"joinDate"`
	BaseSalary   float64 `json:"baseSalary"`
	Status       string  `json:"status"`
	// PTKPStatus (TK/0..TK/3, K/0..K/3) defaults to TK/0; HasNPWP defaults to true.
	PTKPStatus string `json:"ptkpStatus"`
	HasNPWP    *bool  `json:"hasNpwp"`
	NPWP       string `json:"npwp"`

	// Sprint 3 fields
	NIK                   string   `json:"nik"`
	BirthPlace            string   `json:"birthPlace"`
	BirthDate             string   `json:"birthDate"`
	Gender                string   `json:"gender"`
	MaritalStatus         string   `json:"maritalStatus"`
	Address               string   `json:"address"`
	OriginCity            string   `json:"originCity"`
	EmergencyContactName  string   `json:"emergencyContactName"`
	EmergencyContactPhone string   `json:"emergencyContactPhone"`
	BankName              string   `json:"bankName"`
	BankAccountNumber     string   `json:"bankAccountNumber"`
	BankAccountHolder     string   `json:"bankAccountHolder"`
	ContractStatus        string   `json:"contractStatus"`
	ContractStartDate     string   `json:"contractStartDate"`
	ContractEndDate       string   `json:"contractEndDate"`
	PayCycle              string   `json:"payCycle"`
	WeeklyDailyRate       float64  `json:"weeklyDailyRate"`
	LastEducation         string   `json:"lastEducation"`
	EducationMajor        string   `json:"educationMajor"`
	EducationInstitution  string   `json:"educationInstitution"`
	Facilities            []string `json:"facilities"`
	Skills                []string `json:"skills"`
	JobDescription        string     `json:"jobDescription"`
	IsAttendanceExempt    bool        `json:"isAttendanceDeductionExempt"`
	RbacRoleID            *uuid.UUID  `json:"rbacRoleId,omitempty"`
	RbacRoleIDs           []uuid.UUID `json:"rbacRoleIds,omitempty"`
}

type EmployeeResponseDTO struct {
	ID             uuid.UUID  `json:"id"`
	UserID         *uuid.UUID `json:"userId,omitempty"`
	NIP            string     `json:"nip"`
	Name           string     `json:"name"`
	Email          string     `json:"email"`
	Phone          string     `json:"phone"`
	Department     string     `json:"department"`
	Role           string     `json:"role"`
	ContractType   string     `json:"contractType"`
	JoinDate       string     `json:"joinDate"`
	Status         string     `json:"status"`
	BaseSalary     *float64   `json:"baseSalary,omitempty"`
	LeaveQuotaDays int        `json:"leaveQuotaDays"`
	LeaveUsedDays  int        `json:"leaveUsedDays"`
	LeaveBalance   int        `json:"leaveBalance"`
	PTKPStatus     string     `json:"ptkpStatus"`
	HasNPWP        bool       `json:"hasNpwp"`
	NPWP           string     `json:"npwp,omitempty"`
	ManagerID      *uuid.UUID `json:"managerId,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`

	// Sprint 3 fields
	NIK                   string                 `json:"nik,omitempty"`
	BirthPlace            string                 `json:"birthPlace,omitempty"`
	BirthDate             string                 `json:"birthDate,omitempty"`
	Gender                string                 `json:"gender,omitempty"`
	MaritalStatus         string                 `json:"maritalStatus,omitempty"`
	Address               string                 `json:"address,omitempty"`
	OriginCity            string                 `json:"originCity,omitempty"`
	EmergencyContactName  string                 `json:"emergencyContactName,omitempty"`
	EmergencyContactPhone string                 `json:"emergencyContactPhone,omitempty"`
	BankName              string                 `json:"bankName,omitempty"`
	BankAccountNumber     string                 `json:"bankAccountNumber,omitempty"`
	BankAccountHolder     string                 `json:"bankAccountHolder,omitempty"`
	ContractStatus        string                 `json:"contractStatus"`
	ContractStartDate     string                 `json:"contractStartDate,omitempty"`
	ContractEndDate       string                 `json:"contractEndDate,omitempty"`
	PayCycle              string                 `json:"payCycle"`
	WeeklyDailyRate       *float64               `json:"weeklyDailyRate,omitempty"`
	LastEducation         string                 `json:"lastEducation,omitempty"`
	EducationMajor        string                 `json:"educationMajor,omitempty"`
	EducationInstitution  string                 `json:"educationInstitution,omitempty"`
	Facilities            []string               `json:"facilities"`
	Skills                []string               `json:"skills"`
	JobDescription        string                 `json:"jobDescription"`
	JobdescVersion        int                    `json:"jobdescVersion"`
	IsJobdescAcknowledged bool                   `json:"isJobdescAcknowledged"`
	JobdescAcknowledgedAt *time.Time             `json:"jobdescAcknowledgedAt,omitempty"`
	IsAttendanceExempt    bool                   `json:"isAttendanceDeductionExempt"`
	RbacRoleID            *uuid.UUID             `json:"rbacRoleId,omitempty"`
	RbacRoleIDs           []uuid.UUID            `json:"rbacRoleIds,omitempty"`
	RbacRoleName          string                 `json:"rbacRoleName,omitempty"`
	RbacRoleNames         []string               `json:"rbacRoleNames,omitempty"`
	AccountActive         *bool                  `json:"accountActive,omitempty"`
	HasLoggedIn           *bool                  `json:"hasLoggedIn,omitempty"`
	ProvisionedAccount    *ProvisionedAccountDTO `json:"provisionedAccount,omitempty"`
}

type ClockInDTO struct {
	EmployeeName string   `json:"employeeName"`
	NIP          string   `json:"nip"`
	Location     string   `json:"location"`
	Method       string   `json:"method"`
	Latitude     *float64 `json:"latitude,omitempty"`
	Longitude    *float64 `json:"longitude,omitempty"`
	PhotoRef     string   `json:"photoRef,omitempty"`
}

type ClockOutDTO struct {
	NIP       string   `json:"nip"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	PhotoRef  string   `json:"photoRef,omitempty"`
}

type CreateAttendanceLocationDTO struct {
	Name         string  `json:"name"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	RadiusMeters int     `json:"radiusMeters"`
}

type AttendanceLocationResponseDTO struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Latitude     float64   `json:"latitude"`
	Longitude    float64   `json:"longitude"`
	RadiusMeters int       `json:"radiusMeters"`
	IsActive     bool      `json:"isActive"`
}

type AttendanceResponseDTO struct {
	ID           uuid.UUID `json:"id"`
	EmployeeName string    `json:"employeeName"`
	NIP          string    `json:"nip"`
	Date         string    `json:"date"`
	ClockIn      string    `json:"clockIn"`
	ClockOut     string    `json:"clockOut"`
	Location     string    `json:"location"`
	Method       string    `json:"method"`
	Status       string    `json:"status"`
	WorkMinutes  int       `json:"workMinutes"`
	Latitude     *float64  `json:"latitude,omitempty"`
	Longitude    *float64  `json:"longitude,omitempty"`
	PhotoRef     string    `json:"photoRef,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

func parseStringArrayJSON(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func encodeStringArrayJSON(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	b, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func ToEmployeeResponse(e *domain.Employee) *EmployeeResponseDTO {
	if e == nil {
		return nil
	}
	sal := e.BaseSalary
	wdr := e.WeeklyDailyRate
	contractStatus := e.ContractStatus
	if contractStatus == "" {
		contractStatus = inferContractStatus(e.ContractType)
	}
	payCycle := e.PayCycle
	if payCycle == "" {
		if contractStatus == domain.ContractFreelance {
			payCycle = domain.PayCycleWeekly
		} else {
			payCycle = domain.PayCycleMonthly
		}
	}
	return &EmployeeResponseDTO{
		ID:                    e.ID,
		UserID:                e.UserID,
		NIP:                   e.NIP,
		Name:                  e.Name,
		Email:                 e.Email,
		Phone:                 e.Phone,
		Department:            e.Department,
		Role:                  e.Role,
		ContractType:          e.ContractType,
		JoinDate:              e.JoinDate,
		Status:                e.Status,
		BaseSalary:            &sal,
		LeaveQuotaDays:        e.LeaveQuotaDays,
		LeaveUsedDays:         e.LeaveUsedDays,
		LeaveBalance:          e.LeaveQuotaDays - e.LeaveUsedDays,
		PTKPStatus:            e.PTKPStatus,
		HasNPWP:               !e.NoNPWP,
		NPWP:                  e.NPWP,
		ManagerID:             e.ManagerID,
		CreatedAt:             e.CreatedAt,
		NIK:                   e.NIK,
		BirthPlace:            e.BirthPlace,
		BirthDate:             e.BirthDate,
		Gender:                e.Gender,
		MaritalStatus:         e.MaritalStatus,
		Address:               e.Address,
		OriginCity:            e.OriginCity,
		EmergencyContactName:  e.EmergencyContactName,
		EmergencyContactPhone: e.EmergencyContactPhone,
		BankName:              e.BankName,
		BankAccountNumber:     e.BankAccountNumber,
		BankAccountHolder:     e.BankAccountHolder,
		ContractStatus:        contractStatus,
		ContractStartDate:     e.ContractStartDate,
		ContractEndDate:       e.ContractEndDate,
		PayCycle:              payCycle,
		WeeklyDailyRate:       &wdr,
		LastEducation:         e.LastEducation,
		EducationMajor:        e.EducationMajor,
		EducationInstitution:  e.EducationInstitution,
		Facilities:            parseStringArrayJSON(e.FacilitiesJSON),
		Skills:                parseStringArrayJSON(e.SkillsJSON),
		JobDescription:        e.JobDescription,
		JobdescVersion:        e.JobdescVersion,
		IsJobdescAcknowledged: e.IsJobdescAcknowledged,
		JobdescAcknowledgedAt: e.JobdescAcknowledgedAt,
		IsAttendanceExempt:    e.IsAttendanceDeductionExempt,
	}
}

// MaskEmployeeSalary removes nominal salary fields when caller lacks payroll permission.
func MaskEmployeeSalary(ctx context.Context, dto *EmployeeResponseDTO) *EmployeeResponseDTO {
	if dto == nil {
		return nil
	}
	if !actor.CanViewPayroll(ctx) {
		dto.BaseSalary = nil
		dto.WeeklyDailyRate = nil
	}
	return dto
}

func ToEmployeeResponseList(employees []domain.Employee) []EmployeeResponseDTO {
	result := make([]EmployeeResponseDTO, len(employees))
	for i, e := range employees {
		result[i] = *ToEmployeeResponse(&e)
	}
	return result
}

func ToEmployeeResponseListForContext(ctx context.Context, employees []domain.Employee) []EmployeeResponseDTO {
	result := make([]EmployeeResponseDTO, len(employees))
	for i, e := range employees {
		dto := ToEmployeeResponse(&e)
		MaskEmployeeSalary(ctx, dto)
		result[i] = *dto
	}
	return result
}

func ToAttendanceResponse(a *domain.Attendance) *AttendanceResponseDTO {
	if a == nil {
		return nil
	}
	return &AttendanceResponseDTO{
		ID:           a.ID,
		EmployeeName: a.EmployeeName,
		NIP:          a.NIP,
		Date:         a.Date,
		ClockIn:      a.ClockIn,
		ClockOut:     a.ClockOut,
		Location:     a.Location,
		Method:       a.Method,
		Status:       a.Status,
		WorkMinutes:  a.WorkMinutes,
		Latitude:     a.Latitude,
		Longitude:    a.Longitude,
		PhotoRef:     a.PhotoRef,
		CreatedAt:    a.CreatedAt,
	}
}

func ToAttendanceResponseList(records []domain.Attendance) []AttendanceResponseDTO {
	result := make([]AttendanceResponseDTO, len(records))
	for i, a := range records {
		result[i] = *ToAttendanceResponse(&a)
	}
	return result
}
