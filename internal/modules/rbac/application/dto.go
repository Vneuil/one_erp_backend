package application

import (
	"sort"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

type CreateRoleDTO struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	JobDescription string `json:"jobDescription"`
}

type UpdateRoleDTO struct {
	Name           *string `json:"name,omitempty"`
	Description    *string `json:"description,omitempty"`
	JobDescription string  `json:"jobDescription"`
}

type RoleResponseDTO struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	JobDescription string    `json:"jobDescription"`
	IsSystem       bool      `json:"isSystem"`
	CreatedAt      time.Time `json:"createdAt"`
}

func ToRoleResponse(r *domain.Role) RoleResponseDTO {
	return RoleResponseDTO{
		ID:             r.ID,
		Name:           r.Name,
		Description:    r.Description,
		JobDescription: r.JobDescription,
		IsSystem:       r.IsSystem,
		CreatedAt:      r.CreatedAt,
	}
}

func ToRoleResponseList(items []domain.Role) []RoleResponseDTO {
	result := make([]RoleResponseDTO, len(items))
	for i, r := range items {
		result[i] = ToRoleResponse(&r)
	}
	return result
}

type PermissionDTO struct {
	Module        string `json:"module"`
	CanView       bool   `json:"canView"`
	CanCreate     bool   `json:"canCreate"`
	CanEdit       bool   `json:"canEdit"`
	CanDelete     bool   `json:"canDelete"`
	CanSubmit     bool   `json:"canSubmit"`
	CanManage     bool   `json:"canManage"`
	CanApprove    bool   `json:"canApprove"`
	CanViewPrices bool   `json:"canViewPrices"`
	CanEditPrices bool   `json:"canEditPrices"`
}

type SetPermissionsDTO struct {
	Permissions []PermissionDTO `json:"permissions"`
}

// MyPermissionsResponseDTO returns the caller's assigned roles and the unioned
// effective permission matrix across all of those roles.
type MyPermissionsResponseDTO struct {
	Roles        []RoleResponseDTO `json:"roles"`
	RoleIDs      []uuid.UUID       `json:"roleIds"`
	RoleNames    []string          `json:"roleNames"`
	Permissions  []PermissionDTO   `json:"permissions"`
	IsFullAccess bool              `json:"isFullAccess"`
}

type UserMenuAccessDTO struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	IsFullAccess    bool      `json:"isFullAccess"`
	ViewableModules []string  `json:"viewableModules"`
}

type CompanyMenuAccessResponseDTO struct {
	Users []UserMenuAccessDTO `json:"users"`
}

func ToPermissionDTOList(items []domain.Permission) []PermissionDTO {
	result := make([]PermissionDTO, len(items))
	for i, p := range items {
		canManage := p.CanManage || (p.CanCreate && p.CanEdit)
		result[i] = PermissionDTO{
			Module:        p.Module,
			CanView:       p.CanView,
			CanCreate:     p.CanCreate || p.CanManage,
			CanEdit:       p.CanEdit || p.CanManage,
			CanDelete:     p.CanDelete,
			CanSubmit:     p.CanSubmit || p.CanManage,
			CanManage:     canManage,
			CanApprove:    p.CanApprove,
			CanViewPrices: p.CanViewPrices,
			CanEditPrices: p.CanEditPrices,
		}
	}
	return result
}

// MergedPermissionsToDTOList converts a merged permission map into a sorted slice of PermissionDTOs.
func MergedPermissionsToDTOList(merged map[string]actor.ModulePermission) []PermissionDTO {
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]PermissionDTO, 0, len(keys))
	for _, mod := range keys {
		p := merged[mod]
		out = append(out, PermissionDTO{
			Module:        mod,
			CanView:       p.CanView,
			CanCreate:     p.CanCreate,
			CanEdit:       p.CanEdit,
			CanDelete:     p.CanDelete,
			CanSubmit:     p.CanSubmit,
			CanManage:     p.CanManage,
			CanApprove:    p.CanApprove,
			CanViewPrices: p.CanViewPrices,
			CanEditPrices: p.CanEditPrices,
		})
	}
	return out
}
