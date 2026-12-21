package guestbook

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
		Name:    "guestbook",
		Migrate: func(tenantDB *gorm.DB) error { return tenantDB.AutoMigrate(&Book{}, &Entry{}) },
	})
	if err := controlPlaneDB.AutoMigrate(&BookIndex{}); err != nil {
		slog.Error("guestbook: failed to migrate control-plane guestbook_book_index", "error", err)
	}
	h := &handler{reg: &registry{db: controlPlaneDB}, manager: manager}

	admin := router.Group("/guestbook", middleware.Protected(jwtSecret), middleware.TenantContext(manager))
	admin.Get("/books", h.listBooks)
	admin.Post("/books", h.createBook)
	admin.Put("/books/:id", h.updateBook)
	admin.Delete("/books/:id", h.deleteBook)
	admin.Get("/entries", h.listEntries)
	admin.Post("/entries/:id/approval", h.decideEntry)
	admin.Post("/entries/:id/checkout", h.checkoutEntry)
	admin.Delete("/entries/:id", h.deleteEntry)

	// Public, unauthenticated, rate limited per client IP.
	pub := router.Group("/public/guestbook", rateLimit(30, time.Minute))
	pub.Get("/:key", h.info)
	pub.Post("/:key/submit", h.submit)
	pub.Post("/:key/checkout", h.publicCheckout)

	slog.Info("guestbook module initialized (tenant-scoped)")
	return &Module{}
}
