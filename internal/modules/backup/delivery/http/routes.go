package http

import (
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type ResolveUserRolesFunc func(userID uuid.UUID) (accountRole string, rbacRoleName string)

func isStrictOwner(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "owner")
}

// requireStrictOwnerOnly restricts all backup routes exclusively to accounts
// holding the "owner" role (never regular "admin", "manager", or "staff").
func requireStrictOwnerOnly(resolveRoles ResolveUserRolesFunc) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims := middleware.CurrentUser(c)
		if claims == nil {
			return apperrors.NewUnauthorized("Authentication required")
		}
		if isStrictOwner(claims.Role) {
			return c.Next()
		}
		for _, r := range actor.RolesFrom(c.UserContext()) {
			if isStrictOwner(r) {
				return c.Next()
			}
		}
		if resolveRoles != nil {
			acctRole, rbacRole := resolveRoles(claims.UserID)
			if isStrictOwner(acctRole) || isStrictOwner(rbacRole) {
				return c.Next()
			}
		}
		return apperrors.NewForbidden("Akses ditolak. Fitur Backup Data hanya dapat diakses oleh akun dengan role Owner.")
	}
}

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, resolveRoles ResolveUserRolesFunc) {
	protected := middleware.Protected(jwtSecret)
	ownerOnly := requireStrictOwnerOnly(resolveRoles)

	g := router.Group("/backups", protected, ownerOnly)
	g.Get("/status", h.Status)
	g.Get("/", h.List)
	g.Post("/run", h.RunNow)
	g.Get("/settings", h.GetSettings)
	g.Put("/settings", h.UpdateSettings)
	g.Post("/prune", h.Prune)
	g.Get("/restores", h.ListRestores)
	g.Post("/restore/from-r2", h.RestoreFromR2)
	g.Post("/restore/upload", h.RestoreFromUpload)
	g.Get("/:id/download", h.Download)
	g.Delete("/:id", h.Delete)
}
