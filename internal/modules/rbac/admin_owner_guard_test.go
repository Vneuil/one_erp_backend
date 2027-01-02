package rbac

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func TestIsAdminOrOwnerRoleCheck(t *testing.T) {
	if !IsAdminOrOwner(context.Background(), nil, uuid.New(), nil, "admin") {
		t.Fatal("admin must be allowed")
	}
	if !IsAdminOrOwner(context.Background(), nil, uuid.New(), nil, "owner") {
		t.Fatal("owner must be allowed")
	}
	if !IsAdminOrOwner(context.Background(), nil, uuid.New(), nil, "superadmin") {
		t.Fatal("superadmin must be allowed")
	}
	if IsAdminOrOwner(context.Background(), nil, uuid.New(), nil, "manager") {
		t.Fatal("manager must NOT be allowed")
	}
	if IsAdminOrOwner(context.Background(), nil, uuid.New(), nil, "staff") {
		t.Fatal("staff must NOT be allowed")
	}
}

func TestEnforceStrictSystemLogsAccessAndClientEvent(t *testing.T) {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			if ae, ok := err.(*apperrors.AppError); ok {
				return c.Status(ae.StatusCode).SendString(ae.Message)
			}
			return c.Status(fiber.StatusInternalServerError).SendString(err.Error())
		},
	})
	app.Use(func(c *fiber.Ctx) error {
		role := c.Get("X-Test-Role")
		if role != "" {
			c.Locals(middleware.ContextKeyUser, &utils.JWTClaims{
				UserID: uuid.New(),
				Email:  role + "@test.local",
				Role:   role,
			})
		}
		return c.Next()
	})
	app.Use(Enforce(nil))
	app.Get("/api/v1/system-logs/activities", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	app.Get("/api/v1/activity-logs", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	app.Post("/api/v1/system-logs/client-event", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })

	cases := []struct {
		method string
		path   string
		role   string
		want   int
	}{
		{fiber.MethodGet, "/api/v1/system-logs/activities", "admin", fiber.StatusOK},
		{fiber.MethodGet, "/api/v1/system-logs/activities", "owner", fiber.StatusOK},
		{fiber.MethodGet, "/api/v1/system-logs/activities", "manager", fiber.StatusForbidden},
		{fiber.MethodGet, "/api/v1/system-logs/activities", "staff", fiber.StatusForbidden},
		{fiber.MethodGet, "/api/v1/activity-logs", "manager", fiber.StatusForbidden},
		{fiber.MethodGet, "/api/v1/activity-logs", "staff", fiber.StatusForbidden},
		{fiber.MethodGet, "/api/v1/activity-logs", "owner", fiber.StatusOK},
		{fiber.MethodPost, "/api/v1/system-logs/client-event", "staff", fiber.StatusOK},
		{fiber.MethodPost, "/api/v1/system-logs/client-event", "manager", fiber.StatusOK},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("X-Test-Role", tc.role)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		if resp.StatusCode != tc.want {
			t.Errorf("%s %s as %s: got %d, want %d", tc.method, tc.path, tc.role, resp.StatusCode, tc.want)
		}
	}
}
