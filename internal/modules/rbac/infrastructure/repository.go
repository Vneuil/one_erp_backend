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
