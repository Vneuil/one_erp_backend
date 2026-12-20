package http

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/modules/hrm/application"
	rbacDomain "github.com/divinecoid/one-backend/internal/modules/rbac/domain"
	rbacInfra "github.com/divinecoid/one-backend/internal/modules/rbac/infrastructure"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/attachment"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func (h *Handler) lookupRoleJobDescription(userID uuid.UUID) string {
	if h.cpDB == nil || userID == uuid.Nil {
		return ""
	}
	rbacRepo := rbacInfra.NewRBACRepository(h.cpDB)
	roleIDs, err := rbacRepo.ListUserRoleIDs(context.Background(), userID)
	if err != nil || len(roleIDs) == 0 {
		return ""
	}
	roles, err := rbacRepo.ListRolesByIDs(context.Background(), roleIDs)
	if err != nil || len(roles) == 0 {
		return ""
	}
	byID := make(map[uuid.UUID]rbacDomain.Role, len(roles))
	for _, r := range roles {
		byID[r.ID] = r
	}
	var parts []string
	for _, id := range roleIDs {
		if r, ok := byID[id]; ok {
			if jd := strings.TrimSpace(r.JobDescription); jd != "" {
				parts = append(parts, jd)
			}
		}
	}
	return strings.Join(parts, "\n\n")
}

// attachDynamicRBACContext populates actor RBAC context for /hr-self/* routes
// which are exempt from rbac.Enforce, so dynamic onboarding checks work.
func (h *Handler) attachDynamicRBACContext(c *fiber.Ctx, userID uuid.UUID, legacyRole string) context.Context {
	ctx := h.ctx(c)
	if h.cpDB == nil || userID == uuid.Nil || strings.EqualFold(legacyRole, "admin") || actor.IsRBACActive(ctx) {
		return ctx
	}
	rbacRepo := rbacInfra.NewRBACRepository(h.cpDB)
	roleIDs, err := rbacRepo.ListUserRoleIDs(ctx, userID)
	if err != nil || len(roleIDs) == 0 {
		return ctx
	}
	perms, err := rbacRepo.ListPermissionsByRoleIDs(ctx, roleIDs)
	if err != nil {
		return ctx
	}
	merged := rbacDomain.MergeRolePermissions(rbacDomain.GroupPermissionsByRole(perms))
	ctx = actor.WithRoleIDs(ctx, roleIDs)
	ctx = actor.WithRBACActive(ctx, true)
	ctx = actor.WithPermissions(ctx, merged)
	return ctx
}

// ── Employee Account Reset & Jobdesc Audit ───────────────────────────────────

func (h *Handler) ResetEmployeeAccount(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid employee ID format")
	}
	claims := middleware.CurrentUser(c)
	if claims == nil || claims.CompanyID == nil {
		return apperrors.NewBadRequest("Active company context required")
	}
	res, err := svc.ResetEmployeeAccount(h.ctx(c), id, *claims.CompanyID)
	if err != nil {
		return err
	}
	return response.OK(c, "Kredensial akun karyawan berhasil diperbarui", res)
}

func (h *Handler) ListJobdescAudit(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid employee ID format")
	}
	items, err := svc.ListJobdescAudit(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Riwayat audit Jobdesc berhasil dimuat", items)
}

// ── Self-Service Onboarding & Training ───────────────────────────────────────

func (h *Handler) OnboardingStatus(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	fallbackJD := h.lookupRoleJobDescription(claims.UserID)
	ctx := h.attachDynamicRBACContext(c, claims.UserID, claims.Role)
	res, err := svc.GetOnboardingStatus(ctx, claims.UserID, claims.Email, fallbackJD)
	if err != nil {
		return err
	}
	return response.OK(c, "Status onboarding berhasil dimuat", res)
}

func (h *Handler) AcknowledgeJobdesc(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	fallbackJD := h.lookupRoleJobDescription(claims.UserID)
	res, err := svc.AcknowledgeJobdesc(h.ctx(c), claims.UserID, claims.Email, fallbackJD, c.IP(), c.Get("User-Agent"))
	if err != nil {
		return err
	}
	return response.OK(c, "Persetujuan Job Description berhasil dicatat", res)
}

func (h *Handler) MyProfile(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	emp, err := svc.GetMyEmployeeProfile(h.ctx(c), claims.UserID, claims.Email)
	if err != nil {
		return err
	}
	return response.OK(c, "Profil karyawan berhasil dimuat", emp)
}

