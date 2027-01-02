package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

// guardRepo implements only what the guarded calls touch.
type guardRepo struct {
	domain.UserRepository
	users  map[uuid.UUID]*domain.User
	roles  map[uuid.UUID][]uuid.UUID
	names  map[uuid.UUID]string
	writes int
}

func (r *guardRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	if u := r.users[id]; u != nil {
		c := *u
		return &c, nil
	}
	return nil, nil
}
func (r *guardRepo) GetByEmail(context.Context, string) (*domain.User, error) { return nil, nil }
func (r *guardRepo) Create(context.Context, *domain.User) error               { r.writes++; return nil }
func (r *guardRepo) Update(context.Context, *domain.User) error               { r.writes++; return nil }
func (r *guardRepo) Delete(context.Context, uuid.UUID) error                  { r.writes++; return nil }
func (r *guardRepo) ReplaceUserRoles(context.Context, uuid.UUID, []uuid.UUID) error {
	r.writes++
	return nil
}
func (r *guardRepo) GetRoleIDsByUserID(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	return r.roles[id], nil
}
func (r *guardRepo) RoleNames(_ context.Context, ids []uuid.UUID) ([]string, error) {
	var out []string
	for _, id := range ids {
		out = append(out, r.names[id])
	}
	return out, nil
}

func TestOnlyAdminOrOwnerGrantsOrTouchesAdmin(t *testing.T) {
	me, boss, staff := uuid.New(), uuid.New(), uuid.New()
	adminRole, qcRole := uuid.New(), uuid.New()
	newRepo := func() *guardRepo {
		mk := func(id uuid.UUID, role domain.UserRole) *domain.User {
			u := &domain.User{Name: "x", Role: role, IsActive: true}
			u.ID = id
			return u
		}
		return &guardRepo{
			users: map[uuid.UUID]*domain.User{me: mk(me, "staff"), boss: mk(boss, "admin"), staff: mk(staff, "staff")},
			roles: map[uuid.UUID][]uuid.UUID{},
			names: map[uuid.UUID]string{adminRole: "Admin", qcRole: "QC Staff"},
		}
	}
	// HR-like caller: may manage users, is not Admin/Owner.
	hr := actor.WithRoles(actor.WithUserID(context.Background(), me), []string{"staff", "HR"})
	admin := actor.WithRoles(actor.WithUserID(context.Background(), me), []string{"admin"})
	adminR, inactive := domain.UserRole("admin"), false
	ids := func(v ...uuid.UUID) *[]uuid.UUID { return &v }
	newUser := CreateUserDTO{Name: "n", Email: "n@x.test", Password: "secret123"}

	cases := map[string]func(UserUseCase, context.Context) error{
		"create admin account": func(uc UserUseCase, ctx context.Context) error {
			d := newUser
			d.Role = "admin"
			_, err := uc.Create(ctx, d)
			return err
		},
		"create with Admin role": func(uc UserUseCase, ctx context.Context) error {
			d := newUser
			d.RoleIDs = []uuid.UUID{qcRole, adminRole}
			_, err := uc.Create(ctx, d)
			return err
		},
		"promote to admin": func(uc UserUseCase, ctx context.Context) error {
			_, err := uc.Update(ctx, staff, UpdateUserDTO{Role: &adminR})
			return err
		},
		"give someone Admin role": func(uc UserUseCase, ctx context.Context) error {
			_, err := uc.AssignRole(ctx, staff, AssignRoleDTO{RoleIDs: ids(adminRole)})
			return err
		},
		"change own roles": func(uc UserUseCase, ctx context.Context) error {
			_, err := uc.AssignRole(ctx, me, AssignRoleDTO{RoleIDs: ids(qcRole)})
			return err
		},
		"deactivate admin": func(uc UserUseCase, ctx context.Context) error {
			_, err := uc.Update(ctx, boss, UpdateUserDTO{IsActive: &inactive})
			return err
		},
		"delete admin": func(uc UserUseCase, ctx context.Context) error { return uc.Delete(ctx, boss) },
	}
	for name, run := range cases {
		r := newRepo()
		if err := run(NewUserUseCase(r), hr); err == nil || r.writes != 0 {
			t.Errorf("%s as HR: want refusal without writes, got err=%v writes=%d", name, err, r.writes)
		}
		r = newRepo()
		if err := run(NewUserUseCase(r), admin); err != nil {
			t.Errorf("%s as admin: %v", name, err)
		}
	}

	// Ordinary user management stays open.
	r := newRepo()
	if _, err := NewUserUseCase(r).Create(hr, newUser); err != nil {
		t.Errorf("create staff as HR: %v", err)
	}
	if _, err := NewUserUseCase(r).AssignRole(hr, staff, AssignRoleDTO{RoleIDs: ids(qcRole)}); err != nil {
		t.Errorf("give staff a normal role as HR: %v", err)
	}
}
