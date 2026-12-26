package http

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/storage"
	"github.com/divinecoid/one-backend/internal/modules/auth/application"
	userApp "github.com/divinecoid/one-backend/internal/modules/user/application"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type stubBackgroundUC struct {
	application.AuthUseCase
	keys map[uuid.UUID]string
}

func (s *stubBackgroundUC) GetBackgroundKey(_ context.Context, id uuid.UUID) (string, error) {
	return s.keys[id], nil
}

func (s *stubBackgroundUC) SetBackgroundKey(_ context.Context, id uuid.UUID, key string) (*userApp.UserResponseDTO, error) {
	s.keys[id] = key
	return &userApp.UserResponseDTO{ID: id, BackgroundKey: key}, nil
}

func TestBackgroundIsPerAccount(t *testing.T) {
	const secret = "test-jwt-secret"
	userA, userB, comp := uuid.New(), uuid.New(), uuid.New()
	h := NewHandler(&stubBackgroundUC{keys: map[uuid.UUID]string{}})
	h.SetStorage(storage.NewLocal(t.TempDir()))
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			if ae, ok := err.(*apperrors.AppError); ok {
				return c.SendStatus(ae.StatusCode)
			}
			return c.SendStatus(fiber.StatusInternalServerError)
		},
	})
	h.RegisterRoutes(app.Group("/api/v1"), secret)

	do := func(method string, user uuid.UUID, body io.Reader, contentType string) (int, []byte) {
		token, err := utils.GenerateJWT(user, &comp, "x@test.local", "staff", secret, time.Hour)
		if err != nil {
			t.Fatalf("token: %v", err)
		}
		req := httptest.NewRequest(method, "/api/v1/auth/me/background", body)
		req.Header.Set("Authorization", "Bearer "+token)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		resp, err := app.Test(req, 3000)
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		got, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, got
	}

	photo := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "family.jpg")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(photo)
	_ = mw.Close()

	if status, _ := do(http.MethodPost, userA, &body, mw.FormDataContentType()); status != http.StatusOK {
		t.Fatalf("upload: %d", status)
	}
	if status, got := do(http.MethodGet, userA, nil, ""); status != http.StatusOK || !bytes.Equal(got, photo) {
		t.Fatalf("owner fetch: %d %v", status, got)
	}
	if status, _ := do(http.MethodGet, userB, nil, ""); status != http.StatusNotFound {
		t.Fatalf("other account must not see the photo: %d", status)
	}
	if status, _ := do(http.MethodDelete, userA, nil, ""); status != http.StatusOK {
		t.Fatalf("delete: %d", status)
	}
	if status, _ := do(http.MethodGet, userA, nil, ""); status != http.StatusNotFound {
		t.Fatalf("after delete: %d", status)
	}
}
