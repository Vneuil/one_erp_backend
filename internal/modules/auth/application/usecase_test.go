package application

import (
	"context"
	"strings"
	"testing"
	"time"

	authDomain "github.com/divinecoid/one-backend/internal/modules/auth/domain"
	companyDomain "github.com/divinecoid/one-backend/internal/modules/company/domain"
	rbacDomain "github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	tenantDomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
)

type stubUserRepo struct {
	users map[uuid.UUID]*userDomain.User
}

func (r *stubUserRepo) Create(_ context.Context, u *userDomain.User) error {
	if u.ID == uuid.Nil {
		u.ID = uuid.New()
	}
	cp := *u
	r.users[u.ID] = &cp
	return nil
}

func (r *stubUserRepo) GetByID(_ context.Context, id uuid.UUID) (*userDomain.User, error) {
	u, ok := r.users[id]
	if !ok {
		return nil, nil
	}
	cp := *u
	return &cp, nil
}

func (r *stubUserRepo) GetByEmail(_ context.Context, email string) (*userDomain.User, error) {
	for _, u := range r.users {
		if strings.EqualFold(u.Email, email) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *stubUserRepo) List(_ context.Context, _ types.PaginationQuery, companyID *uuid.UUID) ([]userDomain.User, int64, error) {
	out := make([]userDomain.User, 0, len(r.users))
	for _, u := range r.users {
		if companyID != nil && *companyID != uuid.Nil {
			if u.CompanyID == nil || *u.CompanyID != *companyID {
				continue
			}
		}
		out = append(out, *u)
	}
	return out, int64(len(out)), nil
}

func (r *stubUserRepo) Update(_ context.Context, u *userDomain.User) error {
	cp := *u
	r.users[u.ID] = &cp
	return nil
}

func (r *stubUserRepo) MarkHasLoggedIn(_ context.Context, id uuid.UUID) (bool, error) {
	u, ok := r.users[id]
	if !ok || u.HasLoggedIn {
		return false, nil
	}
	u.HasLoggedIn = true
	return true, nil
}

func (r *stubUserRepo) Delete(_ context.Context, id uuid.UUID) error {
	delete(r.users, id)
	return nil
}

func (r *stubUserRepo) ReplaceUserRoles(_ context.Context, userID uuid.UUID, roleIDs []uuid.UUID) error {
	if u, ok := r.users[userID]; ok {
		if len(roleIDs) > 0 {
			id := roleIDs[0]
			u.RoleID = &id
		} else {
			u.RoleID = nil
		}
	}
	return nil
}

func (r *stubUserRepo) GetRoleIDsByUserID(_ context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	if u, ok := r.users[userID]; ok && u.RoleID != nil && *u.RoleID != uuid.Nil {
		return []uuid.UUID{*u.RoleID}, nil
	}
	return []uuid.UUID{}, nil
}

func (r *stubUserRepo) GetRoleIDsByUserIDs(_ context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID)
	for _, id := range userIDs {
		if u, ok := r.users[id]; ok && u.RoleID != nil && *u.RoleID != uuid.Nil {
			out[id] = []uuid.UUID{*u.RoleID}
		}
	}
	return out, nil
}

type stubCompanyRepo struct {
	company *companyDomain.Company
}

func (r *stubCompanyRepo) Create(_ context.Context, _ *companyDomain.Company) error { return nil }
func (r *stubCompanyRepo) GetByID(_ context.Context, id uuid.UUID) (*companyDomain.Company, error) {
	if r.company != nil && r.company.ID == id {
		return r.company, nil
	}
	return nil, nil
}
func (r *stubCompanyRepo) GetByCode(_ context.Context, _ string) (*companyDomain.Company, error) {
	return nil, nil
}
func (r *stubCompanyRepo) List(_ context.Context, _ types.PaginationQuery) ([]companyDomain.Company, int64, error) {
	return nil, 0, nil
}
func (r *stubCompanyRepo) Update(_ context.Context, _ *companyDomain.Company) error { return nil }
func (r *stubCompanyRepo) Delete(_ context.Context, _ uuid.UUID) error              { return nil }

