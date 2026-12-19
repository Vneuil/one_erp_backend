package http

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/supplier/application"
	"github.com/divinecoid/one-backend/internal/modules/supplier/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type Handler struct {
	store storage.Storage
}

func NewHandler(stores ...storage.Storage) *Handler {
	var s storage.Storage
	if len(stores) > 0 {
		s = stores[0]
	}
	return &Handler{store: s}
}

// resolve builds a use-case bound to the caller's own tenant database. The
// schema is migrated and seeded once, at tenant-provision time (see
// module.go's registration with foundation/tenant.RegisterSchema).
func (h *Handler) resolve(c *fiber.Ctx) (application.SupplierUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewSupplierRepository(tenantDB)
	return application.NewSupplierUseCase(repo), nil
}

// ctx returns the request context with the active Tenant ID (see
// modules/workspace) attached, so tenant-aware repository queries can read
// it via tenantctx.FromContext without every usecase method needing an
// extra parameter. A nil tenant ID (the common case) means "no filter".
func (h *Handler) ctx(c *fiber.Ctx) context.Context {
	return tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
}

func (h *Handler) Create(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateSupplierDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	supplier, err := uc.Create(h.ctx(c), dto)
	if err != nil {
		return err
	}

	return response.Created(c, "Supplier created successfully", supplier)
}

func (h *Handler) GetByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplier ID format")
	}

	supplier, err := uc.GetByID(h.ctx(c), id)
	if err != nil {
		return err
	}

	return response.OK(c, "Supplier retrieved successfully", supplier)
}

func (h *Handler) List(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}

	certScheme := strings.TrimSpace(c.Query("certScheme"))
	var (
		suppliers []application.SupplierResponseDTO
		meta      types.PaginationMeta
	)
	if certScheme != "" {
		suppliers, meta, err = uc.ListByCertScheme(h.ctx(c), query, certScheme)
	} else {
		suppliers, meta, err = uc.List(h.ctx(c), query)
	}
	if err != nil {
		return err
	}

	return response.SuccessWithMeta(c, fiber.StatusOK, "Suppliers retrieved successfully", suppliers, meta)
}

func (h *Handler) Update(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplier ID format")
	}

	var dto application.UpdateSupplierDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}

	supplier, err := uc.Update(h.ctx(c), id, dto)
	if err != nil {
		return err
	}

	return response.OK(c, "Supplier updated successfully", supplier)
}

func (h *Handler) Delete(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	idParam := c.Params("id")
	id, err := uuid.Parse(idParam)
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplier ID format")
	}

	if err := uc.Delete(h.ctx(c), id); err != nil {
		return err
	}

	return response.OK(c, "Supplier deleted successfully", nil)
}

// Types lists the vendor code families (PRD / PCK / ATK) the UI offers.
func (h *Handler) Types(c *fiber.Ctx) error {
	return response.OK(c, "Vendor types retrieved successfully", application.VendorTypes)
}

func (h *Handler) SetStatus(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplier ID format")
	}
	var dto application.SetStatusDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	supplier, err := uc.SetStatus(h.ctx(c), id, dto.Status)
	if err != nil {
		return err
	}
	return response.OK(c, "Supplier status updated successfully", supplier)
}

func (h *Handler) ListCodes(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var supplierIDPtr *uuid.UUID
	if sId := c.Query("supplierId"); sId != "" {
		if parsed, err := uuid.Parse(sId); err == nil {
			supplierIDPtr = &parsed
		}
	}
	vendorType := c.Query("vendorType")
	codes, err := uc.ListCodes(h.ctx(c), supplierIDPtr, vendorType)
	if err != nil {
		return err
	}
	return response.OK(c, "Supplier codes retrieved successfully", codes)
}

func (h *Handler) CreateCode(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateSupplierCodeDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	code, err := uc.CreateCode(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Supplier code created successfully", code)
}

func (h *Handler) UpdateCode(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplier code ID format")
	}
	var dto application.UpdateSupplierCodeDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	code, err := uc.UpdateCode(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Supplier code updated successfully", code)
}

func (h *Handler) DeleteCode(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplier code ID format")
	}
	if err := uc.DeleteCode(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Supplier code deleted successfully", nil)
}

func (h *Handler) SetCodeStatus(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid supplier code ID format")
	}
	var dto application.SetStatusDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	code, err := uc.SetCodeStatus(h.ctx(c), id, dto.Status)
	if err != nil {
		return err
	}
	return response.OK(c, "Supplier code status updated successfully", code)
}
