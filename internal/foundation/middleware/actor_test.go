package middleware

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func TestActorContextExposesCallerEmailToHandlers(t *testing.T) {
	var claims *utils.JWTClaims
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		if claims != nil {
			c.Locals(ContextKeyUser, claims)
		}
		return c.Next()
	})
	app.Use(ActorContext())
	app.Get("/who", func(c *fiber.Ctx) error { return c.SendString(actor.EmailFrom(c.UserContext())) })

	get := func() string {
		resp, err := app.Test(httptest.NewRequest("GET", "/who", nil))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	claims = &utils.JWTClaims{Email: "ani@x.com"}
	if got := get(); got != "ani@x.com" {
		t.Fatalf("handler saw actor %q, want ani@x.com", got)
	}
	claims = nil
	if got := get(); got != "" {
		t.Fatalf("unauthenticated request should carry no actor, got %q", got)
	}
}

func TestActorContextExposesNameUserIDAndRoles(t *testing.T) {
	userID := uuid.New()
	var claims *utils.JWTClaims
	var userName string

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		if claims != nil {
			c.Locals(ContextKeyUser, claims)
		}
		if userName != "" {
			c.Locals(ContextKeyUserName, userName)
		}
		return c.Next()
	})
	app.Use(ActorContext())
	app.Get("/info", func(c *fiber.Ctx) error {
		ctx := c.UserContext()
		if actor.UserIDFrom(ctx) != userID {
			t.Fatalf("UserIDFrom = %v, want %v", actor.UserIDFrom(ctx), userID)
		}
		return c.SendString(actor.DisplayNameFrom(ctx))
	})
	app.Get("/override", func(c *fiber.Ctx) error {
		if actor.IsAdminOrOwner(c.UserContext()) {
			return c.SendString("yes")
		}
		return c.SendString("no")
	})

	call := func(path string) string {
		resp, err := app.Test(httptest.NewRequest("GET", path, nil))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}

	// Name preferred over Email
	claims = &utils.JWTClaims{UserID: userID, Email: "budi@manna.id", Role: "staff"}
	userName = "Budi Santoso"
	if got := call("/info"); got != "Budi Santoso" {
		t.Fatalf("DisplayNameFrom = %q, want Budi Santoso", got)
	}
	if got := call("/override"); got != "no" {
		t.Fatalf("IsAdminOrOwner for staff = %q, want no", got)
	}

	// Fallback to Email when Name is empty
	userName = ""
	if got := call("/info"); got != "budi@manna.id" {
		t.Fatalf("DisplayNameFrom fallback = %q, want budi@manna.id", got)
	}

	// Admin / Owner / SuperAdmin role check
	for _, r := range []string{"admin", "owner", "superadmin", "SuperAdmin"} {
		claims = &utils.JWTClaims{UserID: userID, Email: "owner@manna.id", Role: r}
		if got := call("/override"); got != "yes" {
			t.Fatalf("IsAdminOrOwner for role %q = %q, want yes", r, got)
		}
	}
}
