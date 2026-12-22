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
	// Status/delete governed dynamically by rbac.Enforce ("suppliers" module).
	suppliers.Patch("/:id/status", h.SetStatus)
	suppliers.Delete("/:id", h.Delete)

	supplierCodes := router.Group("/supplier-codes", protected, tenantCtx)
	supplierCodes.Get("/", h.ListCodes)
	supplierCodes.Post("/", h.CreateCode)
	supplierCodes.Put("/:id", h.UpdateCode)
	supplierCodes.Patch("/:id/status", h.SetCodeStatus)
	supplierCodes.Delete("/:id", h.DeleteCode)

	// Vendor certificates. Anyone can read/register; suspend/revoke/delete are Manager/Admin only.
	certs := router.Group("/supplier-certificates", protected, tenantCtx)
	certs.Get("/", h.ListCertificates)
	certs.Post("/", h.CreateCertificate)
	certs.Post("/batch", h.CreateCertificatesBatch)
	certs.Put("/:id", h.UpdateCertificate)
	certs.Post("/:id/file", h.UploadCertificateFile)
	certs.Get("/:id/file", h.DownloadCertificateFile)
	certs.Post("/:id/renewal-letter", h.UploadRenewalLetter)
	certs.Get("/:id/renewal-letter", h.DownloadRenewalLetter)
	certs.Patch("/:id/status", h.SetCertificateStatus)
	certs.Delete("/:id", h.DeleteCertificate)

	// Lembaga Sertifikasi master (issuer dropdown of the vendor certificate form).
	bodies := router.Group("/certification-bodies", protected, tenantCtx)
	bodies.Get("/", h.ListCertificationBodies)
	bodies.Post("/", h.CreateCertificationBody)
	bodies.Put("/:id", h.UpdateCertificationBody)
	bodies.Delete("/:id", h.DeleteCertificationBody)

	suppliers.Post("/:supplierId/certificates/:certId/file", h.UploadCertificateFile)
	suppliers.Get("/:supplierId/certificates/:certId/file", h.DownloadCertificateFile)
}
