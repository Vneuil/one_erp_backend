package rbac

import (
	"context"
	"errors"
	"strings"

	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ErrUserUnavailable means the user does not exist or is deactivated, so no
// permissions can be granted on their behalf.
var ErrUserUnavailable = errors.New("rbac: user not found or inactive")

// ResolveActor builds the same actor context that Enforce attaches to an HTTP
// request, but for a user who is not making an HTTP request right now (for
// example an MCP token bound to the user who created it). db is the control-plane
// DB (users, roles, role_permissions).
//
// The resulting context follows Enforce exactly:
//   - admin account: RBAC is not active (full access, like the Enforce bypass)
//   - account with assigned RBAC roles: RBAC active with the merged permissions
//   - legacy account without roles: RBAC not active (opt-in, like Enforce)
//
// Callers must treat actor.IsRBACActive(ctx)==false as "not restricted by role
// permissions", the same way the middleware does.
func ResolveActor(ctx context.Context, db *gorm.DB, userID uuid.UUID) (context.Context, error) {
	if userID == uuid.Nil {
		return ctx, ErrUserUnavailable
	}
	var user userDomain.User
	if err := db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ctx, ErrUserUnavailable
		}
		return ctx, err
	}
	if !user.IsActive {
		return ctx, ErrUserUnavailable
	}

	ctx = actor.WithUserID(ctx, user.ID)
	ctx = actor.WithEmail(ctx, user.Email)
	roles := []string{string(user.Role)}

	if strings.EqualFold(string(user.Role), string(userDomain.RoleAdmin)) {
		return actor.WithRoles(ctx, roles), nil
	}

	roleIDs := loadUserRoleIDs(db, &user)
	if len(roleIDs) == 0 {
		return actor.WithRoles(ctx, roles), nil
	}

	names, merged, err := loadMergedPermissions(db, roleIDs)
	if err != nil {
		return ctx, err
	}
	ctx = actor.WithRoles(ctx, append(roles, names...))
	ctx = actor.WithRoleIDs(ctx, roleIDs)
	ctx = actor.WithRBACActive(ctx, true)
	ctx = actor.WithPermissions(ctx, merged)
	return ctx, nil
}
