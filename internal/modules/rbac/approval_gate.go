package rbac

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// approvalRule marks one endpoint as an approval-type action - approving,
// rejecting, paying, posting or finalizing a document. Those actions need the
// stronger CanApprove grant (or a legacy manager/admin account).
type approvalRule struct {
	method string
	path   *regexp.Regexp
	module string
}

func rule(method, pattern, module string) approvalRule {
	return approvalRule{method: method, path: regexp.MustCompile("^" + pattern + "$"), module: module}
}

const idSeg = `[^/]+`

// approvalRules is the single, auditable list of endpoints that need approval rights.
var approvalRules = []approvalRule{
	rule(http.MethodPost, `/api/v1/leaves/`+idSeg+`/(approve|reject)`, "hrm"),
	rule(http.MethodPost, `/api/v1/reimbursements/`+idSeg+`/(approve|reject|mark-paid)`, "hrm"),
	rule(http.MethodPost, `/api/v1/hrm/(corrections|shift-changes|overtime|cash-advances)/`+idSeg+`/(approve|reject)`, "hrm"),
	rule(http.MethodPost, `/api/v1/hr-letters/`+idSeg+`/(issue|cancel|apply)`, "hrm"),
	rule(http.MethodPost, `/api/v1/payroll/entries/calculate`, "payroll"),
	rule(http.MethodPut, `/api/v1/payroll/entries/`+idSeg+`/status`, "payroll"),
	rule(http.MethodPost, `/api/v1/payroll/runs/calculate-(monthly|weekly)`, "payroll"),
	rule(http.MethodPost, `/api/v1/payroll/shipment-bonuses/`+idSeg+`/approve`, "payroll"),
	rule(http.MethodPost, `/api/v1/payroll/teladan-rewards/`+idSeg+`/approve`, "payroll"),
	rule(http.MethodPost, `/api/v1/hrm/requisitions/`+idSeg+`/review`, "hrm"),
	rule(http.MethodPost, `/api/v1/hrm/kpi-evaluations/`+idSeg+`/finalize`, "hrm"),
	rule(http.MethodPut, `/api/v1/kpi/`+idSeg+`/status`, "hrm"),
	rule(http.MethodPost, `/api/v1/commission/records/`+idSeg+`/(approve|mark-paid)`, "commission"),
	rule(http.MethodPost, `/api/v1/sales/orders/`+idSeg+`/(approve|reject)`, "sales"),
	rule(http.MethodPost, `/api/v1/sales/invoices/`+idSeg+`/(approve|reject)`, "sales"),
	rule(http.MethodPost, `/api/v1/sales/trade-invoices/`+idSeg+`/(issue|cancel)`, "trade-invoices"),
	rule(http.MethodPost, `/api/v1/sales/down-payments/`+idSeg+`/apply`, "sales"),
	rule(http.MethodPost, `/api/v1/procurement/(requests|orders|invoices)/`+idSeg+`/(approve|reject)`, "procurement"),
	rule(http.MethodPost, `/api/v1/procurement/orders/`+idSeg+`/cancel`, "procurement"),
	rule(http.MethodPost, `/api/v1/inventory/batches/`+idSeg+`/write-off`, "inventory"),
	rule(http.MethodPost, `/api/v1/inventory/opname/`+idSeg+`/finalize`, "inventory"),
	rule(http.MethodPost, `/api/v1/inventory/documents/`+idSeg+`/void`, "inventory"),
	rule(http.MethodPost, `/api/v1/inventory/raw-material-stock/`+idSeg+`/(release|void)`, "inventory"),
	rule(http.MethodPost, `/api/v1/finance/journal-entries/`+idSeg+`/(post|reverse)`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/petty-cash/`+idSeg+`/transactions/`+idSeg+`/(approve|reject)`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/capital/drawings`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/cash-vouchers/`+idSeg+`/void`, "finance"),
	rule(http.MethodPost, `/api/v1/project-work-orders/`+idSeg+`/issue`, "project"),
	rule(http.MethodPost, `/api/v1/pos/transactions/`+idSeg+`/(void|refund)`, "pos"),
	rule(http.MethodPost, `/api/v1/manufacturing/production-orders/`+idSeg+`/release`, "manufacturing"),
	rule(http.MethodPost, `/api/v1/manufacturing/production-orders/`+idSeg+`/(step-logs|batches)/`+idSeg+`/void`, "manufacturing"),
	rule(http.MethodPost, `/api/v1/manufacturing/requisitions/`+idSeg+`/(acc-gudang|reject)`, "manufacturing"),
	rule(http.MethodPost, `/api/v1/qc/sieving/cmt/`+idSeg+`/(approve|reject)`, "qc"),
	rule(http.MethodPost, `/api/v1/qc/sieving/cmt/monthly/`+idSeg+`/(approve|reject)`, "qc"),
	rule(http.MethodPost, `/api/v1/qc/inspections/`+idSeg+`/void`, "qa"),
	rule(http.MethodPost, `/api/v1/qc/.+/verify-qa`, "qa"),
	rule(http.MethodPost, `/api/v1/recruitment/candidates/`+idSeg+`/hire`, "recruitment"),
}

// approvalModuleFor returns the permission module an approval-type request
// belongs to, and whether the request is one at all.
func approvalModuleFor(method, path string) (string, bool) {
	path = strings.TrimRight(path, "/")
	for _, r := range approvalRules {
		if r.method == method && r.path.MatchString(path) {
			return r.module, true
		}
	}
	return "", false
}

// mayApprove is the authorization decision, kept free of HTTP and database
// concerns so it can be tested exhaustively.
//
//   - a JWT admin can always approve (the primary account is never locked out);
//   - a user with 1+ custom Roles can approve only where their merged permission
//     for the module has CanApprove;
//   - a user without custom Roles falls back to the legacy account role:
//     admin and manager may approve, staff may not.
func mayApprove(jwtRole string, user *userDomain.User, perm *domain.Permission) bool {
	if strings.EqualFold(jwtRole, string(userDomain.RoleAdmin)) {
		return true
	}
	if user == nil {
		return false
	}
	if user.RoleID != nil {
		return perm != nil && perm.CanApprove
	}
	return user.Role == userDomain.RoleAdmin || user.Role == userDomain.RoleManager
}

func mayApproveMerged(jwtRole string, user *userDomain.User, hasCustomRoles bool, perm actor.ModulePermission, exists bool) bool {
	if strings.EqualFold(jwtRole, string(userDomain.RoleAdmin)) {
		return true
	}
	if user == nil {
		return false
	}
	if hasCustomRoles {
		return exists && perm.CanApprove
	}
	return user.Role == userDomain.RoleAdmin || user.Role == userDomain.RoleManager
}

// ApprovalGate rejects approval-type requests from users who lack approval
// rights across any of their assigned roles. Fails CLOSED on lookup error.
func ApprovalGate(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		module, ok := approvalModuleFor(c.Method(), c.Path())
		if !ok {
			return c.Next()
		}
		claims := middleware.CurrentUser(c)
		if claims == nil {
			return c.Next() // not authenticated yet; the route's own auth rejects it
		}
		if strings.EqualFold(claims.Role, string(userDomain.RoleAdmin)) {
			return c.Next()
		}

		// Reuse merged permissions already loaded by Enforce when available.
		if actor.IsRBACActive(c.UserContext()) {
			if perms, has := actor.PermissionsFrom(c.UserContext()); has {
				p, exists := perms[module]
				if !exists || !p.CanApprove {
					return errors.NewForbidden("You do not have permission to approve, reject or pay documents in this module")
				}
				return c.Next()
			}
		}

		var user userDomain.User
		if err := db.Where("id = ?", claims.UserID).First(&user).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return errors.NewForbidden("Your account could not be found; you cannot approve documents")
			}
			return errors.NewInternal(err, "Unable to verify your approval permission")
		}

		roleIDs := loadUserRoleIDs(db, &user)
		hasCustomRoles := len(roleIDs) > 0
		var p actor.ModulePermission
		var exists bool
		if hasCustomRoles {
			_, merged, err := loadMergedPermissions(db, roleIDs)
			if err != nil {
				return errors.NewInternal(err, "Unable to verify your approval permission")
			}
			p, exists = merged[module]
		}

		if !mayApproveMerged(claims.Role, &user, hasCustomRoles, p, exists) {
			return errors.NewForbidden("You do not have permission to approve, reject or pay documents in this module")
		}
		return c.Next()
	}
}
