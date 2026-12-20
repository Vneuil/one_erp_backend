package aiassistant

import (
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, central *gorm.DB) {
	tenantMgr.RegisterSchema(tenantMgr.SchemaMigrator{
		Name:    "aiassistant",
		Migrate: func(tenantDB *gorm.DB) error { return tenantDB.AutoMigrate(models...) },
	})

	h := &Handler{manager: manager, central: central}
	waDefault = h
	// WhatsApp uses ONE shared number, so routing tables live in the control-plane DB.
	if central != nil {
		if err := central.AutoMigrate(&WhatsAppPhoneIndex{}, &WhatsAppLinkIndex{}); err != nil {
			slog.Error("aiassistant: failed to migrate whatsapp routing tables", "error", err)
		}
	}
	g := router.Group("/ai", middleware.Protected(jwtSecret), middleware.TenantContext(manager))
	g.Get("/settings", h.Get)
	g.Put("/settings", h.Save)
	g.Post("/settings/test", h.TestConnection)
	g.Post("/chat", h.Chat)
	g.Get("/conversations", h.ListConversations)
	g.Get("/conversations/:id/messages", h.ConversationMessages)
	g.Delete("/conversations/:id", h.DeleteConversation)
	g.Get("/audit-logs", h.ListAuditLogs)
	g.Get("/usage", h.GetUsage)
	g.Get("/telegram", h.GetTelegram)
	g.Put("/telegram", h.SaveTelegram)
	g.Get("/whatsapp", h.GetWhatsApp)
	g.Put("/whatsapp", h.SaveWhatsApp)
	g.Get("/channels", h.ListChannels)
	g.Post("/channels/whatsapp/link-code", h.CreateWhatsAppLinkCode)
	g.Post("/channels/telegram/link-code", h.CreateTelegramLinkCode)
	g.Post("/channels/:id/revoke", h.RevokeChannel)
	g.Get("/actions", h.ListActions)
	g.Post("/actions/:id/confirm", h.ConfirmAction)
	g.Post("/actions/:id/cancel", h.CancelAction)
	g.Get("/mcp-tokens", h.ListTokens)
	g.Post("/mcp-tokens", h.CreateToken)
	g.Delete("/mcp-tokens/:id", h.RevokeToken)

	// MCP endpoint (Streamable HTTP). Authenticated by MCP token, not JWT.
	router.Post("/mcp", h.MCP)

	// Telegram webhook: public, authenticated by the per-company secret header.
	router.Post("/ai/telegram/webhook/:companyId", h.TelegramWebhook)
	router.Get("/mcp", h.MCPMethodNotAllowed)

	slog.Info("aiassistant module initialized (tenant-scoped)")
}