type stubMembershipRepo struct{}

func (stubMembershipRepo) Create(_ context.Context, _ *tenantDomain.CompanyMembership) error {
	return nil
}
func (stubMembershipRepo) GetByUserAndCompany(_ context.Context, _, _ uuid.UUID) (*tenantDomain.CompanyMembership, error) {
	return nil, nil
}
func (stubMembershipRepo) ListByUser(_ context.Context, _ uuid.UUID) ([]tenantDomain.CompanyMembership, error) {
	return nil, nil
}

type stubAuthRBACRepo struct {
	roles []*rbacDomain.Role
}

func (r *stubAuthRBACRepo) CreateRole(_ context.Context, _ *rbacDomain.Role) error { return nil }
func (r *stubAuthRBACRepo) UpdateRole(_ context.Context, _ *rbacDomain.Role) error { return nil }
func (r *stubAuthRBACRepo) GetRoleByID(_ context.Context, id uuid.UUID) (*rbacDomain.Role, error) {
	for _, role := range r.roles {
		if role.ID == id {
			cp := *role
			return &cp, nil
		}
	}
	return nil, nil
}
func (r *stubAuthRBACRepo) GetRoleByCompanyAndName(_ context.Context, companyID uuid.UUID, name string) (*rbacDomain.Role, error) {
	for _, role := range r.roles {
		if role.CompanyID == companyID && strings.EqualFold(role.Name, strings.TrimSpace(name)) {
			cp := *role
			return &cp, nil
		}
	}
	return nil, nil
}
func (r *stubAuthRBACRepo) ListRolesByCompany(_ context.Context, _ uuid.UUID) ([]rbacDomain.Role, error) {
	return nil, nil
}
func (r *stubAuthRBACRepo) DeleteRole(_ context.Context, _ uuid.UUID) error { return nil }
func (r *stubAuthRBACRepo) ReplacePermissions(_ context.Context, _ uuid.UUID, _ []rbacDomain.Permission) error {
	return nil
}
func (r *stubAuthRBACRepo) ListPermissionsByRole(_ context.Context, _ uuid.UUID) ([]rbacDomain.Permission, error) {
	return nil, nil
}
func (r *stubAuthRBACRepo) GetPermission(_ context.Context, _ uuid.UUID, _ string) (*rbacDomain.Permission, error) {
	return nil, nil
}
func (r *stubAuthRBACRepo) ListRolesByIDs(_ context.Context, ids []uuid.UUID) ([]rbacDomain.Role, error) {
	var out []rbacDomain.Role
	want := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	for _, role := range r.roles {
		if want[role.ID] {
			out = append(out, *role)
		}
	}
	return out, nil
}
func (r *stubAuthRBACRepo) ListPermissionsByRoleIDs(_ context.Context, _ []uuid.UUID) ([]rbacDomain.Permission, error) {
	return nil, nil
}
func (r *stubAuthRBACRepo) ListUserRoleIDs(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
	return []uuid.UUID{}, nil
}

func (r *stubAuthRBACRepo) ListActiveUsersByCompany(_ context.Context, _ uuid.UUID) ([]rbacDomain.CompanyUserAccessRow, error) {
	return nil, nil
}

func (r *stubAuthRBACRepo) ListUserRoleIDsByUserIDs(_ context.Context, _ []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	return map[uuid.UUID][]uuid.UUID{}, nil
}

type stubResetRepo struct{}

func (stubResetRepo) Create(_ context.Context, _ *authDomain.PasswordResetToken) error { return nil }
func (stubResetRepo) GetByTokenHash(_ context.Context, _ string) (*authDomain.PasswordResetToken, error) {
	return nil, nil
}
func (stubResetRepo) InvalidateActiveForUser(_ context.Context, _ uuid.UUID, _ time.Time) error {
	return nil
}
func (stubResetRepo) MarkUsed(_ context.Context, _ uuid.UUID, _ time.Time) error { return nil }

