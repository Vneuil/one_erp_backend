package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	// Self-Service Portal (EMPLOYEE & all authenticated staff)
	self := router.Group("/hr-self", protected, tenantCtx)
	self.Get("/onboarding-status", h.OnboardingStatus)
	self.Post("/jobdesc/acknowledge", h.AcknowledgeJobdesc)
	self.Get("/profile", h.MyProfile)
	self.Get("/trainings", h.MyTrainings)
	self.Post("/trainings/:scheduleId/evaluate", h.SubmitMyTrainingEvaluation)

	// HRIS General (/api/v1/hrm/* — HRIS_GENERAL & HRIS_PAYROLL)
	hrm := router.Group("/hrm", protected, tenantCtx)

	hrm.Post("/employees", h.CreateEmployee)
	hrm.Get("/employees", h.ListEmployees)
	hrm.Get("/organization", h.Organization)
	hrm.Get("/employees/:id", h.GetEmployeeByID)
	hrm.Put("/employees/:id", h.UpdateEmployee)
	hrm.Delete("/employees/:id", h.DeleteEmployee)
	hrm.Post("/employees/:id/reset-account", h.ResetEmployeeAccount)
	hrm.Get("/employees/:id/jobdesc-audit", h.ListJobdescAudit)

	// Competency Certificates (PDF/JPG/PNG)
	hrm.Get("/employees/:id/certificates", h.ListCertificates)
	hrm.Post("/employees/:id/certificates", h.UploadCertificate)
	hrm.Get("/certificates/:certId/file", h.DownloadCertificate)
	hrm.Delete("/certificates/:certId", h.DeleteCertificate)

	// KPI Parameters & One-Way Annual Competency Evaluations
	hrm.Get("/kpi-parameters", h.ListKPIParameters)
	hrm.Post("/kpi-parameters", h.CreateKPIParameter)
	hrm.Put("/kpi-parameters/:id", h.UpdateKPIParameter)
	hrm.Delete("/kpi-parameters/:id", h.DeleteKPIParameter)
	hrm.Get("/kpi-evaluations", h.ListKPIEvaluations)
	hrm.Get("/kpi-evaluations/:id", h.GetKPIEvaluation)
	hrm.Post("/kpi-evaluations", h.CreateKPIEvaluation)
	hrm.Put("/kpi-evaluations/:id", h.UpdateKPIEvaluation)
	hrm.Post("/kpi-evaluations/:id/finalize", h.FinalizeKPIEvaluation)

	// Annual Training Schedules, Evaluations & Reports
	hrm.Get("/training-schedules", h.ListTrainingSchedules)
	hrm.Get("/training-schedules/:id", h.GetTrainingSchedule)
	hrm.Post("/training-schedules", h.CreateTrainingSchedule)
	hrm.Put("/training-schedules/:id", h.UpdateTrainingSchedule)
	hrm.Delete("/training-schedules/:id", h.DeleteTrainingSchedule)
	hrm.Post("/training-schedules/:id/participants", h.AssignTrainingParticipants)
	hrm.Get("/training-evaluations", h.ListTrainingEvaluations)
	hrm.Post("/training-evaluations", h.SubmitTrainingEvaluation)
	hrm.Get("/training-reports/summary", h.TrainingReportSummary)
	hrm.Get("/training-reports/schedules/:id", h.TrainingScheduleReport)

	// Employee Requisitions
	hrm.Get("/requisitions", h.ListRequisitions)
	hrm.Get("/requisitions/:id", h.GetRequisition)
	hrm.Post("/requisitions", h.CreateRequisition)
	hrm.Put("/requisitions/:id", h.UpdateRequisition)
	hrm.Post("/requisitions/:id/review", h.ReviewRequisition)

	// Attendance & Geofence
	hrm.Post("/attendance/clock-in", h.ClockIn)
	hrm.Post("/attendance/clock-out", h.ClockOut)
	hrm.Get("/attendance", h.ListAttendance)
	hrm.Get("/attendance/locations", h.ListAttendanceLocations)
	hrm.Post("/attendance/locations", middleware.RequireRoles("admin"), h.CreateAttendanceLocation)
	hrm.Delete("/attendance/locations/:id", middleware.RequireRoles("admin"), h.DeleteAttendanceLocation)

	hrm.Get("/employees/:id/training-history", h.GetTrainingHistory)
}