func (h *Handler) MyTrainings(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	items, err := svc.GetMyTrainingSchedules(h.ctx(c), claims.UserID, claims.Email)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar training saya berhasil dimuat", items)
}

func (h *Handler) SubmitMyTrainingEvaluation(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	scheduleID, err := uuid.Parse(c.Params("scheduleId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid schedule ID format")
	}
	var dto application.SubmitTrainingEvaluationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	dto.TrainingScheduleID = scheduleID
	ev, err := svc.SubmitTrainingEvaluation(h.ctx(c), claims.UserID, claims.Email, true, dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Evaluasi training berhasil dikirim", ev)
}

// ── Employee Certificates ────────────────────────────────────────────────────

func (h *Handler) ListCertificates(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	empID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid employee ID format")
	}
	items, err := svc.ListCertificates(h.ctx(c), empID)
	if err != nil {
		return err
	}
	return response.OK(c, "Sertifikat kompetensi berhasil dimuat", items)
}

func (h *Handler) UploadCertificate(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	empID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid employee ID format")
	}
	fh, err := c.FormFile("file")
	if err != nil {
		return apperrors.NewBadRequest("File sertifikat wajib diunggah")
	}
	if fh.Size > attachment.MaxBytes {
		return apperrors.NewBadRequest("Ukuran file maksimal 10 MB")
	}
	f, err := fh.Open()
	if err != nil {
		return apperrors.NewBadRequest("Gagal membaca file sertifikat")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, attachment.MaxBytes+1))
	if err != nil {
		return apperrors.NewBadRequest("Gagal membaca konten file")
	}

	dto := application.CertificateDTO{
		CompetencyName:   c.FormValue("competencyName"),
		CertificateTitle: c.FormValue("certificateTitle"),
		Issuer:           c.FormValue("issuer"),
		IssueDate:        c.FormValue("issueDate"),
		ExpiryDate:       c.FormValue("expiryDate"),
		Notes:            c.FormValue("notes"),
	}
	cert, err := svc.UploadCertificate(h.ctx(c), empID, dto, fh.Filename, data)
	if err != nil {
		return err
	}
	return response.Created(c, "Sertifikat kompetensi berhasil diunggah", cert)
}

func (h *Handler) DownloadCertificate(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	certID, err := uuid.Parse(c.Params("certId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid certificate ID format")
	}
	cert, data, err := svc.GetCertificateFile(h.ctx(c), certID)
	if err != nil {
		return err
	}
	checked, _ := attachment.Check(cert.FileName, []byte{0})
	c.Set("Content-Type", checked.ContentType)
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Content-Disposition", `inline; filename="`+checked.Name+`"`)
	return c.Send(data)
}

func (h *Handler) DeleteCertificate(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	certID, err := uuid.Parse(c.Params("certId"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid certificate ID format")
	}
	if err := svc.DeleteCertificate(h.ctx(c), certID); err != nil {
		return err
	}
	return response.OK(c, "Sertifikat kompetensi berhasil dihapus", nil)
}

// ── KPI Parameters & Annual Evaluations ──────────────────────────────────────

func (h *Handler) ListKPIParameters(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	activeOnly := c.Query("activeOnly") == "true"
	items, err := svc.ListKPIParameters(h.ctx(c), activeOnly)
	if err != nil {
		return err
	}
	return response.OK(c, "Parameter KPI berhasil dimuat", items)
}

func (h *Handler) CreateKPIParameter(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	var dto application.SaveKPIParameterDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	dto.ID = nil
	res, err := svc.SaveKPIParameter(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Parameter KPI berhasil ditambahkan", res)
}

func (h *Handler) UpdateKPIParameter(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid parameter ID format")
	}
	var dto application.SaveKPIParameterDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	dto.ID = &id
	res, err := svc.SaveKPIParameter(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Parameter KPI berhasil diperbarui", res)
}

func (h *Handler) DeleteKPIParameter(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid parameter ID format")
	}
	if err := svc.DeleteKPIParameter(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Parameter KPI berhasil dihapus", nil)
}

func (h *Handler) ListKPIEvaluations(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	year, _ := strconv.Atoi(c.Query("year"))
	var empID *uuid.UUID
	if raw := c.Query("employeeId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid employeeId format")
		}
		empID = &parsed
	}
	items, err := svc.ListKPIEvaluations(h.ctx(c), year, empID)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar evaluasi kompetensi berhasil dimuat", items)
}

func (h *Handler) GetKPIEvaluation(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid evaluation ID format")
	}
	ev, err := svc.GetKPIEvaluation(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Evaluasi kompetensi berhasil dimuat", ev)
}

