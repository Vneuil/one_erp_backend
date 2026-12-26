// Package http exposes the maintenance endpoints.
package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/divinecoid/one-backend/internal/modules/maintenance/application"
	"github.com/divinecoid/one-backend/internal/modules/maintenance/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type action func(c *fiber.Ctx, uc *application.UseCase) (any, error)

func handle(fn action) fiber.Handler {
	return func(c *fiber.Ctx) error {
		db := middleware.TenantDB(c)
		if db == nil {
			return apperrors.NewBadRequest("No active company. Please select or provision a company first.")
		}
		out, err := fn(c, application.New(db))
		if err != nil {
			return err
		}
		return response.OK(c, "OK", out)
	}
}

func withID(c *fiber.Ctx) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid id format")
	}
	return id, nil
}

// body parses the payload and, for routes that have one, the :id parameter.
func body[T any](fn func(c *fiber.Ctx, uc *application.UseCase, id uuid.UUID, in T) (any, error)) fiber.Handler {
	return handle(func(c *fiber.Ctx, uc *application.UseCase) (any, error) {
		id := uuid.Nil
		if c.Params("id") != "" {
			parsed, err := withID(c)
			if err != nil {
				return nil, err
			}
			id = parsed
		}
		var in T
		if err := c.BodyParser(&in); err != nil {
			return nil, apperrors.NewBadRequest("Payload maintenance tidak valid")
		}
		return fn(c, uc, id, in)
	})
}

type checkInput struct {
	CheckedDate string `json:"checkedDate"`
}

// RegisterRoutes mounts /maintenance.
func RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	g := router.Group("/maintenance", middleware.Protected(jwtSecret), middleware.TenantContext(manager))

	g.Get("/requests", handle(func(c *fiber.Ctx, uc *application.UseCase) (any, error) {
		return uc.ListRequests(c.UserContext(), c.Query("month"), c.Query("status"))
	}))
	g.Post("/requests", body(func(c *fiber.Ctx, uc *application.UseCase, _ uuid.UUID, in application.RequestInput) (any, error) {
		return uc.CreateRequest(c.UserContext(), in)
	}))
	g.Put("/requests/:id", body(func(c *fiber.Ctx, uc *application.UseCase, id uuid.UUID, in application.RequestInput) (any, error) {
		return uc.UpdateRequest(c.UserContext(), id, in)
	}))
	g.Delete("/requests/:id", handle(func(c *fiber.Ctx, uc *application.UseCase) (any, error) {
		id, err := withID(c)
		if err != nil {
			return nil, err
		}
		return nil, uc.DeleteRequest(c.UserContext(), id)
	}))
	g.Post("/requests/:id/accept", body(func(c *fiber.Ctx, uc *application.UseCase, id uuid.UUID, in application.AcceptInput) (any, error) {
		return uc.AcceptRequest(c.UserContext(), id, in)
	}))
	g.Post("/requests/:id/complete", body(func(c *fiber.Ctx, uc *application.UseCase, id uuid.UUID, in application.CompleteInput) (any, error) {
		return uc.CompleteRequest(c.UserContext(), id, in)
	}))
	g.Post("/requests/:id/verify", body(func(c *fiber.Ctx, uc *application.UseCase, id uuid.UUID, in application.VerifyInput) (any, error) {
		return uc.VerifyRequest(c.UserContext(), id, in)
	}))

	g.Get("/templates", handle(func(*fiber.Ctx, *application.UseCase) (any, error) {
		return domain.Templates(), nil
	}))
	g.Get("/checklists", handle(func(c *fiber.Ctx, uc *application.UseCase) (any, error) {
		return uc.ListChecklists(c.UserContext(), c.Query("period"), c.Query("templateCode"))
	}))
	g.Post("/checklists", body(func(c *fiber.Ctx, uc *application.UseCase, _ uuid.UUID, in application.ChecklistInput) (any, error) {
		return uc.CreateChecklist(c.UserContext(), in)
	}))
	g.Put("/checklists/:id", body(func(c *fiber.Ctx, uc *application.UseCase, id uuid.UUID, in application.ChecklistInput) (any, error) {
		return uc.UpdateChecklist(c.UserContext(), id, in)
	}))
	g.Delete("/checklists/:id", handle(func(c *fiber.Ctx, uc *application.UseCase) (any, error) {
		id, err := withID(c)
		if err != nil {
			return nil, err
		}
		return nil, uc.DeleteChecklist(c.UserContext(), id)
	}))
	g.Post("/checklists/:id/check", body(func(c *fiber.Ctx, uc *application.UseCase, id uuid.UUID, in checkInput) (any, error) {
		return uc.CheckChecklist(c.UserContext(), id, in.CheckedDate)
	}))
}
