package actor

import (
	"context"
	"strings"
)

// TradeDocRoles are legacy fallback role names used only when dynamic RBAC is
// not active (e.g. unit tests or legacy accounts with no assigned RBAC roles).
var TradeDocRoles = []string{"admin", "superadmin", "owner", "finance", "akuntan", "accountant", "accounting"}

// PriceSettingRoles are legacy fallback role names used only when dynamic RBAC
// is not active.
var PriceSettingRoles = []string{
	"admin", "superadmin", "owner", "finance", "akuntan", "accountant", "accounting",
	"sales", "salesman", "sales_staff", "sales_admin", "salesperson",
}

// HasAnyRole reports whether the caller carries one of the given role names.
func HasAnyRole(ctx context.Context, names ...string) bool {
	for _, have := range RolesFrom(ctx) {
		for _, want := range names {
			if strings.EqualFold(have, want) {
				return true
			}
		}
	}
	return false
}

// MaySeePrices reports whether selling prices may be shown to the caller.
// When dynamic RBAC is active (or rbac.Enforce set canViewPrices), the decision
// comes strictly from RBAC permissions. Otherwise it falls back to legacy role
// names (and unrestricted for empty background/seed contexts).
func MaySeePrices(ctx context.Context) bool {
	if v, ok := canViewPricesSet(ctx); ok {
		if !IsRBACActive(ctx) && IsAdminOrOwner(ctx) {
			return true
		}
		return v
	}
	if IsRBACActive(ctx) {
		if perms, ok := PermissionsFrom(ctx); ok {
			if p, exists := perms["sales"]; exists {
				return p.CanViewPrices || p.CanEditPrices
			}
			return false
		}
	}
	if len(RolesFrom(ctx)) == 0 {
		return true
	}
	return HasAnyRole(ctx, append([]string{"manager", "sales", "salesman", "sales_staff", "sales_admin", "salesperson"}, TradeDocRoles...)...)
}

// MaySetPrices reports whether the caller may enter or change selling prices.
// When dynamic RBAC is active (or rbac.Enforce set canEditPrices), the decision
// comes strictly from RBAC permissions. Otherwise it falls back to legacy role
// names (and unrestricted for empty background/seed contexts).
func MaySetPrices(ctx context.Context) bool {
	if v, ok := CanEditPricesFrom(ctx); ok {
		if !IsRBACActive(ctx) && IsAdminOrOwner(ctx) {
			return true
		}
		return v
	}
	if IsRBACActive(ctx) {
		if perms, ok := PermissionsFrom(ctx); ok {
			if p, exists := perms["sales"]; exists {
				return p.CanEditPrices
			}
			return false
		}
	}
	if len(RolesFrom(ctx)) == 0 {
		return true
	}
	return HasAnyRole(ctx, PriceSettingRoles...)
}
