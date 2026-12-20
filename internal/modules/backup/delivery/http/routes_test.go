package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/gofiber/fiber/v2"
)

func TestBackupRoutesRequireAuth(t *testing.T) {
	const secret = "test-secret"
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	h := NewHandler(nil, 100)
	h.RegisterRoutes(app.Group("/api/v1"), secret)

	// Unauthenticated requests are rejected with 401; authorization for
	// authenticated requests is governed dynamically by rbac.Enforce ("backup" module).
	req := httptest.NewRequest(http.MethodGet, "/api/v1/backups/status", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated backup request, got %d", resp.StatusCode)
	}
}
