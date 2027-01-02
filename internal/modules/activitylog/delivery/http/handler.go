package http

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/application"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type RoleLister func(ctx context.Context, companyID *uuid.UUID) []string

type Handler struct {
	listRoles RoleLister
	controlDB *gorm.DB
}

func NewHandler(listRoles RoleLister, controlDB ...*gorm.DB) *Handler {
	var cdb *gorm.DB
	if len(controlDB) > 0 {
		cdb = controlDB[0]
	}
	return &Handler{listRoles: listRoles, controlDB: cdb}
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

func parseBoolQuery(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	return s == "true" || s == "1" || s == "yes"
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
		SubAction:       c.Query("subAction"),
		ActorType:       c.Query("actorType"),
		UserEmail:       c.Query("userEmail"),
		EntityTable:     c.Query("entityTable"),
		EntityID:        c.Query("entityId"),
		RequestID:       c.Query("requestId"),
		IncludeChildren: parseBoolQuery(c.Query("includeChildren")),
		OnlyMutations:   parseBoolQuery(c.Query("onlyMutations")),
		FromDate:        c.Query("from"),
		ToDate:          c.Query("to"),
	}, nil
}

// ClientEventPayload is the write-only payload sent by the browser when a user
// triggers client-side printing (window.print / Ctrl+P) or blob exports (ExcelJS/CSV).
type ClientEventPayload struct {
	Module      string `json:"module"`
	SubAction   string `json:"subAction"`
	Path        string `json:"path"`
	EntityTable string `json:"entityTable"`
	EntityID    string `json:"entityId"`
	EntityLabel string `json:"entityLabel"`
	Summary     string `json:"summary"`
}

// ClientEvent records a write-only browser PRINT/EXPORT/DOWNLOAD event without
// returning any log data to the caller.
func (h *Handler) ClientEvent(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	var payload ClientEventPayload
	if err := c.BodyParser(&payload); err != nil {
		return apperrors.NewBadRequest("Invalid request payload")
	}
	sub := strings.ToUpper(strings.TrimSpace(payload.SubAction))
	if sub != "PRINT" && sub != "EXPORT" && sub != "DOWNLOAD" {
		return apperrors.NewBadRequest("subAction must be PRINT, EXPORT, or DOWNLOAD")
	}
	mod := strings.ToLower(strings.TrimSpace(payload.Module))
	if mod == "" {
		mod = "report"
	}
	actorName := actor.NameFrom(c.UserContext())
	if actorName == "" {
		actorName = claims.Email
	}
	summary := strings.TrimSpace(payload.Summary)
	if summary == "" {
		label := strings.TrimSpace(payload.EntityLabel)
		switch sub {
		case "PRINT":
			if label != "" {
				summary = "Cetak " + label
			} else {
				summary = "Cetak halaman " + mod
			}
		case "EXPORT":
			if label != "" {
				summary = "Ekspor file " + label
			} else {
				summary = "Ekspor data " + mod
			}
		default:
			if label != "" {
				summary = "Unduh file " + label
			} else {
				summary = "Unduh dokumen " + mod
			}
		}
	}
	reqID := uuid.New()
	ua := strings.TrimSpace(c.Get("User-Agent"))
	if len([]rune(ua)) > 250 {
		ua = string([]rune(ua)[:250]) + "..."
	}
	path := strings.TrimSpace(payload.Path)
	if path == "" {
		path = c.Path()
	}
	row := domain.ActivityLog{
		CompanyID:   claims.CompanyID,
		TenantID:    claims.TenantID,
		RequestID:   &reqID,
		UserID:      claims.UserID,
		UserEmail:   claims.Email,
		UserName:    actorName,
		ActorType:   "user",
		Method:      "CLIENT",
		Path:        path,
		Module:      mod,
		StatusCode:  fiber.StatusOK,
		IPAddress:   c.IP(),
		UserAgent:   ua,
		Action:      audit.ActionRead,
		SubAction:   sub,
		EntityTable: strings.TrimSpace(payload.EntityTable),
		EntityID:    strings.TrimSpace(payload.EntityID),
		EntityLabel: strings.TrimSpace(payload.EntityLabel),
		Summary:     summary,
	}
	row.ID = uuid.New()

	bgCtx := audit.WithSkip(tenantctx.WithTenantID(c.UserContext(), claims.TenantID))
	if tenantDB := middleware.TenantDB(c); tenantDB != nil {
		repo := infrastructure.NewActivityLogRepository(tenantDB)
		if err := repo.Create(bgCtx, &row); err != nil {
			return apperrors.NewInternal(err, "Failed to record client event")
		}
	} else if h.controlDB != nil {
		controlRow := domain.ControlActivityLog{ActivityLog: row}
		if err := h.controlDB.WithContext(bgCtx).Create(&controlRow).Error; err != nil {
			return apperrors.NewInternal(err, "Failed to record client event")
		}
	}
	return response.Success(c, fiber.StatusOK, "Recorded", fiber.Map{"recorded": true})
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
