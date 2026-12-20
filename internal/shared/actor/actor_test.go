package actor_test

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

func TestCanViewPricesFrom(t *testing.T) {
	if !actor.CanViewPricesFrom(context.Background()) {
		t.Fatal("expected CanViewPricesFrom to default to true when unset")
	}
	if actor.CanViewPricesFrom(actor.WithCanViewPrices(context.Background(), false)) {
		t.Fatal("expected CanViewPricesFrom to return false when explicitly disabled")
	}
	if !actor.CanViewPricesFrom(actor.WithCanViewPrices(context.Background(), true)) {
		t.Fatal("expected CanViewPricesFrom to return true when explicitly enabled")
	}
	adminDenied := actor.WithCanViewPrices(actor.WithRoles(context.Background(), []string{"admin"}), false)
	if !actor.CanViewPricesFrom(adminDenied) {
		t.Fatal("expected legacy admin role (non-RBAC-active) to bypass price restriction")
	}
	ownerDenied := actor.WithCanViewPrices(actor.WithRoles(context.Background(), []string{"owner"}), false)
	if !actor.CanViewPricesFrom(ownerDenied) {
		t.Fatal("expected legacy owner role (non-RBAC-active) to bypass price restriction")
	}
	// When RBAC is active, even a custom role named "Owner" follows RBAC flags.
	rbacDenied := actor.WithRBACActive(ownerDenied, true)
	if actor.CanViewPricesFrom(rbacDenied) {
		t.Fatal("expected RBAC-active context to obey explicit CanViewPrices=false")
	}
}

func TestIsOwner(t *testing.T) {
	if actor.IsOwner(context.Background()) {
		t.Fatal("expected empty context not to be owner")
	}
	if !actor.IsOwner(actor.WithRoles(context.Background(), []string{"owner"})) {
		t.Fatal("expected owner role to return true")
	}
	if !actor.IsOwner(actor.WithRoles(context.Background(), []string{"staff", "Owner"})) {
		t.Fatal("expected mixed roles containing Owner to return true")
	}
	for _, role := range []string{"admin", "superadmin", "super_admin", "manager", "staff"} {
		if actor.IsOwner(actor.WithRoles(context.Background(), []string{role})) {
			t.Fatalf("expected role %q not to be owner", role)
		}
	}
}

func TestRoleIDsAndPermissions(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	ctx := actor.WithRoleIDs(context.Background(), []uuid.UUID{id1, id2, id1, uuid.Nil})

	gotIDs := actor.RoleIDsFrom(ctx)
	if len(gotIDs) != 2 || gotIDs[0] != id1 || gotIDs[1] != id2 {
		t.Fatalf("unexpected RoleIDsFrom: %v", gotIDs)
	}
	if primary := actor.RoleIDFrom(ctx); primary == nil || *primary != id1 {
		t.Fatalf("expected primary RoleIDFrom=%s, got %v", id1, primary)
	}

	// Single WithRoleID fallback
	single := actor.WithRoleID(context.Background(), id2)
	if ids := actor.RoleIDsFrom(single); len(ids) != 1 || ids[0] != id2 {
		t.Fatalf("expected single fallback [%s], got %v", id2, ids)
	}

	// Dynamic RBAC permissions
	perms := map[string]actor.ModulePermission{
		"finance":            {CanView: true, CanApprove: true},
		"final-doc-override": {CanEdit: true},
		"sales":              {CanView: true, CanViewPrices: true, CanEditPrices: false},
	}
	rctx := actor.WithRBACActive(actor.WithPermissions(ctx, perms), true)
	if !actor.CanApproveModule(rctx, "finance") {
		t.Fatal("expected finance approve to be allowed")
	}
	if actor.CanApproveModule(rctx, "sales") {
		t.Fatal("expected sales approve to be denied")
	}
	if !actor.CanOverrideFinalDoc(rctx) {
		t.Fatal("expected final-doc-override to be allowed")
	}
	// Custom role without final-doc-override must be denied even if named "Owner"
	deniedOverride := actor.WithRBACActive(
		actor.WithPermissions(actor.WithRoles(context.Background(), []string{"Owner"}), map[string]actor.ModulePermission{}),
		true,
	)
	if actor.CanOverrideFinalDoc(deniedOverride) {
		t.Fatal("expected RBAC-active user without final-doc-override permission to be denied")
	}
}
