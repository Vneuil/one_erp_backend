package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/rbac/application"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type stubRBACUseCase struct{}

func (stubRBACUseCase) ListRoles(_ context.Context, _ uuid.UUID) ([]application.RoleResponseDTO, error) {
	return nil, nil
}
func (stubRBACUseCase) CreateRole(_ context.Context, _ uuid.UUID, dto application.CreateRoleDTO) (*application.RoleResponseDTO, error) {
	return &application.RoleResponseDTO{
		ID:             uuid.New(),
		Name:           dto.Name,
		Description:    dto.Description,
		JobDescription: dto.JobDescription,
	}, nil
}
func (stubRBACUseCase) UpdateRole(_ context.Context, _ uuid.UUID, id uuid.UUID, dto application.UpdateRoleDTO) (*application.RoleResponseDTO, error) {
	return &application.RoleResponseDTO{
		ID:             id,
		Name:           "Updated",
		JobDescription: dto.JobDescription,
	}, nil
}
func (stubRBACUseCase) DeleteRole(_ context.Context, _ uuid.UUID) error { return nil }
func (stubRBACUseCase) GetRoleWithPermissions(_ context.Context, _ uuid.UUID) (*application.RoleWithPermissionsDTO, error) {
	return nil, nil
}
func (stubRBACUseCase) SetPermissions(_ context.Context, _ uuid.UUID, _ application.SetPermissionsDTO) ([]application.PermissionDTO, error) {
	return nil, nil
}
func (stubRBACUseCase) GetUserEffectivePermissions(_ context.Context, _ uuid.UUID, _ string) (*application.MyPermissionsResponseDTO, error) {
	return &application.MyPermissionsResponseDTO{IsFullAccess: true}, nil
}
func (stubRBACUseCase) GetCompanyMenuAccess(_ context.Context, _ uuid.UUID) (*application.CompanyMenuAccessResponseDTO, error) {
	return &application.CompanyMenuAccessResponseDTO{Users: []application.UserMenuAccessDTO{}}, nil
}
func (stubRBACUseCase) AvailableModules() []string { return nil }

func TestRoleMutationDynamicRBACAuthorization(t *testing.T) {
	secret := "test-secret-key"
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			if ae, ok := err.(*apperrors.AppError); ok {
				return c.Status(ae.StatusCode).JSON(fiber.Map{"error": ae.Message})
			}
			return c.SendStatus(fiber.StatusInternalServerError)
		},
	})
	v1 := app.Group("/api/v1")

	legacyOwnerUserID := uuid.New()
	customRBACEditorID := uuid.New()
	customNoRBACOwnerNameID := uuid.New()
	regularUserID := uuid.New()
	companyID := uuid.New()

	handler := NewHandler(stubRBACUseCase{})
	handler.RegisterRoutes(v1, secret, func(uid uuid.UUID) (bool, []string, actor.ModulePermission) {
		switch uid {
		case legacyOwnerUserID:
			return false, []string{"Owner"}, actor.ModulePermission{}
		case customRBACEditorID:
			return true, []string{"Tim Khusus"}, actor.ModulePermission{CanView: true, CanCreate: true, CanEdit: true, CanDelete: true}
		case customNoRBACOwnerNameID:
			// Even if a custom role is named "Owner", RBAC denies when rbac permission is false.
			return true, []string{"Owner"}, actor.ModulePermission{CanView: true}
		default:
			return true, []string{"Staff"}, actor.ModulePermission{}
		}
	})

	doReq := func(method, path, jwtRole string, userID uuid.UUID) int {
		tok, err := utils.GenerateJWT(userID, &companyID, "u@example.com", jwtRole, secret, time.Hour)
		if err != nil {
			t.Fatalf("failed to mint jwt: %v", err)
		}
		body, _ := json.Marshal(map[string]string{
			"name":           "Buyer",
			"description":    "Purchasing",
			"jobDescription": "Handle supplier POs",
		})
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := app.Test(req, 3000)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		return resp.StatusCode
	}

	roleID := uuid.New().String()
	cases := []struct {
		name    string
		method  string
		path    string
		jwtRole string
		userID  uuid.UUID
		want    int
	}{
		{"admin jwt create allowed", http.MethodPost, "/api/v1/rbac/roles/", "admin", regularUserID, http.StatusCreated},
		{"legacy owner create allowed", http.MethodPost, "/api/v1/rbac/roles/", "staff", legacyOwnerUserID, http.StatusCreated},
		{"custom role with rbac create allowed", http.MethodPost, "/api/v1/rbac/roles/", "staff", customRBACEditorID, http.StatusCreated},
		{"custom role with rbac edit allowed", http.MethodPut, "/api/v1/rbac/roles/" + roleID, "staff", customRBACEditorID, http.StatusOK},
		{"custom role with rbac delete allowed", http.MethodDelete, "/api/v1/rbac/roles/" + roleID, "staff", customRBACEditorID, http.StatusOK},
		{"custom role named Owner without rbac perm denied create", http.MethodPost, "/api/v1/rbac/roles/", "staff", customNoRBACOwnerNameID, http.StatusForbidden},
		{"custom role named Owner without rbac perm denied edit", http.MethodPut, "/api/v1/rbac/roles/" + roleID, "staff", customNoRBACOwnerNameID, http.StatusForbidden},
		{"manager create forbidden", http.MethodPost, "/api/v1/rbac/roles/", "manager", regularUserID, http.StatusForbidden},
		{"staff create forbidden", http.MethodPost, "/api/v1/rbac/roles/", "staff", regularUserID, http.StatusForbidden},
		{"admin update allowed", http.MethodPut, "/api/v1/rbac/roles/" + roleID, "admin", regularUserID, http.StatusOK},
	}

	for _, tc := range cases {
		if got := doReq(tc.method, tc.path, tc.jwtRole, tc.userID); got != tc.want {
			t.Errorf("%s: got status %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestGetMenuAccessRouteAuth(t *testing.T) {
	secret := "test-secret-key"
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			if ae, ok := err.(*apperrors.AppError); ok {
				return c.Status(ae.StatusCode).JSON(fiber.Map{"error": ae.Message})
			}
			return c.SendStatus(fiber.StatusInternalServerError)
		},
	})
	v1 := app.Group("/api/v1")
	handler := NewHandler(stubRBACUseCase{})
	handler.RegisterRoutes(v1, secret, nil)

	// Without JWT -> 401
	reqNoAuth := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/menu-access", nil)
	respNoAuth, err := app.Test(reqNoAuth, 3000)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if respNoAuth.StatusCode != http.StatusUnauthorized {
		t.Errorf("unauthenticated menu-access: got %d, want %d", respNoAuth.StatusCode, http.StatusUnauthorized)
	}

	// Authenticated staff, manager, admin -> 200
	companyID := uuid.New()
	for _, role := range []string{"staff", "manager", "admin"} {
		tok, err := utils.GenerateJWT(uuid.New(), &companyID, "u@example.com", role, secret, time.Hour)
		if err != nil {
			t.Fatalf("failed to mint jwt: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/rbac/menu-access", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := app.Test(req, 3000)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Errorf("role %s menu-access: got %d, want %d", role, resp.StatusCode, http.StatusOK)
		}
	}
}

func (stubRBACUseCase) ListCompanyPeople(context.Context, uuid.UUID) ([]application.PersonDTO, error) {
	return nil, nil
}
