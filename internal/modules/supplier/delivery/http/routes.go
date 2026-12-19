package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	suppliers := router.Group("/suppliers", protected, tenantCtx)

	suppliers.Get("/types", h.Types)
	suppliers.Post("/", h.Create)
	suppliers.Get("/", h.List)
	suppliers.Get("/:id", h.GetByID)
	suppliers.Put("/:id", h.Update)
	// Deactivate/reactivate: Manager or Admin only. Staff cannot change vendor status.
	suppliers.Patch("/:id/status", middleware.RequireRoles("admin", "manager"), h.SetStatus)
	// Hard delete is reserved for Manager/Admin and is blocked once the vendor is referenced.
	suppliers.Delete("/:id", middleware.RequireRoles("admin", "manager"), h.Delete)

	supplierCodes := router.Group("/supplier-codes", protected, tenantCtx)
	supplierCodes.Get("/", h.ListCodes)
	supplierCodes.Post("/", h.CreateCode)
	supplierCodes.Put("/:id", h.UpdateCode)
	supplierCodes.Patch("/:id/status", middleware.RequireRoles("admin", "manager"), h.SetCodeStatus)
	supplierCodes.Delete("/:id", middleware.RequireRoles("admin", "manager"), h.DeleteCode)

	// Vendor certificates. Anyone can read/register; suspend/revoke/delete are Manager/Admin only.
	certs := router.Group("/supplier-certificates", protected, tenantCtx)
	certs.Get("/", h.ListCertificates)
	certs.Post("/", h.CreateCertificate)
	certs.Put("/:id", h.UpdateCertificate)
	certs.Post("/:id/file", h.UploadCertificateFile)
	certs.Get("/:id/file", h.DownloadCertificateFile)
	certs.Patch("/:id/status", middleware.RequireRoles("admin", "manager"), h.SetCertificateStatus)
	certs.Delete("/:id", middleware.RequireRoles("admin", "manager"), h.DeleteCertificate)

	suppliers.Post("/:supplierId/certificates/:certId/file", h.UploadCertificateFile)
	suppliers.Get("/:supplierId/certificates/:certId/file", h.DownloadCertificateFile)
}
