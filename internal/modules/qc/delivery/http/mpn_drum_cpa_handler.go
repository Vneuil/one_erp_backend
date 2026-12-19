package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/qc/application"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
)

// ─── MPN: Liquid Sugar Cooling Log (QC-051-MPN) ───────────────────────────────

func (h *Handler) ListLiquidSugarCoolingLogs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	list, err := uc.ListLiquidSugarCoolingLogs(c.UserContext(), c.Query("month"), c.Query("batchNo"))
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar monitoring pendinginan MPN berhasil diambil", list)
}

func (h *Handler) GetLiquidSugarCoolingLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	item, err := uc.GetLiquidSugarCoolingLogByID(c.UserContext(), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Data monitoring pendinginan MPN berhasil diambil", item)
}

func (h *Handler) CreateLiquidSugarCoolingLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateCoolingLogDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload monitoring pendinginan tidak valid")
	}
	item, err := uc.CreateLiquidSugarCoolingLog(c.UserContext(), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Monitoring pendinginan MPN berhasil disimpan", item)
}

func (h *Handler) UpdateLiquidSugarCoolingLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateCoolingLogDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload update monitoring pendinginan tidak valid")
	}
	item, err := uc.UpdateLiquidSugarCoolingLog(c.UserContext(), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Monitoring pendinginan MPN berhasil diperbarui", item)
}

func (h *Handler) DeleteLiquidSugarCoolingLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteLiquidSugarCoolingLog(c.UserContext(), id); err != nil {
		return err
	}
	return response.OK(c, "Monitoring pendinginan MPN berhasil dihapus", fiber.Map{"id": id})
}

// ─── Drum Closure Monitoring (QC-052-MPD) ─────────────────────────────────────

func (h *Handler) ListDrumClosureLogs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	list, err := uc.ListDrumClosureLogs(c.UserContext(), c.Query("month"), c.Query("batchNo"))
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar monitoring penutupan drum berhasil diambil", list)
}

func (h *Handler) GetDrumClosureLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	item, err := uc.GetDrumClosureLogByID(c.UserContext(), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Data monitoring penutupan drum berhasil diambil", item)
}

func (h *Handler) CreateDrumClosureLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateDrumClosureLogDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload penutupan drum tidak valid")
	}
	item, err := uc.CreateDrumClosureLog(c.UserContext(), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Monitoring penutupan drum berhasil disimpan", item)
}

func (h *Handler) UpdateDrumClosureLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateDrumClosureLogDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload update penutupan drum tidak valid")
	}
	item, err := uc.UpdateDrumClosureLog(c.UserContext(), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Monitoring penutupan drum berhasil diperbarui", item)
}

func (h *Handler) DeleteDrumClosureLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteDrumClosureLog(c.UserContext(), id); err != nil {
		return err
	}
	return response.OK(c, "Monitoring penutupan drum berhasil dihapus", fiber.Map{"id": id})
}

// ─── CPA: Equipment Cleaning Log (PRO-008-CPA) ───────────────────────────────

func (h *Handler) ListEquipmentCleaningLogs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	list, err := uc.ListEquipmentCleaningLogs(c.UserContext(), c.Query("month"), c.Query("room"), c.Query("equipmentName"))
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar catatan pembersihan alat CPA berhasil diambil", list)
}

func (h *Handler) GetEquipmentCleaningLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	item, err := uc.GetEquipmentCleaningLogByID(c.UserContext(), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Data catatan pembersihan alat CPA berhasil diambil", item)
}

func (h *Handler) CreateEquipmentCleaningLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateEquipmentCleaningDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload catatan pembersihan alat tidak valid")
	}
	item, err := uc.CreateEquipmentCleaningLog(c.UserContext(), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Catatan pembersihan alat CPA berhasil disimpan", item)
}

func (h *Handler) UpdateEquipmentCleaningLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateEquipmentCleaningDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload update catatan pembersihan alat tidak valid")
	}
	item, err := uc.UpdateEquipmentCleaningLog(c.UserContext(), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Catatan pembersihan alat CPA berhasil diperbarui", item)
}

func (h *Handler) DeleteEquipmentCleaningLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteEquipmentCleaningLog(c.UserContext(), id); err != nil {
		return err
	}
	return response.OK(c, "Catatan pembersihan alat CPA berhasil dihapus", fiber.Map{"id": id})
}
