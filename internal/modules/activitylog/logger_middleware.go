package activitylog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// pathsExcludedFromLogging are endpoints that are either not tenant-scoped
// or would cause noisy/recursive logging & notification loops.
var pathsExcludedFromLogging = []string{
	"/api/v1/auth",
	"/api/v1/activity-logs",
	"/api/v1/hr-self/notifications",
	"/api/v1/system-logs",
	"/api/v1/ai",
	// Private todos and comments must not surface in the activity log.
	"/api/v1/todos",
}

var readLikePostSuffixes = []string{
	"/export",
	"/preview",
	"/search",
	"/calculate",
	"/read",
	"/read-all",
}

var moduleAliases = map[string]string{
	"products":               "product",
	"product-categories":     "product",
	"product-certifications": "product",
	"supplier-certificates":  "suppliers",
	"certification-bodies":   "suppliers",
	"customer-countries":     "customers",
	"customer-cities":        "customers",
	"payment-terms":          "pricing",
	"customer-types":         "pricing",
	"tax-rates":              "pricing",
	"delivery-terms":         "pricing",
	"leaves":                 "hrm",
	"reimbursements":         "hrm",
	"kpi":                    "hrm",
	"cooperative":            "hrm",
	"hr-letters":             "hrm",
	"fingerprint":            "hrm",
	"tax":                    "finance",
	"currencies":             "finance",
	"exchange-rates":         "finance",
	"companies":              "company",
	"reports":                "report",
	"projects":               "project",
	"project-tasks":          "project",
	"project-work-orders":    "project",
	"project-profitability":  "project",
	"project-tickets":        "project",
	"devices":                "device",
	"traceability":           "qa",
}

