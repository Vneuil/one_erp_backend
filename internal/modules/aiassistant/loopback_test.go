package aiassistant

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func TestCallAPICarriesUserIdentityAndAIMarkers(t *testing.T) {
	const secret = "test-secret"
	app := fiber.New()
	app.Delete("/api/v1/customers/:id", func(c *fiber.Ctx) error {
		tok := c.Get("Authorization")[len("Bearer "):]
		claims, err := utils.ParseJWT(tok, secret)
		if err != nil {
			return c.Status(401).JSON(fiber.Map{"success": false, "error": fiber.Map{"message": "bad token"}})
		}
		return c.JSON(fiber.Map{"success": true, "message": "ok", "data": fiber.Map{
			"user": claims.UserID.String(), "via": claims.Via, "action": claims.AIActionID, "channel": claims.AIChannel,
		}})
	})
	old, oldSecret := loopbackApp, loopbackSecret
	defer func() { loopbackApp, loopbackSecret = old, oldSecret }()
	SetLoopback(app, secret)

	uid := uuid.New()
	cl := Caller{UserID: uid, Channel: "web", Claims: &utils.JWTClaims{UserID: uid, Email: "u@x", Role: "staff"}}
	res, err := callAPI(context.Background(), cl, "act-1", "DELETE", "/customers/abc", nil)
	if err != nil || !res.ok() {
		t.Fatalf("call failed: %v %+v", err, res)
	}
	got := string(res.Data)
	for _, want := range []string{uid.String(), `"via":"ai"`, `"action":"act-1"`, `"channel":"web"`} {
		if !contains(got, want) {
			t.Errorf("response %s missing %s", got, want)
		}
	}

	if _, err := callAPI(context.Background(), Caller{}, "", "GET", "/x", nil); err == nil {
		t.Error("a caller without claims must not be able to call the API")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
