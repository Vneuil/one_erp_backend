package domain

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// ModuleParentFallback maps sub-modules introduced after initial role seeding
// to their parent module so existing roles inherit permissions until explicit
// sub-module permissions are saved.
var ModuleParentFallback = map[string]string{
	"bom": "manufacturing",
	"qa":  "qc",
	// Existing production roles can file and follow up repairs without re-seeding.
	"maintenance": "manufacturing",
}

// Role is a company-defined authorization group with granular, per-module
// permissions (see Permission below). Lives in the control-plane database
// alongside modules/user, since a Role is meaningless without the Users it
// governs and Users themselves are control-plane, not tenant, data.
type Role struct {
	types.BaseEntity
	CompanyID      uuid.UUID `gorm:"type:uuid;not null;index" json:"companyId"`
	Name           string    `gorm:"type:varchar(150);not null" json:"name"`
	Description    string    `gorm:"type:varchar(255)" json:"description,omitempty"`
	JobDescription string    `gorm:"type:text;not null;default:''" json:"jobDescription"`
	// IsSystem marks the built-in roles seeded for every company - not
	// deletable, though their permissions can still be edited like any other role.
	IsSystem bool `gorm:"default:false" json:"isSystem"`
}

func (Role) TableName() string {
	return "roles"
}

// Permission is one (role, module) grant: whether the role can view
// (GET), create (POST), edit (PUT/PATCH), delete (DELETE), submit,
// approve, view prices, and edit prices for that module.
// One row per module the role has ANY access to - a module with no row
// for a given role is fully denied once that role is assigned to a user
// (see rbac.Enforce middleware).
type Permission struct {
	types.BaseEntity
	RoleID    uuid.UUID `gorm:"type:uuid;not null;index:idx_permission_role_module,unique" json:"roleId"`
	Module    string    `gorm:"type:varchar(100);not null;index:idx_permission_role_module,unique" json:"module"`
	CanView   bool      `gorm:"default:false" json:"canView"`
	CanCreate bool      `gorm:"default:false" json:"canCreate"`
	CanEdit   bool      `gorm:"default:false" json:"canEdit"`
	CanDelete bool      `gorm:"default:false" json:"canDelete"`
	CanSubmit bool      `gorm:"default:false" json:"canSubmit"`
	// CanManage is preserved for backward compatibility (equivalent to CanCreate && CanEdit).
	CanManage bool `gorm:"default:false" json:"canManage"`
	// CanApprove is a separate, stronger grant than CanManage: it allows the
	// role to approve/reject/pay/post documents in this module (see
	// ApprovalGate).
	CanApprove    bool `gorm:"default:false" json:"canApprove"`
	CanViewPrices bool `gorm:"default:false" json:"canViewPrices"`
	CanEditPrices bool `gorm:"default:false" json:"canEditPrices"`
}

func (Permission) TableName() string {
	return "role_permissions"
}

// MergeRolePermissions unions permissions across multiple roles using logical OR.
// Parent-module inheritance (ModuleParentFallback) is applied per role BEFORE
// unioning so an explicit child denial on one role does not block inheritance
// from another role, and an explicit child grant on one role is never overwritten
// by a parent grant from another role.
func MergeRolePermissions(permsByRole map[uuid.UUID][]Permission) map[string]actor.ModulePermission {
	merged := make(map[string]actor.ModulePermission)
	for _, rolePerms := range permsByRole {
		byModule := make(map[string]Permission, len(rolePerms))
		for _, p := range rolePerms {
			if p.Module == "" {
				continue
			}
			byModule[p.Module] = p
		}
		// Apply parent fallback per role only when that role lacks an explicit child row.
		for child, parent := range ModuleParentFallback {
			if _, hasChild := byModule[child]; hasChild {
				continue
			}
			if parentPerm, hasParent := byModule[parent]; hasParent {
				inherited := parentPerm
				inherited.Module = child
				byModule[child] = inherited
			}
		}
		for mod, p := range byModule {
			cur := merged[mod]
			cur.CanView = cur.CanView || p.CanView
			cur.CanCreate = cur.CanCreate || p.CanCreate || p.CanManage
			cur.CanEdit = cur.CanEdit || p.CanEdit || p.CanManage
			cur.CanDelete = cur.CanDelete || p.CanDelete
			cur.CanSubmit = cur.CanSubmit || p.CanSubmit || p.CanManage
			cur.CanManage = cur.CanManage || p.CanManage || (p.CanCreate && p.CanEdit)
			cur.CanApprove = cur.CanApprove || p.CanApprove
			// "Harga" is one grant; either stored column turns it on.
			harga := p.CanViewPrices || p.CanEditPrices
			cur.CanViewPrices = cur.CanViewPrices || harga
			cur.CanEditPrices = cur.CanEditPrices || harga
			merged[mod] = cur
		}
	}
	return merged
}

// GroupPermissionsByRole groups a flat slice of Permission rows by RoleID.
func GroupPermissionsByRole(perms []Permission) map[uuid.UUID][]Permission {
	out := make(map[uuid.UUID][]Permission)
	for _, p := range perms {
		out[p.RoleID] = append(out[p.RoleID], p)
	}
	return out
}

// HasAnyGrant reports whether a permission carries at least one granted capability.
func HasAnyGrant(p actor.ModulePermission) bool {
	return p.CanView || p.CanCreate || p.CanEdit || p.CanDelete || p.CanSubmit || p.CanManage || p.CanApprove || p.CanViewPrices || p.CanEditPrices
}

// CompanyUserAccessRow is the minimal active user row needed to resolve menu PICs.
type CompanyUserAccessRow struct {
	ID     uuid.UUID
	Name   string
	Email  string
	Role   string
	RoleID *uuid.UUID
}

type RBACRepository interface {
	CreateRole(ctx context.Context, r *Role) error
	UpdateRole(ctx context.Context, r *Role) error
	GetRoleByID(ctx context.Context, id uuid.UUID) (*Role, error)
	ListRolesByIDs(ctx context.Context, ids []uuid.UUID) ([]Role, error)
	GetRoleByCompanyAndName(ctx context.Context, companyID uuid.UUID, name string) (*Role, error)
	ListRolesByCompany(ctx context.Context, companyID uuid.UUID) ([]Role, error)
	DeleteRole(ctx context.Context, id uuid.UUID) error

	ReplacePermissions(ctx context.Context, roleID uuid.UUID, perms []Permission) error
	ListPermissionsByRole(ctx context.Context, roleID uuid.UUID) ([]Permission, error)
	ListPermissionsByRoleIDs(ctx context.Context, roleIDs []uuid.UUID) ([]Permission, error)
	GetPermission(ctx context.Context, roleID uuid.UUID, module string) (*Permission, error)

	ListUserRoleIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	ListActiveUsersByCompany(ctx context.Context, companyID uuid.UUID) ([]CompanyUserAccessRow, error)
	ListUserRoleIDsByUserIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error)
}
