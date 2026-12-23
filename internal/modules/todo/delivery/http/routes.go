package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

// RegisterRoutes mounts /todos. The path is exempt from the module-permission
// gate (every employee has a todo list); the use case checks each record.
func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	todos := router.Group("/todos", middleware.Protected(jwtSecret), middleware.TenantContext(manager))
	todos.Get("/context", h.Context)
	todos.Get("/monitoring", h.Monitoring)
	todos.Get("/attachments/:id", h.Download)
	todos.Get("/", h.List)
	todos.Post("/", h.Create)
	todos.Get("/:id", h.Get)
	todos.Put("/:id", h.Update)
	todos.Delete("/:id", h.Delete)
	todos.Get("/:id/revisions", h.Revisions)
	todos.Get("/:id/comments", h.Comments)
	todos.Post("/:id/comments", h.AddComment)
	todos.Put("/:id/comments/:commentId", h.UpdateComment)
	todos.Delete("/:id/comments/:commentId", h.DeleteComment)
}
