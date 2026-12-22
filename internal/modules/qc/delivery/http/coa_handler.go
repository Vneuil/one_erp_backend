package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/qc/application"
	"github.com/divinecoid/one-backend/internal/modules/qc/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) resolveCOA(c *fiber.Ctx) (*application.COAUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return application.NewCOAUseCase(infrastructure.NewCOARepository(tenantDB)), nil
}

func (h *Handler) ListCOA(c *fiber.Ctx) error {
	uc, err := h.resolveCOA(c)
	if err != nil {
		return err
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	items, err := uc.List(ctx, c.Query("search"))
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar COA berhasil dimuat", items)
}

func (h *Handler) GetCOA(c *fiber.Ctx) error {
	uc, err := h.resolveCOA(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	item, err := uc.GetByID(ctx, id)
	if err != nil {
		return err
	}
	return response.OK(c, "Detail COA berhasil dimuat", item)
}

func (h *Handler) CreateCOA(c *fiber.Ctx) error {
	uc, err := h.resolveCOA(c)
	if err != nil {
		return err
	}
	var dto application.CreateCOADTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload COA tidak valid")
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	item, err := uc.Create(ctx, dto)
	if err != nil {
		return err
	}
	return response.Created(c, "COA berhasil dibuat", item)
}

func (h *Handler) UpdateCOA(c *fiber.Ctx) error {
	uc, err := h.resolveCOA(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateCOADTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload update COA tidak valid")
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	item, err := uc.Update(ctx, id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "COA berhasil diperbarui", item)
}

func (h *Handler) PostCOA(c *fiber.Ctx) error {
	uc, err := h.resolveCOA(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	item, err := uc.Post(ctx, id)
	if err != nil {
		return err
	}
	return response.OK(c, "COA berhasil diposting (final)", item)
}

func (h *Handler) DeleteCOA(c *fiber.Ctx) error {
	uc, err := h.resolveCOA(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	if err := uc.Delete(ctx, id); err != nil {
		return err
	}
	return response.OK(c, "COA berhasil dihapus", fiber.Map{"id": id})
}
