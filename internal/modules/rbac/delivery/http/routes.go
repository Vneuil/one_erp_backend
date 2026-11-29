package http

import (
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func isOwnerOrSuperadmin(role string) bool {
	return strings.EqualFold(role, "admin") ||
		strings.EqualFold(role, "superadmin") ||
		strings.EqualFold(role, "owner")
}

// requireOwnerOnly restricts role & job description mutations to owner/superadmin accounts.
// Because /api/v1/rbac is exempt from rbac.Enforce, actor.RolesFrom may not contain the
// user's assigned RBAC role name unless resolved via resolveUserRole.
func requireOwnerOnly(resolveUserRole func(userID uuid.UUID) string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims := middleware.CurrentUser(c)
		if claims == nil {
			return apperrors.NewUnauthorized("Authentication required")
		}
		if isOwnerOrSuperadmin(claims.Role) {
			return c.Next()
		}
		for _, r := range actor.RolesFrom(c.UserContext()) {
			if isOwnerOrSuperadmin(r) {
				return c.Next()
			}
		}
		if resolveUserRole != nil {
			if resolved := resolveUserRole(claims.UserID); isOwnerOrSuperadmin(resolved) {
				return c.Next()
			}
		}
		return apperrors.NewForbidden("Only owner (superadmin) can manage roles and job descriptions")
	}
}

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, resolveUserRole func(userID uuid.UUID) string) {
	protected := middleware.Protected(jwtSecret)
	ownerOnly := requireOwnerOnly(resolveUserRole)

	roles := router.Group("/rbac/roles", protected)
	roles.Get("/", h.ListRoles)
	roles.Post("/", ownerOnly, h.CreateRole)
	roles.Put("/:id", ownerOnly, h.UpdateRole)
	roles.Delete("/:id", ownerOnly, h.DeleteRole)
	roles.Get("/:id/permissions", h.GetRolePermissions)
	roles.Put("/:id/permissions", ownerOnly, h.SetRolePermissions)

	router.Get("/rbac/modules", protected, h.ListModules)
}