// Logger is the global audit-trail & change-notification middleware:
//  1. Before c.Next(), attaches an audit.Collector to c.UserContext() so the
//     GORM audit plugin captures row-level before/after diffs across all modules.
//  2. After c.Next() succeeds (err == nil && status < 400), persists enriched
//     ActivityLog rows and dispatches one consolidated in-app notification per
//     request according to the tenant's DataChangeNotificationRule.
//
// Logging and notification are best-effort: failures never fail the request.
func Logger(controlDB *gorm.DB, tenantManager *tenantMgr.Manager) fiber.Handler {
	notifier := NewChangeNotifier(controlDB)

	return func(c *fiber.Ctx) error {
		method := c.Method()
		isMutating := method != fiber.MethodGet && method != fiber.MethodHead && method != fiber.MethodOptions
		path := c.Path()
		excluded := isExcludedPath(path)

		var collector *audit.Collector
		if isMutating && !excluded {
			collector = audit.NewCollector()
			c.SetUserContext(audit.WithCollector(c.UserContext(), collector))
		}

		err := c.Next()

		if !isMutating || excluded {
			return err
		}

		// In Fiber, returning a non-nil error leaves Response().StatusCode() at 200
		// until the centralized ErrorHandler runs. Check err explicitly so failed
		// or rolled-back requests are never logged or notified.
		status := c.Response().StatusCode()
		if err != nil || status >= 400 {
			return err
		}

		claims := middleware.CurrentUser(c)
		if claims == nil {
			return err
		}

		tenantDB := middleware.TenantDB(c)
		if tenantDB == nil && claims.CompanyID != nil && tenantManager != nil {
			if resolvedDB, resolveErr := tenantManager.GetDB(audit.WithSkip(context.Background()), *claims.CompanyID); resolveErr == nil {
				tenantDB = resolvedDB
			}
		}
		if tenantDB == nil {
			return err
		}

		module := normalizeModule(path)
		actorName := actor.NameFrom(c.UserContext())
		if actorName == "" {
			actorName = claims.Email
		}
		ipAddr := c.IP()

		events := collector.Events()
		var logs []domain.ActivityLog
		viaAI := claims.Via == "ai"

		if len(events) > 0 {
			logs = make([]domain.ActivityLog, 0, len(events))
			for _, ev := range events {
				beforeJSON := marshalJSONOrEmpty(ev.Before)
				afterJSON := marshalJSONOrEmpty(ev.After)
				changesJSON := marshalJSONOrEmpty(ev.Changes)
				summary := audit.FormatChangesSummary(ev.Action, ev.Table, ev.RecordLabel, ev.Changes)
				row := domain.ActivityLog{
					CompanyID:    claims.CompanyID,
					TenantID:     claims.TenantID,
					UserID:       claims.UserID,
					UserEmail:    claims.Email,
					UserName:     actorName,
					Method:       method,
					Path:         path,
					Module:       module,
					StatusCode:   status,
					IPAddress:    ipAddr,
					Action:       ev.Action,
					EntityTable:  ev.Table,
					EntityID:     ev.RecordID,
					EntityLabel:  ev.RecordLabel,
					Summary:      summary,
					BeforeData:   beforeJSON,
					AfterData:    afterJSON,
					ChangesJSON:  changesJSON,
					ChangedCount: len(ev.Changes),
				}
				row.ID = uuid.New()
				logs = append(logs, row)
			}
		} else {
			if method == fiber.MethodPost && isReadLikePostPath(path) {
				return err
			}
			inferredAction := actionFromMethod(method)
			row := domain.ActivityLog{
				CompanyID:   claims.CompanyID,
				TenantID:    claims.TenantID,
				UserID:      claims.UserID,
				UserEmail:   claims.Email,
				UserName:    actorName,
				Method:      method,
				Path:        path,
				Module:      module,
				StatusCode:  status,
				IPAddress:   ipAddr,
				Action:      inferredAction,
				Summary:     fmt.Sprintf("%s %s (%s %s)", audit.ActionLabelID(inferredAction), moduleDisplayName(module), method, path),
				ChangedCount: 0,
			}
			row.ID = uuid.New()
			logs = append(logs, row)
		}

		if viaAI {
			for i := range logs {
				logs[i].ViaAI, logs[i].AIActionID, logs[i].AIChannel = true, claims.AIActionID, claims.AIChannel
				logs[i].Summary = "[via AI] " + logs[i].Summary
			}
		}

		bgCtx := audit.WithSkip(tenantctx.WithTenantID(context.Background(), claims.TenantID))

		// Dispatch one consolidated in-app notification per request.
		notifiedCount := notifier.Notify(bgCtx, tenantDB, claims.CompanyID, claims.TenantID, &logs[0], len(logs)-1)
		logs[0].NotifiedCount = notifiedCount

		repo := infrastructure.NewActivityLogRepository(tenantDB)
		if logErr := repo.CreateBatch(bgCtx, logs); logErr != nil {
			slog.Debug("failed to write activity log", "error", logErr, "path", path)
		}

		return err
	}
}

func isExcludedPath(path string) bool {
	for _, excluded := range pathsExcludedFromLogging {
		if strings.HasPrefix(path, excluded) {
			return true
		}
	}
	return false
}

func isReadLikePostPath(path string) bool {
	clean := strings.ToLower(strings.TrimRight(path, "/"))
	for _, suffix := range readLikePostSuffixes {
		if strings.HasSuffix(clean, suffix) {
			return true
		}
	}
	return false
}

func actionFromMethod(method string) string {
	switch method {
	case fiber.MethodPost:
		return audit.ActionCreate
	case fiber.MethodDelete:
		return audit.ActionDelete
	default:
		return audit.ActionUpdate
	}
}

func marshalJSONOrEmpty(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	s := string(b)
	if s == "null" || s == "{}" || s == "[]" {
		return ""
	}
	return s
}

// moduleFromPath extracts the module segment from a versioned API path,
// e.g. "/api/v1/sales/orders" -> "sales".
func moduleFromPath(path string) string {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	for i, seg := range segments {
		if seg == "v1" && i+1 < len(segments) {
			return segments[i+1]
		}
	}
	if len(segments) > 0 {
		return segments[0]
	}
	return ""
}

func normalizeModule(path string) string {
	seg := strings.ToLower(strings.TrimSpace(moduleFromPath(path)))
	if seg == "manufacturing" && strings.Contains(strings.ToLower(path), "/bom") {
		return "bom"
	}
	if alias, ok := moduleAliases[seg]; ok {
		return alias
	}
	return seg
}
