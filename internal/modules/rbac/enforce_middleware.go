package rbac

import (
	stderrors "errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// pathsExemptFromEnforcement never require a permission check - either
// because they must stay reachable to reach a permission-granting screen
// at all (auth, rbac's own endpoints), or they're not really "modules"
// (activity-logs is read-only self-service, tenant/company are handled by
// their own middleware/role checks already).
var pathsExemptFromEnforcement = []string{
	"/api/v1/auth",
	"/api/v1/rbac",
	"/api/v1/platform",
	"/api/v1/tenant",
	"/api/v1/companies",
	"/api/v1/backups",
	// Self-service HR (own corrections, overtime, notifications...): every
	// handler only touches the caller's own records.
	"/api/v1/hr-self",
}

// Enforce is a generic, opt-in permission gate: mounted globally (see
// cmd/server/main.go), it runs AFTER modules/activitylog.Logger in the
// middleware chain conceptually but must itself run BEFORE the route
// handler, so unlike Logger it does its work before calling c.Next()
// rather than after.
//
// A user with no custom Role assigned (User.RoleID nil) is let through
// unconditionally - this is what makes RBAC opt-in rather than a
// flag-day lockout: every existing account keeps working exactly as it
// did before this feature existed, until a company admin explicitly
// assigns someone a custom role. Once assigned, access to a module with
// no permission row for that role is denied.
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
			c.SetUserContext(ctx)
			return c.Next()
		}

		var user userDomain.User
		if err := db.Where("id = ?", claims.UserID).First(&user).Error; err != nil {
			// Can't resolve the user record - fail open rather than break
			// every request on a transient DB hiccup, except never leak payroll
			// to non-admin accounts on lookup failure.
			ctx := actor.WithRoles(c.UserContext(), []string{claims.Role})
			canLegacy := strings.EqualFold(claims.Role, "manager") || strings.EqualFold(claims.Role, "owner")
			ctx = actor.WithPayrollAccess(ctx, canLegacy, canLegacy)
			ctx = actor.WithCanViewPrices(ctx, canLegacy)
			c.SetUserContext(ctx)
			return c.Next()
		}

		roles := []string{string(user.Role), claims.Role}
		var assignedRoleName string
		if user.RoleID != nil {
			var assignedRole domain.Role
			if err := db.Select("name").Where("id = ?", *user.RoleID).First(&assignedRole).Error; err == nil && assignedRole.Name != "" {
				assignedRoleName = assignedRole.Name
				roles = append(roles, assignedRole.Name)
			}
			c.SetUserContext(actor.WithRoleID(c.UserContext(), *user.RoleID))
		}
		ctxWithRoles := actor.WithRoles(c.UserContext(), roles)

		if user.RoleID == nil {
			canPayroll := user.Role == userDomain.RoleAdmin || user.Role == userDomain.RoleManager
			ctxPrice := actor.WithPayrollAccess(ctxWithRoles, canPayroll, canPayroll)
			if user.Role == userDomain.RoleStaff {
				ctxPrice = actor.WithCanViewPrices(ctxPrice, false)
			} else {
				ctxPrice = actor.WithCanViewPrices(ctxPrice, true)
			}
			c.SetUserContext(ctxPrice)
			// RBAC is opt-in, so an account with no custom role is otherwise unrestricted.
			// Salary data is the exception: a plain staff account never sees it.
			if staffBlockedFromPath(path, user.Role) {
				return errors.NewForbidden("Payroll data is only available to administrators, managers and roles granted the Payroll module")
			}
			return c.Next()
		}

		var payrollPerm domain.Permission
		canViewPayroll := false
		canEditPayroll := false
		if !strings.EqualFold(assignedRoleName, "HRIS_GENERAL") {
			if err := db.Where("role_id = ? AND module = ?", *user.RoleID, "payroll").First(&payrollPerm).Error; err == nil {
				canViewPayroll = payrollPerm.CanView
				canEditPayroll = payrollPerm.CanEdit || payrollPerm.CanManage || payrollPerm.CanCreate
			}
		}
		c.SetUserContext(actor.WithPayrollAccess(ctxWithRoles, canViewPayroll, canEditPayroll))

		module := moduleFromPath(path)
		if module == "" {
			return c.Next()
		}

		if module == "approval" {
			// Approval requests and active approval queries are cross-cutting workflow
			// features accessible to any authenticated user involved in document approvals.
			// Modifying workflows themselves (/approval/workflows) requires admin or rbac management.
			isMutating := c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead && c.Method() != fiber.MethodOptions
			if strings.Contains(path, "/approval/workflows") && isMutating {
				var rbacPerm domain.Permission
				if err := db.Where("role_id = ? AND module = ?", *user.RoleID, "rbac").First(&rbacPerm).Error; err != nil || !rbacPerm.CanManage {
					return errors.NewForbidden("Your role does not have permission to modify approval workflows")
				}
			}
			return c.Next()
		}

		var perm domain.Permission
		err := db.Where("role_id = ? AND module = ?", *user.RoleID, module).First(&perm).Error
		if err != nil && stderrors.Is(err, gorm.ErrRecordNotFound) {
			if module == "activity-logs" && (c.Method() == fiber.MethodGet || c.Method() == fiber.MethodHead) {
				err = db.Where("role_id = ? AND module = ?", *user.RoleID, "report").First(&perm).Error
			} else if parent, ok := moduleParentFallback[module]; ok {
				err = db.Where("role_id = ? AND module = ?", *user.RoleID, parent).First(&perm).Error
			}
		}
		if err != nil {
			return errors.NewForbidden("Your role does not have access to this module")
		}

		// Field-level price visibility propagated to downstream usecases via actor context.
		c.SetUserContext(actor.WithCanViewPrices(c.UserContext(), perm.CanViewPrices || perm.CanManage))

		// Confidential price endpoint check
		if strings.Contains(path, "/last-price") {
			if !perm.CanViewPrices && !perm.CanManage && !strings.EqualFold(claims.Role, "admin") {
				return errors.NewForbidden("Your role does not have permission to view pricing in this module")
			}
		}

		if allowed, msg := permissionAllowsMethod(c.Method(), path, perm); !allowed {
			return errors.NewForbidden(msg)
		}

		return c.Next()
	}
}

