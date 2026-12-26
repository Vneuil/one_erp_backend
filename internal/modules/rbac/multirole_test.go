package rbac

import (
	"context"
	"net/http"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	userApp "github.com/divinecoid/one-backend/internal/modules/user/application"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

func TestMergeRolePermissionsUnionAndPerRoleFallback(t *testing.T) {
	roleAccounting := uuid.New()
	roleHRIS := uuid.New()
	roleMfg := uuid.New()

	permsByRole := map[uuid.UUID][]domain.Permission{
		roleAccounting: {
			{RoleID: roleAccounting, Module: "finance", CanView: true, CanCreate: true, CanEdit: true, CanManage: true, CanApprove: true, CanViewPrices: true, CanEditPrices: true},
			{RoleID: roleAccounting, Module: "banking", CanView: true, CanManage: true},
			{RoleID: roleAccounting, Module: "trade-invoices", CanView: true, CanCreate: true, CanEdit: true, CanApprove: true},
			{RoleID: roleAccounting, Module: "payroll", CanView: true, CanViewPrices: false},
			// Explicit child denial for bom on Accounting should NOT block inheritance from Mfg role.
			{RoleID: roleAccounting, Module: "bom", CanView: false},
		},
		roleHRIS: {
			{RoleID: roleHRIS, Module: "hrm", CanView: true, CanCreate: true, CanEdit: true, CanManage: true, CanApprove: true},
			{RoleID: roleHRIS, Module: "payroll", CanView: true, CanCreate: true, CanEdit: true, CanApprove: true, CanViewPrices: true, CanEditPrices: true},
		},
		roleMfg: {
			{RoleID: roleMfg, Module: "manufacturing", CanView: true, CanEdit: true},
		},
	}

	merged := domain.MergeRolePermissions(permsByRole)

	// Union across Accounting + HRIS_PAYROLL (Ibu Mimin scenario)
	if !merged["finance"].CanApprove || !merged["banking"].CanView || !merged["trade-invoices"].CanView {
		t.Fatalf("expected finance/banking/trade-invoices union access, got %+v", merged)
	}
	if !merged["hrm"].CanApprove || !merged["payroll"].CanApprove || !merged["payroll"].CanEditPrices {
		t.Fatalf("expected hrm/payroll full union access, got %+v", merged)
	}
	// Parent fallback on roleMfg (manufacturing -> bom) applies before union,
	// so explicit false on roleAccounting does not block roleMfg's inherited bom grant.
	if !merged["bom"].CanView || !merged["bom"].CanEdit {
		t.Fatalf("expected bom to inherit view/edit from manufacturing role, got %+v", merged["bom"])
	}
	if merged["backup"].CanView {
		t.Fatalf("expected backup to stay denied when no role grants it")
	}
}

func TestDynamicModuleRoutingAliases(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"/api/v1/sales/trade-invoices", "trade-invoices"},
		{"/api/v1/sales/trade-invoices/123/issue", "trade-invoices"},
		{"/api/v1/backups", "backup"},
		{"/api/v1/backups/status", "backup"},
		{"/api/v1/system-logs", "system-logs"},
		{"/api/v1/ai/chat", "ai-assistant"},
		{"/api/v1/ai/settings", "ai-assistant"},
		{"/api/v1/supplier-codes", "suppliers"},
		{"/api/v1/supplier-certificates", "suppliers"},
		{"/api/v1/certification-bodies", "suppliers"},
		{"/api/v1/users/123/roles", "users"},
	}
	for _, tc := range cases {
		if got := moduleFromPath(tc.path); got != tc.want {
			t.Errorf("moduleFromPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestDynamicApprovalAndMethodChecks(t *testing.T) {
	if mod, ok := approvalModuleFor(http.MethodPost, "/api/v1/sales/trade-invoices/123/issue"); !ok || mod != "trade-invoices" {
		t.Fatalf("expected trade-invoices approval rule, got mod=%q ok=%v", mod, ok)
	}

	staff := &userDomain.User{Role: userDomain.RoleStaff}
	// Custom role granted CanApprove on trade-invoices
	if !mayApproveMerged("staff", staff, true, actor.ModulePermission{CanView: true, CanApprove: true}, true) {
		t.Fatal("expected custom role with CanApprove=true to approve")
	}
	// Custom role with CanManage=true but CanApprove=false MUST be denied approval
	if mayApproveMerged("staff", staff, true, actor.ModulePermission{CanView: true, CanManage: true, CanApprove: false}, true) {
		t.Fatal("expected custom role without CanApprove to be denied approval even with CanManage=true")
	}

	// Dynamic context helpers with custom role names
	ctx := actor.WithRBACActive(
		actor.WithPermissions(
			actor.WithRoles(context.Background(), []string{"staff", "Tim Ibu Mimin"}),
			map[string]actor.ModulePermission{
				"finance":            {CanView: true, CanManage: true, CanApprove: false},
				"payroll":            {CanView: true, CanEdit: true},
				"sales":              {CanView: true, CanViewPrices: true, CanEditPrices: false},
				"final-doc-override": {CanEdit: true},
			},
		),
		true,
	)
	if actor.CanApproveModule(ctx, "finance") {
		t.Fatal("CanApproveModule must strictly require CanApprove (not CanManage)")
	}
	if !actor.CanViewPayroll(ctx) || !actor.CanEditPayroll(ctx) {
		t.Fatal("expected dynamic payroll access from merged permission")
	}
	if !actor.MaySeePrices(ctx) || actor.MaySetPrices(ctx) {
		t.Fatal("expected sales price view=true, edit=false from dynamic RBAC")
	}
	if !actor.CanOverrideFinalDoc(ctx) {
		t.Fatal("expected final-doc-override=true from dynamic RBAC")
	}

	// Verify ResolveRequestedRoleIDs handles multi-role, dedup, legacy, and clear []
	id1, id2 := uuid.New(), uuid.New()
	multi := []uuid.UUID{id1, id2, id1, uuid.Nil}
	got := userApp.ResolveRequestedRoleIDs(nil, &multi)
	if len(got) != 2 || got[0] != id1 || got[1] != id2 {
		t.Fatalf("unexpected multi ResolveRequestedRoleIDs: %v", got)
	}
	empty := []uuid.UUID{}
	if got := userApp.ResolveRequestedRoleIDs(&id1, &empty); len(got) != 0 {
		t.Fatalf("explicit empty roleIds slice must clear roles, got %v", got)
	}
	if got := userApp.ResolveRequestedRoleIDs(&id1, nil); len(got) != 1 || got[0] != id1 {
		t.Fatalf("legacy roleId fallback failed, got %v", got)
	}
}

func TestWorkflowDocumentFromPathAndCrossModuleRules(t *testing.T) {
	id := uuid.New()
	idStr := id.String()

	wfCases := []struct {
		path    string
		docType string
	}{
		{"/api/v1/sales/orders/" + idStr + "/approve", "sales_order"},
		{"/api/v1/sales/orders/" + idStr + "/reject", "sales_order"},
		{"/api/v1/sales/customer-pos/" + idStr + "/approve", "customer_po"},
		{"/api/v1/sales/invoices/" + idStr + "/reject", "sales_invoice"},
		{"/api/v1/procurement/requests/" + idStr + "/approve", "purchase_request"},
		{"/api/v1/procurement/orders/" + idStr + "/reject", "purchase_order"},
		{"/api/v1/procurement/invoices/" + idStr + "/approve", "purchase_invoice"},
		{"/api/v1/assets/reassessments/" + idStr + "/approve", "asset_reassessment"},
		{"/api/v1/qc/sieving/cmt/monthly/" + idStr + "/approve", "qc_magnet_trap_monthly"},
		{"/api/v1/qc/sieving/cmt/" + idStr + "/approve", "qc_magnet_trap_cmt"},
	}
	for _, tc := range wfCases {
		dt, gotID, ok := workflowDocumentFromPath(http.MethodPost, tc.path)
		if !ok || dt != tc.docType || gotID != id {
			t.Errorf("workflowDocumentFromPath(%q) = (%q, %s, %v), want (%q, %s, true)", tc.path, dt, gotID, ok, tc.docType, id)
		}
	}
	if _, _, ok := workflowDocumentFromPath(http.MethodGet, "/api/v1/sales/orders/"+idStr+"/approve"); ok {
		t.Fatal("GET must not match workflowDocumentFromPath")
	}

	// Verify newly added approvalRules
	addedRules := []struct{ path, wantPrimary string }{
		{"/api/v1/sales/customer-pos/" + idStr + "/approve", "sales"},
		{"/api/v1/assets/reassessments/" + idStr + "/reject", "assets"},
		{"/api/v1/finance/cash-advances/" + idStr + "/approve-cr", "finance"},
		{"/api/v1/finance/cash-advances/" + idStr + "/disburse", "finance"},
		{"/api/v1/finance/periods/activate-cutoff", "finance"},
		{"/api/v1/finance/periods/2026-12/close", "finance"},
		{"/api/v1/finance/periods/2026-12/reopen", "finance"},
		{"/api/v1/finance/transfers/" + idStr + "/void", "finance"},
		{"/api/v1/finance/notes/" + idStr + "/void", "finance"},
	}
	for _, tc := range addedRules {
		if mod, ok := approvalModuleFor(http.MethodPost, tc.path); !ok || mod != tc.wantPrimary {
			t.Errorf("approvalModuleFor(%q) = (%q, %v), want (%q, true)", tc.path, mod, ok, tc.wantPrimary)
		}
	}

	// Cross-module altModules checks
	checkAlt := func(path string, rolePerms map[string]actor.ModulePermission, want bool) {
		mods, ok := approvalModulesFor(http.MethodPost, path)
		if !ok {
			t.Fatalf("expected approval rule for %q", path)
		}
		if got := anyModuleCanApprove(rolePerms, mods); got != want {
			t.Errorf("%s with %v (mods=%v): got %v, want %v", path, rolePerms, mods, got, want)
		}
	}
	checkAlt("/api/v1/manufacturing/requisitions/"+idStr+"/acc-gudang",
		map[string]actor.ModulePermission{"inventory": {CanView: true, CanApprove: true}}, true)
	checkAlt("/api/v1/manufacturing/requisitions/"+idStr+"/reject",
		map[string]actor.ModulePermission{"warehouse": {CanView: true, CanApprove: true}}, true)
	checkAlt("/api/v1/inventory/raw-material-stock/"+idStr+"/release",
		map[string]actor.ModulePermission{"qa": {CanView: true, CanApprove: true}}, true)
	checkAlt("/api/v1/inventory/raw-material-stock/"+idStr+"/void",
		map[string]actor.ModulePermission{"qa": {CanView: true, CanApprove: true}}, false)
	checkAlt("/api/v1/qc/sieving/cmt/"+idStr+"/approve",
		map[string]actor.ModulePermission{"qa": {CanView: true, CanApprove: true}}, true)
	checkAlt("/api/v1/qc/sieving/cmt/monthly/"+idStr+"/approve",
		map[string]actor.ModulePermission{"qa": {CanView: true, CanApprove: true}}, true)
	checkAlt("/api/v1/sales/down-payments/"+idStr+"/apply",
		map[string]actor.ModulePermission{"finance": {CanView: true, CanApprove: true}}, true)

	// candidateModulesFor LST & down-payments
	lstQC := candidateModulesFor(http.MethodPost, "/api/v1/manufacturing/lst/"+idStr+"/verify-qc", "manufacturing")
	if len(lstQC) == 0 || lstQC[0] != "qc" {
		t.Fatalf("expected qc primary for verify-qc, got %v", lstQC)
	}
	lstWH := candidateModulesFor(http.MethodPost, "/api/v1/manufacturing/lst/"+idStr+"/accept-warehouse", "manufacturing")
	if len(lstWH) == 0 || lstWH[0] != "inventory" {
		t.Fatalf("expected inventory primary for accept-warehouse, got %v", lstWH)
	}
	dpMods := candidateModulesFor(http.MethodPost, "/api/v1/sales/down-payments/"+idStr+"/apply", "sales")
	if len(dpMods) != 2 || dpMods[1] != "finance" {
		t.Fatalf("expected [sales finance] for down-payments apply, got %v", dpMods)
	}

	// delivery-terms module routing and candidate modules
	if got := moduleFromPath("/api/v1/delivery-terms"); got != "delivery-terms" {
		t.Fatalf("moduleFromPath(/api/v1/delivery-terms) = %q, want delivery-terms", got)
	}
	dtMods := candidateModulesFor(http.MethodPost, "/api/v1/delivery-terms", "delivery-terms")
	hasDT, hasTI, hasPT := false, false, false
	for _, m := range dtMods {
		switch m {
		case "delivery-terms":
			hasDT = true
		case "trade-invoices":
			hasTI = true
		case "payment-terms":
			hasPT = true
		}
	}
	if !hasDT || !hasTI || !hasPT {
		t.Fatalf("expected delivery-terms, trade-invoices, payment-terms in %v", dtMods)
	}

	// payment-terms, customer-types, tax-rates map directly to canonical module keys
	if got := moduleFromPath("/api/v1/payment-terms"); got != "payment-terms" {
		t.Fatalf("moduleFromPath(/api/v1/payment-terms) = %q, want payment-terms", got)
	}
	if got := moduleFromPath("/api/v1/customer-types"); got != "customer-types" {
		t.Fatalf("moduleFromPath(/api/v1/customer-types) = %q, want customer-types", got)
	}
	if got := moduleFromPath("/api/v1/tax-rates"); got != "tax-rates" {
		t.Fatalf("moduleFromPath(/api/v1/tax-rates) = %q, want tax-rates", got)
	}
	ptReadMods := candidateModulesFor(http.MethodGet, "/api/v1/payment-terms", "payment-terms")
	ptReadSet := map[string]bool{}
	for _, m := range ptReadMods {
		ptReadSet[m] = true
	}
	for _, want := range []string{"payment-terms", "sales", "procurement", "customers", "suppliers", "finance"} {
		if !ptReadSet[want] {
			t.Fatalf("expected %q in GET payment-terms candidate modules %v", want, ptReadMods)
		}
	}
	ptWriteMods := candidateModulesFor(http.MethodPost, "/api/v1/payment-terms", "payment-terms")
	ptWriteSet := map[string]bool{}
	for _, m := range ptWriteMods {
		ptWriteSet[m] = true
	}
	if !ptWriteSet["payment-terms"] || !ptWriteSet["pricing"] {
		t.Fatalf("expected payment-terms and pricing in POST payment-terms candidate modules %v", ptWriteMods)
	}
	if ptWriteSet["sales"] || ptWriteSet["procurement"] {
		t.Fatalf("POST payment-terms must not allow sales/procurement, got %v", ptWriteMods)
	}

	// Pure approver role (CanView=true, CanApprove=true, CanCreate=false, CanEdit=false)
	pureApprover := actor.ModulePermission{CanView: true, CanApprove: true}
	if ok, msg := permissionAllowsMethod(http.MethodPut, "/api/v1/payroll/entries/"+idStr+"/status", pureApprover); !ok {
		t.Fatalf("pure approver must be allowed PUT on payroll approval endpoint: %s", msg)
	}
	if ok, msg := permissionAllowsMethod(http.MethodPut, "/api/v1/kpi/"+idStr+"/status", pureApprover); !ok {
		t.Fatalf("pure approver must be allowed PUT on kpi approval endpoint: %s", msg)
	}
	if ok, msg := permissionAllowsMethod(http.MethodPost, "/api/v1/finance/periods/2026-12/close", pureApprover); !ok {
		t.Fatalf("pure approver must be allowed POST on period close: %s", msg)
	}
	if ok, _ := permissionAllowsMethod(http.MethodPut, "/api/v1/sales/orders/"+idStr, pureApprover); ok {
		t.Fatal("pure approver must NOT be allowed PUT on regular edit endpoint")
	}
}

func TestAISelfServiceCalls(t *testing.T) {
	yes := [][2]string{
		{"POST", "/api/v1/ai/chat"},
		{"POST", "/api/v1/ai/channels/telegram/link-code"},
		{"POST", "/api/v1/ai/channels/3f2a/revoke"},
		{"DELETE", "/api/v1/ai/conversations/3f2a"},
	}
	no := [][2]string{
		{"PUT", "/api/v1/ai/settings"},
		{"POST", "/api/v1/ai/settings/test"},
		{"PUT", "/api/v1/ai/telegram"},
		{"POST", "/api/v1/ai/mcp-tokens"},
		{"DELETE", "/api/v1/ai/mcp-tokens/3f2a"},
		{"POST", "/api/v1/ai/actions/3f2a/confirm"},
		{"POST", "/api/v1/ai/actions/3f2a/cancel"},
		{"GET", "/api/v1/ai/chat"},
	}
	for _, c := range yes {
		if !isAISelfServiceCall(c[0], c[1]) {
			t.Errorf("%v should be allowed for view-only chat users", c)
		}
	}
	for _, c := range no {
		if isAISelfServiceCall(c[0], c[1]) {
			t.Errorf("%v must still need its normal permission", c)
		}
	}
}
