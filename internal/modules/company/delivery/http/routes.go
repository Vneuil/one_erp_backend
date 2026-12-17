package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/gofiber/fiber/v2"
)

// RegisterRoutes registers all company endpoints on the provided router
func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string) {
	var companies fiber.Router
	if jwtSecret != "" {
		companies = router.Group("/companies", middleware.Protected(jwtSecret))
	} else {
		companies = router.Group("/companies")
	}

	companies.Post("/", h.Create)
	companies.Get("/", h.List)

	companies.Get("/current", h.GetCurrent)
	companies.Put("/current", h.UpdateCurrent)
	companies.Post("/current/logo", h.UploadCurrentLogo)
	companies.Get("/current/logo", h.GetCurrentLogo)
	companies.Delete("/current/logo", h.DeleteCurrentLogo)
	companies.Post("/current/signature", h.UploadCurrentSignature)
	companies.Get("/current/signature", h.GetCurrentSignature)
	companies.Delete("/current/signature", h.DeleteCurrentSignature)

	companies.Get("/:id", h.GetByID)
	companies.Put("/:id", h.Update)
	companies.Delete("/:id", h.Delete)
	companies.Post("/:id/logo", h.UploadLogo)
	companies.Get("/:id/logo", h.GetLogo)
	companies.Delete("/:id/logo", h.DeleteLogo)
	companies.Post("/:id/signature", h.UploadSignature)
	companies.Get("/:id/signature", h.GetSignature)
	companies.Delete("/:id/signature", h.DeleteSignature)
}
