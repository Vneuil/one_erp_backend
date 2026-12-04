package middleware

import (
	"github.com/gofiber/fiber/v2"
)

// ActorContext stores the authenticated caller's identity (user ID, email,
// display name, and fallback role) in the request context (see shared/actor).
// It must be mounted after the middleware that parses the JWT; a request
// without valid claims simply carries no actor.
func ActorContext() fiber.Handler {
	return func(c *fiber.Ctx) error {
		attachActorContext(c)
		return c.Next()
	}
}