func permissionAllowsMethod(method, path string, perm domain.Permission) (bool, string) {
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

// restrictedForPlainStaff are areas an account with no custom role and the
// plain staff role cannot reach, even though RBAC is otherwise opt-in.
// Other people's warnings, terminations and mutations are as sensitive as payroll.
var restrictedForPlainStaff = []string{"/api/v1/payroll", "/api/v1/hr-letters", "/api/v1/fingerprint"}

// staffBlockedFromPath reports whether a legacy account (no custom role) with
// the given account role is kept out of path.
func staffBlockedFromPath(path string, role userDomain.UserRole) bool {
	if role == userDomain.RoleAdmin || role == userDomain.RoleManager {
		return false
	}
	for _, p := range restrictedForPlainStaff {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// moduleAliases maps the first URL segment of routes that don't share their
// name with a permission module (see allModules) onto the module they belong
// to. Without this, a user with a custom role could never be granted access to
// e.g. /leaves or /products: no permission row can exist for those segments,
// so every request would be denied.
var moduleAliases = map[string]string{
	"leaves":         "hrm",
	"reimbursements": "hrm",
	"kpi":            "hrm",
	"cooperative":    "hrm",
	"products":               "product",
	"product-categories":     "product",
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
	// Country master is managed from the customer form.
	"customer-countries": "customers",
	"customer-cities":    "customers",
	"tax-rates":      "pricing",
	// Vendor certificates are managed alongside the vendor master.
	"supplier-certificates": "suppliers",
	// Lot tracing belongs to Quality Assurance (with QC parent fallback).
	"traceability":   "qa",
}

var moduleParentFallback = map[string]string{
	"bom": "manufacturing",
	"qa":  "qc",
}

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
