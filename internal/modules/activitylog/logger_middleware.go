package activitylog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"time"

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

// alwaysExcludedPrefixes are paths that must never be logged for any HTTP method
// (private user todos, health checks, noisy device heartbeats).
var alwaysExcludedPrefixes = []string{
	"/api/v1/todos",
	"/health",
	"/iclock/getrequest",
	"/iclock/devicecmd",
}

// readExcludedPrefixes prevent infinite recursion when viewing/auto-refreshing
// System Logs and omit periodic background polling heartbeats.
var readExcludedPrefixes = []string{
	"/api/v1/system-logs",
	"/api/v1/activity-logs",
	"/api/v1/hr-self/notifications",
	"/api/v1/rbac/my-permissions",
	"/api/v1/rbac/menu-access",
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
	"units-of-measure":       "product",
	"product-certifications": "product",
	"suppliers":              "suppliers",
	"supplier-codes":         "suppliers",
	"supplier-certificates":  "suppliers",
	"certification-bodies":   "suppliers",
	"customers":              "customers",
	"customer-countries":     "customers",
	"customer-cities":        "customers",
	"salesmen":               "salesman",
	"shipping-methods":       "shipping",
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
	"hr-self":                "hrm",
	"iclock":                 "hrm",
	"fingerprint-push":       "hrm",
	"tax":                    "finance",
	"currencies":             "finance",
	"exchange-rates":         "finance",
	"companies":              "company",
	"users":                  "users",
	"tenants":                "tenant",
	"tenant-demo":            "tenant",
	"backups":                "backup",
	"ai":                     "ai-assistant",
	"reports":                "report",
	"projects":               "project",
	"project-tasks":          "project",
	"project-work-orders":    "project",
	"project-profitability":  "project",
	"project-tickets":        "project",
	"devices":                "device",
	"goals":                  "goals",
	"traceability":           "qa",
}

