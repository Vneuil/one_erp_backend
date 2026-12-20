package http

import (
	"context"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/application"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type RoleLister func(ctx context.Context, companyID *uuid.UUID) []string

type Handler struct {
	listRoles RoleLister
}

func NewHandler(listRoles RoleLister) *Handler {
	return &Handler{listRoles: listRoles}
}

func (h *Handler) resolve(c *fiber.Ctx) (application.ActivityLogUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewActivityLogRepository(tenantDB)
	return application.NewActivityLogUseCase(repo), nil
}

func (h *Handler) ctx(c *fiber.Ctx) context.Context {
	return tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
}

func parseFilter(c *fiber.Ctx) (domain.ActivityLogFilter, error) {
	var pq types.PaginationQuery
	if err := c.QueryParser(&pq); err != nil {
		return domain.ActivityLogFilter{}, apperrors.NewBadRequest("Invalid query parameters")
	}
	return domain.ActivityLogFilter{
		PaginationQuery: pq,
		Module:          c.Query("module"),
		Action:          c.Query("action"),
		UserEmail:       c.Query("userEmail"),
		EntityTable:     c.Query("entityTable"),
		EntityID:        c.Query("entityId"),
		FromDate:        c.Query("from"),
		ToDate:          c.Query("to"),
	}, nil
}

func (h *Handler) List(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	filter, err := parseFilter(c)
	if err != nil {
		return err
	}
	items, meta, err := uc.List(h.ctx(c), filter)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Activity logs retrieved successfully", items, meta)
}

func (h *Handler) GetByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid activity log ID")
	}
	item, err := uc.GetByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.Success(c, fiber.StatusOK, "Activity log retrieved successfully", item)
}

func (h *Handler) ReportSummary(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	filter, err := parseFilter(c)
	if err != nil {
		return err
	}
	summary, err := uc.ReportSummary(h.ctx(c), filter)
	if err != nil {
		return err
	}
	return response.Success(c, fiber.StatusOK, "Data change report summary retrieved", summary)
}

func (h *Handler) ExportCSV(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	filter, err := parseFilter(c)
	if err != nil {
		return err
	}
	data, err := uc.ExportCSV(h.ctx(c), filter)
	if err != nil {
		return err
	}
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="laporan-perubahan-data.csv"`)
	return c.Send(data)
}

func (h *Handler) ListRules(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var companyID *uuid.UUID
	if claims := middleware.CurrentUser(c); claims != nil {
		companyID = claims.CompanyID
	}
	roles := []string{"admin", "superadmin", "owner", "manager", "staff"}
	if h.listRoles != nil {
		if fetched := h.listRoles(h.ctx(c), companyID); len(fetched) > 0 {
			roles = fetched
		}
	}
	res, err := uc.ListRules(h.ctx(c), roles)
	if err != nil {
		return err
	}
	return response.Success(c, fiber.StatusOK, "Notification rules retrieved successfully", res)
}

func (h *Handler) UpsertRule(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.UpsertNotificationRuleDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request payload")
	}
	email := ""
	if claims := middleware.CurrentUser(c); claims != nil {
		email = claims.Email
	}
	res, err := uc.UpsertRule(h.ctx(c), dto, email)
	if err != nil {
		return err
	}
	return response.Success(c, fiber.StatusOK, "Notification rule saved successfully", res)
}

func (h *Handler) DeleteRule(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	module := c.Params("module")
	if err := uc.DeleteRule(h.ctx(c), module); err != nil {
		return err
	}
	return response.Success(c, fiber.StatusOK, "Notification rule deleted successfully", nil)
}
