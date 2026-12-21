package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/gofiber/fiber/v2"
)

// RegisterRoutes registers user endpoints on the router.
// Authorization is governed dynamically by rbac.Enforce ("users" module).
func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string) {
	users := router.Group("/users")

	// Apply authentication middleware
	users.Use(middleware.Protected(jwtSecret))

	users.Post("/", h.Create)
	users.Get("/", h.List)
	users.Get("/:id", h.GetByID)
	users.Put("/:id", h.Update)
	users.Put("/:id/role", h.AssignRole)
	users.Put("/:id/roles", h.AssignRole)
	users.Post("/:id/signature", h.UploadSignature)
	users.Delete("/:id/signature", h.DeleteSignature)
	users.Delete("/:id", h.Delete)
}
