// Package actor carries the authenticated caller's identity through a
// request context, so use cases can make ownership decisions (for example
// "you cannot approve your own request") without every method taking an
// extra parameter.
package actor

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

type emailKey struct{}
type nameKey struct{}
type userIDKey struct{}
type rolesKey struct{}
type roleIDKey struct{}
type roleIDsKey struct{}
type permsKey struct{}
type rbacActiveKey struct{}
type payrollAccessKey struct{}
type canViewPricesKey struct{}
type canEditPricesKey struct{}

// ModulePermission represents the merged (union across all assigned roles)
// RBAC permission flags for a single module.
type ModulePermission struct {
	CanView       bool
	CanCreate     bool
	CanEdit       bool
	CanDelete     bool
	CanSubmit     bool
	CanManage     bool
	CanApprove    bool
	CanViewPrices bool
	CanEditPrices bool
}

type payrollAccess struct {
	canView bool
	canEdit bool
}

// WithEmail returns ctx carrying the caller's email address.
func WithEmail(ctx context.Context, email string) context.Context {
	return context.WithValue(ctx, emailKey{}, email)
}

// EmailFrom returns the caller's email, or "" when the context carries none
// (background jobs, seeds, tests).
func EmailFrom(ctx context.Context) string {
	email, _ := ctx.Value(emailKey{}).(string)
	return email
}

// WithName returns ctx carrying the caller's display name.
func WithName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, nameKey{}, strings.TrimSpace(name))
}

// NameFrom returns the caller's display name, or "" when unavailable.
func NameFrom(ctx context.Context) string {
	name, _ := ctx.Value(nameKey{}).(string)
	return name
}

// WithUserID returns ctx carrying the caller's user UUID.
func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey{}, id)
}

// UserIDFrom returns the caller's user UUID, or uuid.Nil when unavailable.
func UserIDFrom(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(userIDKey{}).(uuid.UUID)
	return id
}

// DisplayNameFrom returns the caller's full name if present, falling back to email.
func DisplayNameFrom(ctx context.Context) string {
	if name := NameFrom(ctx); name != "" {
		return name
	}
	return strings.TrimSpace(EmailFrom(ctx))
}

// WithRoles returns ctx carrying the caller's effective role names (legacy role
// and/or assigned RBAC role names).
func WithRoles(ctx context.Context, roles []string) context.Context {
	seen := make(map[string]bool, len(roles))
	clean := make([]string, 0, len(roles))
	for _, r := range roles {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		key := strings.ToLower(r)
		if !seen[key] {
			seen[key] = true
			clean = append(clean, r)
		}
	}
	return context.WithValue(ctx, rolesKey{}, clean)
}

// RolesFrom returns the caller's effective role names stored on ctx.
func RolesFrom(ctx context.Context) []string {
	roles, _ := ctx.Value(rolesKey{}).([]string)
	return roles
}

// WithRoleID returns ctx carrying the caller's primary assigned RBAC role UUID.
func WithRoleID(ctx context.Context, id uuid.UUID) context.Context {
	if id == uuid.Nil {
		return ctx
	}
	ctx = context.WithValue(ctx, roleIDKey{}, id)
	if existing := RoleIDsFrom(ctx); len(existing) == 0 {
		ctx = context.WithValue(ctx, roleIDsKey{}, []uuid.UUID{id})
	}
	return ctx
}

// RoleIDFrom returns the caller's primary assigned RBAC role UUID, or nil when unavailable.
func RoleIDFrom(ctx context.Context) *uuid.UUID {
	id, ok := ctx.Value(roleIDKey{}).(uuid.UUID)
	if !ok || id == uuid.Nil {
		return nil
	}
	return &id
}

// WithRoleIDs returns ctx carrying all assigned RBAC role UUIDs for the caller.
// It also populates roleIDKey with the first UUID for legacy callers.
func WithRoleIDs(ctx context.Context, ids []uuid.UUID) context.Context {
	seen := make(map[uuid.UUID]bool, len(ids))
	clean := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	ctx = context.WithValue(ctx, roleIDsKey{}, clean)
	if len(clean) > 0 {
		ctx = context.WithValue(ctx, roleIDKey{}, clean[0])
	}
	return ctx
}

