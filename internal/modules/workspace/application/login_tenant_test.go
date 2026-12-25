package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/workspace/domain"
	"github.com/google/uuid"
)

type loginRepo struct {
	domain.TenantRepository
	tenants   map[uuid.UUID]*domain.Tenant
	preferred *uuid.UUID
}

func (r *loginRepo) GetPreferred(context.Context, uuid.UUID) (*uuid.UUID, error) {
	return r.preferred, nil
}
func (r *loginRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Tenant, error) {
	return r.tenants[id], nil
}
func (r *loginRepo) GetDefault(context.Context) (*domain.Tenant, error) {
	for _, t := range r.tenants {
		if t.IsDefault {
			return t, nil
		}
	}
	return nil, nil
}

func TestLoginTenant(t *testing.T) {
	add := func(r *loginRepo, isDefault, active bool) uuid.UUID {
		tn := &domain.Tenant{IsDefault: isDefault, IsActive: active}
		tn.ID = uuid.New()
		r.tenants[tn.ID] = tn
		return tn.ID
	}
	repo := &loginRepo{tenants: map[uuid.UUID]*domain.Tenant{}}
	expect := func(step string, want *uuid.UUID) {
		t.Helper()
		got, err := LoginTenant(context.Background(), repo, uuid.New())
		if err != nil || (got == nil) != (want == nil) || (got != nil && *got != *want) {
			t.Fatalf("%s: got %v want %v (%v)", step, got, want, err)
		}
	}

	other := add(repo, false, true)
	expect("never chosen, no default", nil)
	def := add(repo, true, true)
	expect("company default", &def)
	repo.preferred = &other
	expect("last switched wins", &other)
	repo.tenants[other].IsActive = false
	expect("inactive choice falls back", &def)
}
