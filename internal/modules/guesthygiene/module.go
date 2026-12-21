package guesthygiene

import (
	"log/slog"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Module struct{}

// NewModule is tenant-scoped, plus one control-plane table (the public key
// index): a public submission has no session, so the owning company must be
// found before its database can be opened.
func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, controlPlaneDB *gorm.DB) *Module {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name:    "guesthygiene",
		Migrate: func(tenantDB *gorm.DB) error { return tenantDB.AutoMigrate(&Form{}, &Entry{}) },
	})
	if err := controlPlaneDB.AutoMigrate(&FormIndex{}); err != nil {
		slog.Error("guesthygiene: failed to migrate control-plane guesthygiene_form_index", "error", err)
	}
	h := &handler{reg: &registry{db: controlPlaneDB}, manager: manager}

	admin := router.Group("/guesthygiene", middleware.Protected(jwtSecret), middleware.TenantContext(manager))
	admin.Get("/questions", h.questions)
	admin.Get("/forms", h.listForms)
	admin.Post("/forms", h.createForm)
	admin.Put("/forms/:id", h.updateForm)
	admin.Delete("/forms/:id", h.deleteForm)
	admin.Get("/entries", h.listEntries)
	admin.Post("/entries/:id/verify", h.verifyEntry)
	admin.Delete("/entries/:id", h.deleteEntry)

	// Public, unauthenticated, rate limited per client IP. The signature is a
	// small PNG, so the body stays far below the default limit.
	pub := router.Group("/public/guesthygiene", rateLimit(30, time.Minute))
	pub.Get("/:key", h.info)
	pub.Post("/:key/submit", h.submit)

	slog.Info("guesthygiene module initialized (tenant-scoped)")
	return &Module{}
}
