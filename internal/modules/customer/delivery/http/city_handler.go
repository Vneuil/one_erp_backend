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

func (h *Handler) cityUC(c *fiber.Ctx) (application.CityUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	return application.NewCityUseCase(infrastructure.NewCityRepository(tenantDB), infrastructure.NewCountryRepository(tenantDB)), nil
}

func (h *Handler) ListCities(c *fiber.Ctx) error {
	uc, err := h.cityUC(c)
	if err != nil {
		return err
	}
	var countryID *uuid.UUID
	if raw := c.Query("countryId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid country ID format")
		}
		countryID = &id
	}
	items, err := uc.List(h.ctx(c), countryID)
	if err != nil {
		return err
	}
	return response.OK(c, "Cities retrieved successfully", items)
}

func (h *Handler) CreateCity(c *fiber.Ctx) error {
	uc, err := h.cityUC(c)
	if err != nil {
		return err
	}
	var dto application.SaveCityDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.Create(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "City created successfully", item)
}

func (h *Handler) UpdateCity(c *fiber.Ctx) error {
	uc, err := h.cityUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid city ID format")
	}
	var dto application.SaveCityDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.Update(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "City updated successfully", item)
}

func (h *Handler) DeleteCity(c *fiber.Ctx) error {
	uc, err := h.cityUC(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid city ID format")
	}
	if err := uc.Delete(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "City deleted successfully", nil)
}
