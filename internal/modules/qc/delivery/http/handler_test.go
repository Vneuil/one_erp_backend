package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/qc/application"
	"github.com/divinecoid/one-backend/internal/modules/qc/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// perRequestVMDRepo mimics infrastructure.NewQCRepository(tenantDB) allocating
// a fresh repository instance on every HTTP request while writing into a shared store
// with a unique constraint on DocumentNo.
type perRequestVMDRepo struct {
	domain.QCRepository
	seenDocs map[string]bool
}

func (r *perRequestVMDRepo) CreateMetalVerificationLog(ctx context.Context, log *domain.MetalDetectorVerificationLog) error {
	if r.seenDocs[log.DocumentNo] {
		return fmt.Errorf("ERROR: duplicate key value violates unique constraint \"idx_qc_metal_detector_verification_logs_document_no\" (SQLSTATE 23505)")
	}
	r.seenDocs[log.DocumentNo] = true
	log.ID = uuid.New()
	return nil
}

func TestCreateMetalVerificationLog_UsesUserContextSequence(t *testing.T) {
	mem := docseq.NewMemorySequencer()
	seenDocs := make(map[string]bool)

	h := &Handler{
		resolveFn: func(c *fiber.Ctx) (application.QCUseCase, error) {
			// Fresh repository instance per request, matching production Handler.resolve.
			return application.NewQCUseCase(&perRequestVMDRepo{seenDocs: seenDocs}), nil
		},
	}

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.SetUserContext(docseq.WithMemory(c.UserContext(), mem))
		return c.Next()
	})
	app.Post("/vmd", h.CreateMetalVerificationLog)

	submit := func() string {
		t.Helper()
		body := []byte(`{"checkDate":"2026-12-03","checkTime":"08:00","picName":"Operator CCP"}`)
		req := httptest.NewRequest(http.MethodPost, "/vmd", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("expected status 201, got %d", resp.StatusCode)
		}

		var envelope struct {
			Success bool `json:"success"`
			Data    struct {
				DocumentNo string `json:"documentNo"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
			t.Fatalf("decode response failed: %v", err)
		}
		return envelope.Data.DocumentNo
	}

	first := submit()
	second := submit()

	if first != "VMD-001-1226" {
		t.Fatalf("expected first documentNo VMD-001-1226, got %q", first)
	}
	if second != "VMD-002-1226" {
		t.Fatalf("expected second documentNo VMD-002-1226, got %q", second)
	}
}
