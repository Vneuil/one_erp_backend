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
type payrollAccessKey struct{}
type canViewPricesKey struct{}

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
// and/or assigned RBAC role name).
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

// WithRoleID returns ctx carrying the caller's assigned RBAC role UUID.
func WithRoleID(ctx context.Context, id uuid.UUID) context.Context {
	if id == uuid.Nil {
		return ctx
	}
	return context.WithValue(ctx, roleIDKey{}, id)
}

// RoleIDFrom returns the caller's assigned RBAC role UUID, or nil when unavailable.
func RoleIDFrom(ctx context.Context) *uuid.UUID {
	id, ok := ctx.Value(roleIDKey{}).(uuid.UUID)
	if !ok || id == uuid.Nil {
		return nil
	}
	return &id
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
	if IsAdminOrOwner(ctx) {
		return true
	}
	v, ok := ctx.Value(payrollAccessKey{}).(payrollAccess)
	if !ok {
		return true
	}
	return v.canView
}

// CanEditPayroll returns true when payroll mutation access is granted or when
// no HTTP RBAC flag was attached to ctx.
func CanEditPayroll(ctx context.Context) bool {
	if IsAdminOrOwner(ctx) {
		return true
	}
	v, ok := ctx.Value(payrollAccessKey{}).(payrollAccess)
	if !ok {
		return true
	}
	return v.canEdit
}

// WithCanViewPrices stores whether the caller is permitted to view monetary/price fields.
func WithCanViewPrices(ctx context.Context, canView bool) context.Context {
	return context.WithValue(ctx, canViewPricesKey{}, canView)
}

// CanViewPricesFrom reports whether monetary/price fields should be visible to the caller.
// Defaults to true for admins/owners and background/test contexts without an HTTP RBAC flag.
func CanViewPricesFrom(ctx context.Context) bool {
	if IsAdminOrOwner(ctx) {
		return true
	}
	v, ok := ctx.Value(canViewPricesKey{}).(bool)
	if !ok {
		return true
	}
	return v
}
