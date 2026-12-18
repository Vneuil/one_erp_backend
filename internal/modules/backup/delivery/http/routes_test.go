package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func TestRequireStrictOwnerOnly(t *testing.T) {
	const secret = "test-secret"
	ownerID := uuid.New()
	adminWithOwnerRBACID := uuid.New()
	adminPlainID := uuid.New()
	managerID := uuid.New()

	resolveRoles := func(userID uuid.UUID) (string, string) {
		switch userID {
		case adminWithOwnerRBACID:
			return "admin", "Owner"
		case adminPlainID:
			return "admin", "Admin"
		default:
			return "", ""
		}
	}

	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/backups/status", middleware.Protected(secret), requireStrictOwnerOnly(resolveRoles), func(c *fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	cases := []struct {
		name   string
		userID uuid.UUID
		role   string
		want   int
	}{
		{"jwt owner allowed", ownerID, "owner", http.StatusOK},
		{"admin account with Owner rbac role allowed", adminWithOwnerRBACID, "admin", http.StatusOK},
		{"plain admin rejected", adminPlainID, "admin", http.StatusForbidden},
		{"manager rejected", managerID, "manager", http.StatusForbidden},
		{"staff rejected", uuid.New(), "staff", http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok, err := utils.GenerateJWT(tc.userID, nil, tc.userID.String()+"@example.com", tc.role, secret, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/backups/status", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.want {
				t.Fatalf("%s: want %d, got %d", tc.name, tc.want, resp.StatusCode)
			}
		})
	}
}
