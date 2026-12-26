package rbac

import (
	"context"
	"net/http"
	"regexp"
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

// WorkflowStepCheckerFunc checks whether a caller carrying roleIDs/roleNames is
// the active approver on the current pending approval step for (docType, docID).
type WorkflowStepCheckerFunc func(
	ctx context.Context,
	companyID uuid.UUID,
	tenantID *uuid.UUID,
	docType string,
	docID uuid.UUID,
	roleIDs []uuid.UUID,
	roleNames []string,
) bool

// Option configures Enforce and ApprovalGate while keeping single-argument calls compatible.
type Option func(*gateConfig)

type gateConfig struct {
	workflowChecker WorkflowStepCheckerFunc
}

// WithWorkflowStepChecker enables dynamic cross-department workflow approvers
// to approve or reject a document directly from its module endpoint when they
// are the active step approver in approval_steps.
func WithWorkflowStepChecker(fn WorkflowStepCheckerFunc) Option {
	return func(cfg *gateConfig) {
		cfg.workflowChecker = fn
	}
}

func buildGateConfig(opts []Option) gateConfig {
	var cfg gateConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

type workflowStepAuthorizedKey struct{}

func withWorkflowStepAuthorized(ctx context.Context) context.Context {
	return context.WithValue(ctx, workflowStepAuthorizedKey{}, true)
}

func isWorkflowStepAuthorized(ctx context.Context) bool {
	v, _ := ctx.Value(workflowStepAuthorizedKey{}).(bool)
	return v
}

// approvalRule marks one endpoint as an approval-type action - approving,
// rejecting, paying, posting or finalizing a document. Those actions need the
// stronger CanApprove grant (or a legacy manager/admin account).
// altModules lists additional RBAC modules whose CanApprove grant also satisfies
// cross-department actions (e.g. Warehouse approving BPB or QA approving CMT).
type approvalRule struct {
	method     string
	path       *regexp.Regexp
	module     string
	altModules []string
}

func rule(method, pattern, module string, altModules ...string) approvalRule {
	return approvalRule{
		method:     method,
		path:       regexp.MustCompile("^" + pattern + "$"),
		module:     module,
		altModules: altModules,
	}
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
	rule(http.MethodPost, `/api/v1/sales/customer-pos/`+idSeg+`/(approve|reject)`, "sales"),
	rule(http.MethodPost, `/api/v1/sales/invoices/`+idSeg+`/(approve|reject)`, "sales"),
	rule(http.MethodPost, `/api/v1/sales/trade-invoices/`+idSeg+`/(issue|cancel)`, "trade-invoices"),
	rule(http.MethodPost, `/api/v1/sales/down-payments/`+idSeg+`/apply`, "sales", "finance"),
	rule(http.MethodPost, `/api/v1/procurement/(requests|orders|invoices)/`+idSeg+`/(approve|reject)`, "procurement"),
	rule(http.MethodPost, `/api/v1/procurement/orders/`+idSeg+`/cancel`, "procurement"),
	rule(http.MethodPost, `/api/v1/assets/reassessments/`+idSeg+`/(approve|reject)`, "assets"),
	rule(http.MethodPost, `/api/v1/inventory/batches/`+idSeg+`/write-off`, "inventory"),
	rule(http.MethodPost, `/api/v1/inventory/opname/`+idSeg+`/finalize`, "inventory"),
	rule(http.MethodPost, `/api/v1/inventory/documents/`+idSeg+`/void`, "inventory"),
	rule(http.MethodPost, `/api/v1/inventory/raw-material-stock/`+idSeg+`/release`, "inventory", "qa"),
	rule(http.MethodPost, `/api/v1/inventory/raw-material-stock/`+idSeg+`/void`, "inventory"),
	rule(http.MethodPost, `/api/v1/finance/journal-entries/`+idSeg+`/(post|reverse)`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/petty-cash/`+idSeg+`/transactions/`+idSeg+`/(approve|reject)`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/capital/drawings`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/cash-vouchers/`+idSeg+`/void`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/(transfers|notes)/`+idSeg+`/void`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/cash-advances/`+idSeg+`/(approve-cr|reject-cr|approve-form|reject-form|disburse|approve-settlement|reject-settlement)`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/periods/activate-cutoff`, "finance"),
	rule(http.MethodPost, `/api/v1/finance/periods/`+idSeg+`/(close|reopen)`, "finance"),
	rule(http.MethodPost, `/api/v1/project-work-orders/`+idSeg+`/issue`, "project"),
	rule(http.MethodPost, `/api/v1/pos/transactions/`+idSeg+`/(void|refund)`, "pos"),
	rule(http.MethodPost, `/api/v1/manufacturing/production-orders/`+idSeg+`/release`, "manufacturing"),
	rule(http.MethodPost, `/api/v1/manufacturing/production-orders/`+idSeg+`/(step-logs|batches)/`+idSeg+`/void`, "manufacturing"),
	rule(http.MethodPost, `/api/v1/manufacturing/requisitions/`+idSeg+`/(acc-gudang|reject)`, "manufacturing", "inventory", "warehouse"),
	rule(http.MethodPost, `/api/v1/qc/sieving/cmt/`+idSeg+`/(approve|reject)`, "qc", "qa"),
	rule(http.MethodPost, `/api/v1/qc/sieving/cmt/monthly/`+idSeg+`/(approve|reject)`, "qc", "qa"),
	rule(http.MethodPost, `/api/v1/qc/sieving/mna/`+idSeg+`/(approve|reject)`, "qc", "qa"),
	rule(http.MethodPost, `/api/v1/qc/sieving/mnm/`+idSeg+`/(approve|reject)`, "qc", "qa"),
	rule(http.MethodPost, `/api/v1/qc/inspections/`+idSeg+`/void`, "qa"),
	rule(http.MethodPost, `/api/v1/qc/.+/verify-qa`, "qa"),
	rule(http.MethodPost, `/api/v1/maintenance/requests/`+idSeg+`/verify`, "maintenance"),
	rule(http.MethodPost, `/api/v1/maintenance/checklists/`+idSeg+`/check`, "maintenance"),
	rule(http.MethodPost, `/api/v1/recruitment/candidates/`+idSeg+`/hire`, "recruitment"),
}

type workflowRouteRule struct {
	path    *regexp.Regexp
	docType string
}

// workflowRouteRules maps dynamic-workflow approve/reject endpoints to their
// registered approval_requests document_type. More specific paths MUST come first.
var workflowRouteRules = []workflowRouteRule{
	{path: regexp.MustCompile(`^/api/v1/qc/sieving/cmt/monthly/([^/]+)/(approve|reject)$`), docType: "qc_magnet_trap_monthly"},
	{path: regexp.MustCompile(`^/api/v1/qc/sieving/cmt/([^/]+)/(approve|reject)$`), docType: "qc_magnet_trap_cmt"},
	{path: regexp.MustCompile(`^/api/v1/qc/sieving/mna/([^/]+)/(approve|reject)$`), docType: "qc_sieving_mna"},
	{path: regexp.MustCompile(`^/api/v1/qc/sieving/mnm/([^/]+)/(approve|reject)$`), docType: "qc_mesh_bolt_mnm"},
	{path: regexp.MustCompile(`^/api/v1/sales/orders/([^/]+)/(approve|reject)$`), docType: "sales_order"},
	{path: regexp.MustCompile(`^/api/v1/sales/customer-pos/([^/]+)/(approve|reject)$`), docType: "customer_po"},
	{path: regexp.MustCompile(`^/api/v1/sales/invoices/([^/]+)/(approve|reject)$`), docType: "sales_invoice"},
	{path: regexp.MustCompile(`^/api/v1/procurement/requests/([^/]+)/(approve|reject)$`), docType: "purchase_request"},
	{path: regexp.MustCompile(`^/api/v1/procurement/orders/([^/]+)/(approve|reject)$`), docType: "purchase_order"},
	{path: regexp.MustCompile(`^/api/v1/procurement/invoices/([^/]+)/(approve|reject)$`), docType: "purchase_invoice"},
	{path: regexp.MustCompile(`^/api/v1/assets/reassessments/([^/]+)/(approve|reject)$`), docType: "asset_reassessment"},
}

// workflowDocumentFromPath returns the workflow document type and UUID for a
// workflow-backed approve/reject endpoint.
func workflowDocumentFromPath(method, path string) (string, uuid.UUID, bool) {
	if method != http.MethodPost {
		return "", uuid.Nil, false
	}
	clean := strings.TrimRight(path, "/")
	for _, r := range workflowRouteRules {
		matches := r.path.FindStringSubmatch(clean)
		if len(matches) < 2 {
			continue
		}
		id, err := uuid.Parse(matches[1])
		if err != nil {
			return "", uuid.Nil, false
		}
		return r.docType, id, true
	}
	return "", uuid.Nil, false
}

// approvalModulesFor returns all permission modules whose CanApprove grant
// authorizes an approval-type request, and whether the request is one at all.
func approvalModulesFor(method, path string) ([]string, bool) {
	path = strings.TrimRight(path, "/")
	for _, r := range approvalRules {
		if r.method == method && r.path.MatchString(path) {
			mods := make([]string, 0, 1+len(r.altModules))
			mods = append(mods, r.module)
			mods = append(mods, r.altModules...)
			return mods, true
		}
	}
	return nil, false
}

// approvalModuleFor returns the primary permission module an approval-type
// request belongs to, and whether the request is one at all.
func approvalModuleFor(method, path string) (string, bool) {
	mods, ok := approvalModulesFor(method, path)
	if !ok || len(mods) == 0 {
		return "", false
	}
	return mods[0], true
}

func anyModuleCanApprove(perms map[string]actor.ModulePermission, modules []string) bool {
	for _, m := range modules {
		if p, exists := perms[m]; exists && p.CanApprove {
			return true
		}
	}
	return false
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
// rights across any of their assigned roles (or the route's allowed altModules),
// unless they are the active approver on the document's dynamic approval workflow.
// Fails CLOSED on lookup error.
func ApprovalGate(db *gorm.DB, opts ...Option) fiber.Handler {
	cfg := buildGateConfig(opts)
	return func(c *fiber.Ctx) error {
		modules, ok := approvalModulesFor(c.Method(), c.Path())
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

		// Reuse workflow step authorization already verified by Enforce.
		if isWorkflowStepAuthorized(c.UserContext()) {
			return c.Next()
		}

		checkWorkflow := func(roleIDs []uuid.UUID, roleNames []string) bool {
			if cfg.workflowChecker == nil || claims.CompanyID == nil {
				return false
			}
			docType, docID, isWF := workflowDocumentFromPath(c.Method(), c.Path())
			if !isWF {
				return false
			}
			return cfg.workflowChecker(
				c.UserContext(),
				*claims.CompanyID,
				middleware.CurrentTenantID(c),
				docType,
				docID,
				roleIDs,
				roleNames,
			)
		}

		// Reuse merged permissions already loaded by Enforce when available.
		if actor.IsRBACActive(c.UserContext()) {
			if perms, has := actor.PermissionsFrom(c.UserContext()); has {
				if anyModuleCanApprove(perms, modules) {
					return c.Next()
				}
				if checkWorkflow(actor.RoleIDsFrom(c.UserContext()), actor.RolesFrom(c.UserContext())) {
					c.SetUserContext(withWorkflowStepAuthorized(c.UserContext()))
					return c.Next()
				}
				return errors.NewForbidden("You do not have permission to approve, reject or pay documents in this module")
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
		roleNames := []string{string(user.Role), claims.Role}
		var allowed bool
		if hasCustomRoles {
			names, merged, err := loadMergedPermissions(db, roleIDs)
			if err != nil {
				return errors.NewInternal(err, "Unable to verify your approval permission")
			}
			roleNames = append(roleNames, names...)
			allowed = anyModuleCanApprove(merged, modules)
		} else {
			allowed = user.Role == userDomain.RoleAdmin || user.Role == userDomain.RoleManager
		}

		if !allowed && checkWorkflow(roleIDs, roleNames) {
			c.SetUserContext(withWorkflowStepAuthorized(c.UserContext()))
			return c.Next()
		}

		if !allowed {
			return errors.NewForbidden("You do not have permission to approve, reject or pay documents in this module")
		}
		return c.Next()
	}
}
