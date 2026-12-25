package application

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/workspace/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
)

type TenantUseCase interface {
	ListTenants(ctx context.Context) ([]TenantResponseDTO, error)
	CreateTenant(ctx context.Context, dto CreateTenantDTO) (*TenantResponseDTO, error)
	SetDefaultTenant(ctx context.Context, tenantID uuid.UUID) (*TenantResponseDTO, error)
	SwitchTenant(ctx context.Context, claims *utils.JWTClaims, tenantID uuid.UUID) (*SwitchTenantResultDTO, error)
}

type tenantUseCase struct {
	repo      domain.TenantRepository
	jwtSecret string
	jwtExpiry time.Duration
}

func NewTenantUseCase(repo domain.TenantRepository, jwtSecret string, jwtExpiry time.Duration) TenantUseCase {
	return &tenantUseCase{repo: repo, jwtSecret: jwtSecret, jwtExpiry: jwtExpiry}
}

func toTenantResponse(t *domain.Tenant) TenantResponseDTO {
	return TenantResponseDTO{
		ID: t.ID, Name: t.Name, Code: t.Code, IsActive: t.IsActive, IsDefault: t.IsDefault, CreatedAt: t.CreatedAt,
	}
}

func (uc *tenantUseCase) ListTenants(ctx context.Context) ([]TenantResponseDTO, error) {
	tenants, err := uc.repo.List(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list tenants")
	}
	dtos := make([]TenantResponseDTO, len(tenants))
	for i := range tenants {
		dtos[i] = toTenantResponse(&tenants[i])
	}
	return dtos, nil
}

func (uc *tenantUseCase) CreateTenant(ctx context.Context, dto CreateTenantDTO) (*TenantResponseDTO, error) {
	name := strings.TrimSpace(dto.Name)
	code := strings.ToUpper(strings.TrimSpace(dto.Code))
	if name == "" || code == "" {
		return nil, apperrors.NewBadRequest("Tenant name and code are required")
	}

	t := &domain.Tenant{Name: name, Code: code, IsActive: true}
	if err := uc.repo.Create(ctx, t); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create tenant")
	}
	resp := toTenantResponse(t)
	return &resp, nil
}

// SwitchTenant mints a new JWT scoped to the given tenant (within the same
// company the caller is already authenticated against), mirroring how
// auth.SwitchCompany reissues a token scoped to a different company.
func (uc *tenantUseCase) SwitchTenant(ctx context.Context, claims *utils.JWTClaims, tenantID uuid.UUID) (*SwitchTenantResultDTO, error) {
	t, err := uc.repo.GetByID(ctx, tenantID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load tenant")
	}
	if t == nil || !t.IsActive {
		return nil, apperrors.NewNotFound("Tenant not found")
	}

	token, err := utils.GenerateJWTWithTenant(claims.UserID, claims.CompanyID, &t.ID, claims.Email, claims.Role, utils.TokenTypeUser, uc.jwtSecret, uc.jwtExpiry)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate authentication token")
	}

	// Remembering the choice is a convenience: failing to must not block the switch.
	if err := uc.repo.SetPreferred(ctx, claims.UserID, t.ID); err != nil {
		slog.Warn("failed to remember tenant", "userId", claims.UserID, "error", err)
	}

	return &SwitchTenantResultDTO{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int64(uc.jwtExpiry.Seconds()),
		Tenant:      toTenantResponse(t),
	}, nil
}

func (uc *tenantUseCase) SetDefaultTenant(ctx context.Context, tenantID uuid.UUID) (*TenantResponseDTO, error) {
	t, err := uc.repo.GetByID(ctx, tenantID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load tenant")
	}
	if t == nil || !t.IsActive {
		return nil, apperrors.NewNotFound("Tenant not found")
	}
	if err := uc.repo.SetDefault(ctx, t.ID); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to set the default tenant")
	}
	t.IsDefault = true
	resp := toTenantResponse(t)
	return &resp, nil
}

// LoginTenant picks the Tenant a new session starts in: the one the user last
// switched to, else the company default. nil means none, which shows all data -
// so a company that never chose either keeps seeing rows saved without a Tenant.
func LoginTenant(ctx context.Context, repo domain.TenantRepository, userID uuid.UUID) (*uuid.UUID, error) {
	preferred, err := repo.GetPreferred(ctx, userID)
	if err != nil {
		return nil, err
	}
	if preferred != nil {
		t, err := repo.GetByID(ctx, *preferred)
		if err != nil {
			return nil, err
		}
		if t != nil && t.IsActive {
			return &t.ID, nil
		}
	}
	t, err := repo.GetDefault(ctx)
	if err != nil || t == nil || !t.IsActive {
		return nil, err
	}
	return &t.ID, nil
}
