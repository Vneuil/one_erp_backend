package rbac

import (
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// pathsExemptFromEnforcement never require a permission check - either
// because they must stay reachable to reach a permission-granting screen
// at all (auth, rbac's own endpoints which self-enforce dynamically), or
// they're tenant/company/self-service endpoints.
var pathsExemptFromEnforcement = []string{
	"/api/v1/auth",
	"/api/v1/rbac",
	"/api/v1/platform",
	"/api/v1/tenant",
	"/api/v1/companies",
	// Self-service HR (own corrections, overtime, notifications...): every
	// handler only touches the caller's own records.
	"/api/v1/hr-self",
}

// loadUserRoleIDs returns all assigned RBAC role UUIDs for user from user_roles,
// falling back to legacy users.role_id if user_roles is empty or not migrated.
func loadUserRoleIDs(db *gorm.DB, user *userDomain.User) []uuid.UUID {
	if db.Migrator().HasTable("user_roles") {
		var ids []uuid.UUID
		if err := db.Table("user_roles").
			Where("user_id = ? AND deleted_at IS NULL", user.ID).
			Order("created_at asc").
			Pluck("role_id", &ids).Error; err == nil && len(ids) > 0 {
			seen := make(map[uuid.UUID]bool, len(ids))
			clean := make([]uuid.UUID, 0, len(ids))
			for _, id := range ids {
				if id != uuid.Nil && !seen[id] {
					seen[id] = true
					clean = append(clean, id)
				}
			}
			if len(clean) > 0 {
				return clean
			}
		}
	}
	if user.RoleID != nil && *user.RoleID != uuid.Nil {
		return []uuid.UUID{*user.RoleID}
	}
	return nil
}

// loadMergedPermissions loads roles and their merged RBAC permissions for roleIDs.
func loadMergedPermissions(db *gorm.DB, roleIDs []uuid.UUID) ([]string, map[string]actor.ModulePermission, error) {
	var assignedRoles []domain.Role
	if err := db.Select("id, name").Where("id IN ?", roleIDs).Find(&assignedRoles).Error; err != nil {
		return nil, nil, err
	}
	names := make([]string, 0, len(assignedRoles))
	for _, r := range assignedRoles {
		if r.Name != "" {
			names = append(names, r.Name)
		}
	}
	var rawPerms []domain.Permission
	if err := db.Where("role_id IN ?", roleIDs).Find(&rawPerms).Error; err != nil {
		return names, nil, err
	}
	merged := domain.MergeRolePermissions(domain.GroupPermissionsByRole(rawPerms))
	return names, merged, nil
}

// Enforce is the global dynamic RBAC permission gate.
//
// A legacy root "admin" account bypasses checks so the primary company account
// can never lock itself out. A non-admin account with 1+ assigned RBAC roles
// (user_roles) is governed 100% dynamically by the UNION (logical OR) of
// permissions across all its assigned roles. A legacy account with 0 assigned
// RBAC roles remains opt-in except for sensitive restricted paths.
func Enforce(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		path := c.Path()
		for _, exempt := range pathsExemptFromEnforcement {
			if strings.HasPrefix(path, exempt) {
				return c.Next()
			}
		}

		claims := middleware.CurrentUser(c)
		if claims == nil {
			return c.Next()
		}

		// The legacy admin role string is always a full bypass - never
		// lock out the primary account a company was created with.
		if strings.EqualFold(claims.Role, "admin") {
			ctx := actor.WithRoles(c.UserContext(), []string{claims.Role})
			ctx = actor.WithPayrollAccess(ctx, true, true)
			ctx = actor.WithCanViewPrices(ctx, true)
			ctx = actor.WithCanEditPrices(ctx, true)
			c.SetUserContext(ctx)
			return c.Next()
		}

		var user userDomain.User
		if err := db.Where("id = ?", claims.UserID).First(&user).Error; err != nil {
			// Can't resolve the user record - fail open except never leak payroll/backup
			// to non-admin accounts on lookup failure.
			ctx := actor.WithRoles(c.UserContext(), []string{claims.Role})
			canLegacy := strings.EqualFold(claims.Role, "manager") || strings.EqualFold(claims.Role, "owner")
			ctx = actor.WithPayrollAccess(ctx, canLegacy, canLegacy)
			ctx = actor.WithCanViewPrices(ctx, canLegacy)
			ctx = actor.WithCanEditPrices(ctx, strings.EqualFold(claims.Role, "owner"))
			c.SetUserContext(ctx)
			return c.Next()
		}

		roleIDs := loadUserRoleIDs(db, &user)
		roles := []string{string(user.Role), claims.Role}

		if len(roleIDs) == 0 {
			ctxWithRoles := actor.WithRoles(c.UserContext(), roles)
			canPayroll := user.Role == userDomain.RoleAdmin || user.Role == userDomain.RoleManager
			ctxPrice := actor.WithPayrollAccess(ctxWithRoles, canPayroll, canPayroll)
			if user.Role == userDomain.RoleStaff {
				ctxPrice = actor.WithCanViewPrices(ctxPrice, false)
				ctxPrice = actor.WithCanEditPrices(ctxPrice, false)
			} else {
				ctxPrice = actor.WithCanViewPrices(ctxPrice, true)
				ctxPrice = actor.WithCanEditPrices(ctxPrice, user.Role == userDomain.RoleAdmin)
			}
			c.SetUserContext(ctxPrice)
			if strings.HasPrefix(path, "/api/v1/backups") && !strings.EqualFold(string(user.Role), "owner") {
				return errors.NewForbidden("Akses ditolak. Fitur Backup Data hanya dapat diakses oleh role yang memiliki izin modul Backup.")
			}
			if staffBlockedFromPath(path, c.Method(), user.Role) {
				return errors.NewForbidden("Akses ke modul ini dibatasi untuk akun administrator, manager, atau role RBAC yang diberi izin.")
			}
			return c.Next()
		}

		roleNames, mergedPerms, err := loadMergedPermissions(db, roleIDs)
		if err != nil {
			return errors.NewInternal(err, "Unable to verify your role permissions")
		}
		roles = append(roles, roleNames...)

		ctx := actor.WithRoles(c.UserContext(), roles)
		ctx = actor.WithRoleIDs(ctx, roleIDs)
		ctx = actor.WithRBACActive(ctx, true)
		ctx = actor.WithPermissions(ctx, mergedPerms)

		// Payroll visibility & edit flags come purely from merged "payroll" RBAC permission.
		payrollPerm := mergedPerms["payroll"]
		canViewPayroll := payrollPerm.CanView
		canEditPayroll := payrollPerm.CanEdit || payrollPerm.CanManage || payrollPerm.CanCreate
		ctx = actor.WithPayrollAccess(ctx, canViewPayroll, canEditPayroll)

		module := moduleFromPath(path)
		if module == "" {
			// Still propagate sales price flags if present so downstream use cases use RBAC.
			if sp, ok := mergedPerms["sales"]; ok {
				ctx = actor.WithCanViewPrices(ctx, sp.CanViewPrices || sp.CanEditPrices)
				ctx = actor.WithCanEditPrices(ctx, sp.CanEditPrices)
			} else {
				ctx = actor.WithCanViewPrices(ctx, false)
				ctx = actor.WithCanEditPrices(ctx, false)
			}
			c.SetUserContext(ctx)
			return c.Next()
		}

		if module == "approval" {
			// Approval requests and active approval queries are cross-cutting workflow
			// features accessible to any authenticated user involved in document approvals.
			// Modifying workflows themselves (/approval/workflows) requires rbac edit/manage.
			isMutating := c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead && c.Method() != fiber.MethodOptions
			if strings.Contains(path, "/approval/workflows") && isMutating {
				rbacPerm := mergedPerms["rbac"]
				if !rbacPerm.CanEdit && !rbacPerm.CanManage {
					return errors.NewForbidden("Role Anda tidak memiliki izin untuk mengubah approval workflow")
				}
			}
			c.SetUserContext(ctx)
			return c.Next()
		}

		perm, ok := mergedPerms[module]
		if !ok || !domain.HasAnyGrant(perm) {
			if module == "activity-logs" && (c.Method() == fiber.MethodGet || c.Method() == fiber.MethodHead) {
				if rep, hasRep := mergedPerms["report"]; hasRep && rep.CanView {
					perm = rep
					ok = true
				}
			}
		}
		if !ok || !domain.HasAnyGrant(perm) {
			return errors.NewForbidden("Your role does not have access to this module")
		}

		// Field-level price visibility propagated strictly from RBAC flags (no CanManage leak).
		ctx = actor.WithCanViewPrices(ctx, perm.CanViewPrices || perm.CanEditPrices)
		ctx = actor.WithCanEditPrices(ctx, perm.CanEditPrices)
		c.SetUserContext(ctx)

		// Confidential price endpoint check.
		if strings.Contains(path, "/last-price") {
			if !perm.CanViewPrices && !perm.CanEditPrices {
				return errors.NewForbidden("Your role does not have permission to view pricing in this module")
			}
		}

		// Special rule for AI Assistant chat: any role with ai-assistant CanView may chat.
		if module == "ai-assistant" && c.Method() == fiber.MethodPost && strings.HasSuffix(strings.TrimRight(path, "/"), "/ai/chat") {
			if !perm.CanView && !perm.CanCreate && !perm.CanManage {
				return errors.NewForbidden("Your role does not have permission to use AI Assistant")
			}
			return c.Next()
		}

		if allowed, msg := permissionAllowsMethod(c.Method(), path, perm); !allowed {
			return errors.NewForbidden(msg)
		}

		return c.Next()
	}
}

