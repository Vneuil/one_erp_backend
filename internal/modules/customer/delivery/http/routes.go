package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	countries := router.Group("/customer-countries", protected, tenantCtx)
	countries.Get("/", h.ListCountries)
	countries.Post("/", h.CreateCountry)
	countries.Put("/:id", h.UpdateCountry)
	countries.Delete("/:id", h.DeleteCountry)

	cities := router.Group("/customer-cities", protected, tenantCtx)
	cities.Get("/", h.ListCities)
	cities.Post("/", h.CreateCity)
	cities.Put("/:id", h.UpdateCity)
	cities.Delete("/:id", h.DeleteCity)

	customers := router.Group("/customers", protected, tenantCtx)

	customers.Post("/", h.Create)
	customers.Get("/", h.List)
	customers.Get("/:id", h.GetByID)
	customers.Put("/:id", h.Update)
	// Deactivate/reactivate: Manager or Admin. Hard delete: Superadmin/Admin only.
	customers.Patch("/:id/status", middleware.RequireRoles("admin", "manager"), h.SetStatus)
	customers.Delete("/:id", middleware.RequireRoles("admin", "superadmin", "owner"), h.Delete)
}
