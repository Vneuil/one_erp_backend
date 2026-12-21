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

type stubAuthUC struct {
	application.AuthUseCase
	keys      map[uuid.UUID]string
	companies map[uuid.UUID]uuid.UUID
}

func (s *stubAuthUC) SetSignatureKey(_ context.Context, userID uuid.UUID, key string) (*userApp.UserResponseDTO, error) {
	s.keys[userID] = key
	return &userApp.UserResponseDTO{ID: userID, SignatureKey: key}, nil
}

func (s *stubAuthUC) GetSignatureKeyForViewer(_ context.Context, viewerID uuid.UUID, viewerCompanyID *uuid.UUID, viewerIsConsultant bool, targetID uuid.UUID) (string, error) {
	if _, ok := s.companies[targetID]; !ok {
		return "", apperrors.NewNotFound("User not found")
	}
	if viewerID == targetID || viewerIsConsultant || (viewerCompanyID != nil && *viewerCompanyID == s.companies[targetID]) {
		return s.keys[targetID], nil
	}
	return "", apperrors.NewForbidden("Forbidden")
}

func TestSignatureUploadStreamAndDeleteEndpoints(t *testing.T) {
	const secret = "test-jwt-secret"
	compA := uuid.New()
	compB := uuid.New()
	userA := uuid.New()
	userPeer := uuid.New()
	userB := uuid.New()

	uc := &stubAuthUC{
		keys: map[uuid.UUID]string{},
		companies: map[uuid.UUID]uuid.UUID{
			userA:    compA,
			userPeer: compA,
			userB:    compB,
		},
	}
	h := NewHandler(uc)
	h.SetStorage(storage.NewLocal(t.TempDir()))

	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			if ae, ok := err.(*apperrors.AppError); ok {
				return c.Status(ae.StatusCode).JSON(fiber.Map{"error": ae.Message})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		},
	})
	h.RegisterRoutes(app.Group("/api/v1"), secret)

	tokenA, err := utils.GenerateJWT(userA, &compA, "a@test.local", "staff", secret, time.Hour)
	if err != nil {
		t.Fatalf("tokenA: %v", err)
	}
	tokenPeer, err := utils.GenerateJWT(userPeer, &compA, "peer@test.local", "staff", secret, time.Hour)
	if err != nil {
		t.Fatalf("tokenPeer: %v", err)
	}
	tokenB, err := utils.GenerateJWT(userB, &compB, "b@test.local", "staff", secret, time.Hour)
	if err != nil {
		t.Fatalf("tokenB: %v", err)
	}

	// Upload PNG for userA
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "sig.png")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(pngBytes)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/me/signature", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tokenA)
	resp, err := app.Test(req, 3000)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("upload failed: status=%v err=%v", resp, err)
	}

	// Peer in same company can fetch userA's signature
	getPeerReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/users/"+userA.String()+"/signature", nil)
	getPeerReq.Header.Set("Authorization", "Bearer "+tokenPeer)
	getPeerResp, err := app.Test(getPeerReq, 3000)
	if err != nil || getPeerResp.StatusCode != http.StatusOK {
		t.Fatalf("peer fetch failed: status=%d err=%v", getPeerResp.StatusCode, err)
	}
	got, _ := io.ReadAll(getPeerResp.Body)
	if !bytes.Equal(got, pngBytes) {
		t.Fatalf("unexpected signature bytes: got %v want %v", got, pngBytes)
	}

	// User in another company is forbidden
	getBReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/users/"+userA.String()+"/signature", nil)
	getBReq.Header.Set("Authorization", "Bearer "+tokenB)
	getBResp, err := app.Test(getBReq, 3000)
	if err != nil || getBResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-company viewer, got status=%d err=%v", getBResp.StatusCode, err)
	}

	// Delete userA's signature
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/me/signature", nil)
	delReq.Header.Set("Authorization", "Bearer "+tokenA)
	delResp, err := app.Test(delReq, 3000)
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete failed: status=%d err=%v", delResp.StatusCode, err)
	}

	// Fetching deleted signature returns 404
	getMeReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me/signature", nil)
	getMeReq.Header.Set("Authorization", "Bearer "+tokenA)
	getMeResp, err := app.Test(getMeReq, 3000)
	if err != nil || getMeResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got status=%d err=%v", getMeResp.StatusCode, err)
	}
}
