package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) Dashboard(c *fiber.Ctx) error {
	svc, caller, err := h.resolve(c)
	if err != nil {
		return err
	}
	// rbac.Enforce has already verified hrm.canView for users with a custom
	// RBAC role (e.g. HRIS_GENERAL / HRIS_PAYROLL) whose legacy role may be
	// "staff". Legacy accounts without a custom role still use role=="admin"|"manager".
	if len(actor.RoleIDsFrom(c.UserContext())) > 0 || actor.IsAdminOrOwner(c.UserContext()) {
		caller.Privileged = true
	}
	v, err := svc.Dashboard(h.ctx(c), caller)
	if err != nil {
		return err
	}
	return response.OK(c, "HR dashboard retrieved", v)
}
