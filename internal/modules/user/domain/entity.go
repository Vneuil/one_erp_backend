package domain

import (
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type UserRole string

const (
	RoleAdmin   UserRole = "admin"
	RoleManager UserRole = "manager"
	RoleStaff   UserRole = "staff"
)

// User represents a system user account
type User struct {
	types.BaseEntity
	CompanyID    *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	Name         string     `gorm:"type:varchar(255);not null" json:"name"`
	Email        string     `gorm:"type:varchar(255);uniqueIndex;not null" json:"email"`
	PasswordHash string     `gorm:"type:varchar(255);not null" json:"-"`
	Role         UserRole   `gorm:"type:varchar(50);default:'staff';not null" json:"role"`
	// RoleID stores the primary (first) assigned custom Role (see modules/rbac)
	// for backward compatibility. The canonical multi-role assignment list lives
	// in UserRoleAssignment (table: user_roles). Nil means no custom role assigned.
	RoleID           *uuid.UUID `gorm:"type:uuid;index" json:"roleId,omitempty"`
	IsActive         bool       `gorm:"default:true" json:"isActive"`
	HasLoggedIn      bool       `gorm:"default:false;not null" json:"hasLoggedIn"`
	ThemePreferences string     `gorm:"type:text" json:"themePreferences,omitempty"`
	SignatureKey     string     `gorm:"type:text" json:"signatureKey,omitempty"`
	BackgroundKey    string     `gorm:"type:text" json:"backgroundKey,omitempty"`
}

func (User) TableName() string {
	return "users"
}

// UserRoleAssignment is the N:M join table linking Users to one or more RBAC Roles.
type UserRoleAssignment struct {
	types.BaseEntity
	UserID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_user_role_unique;index" json:"userId"`
	RoleID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:idx_user_role_unique;index" json:"roleId"`
}

func (UserRoleAssignment) TableName() string {
	return "user_roles"
}
