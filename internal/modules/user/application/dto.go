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
	RoleIDs   []uuid.UUID     `json:"roleIds,omitempty"`
}

type UpdateUserDTO struct {
	Name     *string          `json:"name"`
	Role     *domain.UserRole `json:"role"`
	IsActive *bool            `json:"isActive"`
}

type AssignRoleDTO struct {
	RoleID  *uuid.UUID   `json:"roleId,omitempty"`
	RoleIDs *[]uuid.UUID `json:"roleIds,omitempty"`
}

// ResolveRequestedRoleIDs normalizes multi-role (roleIds) and legacy single-role
// (roleId) inputs into a deduplicated slice of non-nil UUIDs.
func ResolveRequestedRoleIDs(roleID *uuid.UUID, roleIDs *[]uuid.UUID) []uuid.UUID {
	var raw []uuid.UUID
	if roleIDs != nil {
		raw = *roleIDs
	} else if roleID != nil && *roleID != uuid.Nil {
		raw = []uuid.UUID{*roleID}
	}
	seen := make(map[uuid.UUID]bool, len(raw))
	out := make([]uuid.UUID, 0, len(raw))
	for _, id := range raw {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

type UserResponseDTO struct {
	ID               uuid.UUID       `json:"id"`
	CompanyID        *uuid.UUID      `json:"companyId,omitempty"`
	Name             string          `json:"name"`
	Email            string          `json:"email"`
	Role             domain.UserRole `json:"role"`
	RoleID           *uuid.UUID      `json:"roleId,omitempty"`
	RoleIDs          []uuid.UUID     `json:"roleIds"`
	RoleName         string          `json:"roleName,omitempty"`
	RoleNames        []string        `json:"roleNames,omitempty"`
	IsActive         bool            `json:"isActive"`
	HasLoggedIn      bool            `json:"hasLoggedIn"`
	ThemePreferences json.RawMessage `json:"themePreferences,omitempty"`
	SignatureKey     string          `json:"signatureKey,omitempty"`
	BackgroundKey    string          `json:"backgroundKey,omitempty"`
	EmployeeID       *uuid.UUID      `json:"employeeId,omitempty"`
	EmployeeNIP      string          `json:"employeeNip,omitempty"`
	Department       string          `json:"department,omitempty"`
	Position         string          `json:"position,omitempty"`
	EmployeeStatus   string          `json:"employeeStatus,omitempty"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

func ToUserResponse(user *domain.User) UserResponseDTO {
	var prefs json.RawMessage
	if raw := strings.TrimSpace(user.ThemePreferences); raw != "" && json.Valid([]byte(raw)) {
		prefs = json.RawMessage(raw)
	}
	roleIDs := []uuid.UUID{}
	if user.RoleID != nil && *user.RoleID != uuid.Nil {
		roleIDs = []uuid.UUID{*user.RoleID}
	}
	return UserResponseDTO{
		ID:               user.ID,
		CompanyID:        user.CompanyID,
		Name:             user.Name,
		Email:            user.Email,
		Role:             user.Role,
		RoleID:           user.RoleID,
		RoleIDs:          roleIDs,
		IsActive:         user.IsActive,
		HasLoggedIn:      user.HasLoggedIn,
		ThemePreferences: prefs,
		SignatureKey:     user.SignatureKey,
		BackgroundKey:    user.BackgroundKey,
		CreatedAt:        user.CreatedAt,
		UpdatedAt:        user.UpdatedAt,
	}
}