// Logger is the global unified CRUD & audit-trail middleware:
//  1. Before c.Next(), attaches an audit.Collector and mutable ResolvedAuditTarget
//     to c.UserContext() so the GORM plugin and public/auth/device handlers can
//     capture row-level diffs and resolved actor metadata.
//  2. After c.Next(), records CREATE, READ (list, detail, search, report, export,
//     download, print), UPDATE (including approve/reject/post/void), DELETE, and
//     AUTH events into the tenant's activity_logs table (or control_activity_logs
//     when no tenant database is active).
//  3. Dispatches one consolidated in-app bell notification per request ONLY for
//     data mutations (CREATE/UPDATE/DELETE) — never for READ or AUTH.
func Logger(controlDB *gorm.DB, tenantManager *tenantMgr.Manager) fiber.Handler {
	notifier := NewChangeNotifier(controlDB)

	return func(c *fiber.Ctx) error {
		method := strings.ToUpper(c.Method())
		path := c.Path()
		excluded := isExcludedRequest(method, path)

		startTime := time.Now()
		var collector *audit.Collector
		var targetHolder *audit.ResolvedAuditTarget

		if !excluded {
			collector = audit.NewCollector()
			targetHolder = &audit.ResolvedAuditTarget{}
			ctx := audit.WithCollector(c.UserContext(), collector)
			ctx = audit.WithTargetHolder(ctx, targetHolder)
			c.SetUserContext(ctx)
		}

		err := c.Next()

		if excluded {
			return err
		}

		durationMs := time.Since(startTime).Milliseconds()
		status := c.Response().StatusCode()
		isLoginPath := isAuthLoginPath(path)

		// For failed logins, still persist a LOGIN_FAILED audit entry.
		// For all other endpoints, skip failed/rolled-back requests (500s go to logstore).
		isFailedLogin := isLoginPath && (err != nil || status >= 400)
		if (err != nil || status >= 400) && !isFailedLogin {
			return err
		}
		if isFailedLogin && status < 400 {
			status = fiber.StatusUnauthorized
		}

		target, hasTarget := targetHolder.Snapshot()
		claims := middleware.CurrentUser(c)

		// Resolve actor & company metadata from JWT claims first, falling back to handler-provided target.
		var companyID *uuid.UUID
		var tenantID *uuid.UUID
		var userID uuid.UUID
		userEmail := ""
		userName := ""
		viaAI := false
		aiActionID := ""
		aiChannel := ""
		actorType := "user"

		if claims != nil {
			companyID = claims.CompanyID
			tenantID = claims.TenantID
			userID = claims.UserID
			userEmail = claims.Email
			userName = actor.NameFrom(c.UserContext())
			if userName == "" {
				userName = claims.Email
			}
			if claims.Via == "ai" {
				viaAI = true
				aiActionID = claims.AIActionID
				aiChannel = claims.AIChannel
				actorType = "ai"
			}
		}

		if hasTarget {
			if companyID == nil && target.CompanyID != nil {
				companyID = target.CompanyID
			}
			if tenantID == nil && target.TenantID != nil {
				tenantID = target.TenantID
			}
			if userID == uuid.Nil && target.UserID != uuid.Nil {
				userID = target.UserID
			}
			if userEmail == "" && target.UserEmail != "" {
				userEmail = target.UserEmail
			}
			if userName == "" && target.UserName != "" {
				userName = target.UserName
			}
			if target.ActorType != "" && !viaAI {
				actorType = target.ActorType
			}
		}

		if claims == nil && !hasTarget {
			// Anonymous request that didn't resolve to any company/actor target (e.g. probe).
			return err
		}
		if userName == "" {
			if userEmail != "" {
				userName = userEmail
			} else if actorType == "public" {
				userName = "Tamu Publik"
			} else if actorType == "device" {
				userName = "Mesin Absensi"
			} else if actorType == "webhook" {
				userName = "Webhook"
			} else {
				userName = "Sistem"
			}
		}

		// A failed login has no session, so find the company of the account that
		// was tried; otherwise the attempt never reaches that company's log.
		if companyID == nil && isFailedLogin && userEmail != "" && controlDB != nil {
			var row struct{ CompanyID *uuid.UUID }
			if lookupErr := controlDB.WithContext(audit.WithSkip(context.Background())).Table("users").
				Select("company_id").Where("email = ? AND deleted_at IS NULL", userEmail).Take(&row).Error; lookupErr == nil {
				companyID = row.CompanyID
			}
		}

		tenantDB := middleware.TenantDB(c)
		if tenantDB == nil && companyID != nil && tenantManager != nil {
			if resolvedDB, resolveErr := tenantManager.GetDB(audit.WithSkip(context.Background()), *companyID); resolveErr == nil {
				tenantDB = resolvedDB
			}
		}
		if tenantDB == nil && controlDB == nil {
			return err
		}

		module := normalizeModule(path)
		ipAddr := c.IP()
		userAgent := truncateString(c.Get("User-Agent"), 250)
		queryParams := sanitizeQueryString(c)
		reqID := uuid.New()

		action, subAction := classifyRequest(method, path, &target, isFailedLogin)
		events := collector.Events()
		var logs []domain.ActivityLog

		if len(events) > 0 && !isFailedLogin {
			logs = make([]domain.ActivityLog, 0, len(events))
			for _, ev := range events {
				beforeJSON := marshalJSONOrEmpty(ev.Before)
				afterJSON := marshalJSONOrEmpty(ev.After)
				changesJSON := marshalJSONOrEmpty(ev.Changes)
				summary := audit.FormatChangesSummary(ev.Action, ev.Table, ev.RecordLabel, ev.Changes)
				if target.Summary != "" && len(events) == 1 {
					summary = target.Summary
				}
				rowSubAction := subAction
				if rowSubAction == "" || (ev.Action != action && action != audit.ActionUpdate) {
					rowSubAction = ev.Action
				}
				row := domain.ActivityLog{
					CompanyID:         companyID,
					TenantID:          tenantID,
					RequestID:         &reqID,
					UserID:            userID,
					UserEmail:         userEmail,
					UserName:          userName,
					ActorType:         actorType,
					Method:            method,
					Path:              truncateString(path, 250),
					QueryParams:       queryParams,
					Module:            module,
					StatusCode:        status,
					DurationMs:        durationMs,
					IPAddress:         ipAddr,
					UserAgent:         userAgent,
					Action:            ev.Action,
					SubAction:         rowSubAction,
					EntityTable:       ev.Table,
					EntityID:          ev.RecordID,
					EntityLabel:       ev.RecordLabel,
					ParentEntityTable: ev.ParentTable,
					ParentEntityID:    ev.ParentID,
					Summary:           summary,
					BeforeData:        beforeJSON,
					AfterData:         afterJSON,
					ChangesJSON:       changesJSON,
					ChangedCount:      len(ev.Changes),
				}
				row.ID = uuid.New()
				logs = append(logs, row)
			}
		} else {
			entityTable := target.EntityTable
			entityID := target.EntityID
			entityLabel := target.EntityLabel
			if entityID == "" && (action == audit.ActionRead || subAction == "READ_DETAIL") {
				entityID = extractDetailID(path)
			}
			summary := target.Summary
			if summary == "" {
				summary = formatNonMutationSummary(action, subAction, module, method, path, queryParams)
			}
			row := domain.ActivityLog{
				CompanyID:    companyID,
				TenantID:     tenantID,
				RequestID:    &reqID,
				UserID:       userID,
				UserEmail:    userEmail,
				UserName:     userName,
				ActorType:    actorType,
				Method:       method,
				Path:         truncateString(path, 250),
				QueryParams:  queryParams,
				Module:       module,
				StatusCode:   status,
				DurationMs:   durationMs,
				IPAddress:    ipAddr,
				UserAgent:    userAgent,
				Action:       action,
				SubAction:    subAction,
				EntityTable:  entityTable,
				EntityID:     entityID,
				EntityLabel:  entityLabel,
				Summary:      summary,
				ChangedCount: 0,
			}
			row.ID = uuid.New()
			logs = append(logs, row)
		}

		if viaAI {
			for i := range logs {
				logs[i].ViaAI, logs[i].AIActionID, logs[i].AIChannel = true, aiActionID, aiChannel
				logs[i].ActorType = "ai"
				if !strings.HasPrefix(logs[i].Summary, "[via AI] ") {
					logs[i].Summary = "[via AI] " + logs[i].Summary
				}
			}
		}

		bgCtx := audit.WithSkip(tenantctx.WithTenantID(context.Background(), tenantID))

		if tenantDB != nil {
			// Only send bell notifications for data mutations (CREATE / UPDATE / DELETE).
			if len(logs) > 0 && isMutatingAction(logs[0].Action) {
				notifiedCount := notifier.Notify(bgCtx, tenantDB, companyID, tenantID, &logs[0], len(logs)-1)
				logs[0].NotifiedCount = notifiedCount
			}
			repo := infrastructure.NewActivityLogRepository(tenantDB)
			if logErr := repo.CreateBatch(bgCtx, logs); logErr != nil {
				slog.Debug("failed to write activity log", "error", logErr, "path", path)
			}
		} else if controlDB != nil {
			controlRows := make([]domain.ControlActivityLog, 0, len(logs))
			for _, l := range logs {
				controlRows = append(controlRows, domain.ControlActivityLog{ActivityLog: l})
			}
			if logErr := controlDB.WithContext(bgCtx).CreateInBatches(controlRows, 50).Error; logErr != nil {
				slog.Debug("failed to write control activity log", "error", logErr, "path", path)
			}
		}

		return err
	}
}

