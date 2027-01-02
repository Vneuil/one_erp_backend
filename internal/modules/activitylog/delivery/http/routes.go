package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, adminOwnerGuard ...fiber.Handler) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	// Write-only browser PRINT/EXPORT/DOWNLOAD telemetry route (any signed-in user).
	router.Post("/activity-logs/client-event", protected, tenantCtx, h.ClientEvent)

	middlewares := []fiber.Handler{protected}
	if len(adminOwnerGuard) > 0 && adminOwnerGuard[0] != nil {
		middlewares = append(middlewares, adminOwnerGuard[0])
	}
	middlewares = append(middlewares, tenantCtx)

	logs := router.Group("/activity-logs", middlewares...)
	logs.Get("/", h.List)
	// Register static sub-routes before /:id so Fiber does not match them as :id.
	logs.Get("/report/summary", h.ReportSummary)
	logs.Get("/report/export", h.ExportCSV)
	logs.Get("/notification-rules", h.ListRules)
	logs.Put("/notification-rules", h.UpsertRule)
	logs.Delete("/notification-rules/:module", h.DeleteRule)
	logs.Get("/:id", h.GetByID)
}
