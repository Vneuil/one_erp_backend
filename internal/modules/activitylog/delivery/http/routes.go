package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)
	adminOnly := middleware.RequireRoles("admin", "superadmin", "super_admin", "owner")

	logs := router.Group("/activity-logs", protected, tenantCtx)
	logs.Get("/", h.List)
	// Register static sub-routes before /:id so Fiber does not match them as :id.
	logs.Get("/report/summary", h.ReportSummary)
	logs.Get("/report/export", h.ExportCSV)
	logs.Get("/notification-rules", h.ListRules)
	logs.Put("/notification-rules", adminOnly, h.UpsertRule)
	logs.Delete("/notification-rules/:module", adminOnly, h.DeleteRule)
	logs.Get("/:id", h.GetByID)
}