func isMutatingAction(action string) bool {
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case audit.ActionCreate, audit.ActionUpdate, audit.ActionDelete:
		return true
	default:
		return false
	}
}

func isAuthLoginPath(path string) bool {
	clean := strings.ToLower(strings.TrimRight(path, "/"))
	return clean == "/api/v1/auth/login"
}

func isExcludedPath(path string) bool {
	return isExcludedRequest(fiber.MethodPost, path) || isReadExcludedPath(path)
}

func isReadExcludedPath(path string) bool {
	clean := strings.TrimRight(path, "/")
	if clean == "/api/v1/auth/me" {
		return true
	}
	for _, excluded := range readExcludedPrefixes {
		if path == excluded || strings.HasPrefix(path, excluded+"/") {
			return true
		}
	}
	return false
}

func isExcludedRequest(method, path string) bool {
	m := strings.ToUpper(strings.TrimSpace(method))
	if m == fiber.MethodOptions {
		return true
	}
	for _, excluded := range alwaysExcludedPrefixes {
		if path == excluded || strings.HasPrefix(path, excluded+"/") {
			return true
		}
	}
	clean := strings.TrimRight(strings.ToLower(path), "/")
	if m == fiber.MethodPost && (clean == "/api/v1/system-logs/client-event" || clean == "/api/v1/activity-logs/client-event") {
		return true
	}
	if m == fiber.MethodGet || m == fiber.MethodHead {
		return isReadExcludedPath(path)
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

func classifyRequest(method, path string, target *audit.ResolvedAuditTarget, isFailedLogin bool) (action, subAction string) {
	if isFailedLogin {
		return audit.ActionAuth, "LOGIN_FAILED"
	}
	m := strings.ToUpper(strings.TrimSpace(method))
	clean := strings.ToLower(strings.TrimRight(path, "/"))

	if target != nil && target.SubAction != "" {
		sa := strings.ToUpper(strings.TrimSpace(target.SubAction))
		switch {
		case strings.HasPrefix(sa, "LOGIN"), sa == "LOGOUT", sa == "REGISTER", strings.HasPrefix(sa, "PASSWORD_"), sa == "SWITCH_COMPANY":
			return audit.ActionAuth, sa
		case strings.HasPrefix(sa, "READ"), sa == "PRINT", sa == "EXPORT", sa == "DOWNLOAD", sa == "REPORT", sa == "SEARCH":
			return audit.ActionRead, sa
		case sa == "PUBLIC_SUBMIT", sa == "CREATE":
			return audit.ActionCreate, sa
		case sa == "DELETE":
			return audit.ActionDelete, sa
		case sa == "DEVICE_SYNC", sa == "WEBHOOK":
			if m == fiber.MethodGet || m == fiber.MethodHead {
				return audit.ActionRead, sa
			}
			return audit.ActionCreate, sa
		default:
			return audit.ActionUpdate, sa
		}
	}

	if strings.HasPrefix(clean, "/api/v1/auth") {
		switch {
		case strings.HasSuffix(clean, "/login"):
			return audit.ActionAuth, "LOGIN"
		case strings.HasSuffix(clean, "/logout"):
			return audit.ActionAuth, "LOGOUT"
		case strings.HasSuffix(clean, "/register"):
			return audit.ActionAuth, "REGISTER"
		case strings.HasSuffix(clean, "/me/password"):
			return audit.ActionAuth, "PASSWORD_CHANGE"
		case strings.HasSuffix(clean, "/forgot-password"), strings.HasSuffix(clean, "/reset-password"):
			return audit.ActionAuth, "PASSWORD_RESET"
		case strings.HasSuffix(clean, "/switch-company"):
			return audit.ActionAuth, "SWITCH_COMPANY"
		}
	}

	if m == fiber.MethodGet || m == fiber.MethodHead || (m == fiber.MethodPost && isReadLikePostPath(clean)) {
		switch {
		case strings.Contains(clean, "/export"):
			return audit.ActionRead, "EXPORT"
		case strings.Contains(clean, "/download"), strings.Contains(clean, "/pdf"):
			return audit.ActionRead, "DOWNLOAD"
		case strings.Contains(clean, "/print"):
			return audit.ActionRead, "PRINT"
		case strings.Contains(clean, "/reports"), strings.Contains(clean, "/summary"), strings.Contains(clean, "/analytics"):
			return audit.ActionRead, "REPORT"
		case strings.HasSuffix(clean, "/search"), strings.HasSuffix(clean, "/preview"), strings.HasSuffix(clean, "/calculate"):
			return audit.ActionRead, "SEARCH"
		case extractDetailID(path) != "":
			return audit.ActionRead, "READ_DETAIL"
		default:
			return audit.ActionRead, "READ_LIST"
		}
	}

	if m == fiber.MethodDelete {
		return audit.ActionDelete, "DELETE"
	}

	// Detect workflow transition sub-actions on mutating endpoints.
	switch {
	case strings.HasSuffix(clean, "/approve"), strings.HasSuffix(clean, "/verify"),
		strings.HasSuffix(clean, "/verify-qc"), strings.HasSuffix(clean, "/verify-qa"),
		strings.HasSuffix(clean, "/accept-warehouse"), strings.HasSuffix(clean, "/decide"):
		return audit.ActionUpdate, "APPROVE"
	case strings.HasSuffix(clean, "/reject"), strings.HasSuffix(clean, "/decline"):
		return audit.ActionUpdate, "REJECT"
	case strings.HasSuffix(clean, "/post"), strings.HasSuffix(clean, "/lock"),
		strings.HasSuffix(clean, "/close"), strings.HasSuffix(clean, "/finalize"),
		strings.HasSuffix(clean, "/publish"), strings.HasSuffix(clean, "/issue"):
		return audit.ActionUpdate, "POST"
	case strings.HasSuffix(clean, "/void"), strings.HasSuffix(clean, "/cancel"),
		strings.HasSuffix(clean, "/reopen"), strings.HasSuffix(clean, "/unlock"):
		return audit.ActionUpdate, "VOID"
	}

	if m == fiber.MethodPost {
		return audit.ActionCreate, "CREATE"
	}
	return audit.ActionUpdate, "UPDATE"
}

func formatNonMutationSummary(action, subAction, module, method, path, queryParams string) string {
	modLabel := moduleDisplayName(module)
	switch action {
	case audit.ActionAuth:
		switch subAction {
		case "LOGIN":
			return "Login pengguna berhasil"
		case "LOGIN_FAILED":
			return "Percobaan login gagal"
		case "LOGOUT":
			return "Logout pengguna"
		case "REGISTER":
			return "Registrasi akun baru"
		case "PASSWORD_CHANGE":
			return "Perubahan kata sandi akun"
		case "PASSWORD_RESET":
			return "Permintaan / reset kata sandi"
		case "SWITCH_COMPANY":
			return "Berpindah perusahaan aktif"
		default:
			return fmt.Sprintf("Autentikasi (%s %s)", method, path)
		}
	case audit.ActionRead:
		var prefix string
		switch subAction {
		case "EXPORT":
			prefix = "Ekspor data"
		case "DOWNLOAD":
			prefix = "Unduh file / dokumen"
		case "PRINT":
			prefix = "Cetak dokumen"
		case "REPORT":
			prefix = "Lihat laporan"
		case "SEARCH":
			prefix = "Pencarian / hitung data"
		case "READ_DETAIL":
			prefix = "Lihat detail"
		default:
			prefix = "Lihat daftar"
		}
		if queryParams != "" {
			return fmt.Sprintf("%s %s (%s)", prefix, modLabel, truncateString(queryParams, 80))
		}
		return fmt.Sprintf("%s %s (%s)", prefix, modLabel, path)
	default:
		return fmt.Sprintf("%s %s (%s %s)", audit.ActionLabelID(action), modLabel, method, path)
	}
}

func extractDetailID(path string) string {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) == 0 {
		return ""
	}
	last := segments[len(segments)-1]
	if _, err := uuid.Parse(last); err == nil {
		return last
	}
	// Support common action suffixes after UUID like /orders/<uuid>/pdf or /orders/<uuid>/export
	if len(segments) >= 2 {
		prev := segments[len(segments)-2]
		if _, err := uuid.Parse(prev); err == nil {
			return prev
		}
	}
	return ""
}

func sanitizeQueryString(c *fiber.Ctx) string {
	raw := string(c.Request().URI().QueryString())
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	vals, err := url.ParseQuery(raw)
	if err != nil || len(vals) == 0 {
		return ""
	}
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if audit.IsSensitiveField(k) {
			parts = append(parts, fmt.Sprintf("%s=%s", k, audit.RedactedValue))
			continue
		}
		v := strings.Join(vals[k], ",")
		if strings.TrimSpace(v) == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%s", k, v))
	}
	return truncateString(strings.Join(parts, "&"), 500)
}

func truncateString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "..."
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
	lower := strings.ToLower(strings.TrimSpace(path))
	switch {
	case strings.HasPrefix(lower, "/api/v1/public/guestbook"):
		return "guestbook"
	case strings.HasPrefix(lower, "/api/v1/public/guesthygiene"):
		return "guesthygiene"
	case strings.HasPrefix(lower, "/api/v1/public/lead-forms"):
		return "crm"
	case strings.HasPrefix(lower, "/api/v1/manufacturing/bom"):
		return "bom"
	case strings.HasPrefix(lower, "/api/v1/qc/parameters"),
		strings.HasPrefix(lower, "/api/v1/qc/coa"),
		strings.HasPrefix(lower, "/api/v1/qc/reports"):
		return "qa"
	}
	seg := strings.ToLower(strings.TrimSpace(moduleFromPath(path)))
	if alias, ok := moduleAliases[seg]; ok {
		return alias
	}
	return seg
}
