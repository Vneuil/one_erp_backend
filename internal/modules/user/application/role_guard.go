package application

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

// Having the "users" permission lets an account manage ordinary users. It must
// not let it hand out Admin/Owner, take over or disable an Admin, or rewrite its
// own roles. The same rule applies to HRIS account provisioning.

// roleNamer is implemented by the repository to resolve RBAC role names.
type roleNamer interface {
	RoleNames(ctx context.Context, ids []uuid.UUID) ([]string, error)
}

// mayGrantAdmin is true for Admin/Owner, holders of "rbac" edit, and calls with
// no signed-in actor (seeding, provisioning).
func mayGrantAdmin(ctx context.Context) bool {
	return actor.UserIDFrom(ctx) == uuid.Nil || actor.IsAdminOrOwner(ctx) || actor.CanEditModule(ctx, "rbac")
}

func isAdminName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "admin", "superadmin", "super_admin", "owner":
		return true
	}
	return false
}

func (uc *userUseCase) hasAdminRole(ctx context.Context, ids []uuid.UUID) (bool, error) {
	namer, ok := uc.repo.(roleNamer)
	if !ok || len(ids) == 0 {
		return false, nil
	}
	names, err := namer.RoleNames(ctx, ids)
	if err != nil {
		return false, apperrors.NewInternal(err, "Unable to verify the requested roles")
	}
	for _, n := range names {
		if isAdminName(n) {
			return true, nil
		}
	}
	return false, nil
}

func (uc *userUseCase) isAdminAccount(ctx context.Context, user *domain.User) (bool, error) {
	if isAdminName(string(user.Role)) {
		return true, nil
	}
	ids, err := uc.repo.GetRoleIDsByUserID(ctx, user.ID)
	if err != nil {
		return false, apperrors.NewInternal(err, "Unable to verify the account roles")
	}
	return uc.hasAdminRole(ctx, ids)
}

func errAdminOnly() error {
	return apperrors.NewForbidden("Hanya Admin atau Owner yang dapat memberikan akses Admin/Owner atau mengubah akun Administrator.")
}

func (uc *userUseCase) guardCreate(ctx context.Context, role domain.UserRole, roleIDs []uuid.UUID) error {
	if mayGrantAdmin(ctx) {
		return nil
	}
	admin, err := uc.hasAdminRole(ctx, roleIDs)
	if err != nil {
		return err
	}
	if admin || role != domain.RoleStaff {
		return errAdminOnly()
	}
	return nil
}

// guardChange covers edits to an existing account: sensitive is true when the
// request changes its account role or active state, or removes it.
func (uc *userUseCase) guardChange(ctx context.Context, user *domain.User, sensitive bool) error {
	if !sensitive || mayGrantAdmin(ctx) {
		return nil
	}
	admin, err := uc.isAdminAccount(ctx, user)
	if err != nil {
		return err
	}
	if admin {
		return errAdminOnly()
	}
	return nil
}

func (uc *userUseCase) guardAssign(ctx context.Context, user *domain.User, next []uuid.UUID) error {
	if mayGrantAdmin(ctx) {
		return nil
	}
	current, err := uc.repo.GetRoleIDsByUserID(ctx, user.ID)
	if err != nil {
		return apperrors.NewInternal(err, "Unable to verify the account roles")
	}
	if sameIDs(current, next) {
		return nil
	}
	if user.ID == actor.UserIDFrom(ctx) {
		return apperrors.NewForbidden("Anda tidak dapat mengubah role akun Anda sendiri.")
	}
	if err := uc.guardChange(ctx, user, true); err != nil {
		return err
	}
	admin, err := uc.hasAdminRole(ctx, next)
	if err != nil {
		return err
	}
	if admin {
		return errAdminOnly()
	}
	return nil
}

func sameIDs(a, b []uuid.UUID) bool {
	if len(a) != len(b) {
		return false
	}
	have := make(map[uuid.UUID]bool, len(a))
	for _, id := range a {
		have[id] = true
	}
	for _, id := range b {
		if !have[id] {
			return false
		}
	}
	return true
}
