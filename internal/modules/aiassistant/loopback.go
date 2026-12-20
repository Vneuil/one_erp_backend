package aiassistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
)

// The AI never touches business tables itself. Every read-through and every
// confirmed write is an in-process HTTP call to the normal REST API with a
// short-lived token for the same user, so rbac.Enforce, ApprovalGate, validation,
// document rules and the activity log all apply exactly as for the user's own click.
var (
	loopbackApp    *fiber.App
	loopbackSecret string
)

const (
	apiPrefix        = "/api/v1"
	loopbackTokenTTL = 2 * time.Minute
	loopbackTimeout  = 30 * time.Second
)

// SetLoopback wires the running Fiber app. Without it write tools stay disabled.
func SetLoopback(app *fiber.App, jwtSecret string) {
	loopbackApp, loopbackSecret = app, jwtSecret
}

type apiResult struct {
	Status  int
	Data    json.RawMessage
	Message string
}

func (r *apiResult) ok() bool { return r.Status >= 200 && r.Status < 300 }

// callAPI runs one request as the caller. path is relative to /api/v1.
func callAPI(ctx context.Context, cl Caller, actionID, method, path string, body []byte) (*apiResult, error) {
	if loopbackApp == nil || cl.Claims == nil {
		return nil, fmt.Errorf("akses API tidak tersedia untuk kanal ini")
	}
	token, err := utils.GenerateAIActionJWT(cl.Claims, actionID, cl.Channel, loopbackSecret, loopbackTokenTTL)
	if err != nil {
		return nil, err
	}
	var rdr io.Reader
	if len(body) > 0 {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, apiPrefix+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := loopbackApp.Test(req, int(loopbackTimeout/time.Millisecond))
	if err != nil {
		return nil, fmt.Errorf("gagal memanggil API: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	var env struct {
		Success bool            `json:"success"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &env)
	msg := env.Message
	if env.Error.Message != "" {
		msg = env.Error.Message
	}
	return &apiResult{Status: resp.StatusCode, Data: env.Data, Message: msg}, nil
}
