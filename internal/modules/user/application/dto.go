package application

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/google/uuid"
)

type CreateUserDTO struct {
	CompanyID *uuid.UUID      `json:"companyId"`
	Name      string          `json:"name"`
	Email     string          `json:"email"`
	Password  string          `json:"password"`
	Role      domain.UserRole `json:"role"`
	RoleID    *uuid.UUID      `json:"roleId,omitempty"`
}

type UpdateUserDTO struct {
	Name     *string          `json:"name"`
	Role     *domain.UserRole `json:"role"`
	IsActive *bool            `json:"isActive"`
}

type AssignRoleDTO struct {
	RoleID *uuid.UUID `json:"roleId"`
}

type UserResponseDTO struct {
	ID             uuid.UUID       `json:"id"`
	CompanyID      *uuid.UUID      `json:"companyId,omitempty"`
	Name           string          `json:"name"`
	Email          string          `json:"email"`
	Role           domain.UserRole `json:"role"`
	RoleID         *uuid.UUID      `json:"roleId,omitempty"`
	RoleName       string          `json:"roleName,omitempty"`
	IsActive         bool            `json:"isActive"`
	HasLoggedIn      bool            `json:"hasLoggedIn"`
	ThemePreferences json.RawMessage `json:"themePreferences,omitempty"`
	EmployeeID       *uuid.UUID      `json:"employeeId,omitempty"`
	EmployeeNIP    string          `json:"employeeNip,omitempty"`
	Department     string          `json:"department,omitempty"`
	Position       string          `json:"position,omitempty"`
	EmployeeStatus string          `json:"employeeStatus,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

func ToUserResponse(user *domain.User) UserResponseDTO {
	var prefs json.RawMessage
	if raw := strings.TrimSpace(user.ThemePreferences); raw != "" && json.Valid([]byte(raw)) {
		prefs = json.RawMessage(raw)
	}
	return UserResponseDTO{
		ID:               user.ID,
		CompanyID:        user.CompanyID,
		Name:             user.Name,
		Email:            user.Email,
		Role:             user.Role,
		RoleID:           user.RoleID,
		IsActive:         user.IsActive,
		HasLoggedIn:      user.HasLoggedIn,
		ThemePreferences: prefs,
		CreatedAt:        user.CreatedAt,
		UpdatedAt:        user.UpdatedAt,
	}
}
