package infrastructure

import (
	"context"
	"errors"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type rbacRepository struct {
	db *gorm.DB
}

func NewRBACRepository(db *gorm.DB) domain.RBACRepository {
	return &rbacRepository{db: db}
}

func (r *rbacRepository) CreateRole(ctx context.Context, role *domain.Role) error {
	return r.db.WithContext(ctx).Create(role).Error
}

func (r *rbacRepository) UpdateRole(ctx context.Context, role *domain.Role) error {
	return r.db.WithContext(ctx).Save(role).Error
}

func (r *rbacRepository) GetRoleByID(ctx context.Context, id uuid.UUID) (*domain.Role, error) {
	var role domain.Role
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&role).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (r *rbacRepository) ListRolesByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.Role, error) {
	if len(ids) == 0 {
		return []domain.Role{}, nil
	}
	var roles []domain.Role
	err := r.db.WithContext(ctx).Where("id IN ?", ids).Find(&roles).Error
	return roles, err
}

func (r *rbacRepository) GetRoleByCompanyAndName(ctx context.Context, companyID uuid.UUID, name string) (*domain.Role, error) {
	var role domain.Role
	err := r.db.WithContext(ctx).
		Where("company_id = ? AND LOWER(name) = LOWER(?)", companyID, strings.TrimSpace(name)).
		First(&role).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (r *rbacRepository) ListRolesByCompany(ctx context.Context, companyID uuid.UUID) ([]domain.Role, error) {
	var roles []domain.Role
	err := r.db.WithContext(ctx).Where("company_id = ?", companyID).Order("is_system desc, name asc").Find(&roles).Error
	return roles, err
}

func (r *rbacRepository) DeleteRole(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("role_id = ?", id).Delete(&domain.Permission{}).Error; err != nil {
			return err
		}
		if tx.Migrator().HasTable("user_roles") {
			// Find users who had this role before deleting join rows so we can update users.role_id.
			var affectedUserIDs []uuid.UUID
			_ = tx.Table("user_roles").Where("role_id = ?", id).Pluck("user_id", &affectedUserIDs).Error
			if err := tx.Table("user_roles").Where("role_id = ?", id).Delete(map[string]any{}).Error; err != nil {
				return err
			}
			// Also include users whose legacy users.role_id equals id.
			var legacyAffected []uuid.UUID
			_ = tx.Table("users").Where("role_id = ?", id).Pluck("id", &legacyAffected).Error
			seen := make(map[uuid.UUID]bool, len(affectedUserIDs)+len(legacyAffected))
			for _, uid := range append(affectedUserIDs, legacyAffected...) {
				if uid == uuid.Nil || seen[uid] {
					continue
				}
				seen[uid] = true
				var nextRoleID uuid.UUID
				err := tx.Table("user_roles").
					Select("role_id").
					Where("user_id = ? AND deleted_at IS NULL", uid).
					Order("created_at asc").
					Limit(1).
					Scan(&nextRoleID).Error
				var primary *uuid.UUID
				if err == nil && nextRoleID != uuid.Nil {
					tmp := nextRoleID
					primary = &tmp
				}
				if err := tx.Table("users").Where("id = ? AND role_id = ?", uid, id).Update("role_id", primary).Error; err != nil {
					return err
				}
			}
		} else {
			_ = tx.Table("users").Where("role_id = ?", id).Update("role_id", nil).Error
		}
		return tx.Delete(&domain.Role{}, id).Error
	})
}

func (r *rbacRepository) ReplacePermissions(ctx context.Context, roleID uuid.UUID, perms []domain.Permission) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("role_id = ?", roleID).Delete(&domain.Permission{}).Error; err != nil {
			return err
		}
		if len(perms) == 0 {
			return nil
		}
		seen := make(map[string]bool)
		uniquePerms := make([]domain.Permission, 0, len(perms))
		for _, p := range perms {
			if p.Module == "" || seen[p.Module] {
				continue
			}
			seen[p.Module] = true
			p.ID = uuid.Nil
			p.RoleID = roleID
			uniquePerms = append(uniquePerms, p)
		}
		if len(uniquePerms) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "role_id"}, {Name: "module"}},
			DoUpdates: clause.AssignmentColumns([]string{"can_view", "can_create", "can_edit", "can_delete", "can_submit", "can_manage", "can_approve", "can_view_prices", "can_edit_prices", "updated_at", "deleted_at"}),
		}).Create(&uniquePerms).Error
	})
}

func (r *rbacRepository) ListPermissionsByRole(ctx context.Context, roleID uuid.UUID) ([]domain.Permission, error) {
	var perms []domain.Permission
	err := r.db.WithContext(ctx).Where("role_id = ?", roleID).Order("module asc").Find(&perms).Error
	return perms, err
}

func (r *rbacRepository) ListPermissionsByRoleIDs(ctx context.Context, roleIDs []uuid.UUID) ([]domain.Permission, error) {
	if len(roleIDs) == 0 {
		return []domain.Permission{}, nil
	}
	var perms []domain.Permission
	err := r.db.WithContext(ctx).Where("role_id IN ?", roleIDs).Order("module asc").Find(&perms).Error
	return perms, err
}

func (r *rbacRepository) GetPermission(ctx context.Context, roleID uuid.UUID, module string) (*domain.Permission, error) {
	var perm domain.Permission
	err := r.db.WithContext(ctx).Where("role_id = ? AND module = ?", roleID, module).First(&perm).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &perm, nil
}

func (r *rbacRepository) ListUserRoleIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	if userID == uuid.Nil {
		return []uuid.UUID{}, nil
	}
	if r.db.Migrator().HasTable("user_roles") {
		var ids []uuid.UUID
		if err := r.db.WithContext(ctx).
			Table("user_roles").
			Where("user_id = ? AND deleted_at IS NULL", userID).
			Order("created_at asc").
			Pluck("role_id", &ids).Error; err == nil && len(ids) > 0 {
			return ids, nil
		}
	}
	var row struct {
		RoleID *uuid.UUID
	}
	if err := r.db.WithContext(ctx).
		Table("users").
		Select("role_id").
		Where("id = ? AND deleted_at IS NULL", userID).
		Scan(&row).Error; err != nil {
		return nil, err
	}
	if row.RoleID != nil && *row.RoleID != uuid.Nil {
		return []uuid.UUID{*row.RoleID}, nil
	}
	return []uuid.UUID{}, nil
}

func (r *rbacRepository) ListActiveUsersByCompany(ctx context.Context, companyID uuid.UUID) ([]domain.CompanyUserAccessRow, error) {
	var rows []domain.CompanyUserAccessRow
	err := r.db.WithContext(ctx).
		Table("users").
		Select("id, name, email, role, role_id").
		Where("company_id = ? AND is_active = ? AND deleted_at IS NULL", companyID, true).
		Order("LOWER(name) ASC, name ASC").
		Scan(&rows).Error
	return rows, err
}

func (r *rbacRepository) ListUserRoleIDsByUserIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID)
	if len(userIDs) == 0 || !r.db.Migrator().HasTable("user_roles") {
		return out, nil
	}
	var rows []struct {
		UserID uuid.UUID
		RoleID uuid.UUID
	}
	if err := r.db.WithContext(ctx).
		Table("user_roles").
		Select("user_id, role_id").
		Where("user_id IN ? AND deleted_at IS NULL", userIDs).
		Order("created_at asc").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.RoleID != uuid.Nil {
			out[row.UserID] = append(out[row.UserID], row.RoleID)
		}
	}
	return out, nil
}
