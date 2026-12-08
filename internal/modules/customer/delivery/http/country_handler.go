package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/customer/application"
	"github.com/divinecoid/one-backend/internal/modules/customer/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func (h *Handler) countryUC(c *fiber.Ctx) (application.CountryUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return application.NewCountryUseCase(infrastructure.NewCountryRepository(tenantDB)), nil
}

func (h *Handler) ListCountries(c *fiber.Ctx) error {
	uc, err := h.countryUC(c)
	if err != nil {
		return err
	}
	items, err := uc.List(h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, "Countries retrieved successfully", items)
}

func (h *Handler) CreateCountry(c *fiber.Ctx) error {
	uc, err := h.countryUC(c)
	if err != nil {
		return err
	}
	var dto application.SaveCountryDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.Create(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Country created successfully", item)
}

func (h *Handler) UpdateCountry(c *fiber.Ctx) error {
	uc, err := h.countryUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid country ID format")
	}
	var dto application.SaveCountryDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.Update(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Country updated successfully", item)
}

func (h *Handler) DeleteCountry(c *fiber.Ctx) error {
	uc, err := h.countryUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid country ID format")
	}
	if err := uc.Delete(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Country deleted successfully", nil)
}
