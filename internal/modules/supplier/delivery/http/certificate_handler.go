package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/supplier/application"
	"github.com/divinecoid/one-backend/internal/modules/supplier/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func (h *Handler) resolveCerts(c *fiber.Ctx) (application.CertificateUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return application.NewCertificateUseCase(infrastructure.NewCertificateRepository(tenantDB)), nil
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
