package infrastructure

import (
	"context"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// The Owner role can read every employee's private todos, so once a company has
// an Owner only an Owner may hand the role out, take it away, or change the
// sign-in identity of an account holding it. The first Owner is assigned by
// whoever may already assign roles.

type ownerRoleRow struct {
	ID        uuid.UUID
	CompanyID uuid.UUID
}

// ownerRoles lists the roles named "owner" among roleIDs (or all held by userID
// when roleIDs is nil).
func ownerRoles(db *gorm.DB, userID uuid.UUID, roleIDs []uuid.UUID) ([]ownerRoleRow, error) {
	var rows []ownerRoleRow
	q := db.Table("roles").Select("roles.id, roles.company_id").
		Where("LOWER(TRIM(roles.name)) = ? AND roles.deleted_at IS NULL", "owner")
	if roleIDs != nil {
		if len(roleIDs) == 0 {
			return rows, nil
		}
		q = q.Where("roles.id IN ?", roleIDs)
	} else {
		q = q.Where("roles.id IN (SELECT role_id FROM user_roles WHERE user_id = ? AND deleted_at IS NULL)", userID)
	}
	return rows, q.Scan(&rows).Error
}

// companyOwnerCheck reports whether the company has any Owner, and whether
// actorID is one of them.
func companyOwnerCheck(db *gorm.DB, companyID, actorID uuid.UUID) (exists, actorIsOwner bool, err error) {
	var holders []uuid.UUID
	err = db.Table("user_roles").
		Joins("JOIN roles ON roles.id = user_roles.role_id AND roles.deleted_at IS NULL").
		Joins("JOIN users ON users.id = user_roles.user_id AND users.deleted_at IS NULL AND users.is_active").
		Where("roles.company_id = ? AND LOWER(TRIM(roles.name)) = ? AND user_roles.deleted_at IS NULL", companyID, "owner").
		Pluck("user_roles.user_id", &holders).Error
	for _, h := range holders {
		if h == actorID {
			actorIsOwner = true
		}
	}
	return len(holders) > 0, actorIsOwner, err
}

func ensureOwnerRoleChangeAllowed(ctx context.Context, db *gorm.DB, userID uuid.UUID, newRoleIDs []uuid.UUID) error {
	if !db.Migrator().HasTable("roles") {
		return nil
	}
	current, err := ownerRoles(db, userID, nil)
	if err != nil {
		return err
	}
	if newRoleIDs == nil {
		newRoleIDs = []uuid.UUID{}
	}
	next, err := ownerRoles(db, userID, newRoleIDs)
	if err != nil {
		return err
	}
	changed := map[uuid.UUID]int{}
	company := map[uuid.UUID]uuid.UUID{}
	for _, r := range current {
		changed[r.ID]--
		company[r.ID] = r.CompanyID
	}
	for _, r := range next {
		changed[r.ID]++
		company[r.ID] = r.CompanyID
	}
	for id, delta := range changed {
		if delta == 0 {
			continue
		}
		exists, isOwner, err := companyOwnerCheck(db, company[id], actor.UserIDFrom(ctx))
		if err != nil {
			return err
		}
		if exists && !isOwner {
			return apperrors.NewForbidden("Hanya Owner yang dapat memberikan atau mencabut role Owner.")
		}
	}
	return nil
}

// ensureOwnerAccountChangeAllowed blocks someone else (not an Owner) from taking
// over or disabling an Owner's account. Requests with no signed-in actor (login,
// password reset by email) are left alone.
func ensureOwnerAccountChangeAllowed(ctx context.Context, db *gorm.DB, next *domain.User) error {
	actorID := actor.UserIDFrom(ctx)
	if next == nil || actorID == uuid.Nil || actorID == next.ID || !db.Migrator().HasTable("roles") {
		return nil
	}
	roles, err := ownerRoles(db, next.ID, nil)
	if err != nil || len(roles) == 0 {
		return err
	}
	if next.DeletedAt.Valid == false {
		var old domain.User
		if err := db.Where("id = ?", next.ID).First(&old).Error; err != nil {
			return err
		}
		if strings.EqualFold(old.Email, next.Email) && old.PasswordHash == next.PasswordHash &&
			old.IsActive == next.IsActive && old.Role == next.Role {
			return nil
		}
	}
	for _, r := range roles {
		_, isOwner, err := companyOwnerCheck(db, r.CompanyID, actorID)
		if err != nil {
			return err
		}
		if !isOwner {
			return apperrors.NewForbidden("Akun Owner hanya dapat diubah oleh Owner atau pemilik akun itu sendiri.")
		}
	}
	return nil
}
