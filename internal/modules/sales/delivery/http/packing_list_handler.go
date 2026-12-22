package http

import (
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/modules/sales/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/modules/sales/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func (h *Handler) packingListUC(c *fiber.Ctx) (application.PackingListUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return application.NewPackingListUseCase(
		infrastructure.NewPackingListRepository(tenantDB),
		infrastructure.NewTradeInvoiceRepository(tenantDB),
	), nil
}

func (h *Handler) CreatePackingList(c *fiber.Ctx) error {
	uc, err := h.packingListUC(c)
	if err != nil {
		return err
	}
	var dto application.CreatePackingListDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	pl, err := uc.Create(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Packing List berhasil dibuat", pl)
}

func (h *Handler) ListPackingLists(c *fiber.Ctx) error {
	uc, err := h.packingListUC(c)
	if err != nil {
		return err
	}
	var filter domain.PackingListFilter
	if err := c.QueryParser(&filter.PaginationQuery); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	filter.Status = strings.TrimSpace(c.Query("status"))
	if cid := strings.TrimSpace(c.Query("customerId")); cid != "" {
		parsed, err := uuid.Parse(cid)
		if err != nil {
			return apperrors.NewBadRequest("Invalid customerId")
		}
		filter.CustomerID = &parsed
	}
	if ti := strings.TrimSpace(c.Query("tradeInvoiceId")); ti != "" {
		parsed, err := uuid.Parse(ti)
		if err != nil {
			return apperrors.NewBadRequest("Invalid tradeInvoiceId")
		}
		filter.TradeInvoiceID = &parsed
	}
	items, meta, err := uc.List(h.ctx(c), filter)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Daftar Packing List berhasil diambil", items, meta)
}

func (h *Handler) GetPackingList(c *fiber.Ctx) error {
	uc, err := h.packingListUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid Packing List ID format")
	}
	pl, err := uc.Get(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Packing List berhasil diambil", pl)
}

func (h *Handler) UpdatePackingList(c *fiber.Ctx) error {
	uc, err := h.packingListUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid Packing List ID format")
	}
	var dto application.UpdatePackingListDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.ParseBodyError(err)
	}
	pl, err := uc.Update(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Packing List berhasil diperbarui", pl)
}

func (h *Handler) IssuePackingList(c *fiber.Ctx) error {
	uc, err := h.packingListUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid Packing List ID format")
	}
	pl, err := uc.Issue(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Packing List berhasil diterbitkan", pl)
}

func (h *Handler) CancelPackingList(c *fiber.Ctx) error {
	uc, err := h.packingListUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid Packing List ID format")
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.BodyParser(&body)
	pl, err := uc.Cancel(h.ctx(c), id, body.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Packing List berhasil dibatalkan", pl)
}

func (h *Handler) DeletePackingList(c *fiber.Ctx) error {
	uc, err := h.packingListUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid Packing List ID format")
	}
	if err := uc.Delete(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Packing List berhasil dihapus", nil)
}
