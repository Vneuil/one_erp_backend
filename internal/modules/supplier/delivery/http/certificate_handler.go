package http

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/supplier/application"
	"github.com/divinecoid/one-backend/internal/modules/supplier/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func (h *Handler) resolveCerts(c *fiber.Ctx) (application.CertificateUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return application.NewCertificateUseCase(infrastructure.NewCertificateRepository(tenantDB), infrastructure.NewCertificationBodyRepository(tenantDB)), nil
}

func (h *Handler) ListCertificates(c *fiber.Ctx) error {
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	var supplierID *uuid.UUID
	if raw := c.Query("supplierId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid supplier ID format")
		}
		supplierID = &id
	}
	items, err := uc.List(h.ctx(c), supplierID)
	if err != nil {
		return err
	}
	return response.OK(c, "Certificates retrieved successfully", items)
}

func (h *Handler) CreateCertificate(c *fiber.Ctx) error {
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	var dto application.CreateCertificateDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.Create(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Certificate created successfully", item)
}

// CreateCertificatesBatch registers several certificates (one per Jenis Sertifikat) for one vendor.
func (h *Handler) CreateCertificatesBatch(c *fiber.Ctx) error {
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	var dto application.BatchCreateCertificatesDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	items, err := uc.CreateBatch(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Certificates created successfully", items)
}

func (h *Handler) UpdateCertificate(c *fiber.Ctx) error {
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid certificate ID format")
	}
	var dto application.UpdateCertificateDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.Update(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Certificate updated successfully", item)
}

func (h *Handler) SetCertificateStatus(c *fiber.Ctx) error {
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid certificate ID format")
	}
	var dto application.SetCertificateStatusDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.SetStatus(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Certificate status updated successfully", item)
}

func (h *Handler) DeleteCertificate(c *fiber.Ctx) error {
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid certificate ID format")
	}
	if err := uc.Delete(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Certificate deleted successfully", nil)
}

func certIDFromParams(c *fiber.Ctx) (uuid.UUID, error) {
	raw := c.Params("certId")
	if raw == "" {
		raw = c.Params("id")
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid certificate ID format")
	}
	return id, nil
}

// UploadCertificateFile uploads a certificate proof file and binds its key to the supplier certificate.
func (h *Handler) UploadCertificateFile(c *fiber.Ctx) error {
	return h.uploadCertificateDoc(c, false)
}

// UploadRenewalLetter stores the vendor's renewal statement letter for a certificate.
func (h *Handler) UploadRenewalLetter(c *fiber.Ctx) error {
	return h.uploadCertificateDoc(c, true)
}

func (h *Handler) uploadCertificateDoc(c *fiber.Ctx, renewal bool) error {
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("File storage is not configured.")
	}
	id, err := certIDFromParams(c)
	if err != nil {
		return err
	}
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	if _, err := uc.GetByID(h.ctx(c), id); err != nil {
		return err
	}

	fh, err := c.FormFile("file")
	if err != nil {
		return apperrors.NewBadRequest("File is required in multipart field 'file'")
	}
	f, err := fh.Open()
	if err != nil {
		return apperrors.NewBadRequest("Failed to open uploaded file")
	}
	defer f.Close()

	content, err := io.ReadAll(io.LimitReader(f, attachment.MaxBytes+1))
	if err != nil {
		return apperrors.NewInternal(err, "Failed to read uploaded file")
	}

	prefix := "supplier-certificates"
	if tenantID := middleware.CurrentTenantID(c); tenantID != nil {
		prefix = fmt.Sprintf("tenants/%s/supplier-certificates", tenantID.String())
	}

	saved, err := attachment.Save(h.ctx(c), h.store, prefix, fh.Filename, content)
	if err != nil {
		return err
	}

	dto := application.UpdateCertificateDTO{Attachment: &saved.Key, AttachmentName: &saved.Name}
	if renewal {
		dto = application.UpdateCertificateDTO{RenewalLetter: &saved.Key, RenewalLetterName: &saved.Name}
	}
	updated, err := uc.Update(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Certificate file uploaded successfully", updated)
}

// DownloadCertificateFile streams the stored attachment for a supplier certificate.
func (h *Handler) DownloadCertificateFile(c *fiber.Ctx) error {
	return h.downloadCertificateDoc(c, false)
}

// DownloadRenewalLetter streams the renewal statement letter of a certificate.
func (h *Handler) DownloadRenewalLetter(c *fiber.Ctx) error {
	return h.downloadCertificateDoc(c, true)
}

func (h *Handler) downloadCertificateDoc(c *fiber.Ctx, renewal bool) error {
	id, err := certIDFromParams(c)
	if err != nil {
		return err
	}
	uc, err := h.resolveCerts(c)
	if err != nil {
		return err
	}
	cert, err := uc.GetByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	if renewal {
		cert.Attachment, cert.AttachmentName = cert.RenewalLetter, cert.RenewalLetterName
	}
	if cert.Attachment == "" {
		return apperrors.NewNotFound("No file attachment on this certificate")
	}
	if strings.HasPrefix(cert.Attachment, "http://") || strings.HasPrefix(cert.Attachment, "https://") {
		return c.Redirect(cert.Attachment, fiber.StatusTemporaryRedirect)
	}
	if h.store == nil || !h.store.Enabled() {
		return apperrors.NewServiceUnavailable("File storage is not configured.")
	}

	data, err := attachment.Load(h.ctx(c), h.store, cert.Attachment)
	if err != nil {
		return err
	}
	filename := cert.AttachmentName
	if filename == "" {
		filename = filepath.Base(cert.Attachment)
	}
	f, _ := attachment.Check(filename, []byte{0})
	contentType := f.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	c.Set("Content-Type", contentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", filename))
	return c.Send(data)
}
