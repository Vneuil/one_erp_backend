package actor

import (
	"context"
	"testing"
)

func TestPriceAccessByRole(t *testing.T) {
	bg := context.Background()
	if !MaySeePrices(bg) || !MaySetPrices(bg) {
		t.Fatal("a context without roles (seed/job) is unrestricted")
	}
	staff := WithRoles(bg, []string{"staff"})
	if MaySeePrices(staff) || MaySetPrices(staff) {
		t.Fatal("staff must neither see nor set prices")
	}
	mgr := WithRoles(bg, []string{"manager"})
	if !MaySeePrices(mgr) || MaySetPrices(mgr) {
		t.Fatal("manager sees prices but does not set them")
	}
	// A staff account whose assigned RBAC role is named "Akuntan".
	acct := WithRoles(bg, []string{"staff", "Akuntan"})
	if !MaySeePrices(acct) || !MaySetPrices(acct) || !HasAnyRole(acct, TradeDocRoles...) {
		t.Fatal("accountant role must have price and PI/CI access")
	}
}

func TestPriceAccessDynamicRBAC(t *testing.T) {
	// Custom role named "Ibu Mimin" with sales price view/edit enabled dynamically.
	ctx := WithRBACActive(
		WithPermissions(
			WithRoles(context.Background(), []string{"staff", "Ibu Mimin"}),
			map[string]ModulePermission{
				"sales": {CanView: true, CanViewPrices: true, CanEditPrices: true},
			},
		),
		true,
	)
	if !MaySeePrices(ctx) || !MaySetPrices(ctx) {
		t.Fatal("expected RBAC-granted sales prices to allow view and edit regardless of role name")
	}

	// Role named "Finance" explicitly denied sales price edit via RBAC.
	denied := WithRBACActive(
		WithPermissions(
			WithRoles(context.Background(), []string{"staff", "Finance"}),
			map[string]ModulePermission{
				"sales": {CanView: true, CanViewPrices: true, CanEditPrices: false},
			},
		),
		true,
	)
	if !MaySeePrices(denied) {
		t.Fatal("expected RBAC-granted CanViewPrices to allow seeing prices")
	}
	if MaySetPrices(denied) {
		t.Fatal("expected RBAC-denied CanEditPrices to block editing prices even for role named Finance")
	}

	// Explicit middleware flags win in RBAC-active mode.
	explicit := WithCanEditPrices(WithCanViewPrices(ctx, false), false)
	if MaySeePrices(explicit) || MaySetPrices(explicit) {
		t.Fatal("expected explicit RBAC middleware price flags to take precedence")
	}
}
