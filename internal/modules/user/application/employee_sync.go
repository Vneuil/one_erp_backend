package application

import (
	"context"

	"github.com/google/uuid"
)

// LinkedEmployeeInfo holds the tenant employee metadata and RBAC role names
// enriched onto control-plane User responses.
type LinkedEmployeeInfo struct {
	RoleName       string
	RoleNames      []string
	EmployeeID     *uuid.UUID
	EmployeeNIP    string
	Department     string
	Position       string
	EmployeeStatus string
}

// ApplyLinkedEmployee copies enriched metadata onto dto.
func ApplyLinkedEmployee(dto *UserResponseDTO, info *LinkedEmployeeInfo) {
	if dto == nil || info == nil {
		return
	}
	if len(info.RoleNames) > 0 {
		dto.RoleNames = info.RoleNames
		if dto.RoleName == "" {
			dto.RoleName = info.RoleNames[0]
		}
	}
	if info.RoleName != "" {
		dto.RoleName = info.RoleName
	}
	if info.EmployeeID != nil {
		dto.EmployeeID = info.EmployeeID
	}
	if info.EmployeeNIP != "" {
		dto.EmployeeNIP = info.EmployeeNIP
	}
	if info.Department != "" {
		dto.Department = info.Department
	}
	if info.Position != "" {
		dto.Position = info.Position
	}
	if info.EmployeeStatus != "" {
		dto.EmployeeStatus = info.EmployeeStatus
	}
}

// EmployeeSyncer synchronizes User changes from /settings/users back to the
// tenant's HR employee records (implemented by modules/hrm to avoid circular deps).
type EmployeeSyncer interface {
	SyncUserToEmployee(ctx context.Context, companyID uuid.UUID, u *UserResponseDTO, ensureMembership bool) (*LinkedEmployeeInfo, error)
	EnrichUsers(ctx context.Context, companyID uuid.UUID, users []UserResponseDTO) []UserResponseDTO
}
