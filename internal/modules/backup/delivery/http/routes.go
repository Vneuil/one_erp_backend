package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/gofiber/fiber/v2"
)

// RegisterRoutes mounts the backup endpoints. Access is governed dynamically
// by rbac.Enforce ("backup" module).
func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string) {
	protected := middleware.Protected(jwtSecret)

	g := router.Group("/backups", protected)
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