// RoleIDsFrom returns all assigned RBAC role UUIDs stored on ctx, falling back
// to the single RoleIDFrom when only WithRoleID was called.
func RoleIDsFrom(ctx context.Context) []uuid.UUID {
	if ids, ok := ctx.Value(roleIDsKey{}).([]uuid.UUID); ok && len(ids) > 0 {
		out := make([]uuid.UUID, len(ids))
		copy(out, ids)
		return out
	}
	if id := RoleIDFrom(ctx); id != nil {
		return []uuid.UUID{*id}
	}
	return nil
}

// WithRBACActive marks whether dynamic RBAC permission evaluation is active
// for the current request (i.e. user has one or more assigned RBAC roles).
func WithRBACActive(ctx context.Context, active bool) context.Context {
	return context.WithValue(ctx, rbacActiveKey{}, active)
}

// IsRBACActive reports whether dynamic RBAC permissions govern this request.
func IsRBACActive(ctx context.Context) bool {
	v, _ := ctx.Value(rbacActiveKey{}).(bool)
	return v
}

// WithPermissions attaches the merged per-module RBAC permissions map to ctx.
func WithPermissions(ctx context.Context, perms map[string]ModulePermission) context.Context {
	cp := make(map[string]ModulePermission, len(perms))
	for k, v := range perms {
		cp[k] = v
	}
	return context.WithValue(ctx, permsKey{}, cp)
}

// PermissionsFrom returns the merged RBAC permissions map and whether it was set.
func PermissionsFrom(ctx context.Context) (map[string]ModulePermission, bool) {
	perms, ok := ctx.Value(permsKey{}).(map[string]ModulePermission)
	return perms, ok
}

// HasModulePermission evaluates fn against module's merged RBAC permission when
// RBAC is active. Returns (allowed, true) if evaluated via RBAC, or (false, false)
// when dynamic RBAC is not active on ctx.
func HasModulePermission(ctx context.Context, module string, fn func(ModulePermission) bool) (bool, bool) {
	if !IsRBACActive(ctx) {
		return false, false
	}
	perms, ok := PermissionsFrom(ctx)
	if !ok {
		return false, true
	}
	p, exists := perms[module]
	if !exists {
		return false, true
	}
	return fn(p), true
}

func CanViewModule(ctx context.Context, module string) bool {
	ok, evaluated := HasModulePermission(ctx, module, func(p ModulePermission) bool {
		return p.CanView
	})
	return evaluated && ok
}

func CanCreateModule(ctx context.Context, module string) bool {
	ok, evaluated := HasModulePermission(ctx, module, func(p ModulePermission) bool {
		return p.CanCreate || p.CanManage
	})
	return evaluated && ok
}

func CanEditModule(ctx context.Context, module string) bool {
	ok, evaluated := HasModulePermission(ctx, module, func(p ModulePermission) bool {
		return p.CanEdit || p.CanManage
	})
	return evaluated && ok
}

func CanDeleteModule(ctx context.Context, module string) bool {
	ok, evaluated := HasModulePermission(ctx, module, func(p ModulePermission) bool {
		return p.CanDelete || p.CanManage
	})
	return evaluated && ok
}

func CanApproveModule(ctx context.Context, module string) bool {
	ok, evaluated := HasModulePermission(ctx, module, func(p ModulePermission) bool {
		return p.CanApprove
	})
	return evaluated && ok
}

func CanViewModulePrices(ctx context.Context, module string) bool {
	ok, evaluated := HasModulePermission(ctx, module, func(p ModulePermission) bool {
		return p.CanViewPrices || p.CanEditPrices
	})
	return evaluated && ok
}

func CanEditModulePrices(ctx context.Context, module string) bool {
	ok, evaluated := HasModulePermission(ctx, module, func(p ModulePermission) bool {
		return p.CanEditPrices
	})
	return evaluated && ok
}

// CanOverrideFinalDoc reports whether the caller may edit/override finalized documents.
// When RBAC is active, this is dynamically driven by the "final-doc-override" module permission.
// Otherwise, it falls back to legacy admin/owner role checks.
func CanOverrideFinalDoc(ctx context.Context) bool {
	if allowed, evaluated := HasModulePermission(ctx, "final-doc-override", func(p ModulePermission) bool {
		return p.CanEdit || p.CanManage || p.CanApprove
	}); evaluated {
		return allowed
	}
	return IsAdminOrOwner(ctx)
}

