package rbac

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func isAdminOrOwnerRoleName(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "admin", "owner", "superadmin", "super_admin":
		return true
	default:
		return false
	}
}

// IsAdminOrOwner reports whether the caller is an Admin or Owner via their
// primary account role, active company membership role, or assigned RBAC role name.
func IsAdminOrOwner(ctx context.Context, controlDB *gorm.DB, userID uuid.UUID, companyID *uuid.UUID, claimRole string) bool {
	if isAdminOrOwnerRoleName(claimRole) {
		return true
	}
	if controlDB == nil || userID == uuid.Nil {
		return false
	}

	var user userDomain.User
	if err := controlDB.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return false
	}
	if !user.IsActive {
		return false
	}
	if isAdminOrOwnerRoleName(string(user.Role)) {
		return true
	}

	if companyID != nil && *companyID != uuid.Nil && controlDB.Migrator().HasTable("company_users") {
		var memberRole string
		if err := controlDB.WithContext(ctx).Table("company_users").
			Select("role").
			Where("user_id = ? AND company_id = ? AND status = 'active'", userID, *companyID).
			Limit(1).
			Scan(&memberRole).Error; err == nil && isAdminOrOwnerRoleName(memberRole) {
			return true
		}
	}

	roleIDs := loadUserRoleIDs(controlDB, &user)
	if len(roleIDs) > 0 {
		var names []string
		if err := controlDB.WithContext(ctx).Table("roles").
			Where("id IN ? AND deleted_at IS NULL", roleIDs).
			Pluck("name", &names).Error; err == nil {
			for _, name := range names {
				if isAdminOrOwnerRoleName(name) {
					return true
				}
			}
		}
	}

	return false
}

// RequireAdminOrOwner restricts an HTTP route strictly to Admin and Owner accounts.
func RequireAdminOrOwner(controlDB *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims := middleware.CurrentUser(c)
		if claims == nil {
			return errors.NewUnauthorized("Authentication required")
		}
		if !IsAdminOrOwner(c.UserContext(), controlDB, claims.UserID, claims.CompanyID, claims.Role) {
			return errors.NewForbidden("Akses ditolak. System Logs hanya dapat diakses oleh Admin dan Owner.")
		}
		return c.Next()
	}
}
