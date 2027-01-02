package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type userRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) domain.UserRepository {
	return &userRepository{db: db}
}

func (r *userRepository) Create(ctx context.Context, user *domain.User) error {
	return r.db.WithContext(ctx).Create(user).Error
}

func (r *userRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	var user domain.User
	err := r.db.WithContext(ctx).First(&user, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	var user domain.User
	err := r.db.WithContext(ctx).First(&user, "email = ?", email).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &user, nil
}

func (r *userRepository) List(ctx context.Context, query types.PaginationQuery, companyID *uuid.UUID) ([]domain.User, int64, error) {
	var users []domain.User
	var total int64

	dbQuery := r.db.WithContext(ctx).Model(&domain.User{})

	if companyID != nil {
		dbQuery = dbQuery.Where("company_id = ?", companyID)
	}

	if query.Search != "" {
		searchParam := "%" + query.Search + "%"
		dbQuery = dbQuery.Where("name ILIKE ? OR email ILIKE ?", searchParam, searchParam)
	}

	if err := dbQuery.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	sortBy := "created_at"
	allowedSorts := map[string]bool{
		"name":       true,
		"email":      true,
		"role":       true,
		"created_at": true,
	}
	if allowedSorts[query.SortBy] {
		sortBy = query.SortBy
	}

	orderClause := fmt.Sprintf("%s %s", sortBy, query.SortDir)

	err := dbQuery.Order(orderClause).
		Offset(query.Offset()).
		Limit(query.PerPage).
		Find(&users).Error

	if err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

func (r *userRepository) Update(ctx context.Context, user *domain.User) error {
	if err := ensureOwnerAccountChangeAllowed(ctx, r.db.WithContext(ctx), user); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Save(user).Error
}

func (r *userRepository) MarkHasLoggedIn(ctx context.Context, id uuid.UUID) (bool, error) {
	res := r.db.WithContext(ctx).
		Model(&domain.User{}).
		Where("id = ? AND has_logged_in = ?", id, false).
		Update("has_logged_in", true)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (r *userRepository) Delete(ctx context.Context, id uuid.UUID) error {
	gone := &domain.User{}
	gone.ID, gone.DeletedAt = id, gorm.DeletedAt{Valid: true}
	if err := ensureOwnerAccountChangeAllowed(ctx, r.db.WithContext(ctx), gone); err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("user_id = ?", id).Delete(&domain.UserRoleAssignment{}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.User{}, "id = ?", id).Error
	})
}

func (r *userRepository) ReplaceUserRoles(ctx context.Context, userID uuid.UUID, roleIDs []uuid.UUID) error {
	seen := make(map[uuid.UUID]bool, len(roleIDs))
	unique := make([]uuid.UUID, 0, len(roleIDs))
	for _, rid := range roleIDs {
		if rid == uuid.Nil || seen[rid] {
			continue
		}
		seen[rid] = true
		unique = append(unique, rid)
	}

	if err := ensureOwnerRoleChangeAllowed(ctx, r.db.WithContext(ctx), userID, unique); err != nil {
		return err
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Hard-delete to avoid unique index conflicts when re-assigning a previously removed role.
		if err := tx.Unscoped().Where("user_id = ?", userID).Delete(&domain.UserRoleAssignment{}).Error; err != nil {
			return err
		}
		if len(unique) > 0 {
			rows := make([]domain.UserRoleAssignment, 0, len(unique))
			for _, rid := range unique {
				rows = append(rows, domain.UserRoleAssignment{
					UserID: userID,
					RoleID: rid,
				})
			}
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}
		var primary *uuid.UUID
		if len(unique) > 0 {
			id := unique[0]
			primary = &id
		}
		return tx.Model(&domain.User{}).Where("id = ?", userID).Update("role_id", primary).Error
	})
}

func (r *userRepository) GetRoleIDsByUserID(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	var rows []domain.UserRoleAssignment
	if err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("created_at asc").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		out := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			if row.RoleID != uuid.Nil {
				out = append(out, row.RoleID)
			}
		}
		return out, nil
	}
	// Fallback to legacy users.role_id if user_roles has no entry yet.
	var user domain.User
	if err := r.db.WithContext(ctx).Select("role_id").First(&user, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return []uuid.UUID{}, nil
		}
		return nil, err
	}
	if user.RoleID != nil && *user.RoleID != uuid.Nil {
		return []uuid.UUID{*user.RoleID}, nil
	}
	return []uuid.UUID{}, nil
}

func (r *userRepository) GetRoleIDsByUserIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []domain.UserRoleAssignment
	if err := r.db.WithContext(ctx).
		Where("user_id IN ?", userIDs).
		Order("created_at asc").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.RoleID != uuid.Nil {
			out[row.UserID] = append(out[row.UserID], row.RoleID)
		}
	}
	return out, nil
}

// RoleNames returns the names of the given RBAC roles.
func (r *userRepository) RoleNames(ctx context.Context, ids []uuid.UUID) ([]string, error) {
	var names []string
	err := r.db.WithContext(ctx).Table("roles").
		Where("id IN ? AND deleted_at IS NULL", ids).
		Pluck("name", &names).Error
	return names, err
}
