package middleware

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func TestErrorHandlerSanitizesTechnicalErrors(t *testing.T) {
	app := fiber.New(fiber.Config{
		ErrorHandler: ErrorHandler,
	})

	app.Get("/internal", func(c *fiber.Ctx) error {
		return apperrors.NewInternal(errors.New("sql: syntax error at or near"), "Failed to query foo")
	})
	app.Get("/not-found-gorm", func(c *fiber.Ctx) error {
		return gorm.ErrRecordNotFound
	})
	app.Get("/bad-body", func(c *fiber.Ctx) error {
		return apperrors.NewBadRequest("Invalid request body")
	})
	app.Get("/too-large", func(c *fiber.Ctx) error {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "Request Entity Too Large")
	})

	readBody := func(path string) (int, string) {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
		if err != nil {
			t.Fatalf("request %s failed: %v", path, err)
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body %s failed: %v", path, err)
		}
		return resp.StatusCode, string(b)
	}

	t.Run("500 hides developer message and sql error", func(t *testing.T) {
		code, body := readBody("/internal")
		if code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", code)
		}
		if !strings.Contains(body, "Terjadi kesalahan pada server") {
			t.Fatalf("expected friendly server error in %s", body)
		}
		if strings.Contains(body, "Failed to query foo") || strings.Contains(body, "sql:") {
			t.Fatalf("leaked internal details in %s", body)
		}
	})

	t.Run("gorm.ErrRecordNotFound becomes 404", func(t *testing.T) {
		code, body := readBody("/not-found-gorm")
		if code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", code)
		}
		if !strings.Contains(body, "Data tidak ditemukan.") {
			t.Fatalf("expected friendly 404 in %s", body)
		}
	})

	t.Run("Invalid request body normalized", func(t *testing.T) {
		code, body := readBody("/bad-body")
		if code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", code)
		}
		if !strings.Contains(body, "Format data yang dikirim tidak valid") {
			t.Fatalf("expected friendly body error in %s", body)
		}
	})

	t.Run("Fiber 404 and 413 mapped to Indonesian", func(t *testing.T) {
		code404, body404 := readBody("/missing-route")
		if code404 != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", code404)
		}
		if !strings.Contains(body404, "Data atau halaman yang diminta tidak ditemukan.") {
			t.Fatalf("expected friendly fiber 404 in %s", body404)
		}

		code413, body413 := readBody("/too-large")
		if code413 != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", code413)
		}
		if !strings.Contains(body413, "Ukuran berkas atau data terlalu besar") {
			t.Fatalf("expected friendly fiber 413 in %s", body413)
		}
	})
}