func (h *Handler) CreateKPIEvaluation(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	var dto application.SaveKPIEvaluationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ev, err := svc.CreateKPIEvaluation(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Evaluasi kompetensi berhasil disimpan", ev)
}

func (h *Handler) UpdateKPIEvaluation(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid evaluation ID format")
	}
	var dto application.SaveKPIEvaluationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ev, err := svc.UpdateKPIEvaluation(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Evaluasi kompetensi berhasil diperbarui", ev)
}

func (h *Handler) FinalizeKPIEvaluation(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid evaluation ID format")
	}
	ev, err := svc.FinalizeKPIEvaluation(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Evaluasi kompetensi berhasil difinalisasi", ev)
}

// ── Training Schedules, Evaluations & Reports ────────────────────────────────

func (h *Handler) ListTrainingSchedules(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	year, _ := strconv.Atoi(c.Query("year"))
	items, err := svc.ListTrainingSchedules(h.ctx(c), year)
	if err != nil {
		return err
	}
	return response.OK(c, "Jadwal training tahunan berhasil dimuat", items)
}

func (h *Handler) GetTrainingSchedule(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid schedule ID format")
	}
	item, err := svc.GetTrainingSchedule(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Detail jadwal training berhasil dimuat", item)
}

func (h *Handler) CreateTrainingSchedule(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	var dto application.SaveTrainingScheduleDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := svc.CreateTrainingSchedule(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Jadwal training berhasil dibuat", item)
}

func (h *Handler) UpdateTrainingSchedule(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid schedule ID format")
	}
	var dto application.SaveTrainingScheduleDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := svc.UpdateTrainingSchedule(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Jadwal training berhasil diperbarui", item)
}

func (h *Handler) DeleteTrainingSchedule(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid schedule ID format")
	}
	if err := svc.DeleteTrainingSchedule(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Jadwal training berhasil dihapus", nil)
}

func (h *Handler) AssignTrainingParticipants(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid schedule ID format")
	}
	var dto application.AssignParticipantsDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := svc.AssignTrainingParticipants(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Peserta training berhasil diperbarui", item)
}

func (h *Handler) ListTrainingEvaluations(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	var schedID *uuid.UUID
	if raw := c.Query("scheduleId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return apperrors.NewBadRequest("Invalid scheduleId format")
		}
		schedID = &parsed
	}
	items, err := svc.ListTrainingEvaluations(h.ctx(c), schedID)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar evaluasi training berhasil dimuat", items)
}

func (h *Handler) SubmitTrainingEvaluation(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	claims := middleware.CurrentUser(c)
	if claims == nil {
		return apperrors.NewUnauthorized("Authentication required")
	}
	var dto application.SubmitTrainingEvaluationDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	ev, err := svc.SubmitTrainingEvaluation(h.ctx(c), claims.UserID, claims.Email, false, dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Evaluasi training berhasil disimpan", ev)
}

func (h *Handler) TrainingReportSummary(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	year, _ := strconv.Atoi(c.Query("year"))
	res, err := svc.GetTrainingReportSummary(h.ctx(c), year)
	if err != nil {
		return err
	}
	return response.OK(c, "Rekap laporan evaluasi training berhasil dimuat", res)
}

func (h *Handler) TrainingScheduleReport(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid schedule ID format")
	}
	res, err := svc.GetTrainingScheduleReport(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Laporan evaluasi training berhasil dimuat", res)
}

// ── Employee Requisitions ────────────────────────────────────────────────────

func (h *Handler) ListRequisitions(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	items, err := svc.ListRequisitions(h.ctx(c), c.Query("status"))
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar permohonan karyawan baru berhasil dimuat", items)
}

func (h *Handler) GetRequisition(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid requisition ID format")
	}
	item, err := svc.GetRequisition(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Detail permohonan karyawan berhasil dimuat", item)
}

func (h *Handler) CreateRequisition(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	var dto application.SaveRequisitionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := svc.CreateRequisition(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Permohonan karyawan baru berhasil dibuat", item)
}

func (h *Handler) UpdateRequisition(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid requisition ID format")
	}
	var dto application.SaveRequisitionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := svc.UpdateRequisition(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Permohonan karyawan baru berhasil diperbarui", item)
}

func (h *Handler) ReviewRequisition(c *fiber.Ctx) error {
	svc, err := h.resolveHRIS(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid requisition ID format")
	}
	var dto application.ReviewRequisitionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := svc.ReviewRequisition(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Keputusan permohonan karyawan baru berhasil disimpan", item)
}
