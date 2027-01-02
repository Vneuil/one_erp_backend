// Package systemlogs provides the unified Admin & Owner-only System Logs API:
//   - Full CRUD + Read + Auth + Public + Device + Webhook activity logs (backed by activity_logs)
//   - Analytics / summary stats + CSV export + notification rules
//   - Recent server errors (500s and panics) from foundation/logstore's in-memory ring buffer
//   - A write-only client-event endpoint so any logged-in user's browser PRINT/EXPORT/DOWNLOAD
//     actions are recorded in System Logs without exposing any log data to non-admins.
package systemlogs

import (
	"context"
	"log/slog"

	"github.com/divinecoid/one-backend/internal/foundation/logstore"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/activitylog"
	actApp "github.com/divinecoid/one-backend/internal/modules/activitylog/application"
	actDomain "github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	actHTTP "github.com/divinecoid/one-backend/internal/modules/activitylog/delivery/http"
	actInfra "github.com/divinecoid/one-backend/internal/modules/activitylog/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/rbac"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// List handles GET /system-logs and GET /system-logs/errors - Admin & Owner only,
// returns the caller's own company's most recent captured server errors, newest first.
func List(c *fiber.Ctx) error {
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	if claims.CompanyID == nil {
		return apperrors.NewBadRequest("No active company")
	}

	limit := c.QueryInt("limit", 100)
	if limit <= 0 || limit > 500 {
		limit = 100
	}

	entries := logstore.List(*claims.CompanyID, limit)
	return response.OK(c, "Recent server errors", fiber.Map{
		"entries": entries,
		"count":   len(entries),
	})
}

type summaryWithErrors struct {
	*actDomain.DataChangeReportSummary
	ServerErrorCount int `json:"serverErrorCount"`
}

func summaryHandler(c *fiber.Ctx) error {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	var pq types.PaginationQuery
	if err := c.QueryParser(&pq); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	onlyMut := c.Query("onlyMutations") == "true" || c.Query("onlyMutations") == "1"
	incChildren := c.Query("includeChildren") == "true" || c.Query("includeChildren") == "1"
	filter := actDomain.ActivityLogFilter{
		PaginationQuery: pq,
		Module:          c.Query("module"),
		Action:          c.Query("action"),
		SubAction:       c.Query("subAction"),
		ActorType:       c.Query("actorType"),
		UserEmail:       c.Query("userEmail"),
		EntityTable:     c.Query("entityTable"),
		EntityID:        c.Query("entityId"),
		RequestID:       c.Query("requestId"),
		IncludeChildren: incChildren,
		OnlyMutations:   onlyMut,
		FromDate:        c.Query("from"),
		ToDate:          c.Query("to"),
	}
	ctx := tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
	uc := actApp.NewActivityLogUseCase(actInfra.NewActivityLogRepository(tenantDB))
	summary, err := uc.ReportSummary(ctx, filter)
	if err != nil {
		return err
	}
	errCount := 0
	if claims := middleware.CurrentUser(c); claims != nil && claims.CompanyID != nil {
		errCount = len(logstore.List(*claims.CompanyID, 500))
	}
	return response.Success(c, fiber.StatusOK, "System logs summary retrieved", summaryWithErrors{
		DataChangeReportSummary: summary,
		ServerErrorCount:        errCount,
	})
}

func NewModule(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager, controlDB *gorm.DB) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)
	adminOwner := rbac.RequireAdminOrOwner(controlDB)

	actHandler := actHTTP.NewHandler(func(ctx context.Context, companyID *uuid.UUID) []string {
		return activitylog.ListCompanyRoles(ctx, controlDB, companyID)
	}, controlDB)

	// Write-only client telemetry endpoint (any authenticated user may log their own PRINT/EXPORT/DOWNLOAD).
	router.Post("/system-logs/client-event", protected, tenantCtx, actHandler.ClientEvent)

	// All read / export / notification-rule endpoints are strictly Admin & Owner only.
	logs := router.Group("/system-logs", protected, adminOwner, tenantCtx)
	logs.Get("/", List)
	logs.Get("/errors", List)
	logs.Get("/summary", summaryHandler)
	logs.Get("/export", actHandler.ExportCSV)
	logs.Get("/activities", actHandler.List)
	logs.Get("/activities/:id", actHandler.GetByID)
	logs.Get("/notification-rules", actHandler.ListRules)
	logs.Put("/notification-rules", actHandler.UpsertRule)
	logs.Delete("/notification-rules/:module", actHandler.DeleteRule)

	slog.Info("system logs module initialized (unified CRUD + server errors, admin/owner only)")
}