func permissionAllowsMethod(method, path string, perm actor.ModulePermission) (bool, string) {
	switch method {
	case fiber.MethodGet, fiber.MethodHead, fiber.MethodOptions:
		if !perm.CanView {
			return false, "Your role does not have permission to view this module"
		}
	case fiber.MethodDelete:
		if !perm.CanDelete && !perm.CanManage {
			return false, "Your role does not have permission to delete records in this module"
		}
	case fiber.MethodPut, fiber.MethodPatch:
		if !perm.CanEdit && !perm.CanManage {
			return false, "Your role does not have permission to edit records in this module"
		}
	case fiber.MethodPost:
		// Check if this action is an approval operation
		if _, isApproval := approvalModuleFor(method, path); isApproval {
			if !perm.CanApprove && !perm.CanManage {
				return false, "Your role does not have permission to approve documents in this module"
			}
		} else if isSubmitPath(path) {
			if !perm.CanSubmit && !perm.CanManage {
				return false, "Your role does not have permission to submit documents in this module"
			}
		} else {
			if !perm.CanCreate && !perm.CanManage {
				return false, "Your role does not have permission to create records in this module"
			}
		}
	default:
		if !perm.CanManage {
			return false, "Your role does not have permission to modify this module"
		}
	}
	return true, ""
}

