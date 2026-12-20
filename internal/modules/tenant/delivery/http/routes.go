package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenant "github.com/divinecoid/one-backend/internal/foundation/tenant"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"strings"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenant.Manager, canManageTenant func(userID uuid.UUID) bool) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	requireTenantAccess := func(c *fiber.Ctx) error {
		claims := middleware.CurrentUser(c)
		if claims == nil {
			return apperrors.NewUnauthorized("Authentication required")
		}
		if strings.EqualFold(claims.Role, "admin") {
			return c.Next()
		}
		if canManageTenant != nil && canManageTenant(claims.UserID) {
			return c.Next()
		}
		return apperrors.NewForbidden("Role Anda tidak memiliki izin pada modul Tenant untuk menjalankan tindakan ini")
	}

	tenantGroup := router.Group("/tenant")
	tenantGroup.Post("/provision", protected, h.Provision)
	tenantGroup.Post("/backfill-schema", protected, requireTenantAccess, h.BackfillSchema)

	demo := router.Group("/tenant-demo")
	demo.Post("/ping", protected, tenantCtx, h.Ping)
}
