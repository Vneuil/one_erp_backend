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
