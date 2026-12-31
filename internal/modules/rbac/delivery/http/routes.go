package http

import (
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// ResolveRBACAccessFunc resolves whether userID is allowed to perform an RBAC
// mutation for the given HTTP action ("create", "edit", "delete") based on
// the user's merged "rbac" module permissions across all assigned roles.
type ResolveRBACAccessFunc func(userID uuid.UUID) (hasAssignedRoles bool, roleNames []string, rbacPerm actor.ModulePermission)

func isLegacyRootAdmin(role string) bool {
	return strings.EqualFold(role, "admin") ||
		strings.EqualFold(role, "superadmin") ||
		strings.EqualFold(role, "owner")
}

// requireRBACPermission enforces dynamic "rbac" module permissions for role &
// permission mutations. Legacy root admin accounts bypass this check so the
// primary company admin can never lock itself out.
func requireRBACPermission(action string, resolve ResolveRBACAccessFunc) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims := middleware.CurrentUser(c)
		if claims == nil {
			return apperrors.NewUnauthorized("Authentication required")
		}
		if strings.EqualFold(claims.Role, "admin") {
			return c.Next()
		}

		if resolve != nil {
			hasRoles, roleNames, perm := resolve(claims.UserID)
			if hasRoles {
				allowed := false
				switch action {
				case "create":
					allowed = perm.CanCreate || perm.CanManage
				case "edit":
					allowed = perm.CanEdit || perm.CanManage
				case "delete":
					allowed = perm.CanDelete || perm.CanManage
				}
				if allowed {
					return c.Next()
				}
				return apperrors.NewForbidden("Role Anda tidak memiliki izin pada modul RBAC untuk melakukan tindakan ini")
			}
			// Legacy accounts with no assigned RBAC roles fall back to role name check.
			for _, r := range roleNames {
				if isLegacyRootAdmin(r) {
					return c.Next()
				}
			}
		}

		if isLegacyRootAdmin(claims.Role) {
			return c.Next()
		}
		for _, r := range actor.RolesFrom(c.UserContext()) {
			if isLegacyRootAdmin(r) {
				return c.Next()
			}
		}
		return apperrors.NewForbidden("Role Anda tidak memiliki izin untuk mengelola role dan permission")
	}
}

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, resolve ResolveRBACAccessFunc) {
	protected := middleware.Protected(jwtSecret)

	router.Get("/rbac/my-permissions", protected, h.GetMyPermissions)
	router.Get("/rbac/menu-access", protected, h.GetMenuAccess)
	router.Get("/rbac/people", protected, h.ListPeople)
	router.Get("/rbac/modules", protected, h.ListModules)

	roles := router.Group("/rbac/roles", protected)
	roles.Get("/", h.ListRoles)
	roles.Post("/", requireRBACPermission("create", resolve), h.CreateRole)
	roles.Put("/:id", requireRBACPermission("edit", resolve), h.UpdateRole)
	roles.Delete("/:id", requireRBACPermission("delete", resolve), h.DeleteRole)
	roles.Get("/:id/permissions", h.GetRolePermissions)
	roles.Put("/:id/permissions", requireRBACPermission("edit", resolve), h.SetRolePermissions)
}