func TestLoginFirstLoginAndJobDescription(t *testing.T) {
	ctx := context.Background()
	companyID := uuid.New()
	customRoleID := uuid.New()
	staffRoleID := uuid.New()

	passHash, err := utils.HashPassword("Secret123!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	userWithRoleID := &userDomain.User{
		BaseEntity:   types.BaseEntity{ID: uuid.New()},
		CompanyID:    &companyID,
		Name:         "Custom Role User",
		Email:        "custom@company.com",
		PasswordHash: passHash,
		Role:         userDomain.RoleStaff,
		RoleID:       &customRoleID,
		IsActive:     true,
		HasLoggedIn:  false,
	}

	userFallbackRole := &userDomain.User{
		BaseEntity:   types.BaseEntity{ID: uuid.New()},
		CompanyID:    &companyID,
		Name:         "Legacy Staff User",
		Email:        "staff@company.com",
		PasswordHash: passHash,
		Role:         userDomain.RoleStaff,
		RoleID:       nil,
		IsActive:     true,
		HasLoggedIn:  false,
	}

	userRepo := &stubUserRepo{
		users: map[uuid.UUID]*userDomain.User{
			userWithRoleID.ID:   userWithRoleID,
			userFallbackRole.ID: userFallbackRole,
		},
	}

	rbacRepo := &stubAuthRBACRepo{
		roles: []*rbacDomain.Role{
			{
				BaseEntity:     types.BaseEntity{ID: customRoleID},
				CompanyID:      companyID,
				Name:           "Sales Executive",
				JobDescription: "Menangani prospek dan penawaran penjualan.",
			},
			{
				BaseEntity:     types.BaseEntity{ID: staffRoleID},
				CompanyID:      companyID,
				Name:           "Staff",
				JobDescription: "Job description bawaan Staff.",
			},
		},
	}

	compRepo := &stubCompanyRepo{
		company: &companyDomain.Company{
			BaseEntity: types.BaseEntity{ID: companyID},
			Code:       "TEST",
			Name:       "Test Corp",
			Currency:   "IDR",
		},
	}

	uc := NewAuthUseCase(
		userRepo,
		compRepo,
		stubMembershipRepo{},
		rbacRepo,
		stubResetRepo{},
		nil,
		"http://localhost:3001",
		"jwt-secret",
		time.Hour,
	)

	// First login for user with RoleID
	res1, err := uc.Login(ctx, LoginDTO{Email: "custom@company.com", Password: "Secret123!"})
	if err != nil {
		t.Fatalf("first login failed: %v", err)
	}
	if !res1.IsFirstLogin {
		t.Fatalf("expected IsFirstLogin=true on first login")
	}
	if !res1.User.HasLoggedIn {
		t.Fatalf("expected User.HasLoggedIn=true after first login")
	}
	if res1.JobDescription == nil || res1.JobDescription.RoleName != "Sales Executive" || res1.JobDescription.JobDescription != "Menangani prospek dan penawaran penjualan." {
		t.Fatalf("unexpected JobDescription on first login: %+v", res1.JobDescription)
	}

	// Second login for same user should return IsFirstLogin=false
	res2, err := uc.Login(ctx, LoginDTO{Email: "custom@company.com", Password: "Secret123!"})
	if err != nil {
		t.Fatalf("second login failed: %v", err)
	}
	if res2.IsFirstLogin {
		t.Fatalf("expected IsFirstLogin=false on second login")
	}
	if !res2.User.HasLoggedIn {
		t.Fatalf("expected User.HasLoggedIn=true on second login")
	}

	// User without RoleID falls back to company role matching user.Role ("staff" -> "Staff")
	resFallback, err := uc.Login(ctx, LoginDTO{Email: "staff@company.com", Password: "Secret123!"})
	if err != nil {
		t.Fatalf("fallback login failed: %v", err)
	}
	if !resFallback.IsFirstLogin {
		t.Fatalf("expected IsFirstLogin=true on fallback user's first login")
	}
	if resFallback.JobDescription == nil || resFallback.JobDescription.RoleName != "Staff" || resFallback.JobDescription.JobDescription != "Job description bawaan Staff." {
		t.Fatalf("unexpected fallback JobDescription: %+v", resFallback.JobDescription)
	}
}
