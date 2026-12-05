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
