package infrastructure

import (
	"context"
	"strings"

	hrmDomain "github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"github.com/divinecoid/one-backend/internal/modules/todo/application"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// directory answers "who is who" from the control-plane database (accounts and
// roles) and the company's own database (reporting lines).
type directory struct{ control, tenant *gorm.DB }

func NewDirectory(control, tenant *gorm.DB) application.Directory {
	return &directory{control: control, tenant: tenant}
}

func (d *directory) Members(ctx context.Context, companyID uuid.UUID) ([]application.Person, error) {
	var out []application.Person
	err := d.control.WithContext(ctx).Table("users").Select("users.id, users.name, users.email").
		Where(`users.deleted_at IS NULL AND users.is_active AND (users.company_id = ? OR users.id IN (
			SELECT user_id FROM company_users WHERE company_id = ? AND status = 'active' AND deleted_at IS NULL))`,
			companyID, companyID).
		Order("LOWER(users.name)").Scan(&out).Error
	return out, err
}

// People includes deactivated accounts, so old todos still show a name.
func (d *directory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]application.Person, error) {
	out := map[uuid.UUID]application.Person{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []application.Person
	if err := d.control.WithContext(ctx).Table("users").Select("id, name, email").Where("id IN ?", ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, p := range rows {
		out[p.ID] = p
	}
	return out, nil
}

func (d *directory) IsOwner(ctx context.Context, companyID, userID uuid.UUID) (bool, error) {
	var n int64
	err := d.control.WithContext(ctx).Table("roles").
		Where("roles.company_id = ? AND LOWER(TRIM(roles.name)) = 'owner' AND roles.deleted_at IS NULL", companyID).
		Where(`roles.id IN (SELECT role_id FROM user_roles WHERE user_id = ? AND deleted_at IS NULL)`, userID).
		Count(&n).Error
	return n > 0, err
}

// DirectReports lists the accounts of employees whose HR record names userID's
// employee record as manager.
func (d *directory) DirectReports(ctx context.Context, companyID, userID uuid.UUID) ([]application.Person, error) {
	members, err := d.Members(ctx, companyID)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]application.Person{}
	byEmail := map[string]application.Person{}
	for _, m := range members {
		byID[m.ID] = m
		byEmail[strings.ToLower(m.Email)] = m
	}
	me, ok := byID[userID]
	if !ok {
		return nil, nil
	}
	var mine []uuid.UUID
	if err := d.tenant.WithContext(ctx).Model(&hrmDomain.Employee{}).
		Where("user_id = ? OR (user_id IS NULL AND LOWER(email) = ?)", userID, strings.ToLower(me.Email)).
		Pluck("id", &mine).Error; err != nil || len(mine) == 0 {
		return nil, err
	}
	var reports []hrmDomain.Employee
	if err := d.tenant.WithContext(ctx).Select("user_id", "email").Where("manager_id IN ?", mine).Find(&reports).Error; err != nil {
		return nil, err
	}
	var out []application.Person
	seen := map[uuid.UUID]bool{userID: true}
	for _, e := range reports {
		var p application.Person
		var found bool
		if e.UserID != nil {
			p, found = byID[*e.UserID]
		} else if e.Email != "" {
			p, found = byEmail[strings.ToLower(e.Email)]
		}
		if found && !seen[p.ID] {
			seen[p.ID] = true
			out = append(out, p)
		}
	}
	return out, nil
}