// IsOwner reports whether any of the caller's effective roles is strictly "owner".
func IsOwner(ctx context.Context) bool {
	for _, r := range RolesFrom(ctx) {
		if strings.EqualFold(strings.TrimSpace(r), "owner") {
			return true
		}
	}
	return false
}

// IsAdminOrOwner reports whether any of the caller's effective roles grants
// administrative/owner override privileges (admin, superadmin, super_admin, owner).
func IsAdminOrOwner(ctx context.Context) bool {
	for _, r := range RolesFrom(ctx) {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "admin", "superadmin", "super_admin", "owner":
			return true
		}
	}
	return false
}

// WithPayrollAccess stores whether the caller is allowed to view/edit private
// payroll and salary fields (set by rbac.Enforce on HTTP requests).
func WithPayrollAccess(ctx context.Context, canView, canEdit bool) context.Context {
	return context.WithValue(ctx, payrollAccessKey{}, payrollAccess{canView: canView, canEdit: canEdit})
}

// PayrollAccessFrom returns (canView, canEdit, isExplicitlySet).
func PayrollAccessFrom(ctx context.Context) (bool, bool, bool) {
	v, ok := ctx.Value(payrollAccessKey{}).(payrollAccess)
	return v.canView, v.canEdit, ok
}

// CanViewPayroll returns true when payroll access is granted or when no HTTP
// RBAC flag was attached to ctx (e.g., background jobs, seeds, unit tests).
func CanViewPayroll(ctx context.Context) bool {
	if v, ok := ctx.Value(payrollAccessKey{}).(payrollAccess); ok {
		if !IsRBACActive(ctx) && IsAdminOrOwner(ctx) {
			return true
		}
		return v.canView
	}
	if IsRBACActive(ctx) {
		return CanViewModule(ctx, "payroll")
	}
	if IsAdminOrOwner(ctx) {
		return true
	}
	return true
}

// CanEditPayroll returns true when payroll mutation access is granted or when
// no HTTP RBAC flag was attached to ctx.
func CanEditPayroll(ctx context.Context) bool {
	if v, ok := ctx.Value(payrollAccessKey{}).(payrollAccess); ok {
		if !IsRBACActive(ctx) && IsAdminOrOwner(ctx) {
			return true
		}
		return v.canEdit
	}
	if IsRBACActive(ctx) {
		allowed, _ := HasModulePermission(ctx, "payroll", func(p ModulePermission) bool {
			return p.CanEdit || p.CanManage || p.CanCreate
		})
		return allowed
	}
	if IsAdminOrOwner(ctx) {
		return true
	}
	return true
}

// WithCanViewPrices stores whether the caller is permitted to view monetary/price fields.
func WithCanViewPrices(ctx context.Context, canView bool) context.Context {
	return context.WithValue(ctx, canViewPricesKey{}, canView)
}

func canViewPricesSet(ctx context.Context) (bool, bool) {
	v, ok := ctx.Value(canViewPricesKey{}).(bool)
	return v, ok
}

// CanViewPricesFrom reports whether monetary/price fields should be visible to the caller.
// Defaults to true for legacy admins/owners and background/test contexts without an HTTP RBAC flag.
func CanViewPricesFrom(ctx context.Context) bool {
	if !IsRBACActive(ctx) && IsAdminOrOwner(ctx) {
		return true
	}
	v, ok := ctx.Value(canViewPricesKey{}).(bool)
	if !ok {
		return true
	}
	return v
}

// WithCanEditPrices stores whether the caller is permitted to edit/set price fields.
func WithCanEditPrices(ctx context.Context, canEdit bool) context.Context {
	return context.WithValue(ctx, canEditPricesKey{}, canEdit)
}

// CanEditPricesFrom reports whether price-edit access was explicitly set and its value.
func CanEditPricesFrom(ctx context.Context) (bool, bool) {
	v, ok := ctx.Value(canEditPricesKey{}).(bool)
	return v, ok
}