func isSubmitPath(path string) bool {
	clean := strings.TrimRight(path, "/")
	return strings.HasSuffix(clean, "/submit")
}

// restrictedForPlainStaff are areas a legacy account with no custom role and the
// plain staff role cannot reach, even though RBAC is otherwise opt-in.
var restrictedForPlainStaff = []string{
	"/api/v1/payroll",
	"/api/v1/hr-letters",
	"/api/v1/fingerprint",
	"/api/v1/backups",
	"/api/v1/system-logs",
}

// staffBlockedFromPath reports whether a legacy account (no custom role) with
// the given account role is kept out of path.
func staffBlockedFromPath(path, method string, role userDomain.UserRole) bool {
	if role == userDomain.RoleAdmin || role == userDomain.RoleManager {
		return false
	}
	for _, p := range restrictedForPlainStaff {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	// Plain legacy staff cannot mutate user accounts.
	if (path == "/api/v1/users" || strings.HasPrefix(path, "/api/v1/users/")) &&
		method != fiber.MethodGet && method != fiber.MethodHead && method != fiber.MethodOptions {
		return true
	}
	return false
}

// moduleAliases maps the first URL segment of routes that don't share their
// name with a permission module (see allModules) onto the module they belong to.
var moduleAliases = map[string]string{
	"leaves":                "hrm",
	"reimbursements":        "hrm",
	"kpi":                   "hrm",
	"cooperative":           "hrm",
	"products":              "product",
	"product-categories":    "product",
	"product-certifications": "product",
	"reports":               "report",
	"projects":              "project",
	"project-tasks":         "project",
	"project-work-orders":   "project",
	"project-profitability": "project",
	"project-tickets":       "project",
	"devices":               "device",
	"tax":                   "finance",
	"hr-letters":            "hrm",
	"fingerprint":           "hrm",
	"currencies":            "finance",
	"exchange-rates":        "finance",
	"commission":            "commission",
	"warehouse":             "warehouse",
	// Master Data TOP & Pricing
	"payment-terms":  "pricing",
	"customer-types": "pricing",
	// Country/city master is managed from the customer form.
	"customer-countries": "customers",
	"customer-cities":    "customers",
	"tax-rates":          "pricing",
	// Vendor codes & certificates are managed alongside the vendor master.
	"supplier-codes":        "suppliers",
	"supplier-certificates": "suppliers",
	// Lot tracing belongs to Quality Assurance (with QC parent fallback).
	"traceability": "qa",
	// System & dynamically governed modules
	"backups":     "backup",
	"system-logs": "system-logs",
	"ai":          "ai-assistant",
}

var moduleParentFallback = domain.ModuleParentFallback

func moduleFromPath(path string) string {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	seg := ""
	sub := ""
	for i, s := range segments {
		if s == "v1" && i+1 < len(segments) {
			seg = segments[i+1]
			if i+2 < len(segments) {
				sub = segments[i+2]
			}
			break
		}
	}
	if seg == "" && len(segments) > 0 {
		seg = segments[0]
		if len(segments) > 1 {
			sub = segments[1]
		}
	}
	if seg == "sales" && sub == "trade-invoices" {
		return "trade-invoices"
	}
	if seg == "manufacturing" && sub == "bom" {
		return "bom"
	}
	if seg == "qc" && (sub == "reports" || sub == "parameters" || strings.HasSuffix(strings.TrimRight(path, "/"), "/verify-qa")) {
		return "qa"
	}
	if alias, ok := moduleAliases[seg]; ok {
		return alias
	}
	return seg
}
