package http

import (
	"io"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/payroll/application"
	"github.com/divinecoid/one-backend/internal/modules/payroll/domain"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// ── Dynamic Configs ──────────────────────────────────────────────────────────

func (h *Handler) GetConfigs(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	cfg, err := svc.GetConfig(h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, "Konfigurasi payroll berhasil dimuat", cfg)
}

func (h *Handler) UpdateConfigs(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var dto domain.PayrollConfig
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	cfg, err := svc.UpdateConfig(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Konfigurasi payroll berhasil diperbarui", cfg)
}

// ── Employee Compensation & Allowances ───────────────────────────────────────

func (h *Handler) ListEmployeeCompensation(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	items, err := svc.ListEmployeeCompensation(h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, "Profil kompensasi karyawan berhasil dimuat", items)
}

func (h *Handler) UpdateEmployeeCompensation(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	empID, err := uuid.Parse(c.Params("employeeId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid employeeId format")
	}
	var dto application.UpdateEmployeeCompensationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := svc.UpdateEmployeeCompensation(h.ctx(c), empID, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Profil kompensasi karyawan berhasil disimpan", res)
}

// ── Sales Shipment Bonuses ───────────────────────────────────────────────────

func (h *Handler) ListShipmentBonuses(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var empID *uuid.UUID
	if raw := c.Query("employeeId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid employeeId format")
		}
		empID = &parsed
	}
	items, err := svc.ListShipmentBonuses(h.ctx(c), c.Query("period"), empID)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar bonus pengiriman berhasil dimuat", items)
}

func (h *Handler) CreateShipmentBonus(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var dto application.SaveShipmentBonusDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := svc.CreateShipmentBonus(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Bonus pengiriman berhasil dicatat", res)
}

func (h *Handler) UpdateShipmentBonus(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid ID format")
	}
	var dto application.SaveShipmentBonusDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := svc.UpdateShipmentBonus(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Bonus pengiriman berhasil diperbarui", res)
}

func (h *Handler) ApproveShipmentBonus(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid ID format")
	}
	res, err := svc.ApproveShipmentBonus(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Bonus pengiriman berhasil disetujui", res)
}

func (h *Handler) DeleteShipmentBonus(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid ID format")
	}
	if err := svc.DeleteShipmentBonus(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Bonus pengiriman berhasil dihapus", nil)
}

// ── Teladan Rewards ──────────────────────────────────────────────────────────

func (h *Handler) ListTeladanRewards(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var empID *uuid.UUID
	if raw := c.Query("employeeId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid employeeId format")
		}
		empID = &parsed
	}
	items, err := svc.ListTeladanRewards(h.ctx(c), c.Query("periodLabel"), empID)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar reward karyawan teladan berhasil dimuat", items)
}

func (h *Handler) EvaluateTeladanCandidates(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var dto application.EvaluateTeladanDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	items, err := svc.EvaluateTeladanCandidates(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Evaluasi kandidat karyawan teladan selesai", items)
}

func (h *Handler) ApproveTeladanReward(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid ID format")
	}
	res, err := svc.ApproveTeladanReward(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Reward karyawan teladan berhasil disetujui", res)
}

func (h *Handler) MyTeladanBanner(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	res, err := svc.GetMyTeladanBanner(h.ctx(c), claims.UserID, claims.Email)
	if err != nil {
		return err
	}
	return response.OK(c, "Status banner karyawan teladan", res)
}

func (h *Handler) DismissTeladanBanner(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid ID format")
	}
	if err := svc.DismissMyTeladanBanner(h.ctx(c), claims.UserID, claims.Email, id); err != nil {
		return err
	}
	return response.OK(c, "Notifikasi karyawan teladan ditandai terbaca", nil)
}

// ── Monthly & Weekly Runs ────────────────────────────────────────────────────

func (h *Handler) CalculateMonthlyRun(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var dto application.CalculateMonthlyRunDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	entries, err := svc.CalculateMonthlyRun(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Kalkulasi payroll bulanan berhasil dijalankan", entries)
}

func (h *Handler) CalculateWeeklyRun(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var dto application.CalculateWeeklyRunDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	entries, err := svc.CalculateWeeklyRun(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Kalkulasi payroll mingguan & BBM relokasi berhasil dijalankan", entries)
}

// ── Company Regulations (PP) ─────────────────────────────────────────────────

func (h *Handler) ListRegulations(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	items, err := svc.ListRegulations(h.ctx(c), false)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar Peraturan Perusahaan (PP) berhasil dimuat", items)
}

func (h *Handler) ListPublicRegulations(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	items, err := svc.ListRegulations(h.ctx(c), true)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar Peraturan Perusahaan berhasil dimuat", items)
}

func (h *Handler) UploadRegulation(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	var data []byte
	var filename string
	if fh, err := c.FormFile("file"); err == nil && fh != nil {
		if fh.Size > attachment.MaxBytes {
			return apperrors.NewBadRequest("Ukuran berkas maksimal 10 MB")
		}
		f, err := fh.Open()
		if err != nil {
			return apperrors.NewBadRequest("Gagal membaca berkas Peraturan Perusahaan")
		}
		defer f.Close()
		data, err = io.ReadAll(io.LimitReader(f, attachment.MaxBytes+1))
		if err != nil {
			return apperrors.NewBadRequest("Gagal membaca isi berkas")
		}
		filename = fh.Filename
	}

	isActive := c.FormValue("isActive") != "false"
	isVis := c.FormValue("isVisibleToEmployees") == "true"
	dto := application.SaveRegulationDTO{
		Title:                c.FormValue("title"),
		Version:              c.FormValue("version"),
		EffectiveDate:        c.FormValue("effectiveDate"),
		Category:             c.FormValue("category"),
		SummaryNotes:         c.FormValue("summaryNotes"),
		SeveranceRulesJSON:   c.FormValue("severanceRulesJson"),
		IsActive:             &isActive,
		IsVisibleToEmployees: &isVis,
	}
	reg, err := svc.UploadRegulation(h.ctx(c), dto, filename, data)
	if err != nil {
		return err
	}
	return response.Created(c, "Dokumen Peraturan Perusahaan berhasil diunggah", reg)
}

func (h *Handler) UpdateRegulation(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid ID format")
	}
	var dto application.SaveRegulationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	reg, err := svc.UpdateRegulation(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Peraturan Perusahaan berhasil diperbarui", reg)
}

func (h *Handler) DeleteRegulation(c *fiber.Ctx) error {
	svc, err := h.resolveSprint3(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid ID format")
	}
	if err := svc.DeleteRegulation(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Dokumen Peraturan Perusahaan berhasil dihapus", nil)
}

func (h *Handler) DownloadRegulationFile(publicOnly bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		svc, err := h.resolveSprint3(c)
		if err != nil {
			return err
		}
		id, err := uuid.Parse(c.Params("id"))
		if err != nil {
			return apperrors.NewBadRequest("Invalid ID format")
		}
		reg, data, err := svc.GetRegulationFile(h.ctx(c), id, publicOnly)
		if err != nil {
			return err
		}
		checked, _ := attachment.Check(reg.FileName, []byte{0})
		c.Set("Content-Type", checked.ContentType)
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Content-Disposition", `inline; filename="`+checked.Name+`"`)
		return c.Send(data)
	}
}
