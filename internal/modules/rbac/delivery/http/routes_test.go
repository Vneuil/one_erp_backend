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
func (stubRBACUseCase) AvailableModules() []string { return nil }

func TestRoleMutationOwnerOnlyAuthorization(t *testing.T) {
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

	ownerUserID := uuid.New()
	regularUserID := uuid.New()
	companyID := uuid.New()

	handler := NewHandler(stubRBACUseCase{})
	handler.RegisterRoutes(v1, secret, func(uid uuid.UUID) string {
		if uid == ownerUserID {
			return "Owner"
		}
		return "Staff"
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
		{"admin create allowed", http.MethodPost, "/api/v1/rbac/roles/", "admin", regularUserID, http.StatusCreated},
		{"superadmin create allowed", http.MethodPost, "/api/v1/rbac/roles/", "superadmin", regularUserID, http.StatusCreated},
		{"owner jwt create allowed", http.MethodPost, "/api/v1/rbac/roles/", "owner", regularUserID, http.StatusCreated},
		{"staff with Owner RBAC role create allowed", http.MethodPost, "/api/v1/rbac/roles/", "staff", ownerUserID, http.StatusCreated},
		{"manager create forbidden", http.MethodPost, "/api/v1/rbac/roles/", "manager", regularUserID, http.StatusForbidden},
		{"staff create forbidden", http.MethodPost, "/api/v1/rbac/roles/", "staff", regularUserID, http.StatusForbidden},
		{"admin update allowed", http.MethodPut, "/api/v1/rbac/roles/" + roleID, "admin", regularUserID, http.StatusOK},
		{"staff with Owner RBAC role update allowed", http.MethodPut, "/api/v1/rbac/roles/" + roleID, "staff", ownerUserID, http.StatusOK},
		{"manager update forbidden", http.MethodPut, "/api/v1/rbac/roles/" + roleID, "manager", regularUserID, http.StatusForbidden},
		{"staff update forbidden", http.MethodPut, "/api/v1/rbac/roles/" + roleID, "staff", regularUserID, http.StatusForbidden},
	}

	for _, tc := range cases {
		if got := doReq(tc.method, tc.path, tc.jwtRole, tc.userID); got != tc.want {
			t.Errorf("%s: got status %d, want %d", tc.name, got, tc.want)
		}
	}
}
