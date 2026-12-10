package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	// Self-Service Employee Portal routes (exempt from payroll RBAC)
	self := router.Group("/hr-self/payslips", protected, tenantCtx)
	self.Get("/", h.MyPayslips)
	self.Get("/:id", h.Payslip(false))

	hrSelf := router.Group("/hr-self", protected, tenantCtx)
	hrSelf.Get("/teladan-banner", h.MyTeladanBanner)
	hrSelf.Post("/teladan-banner/:id/dismiss", h.DismissTeladanBanner)
	hrSelf.Get("/company-regulations", h.ListPublicRegulations)
	hrSelf.Get("/company-regulations/:id/file", h.DownloadRegulationFile(true))

	// Private Payroll routes (STRICTLY protected by module "payroll" in rbac.Enforce)
	payroll := router.Group("/payroll", protected, tenantCtx)

	payroll.Post("/entries", h.CreateEntry)
	payroll.Get("/entries", h.ListEntries)
	payroll.Post("/entries/calculate", h.CalculatePeriod)
	payroll.Put("/entries/:id/status", h.UpdateStatus)
	// HR can open any payslip; employees reach their own through /hr-self/payslips.
	payroll.Get("/entries/:id/payslip", h.Payslip(true))
	payroll.Get("/policy", h.GetPolicy)
	payroll.Put("/policy", middleware.RequireRoles("admin"), h.UpdatePolicy)

	// Sprint 3 Payroll Engine & Master Configurations
	payroll.Get("/configs", h.GetConfigs)
	payroll.Put("/configs", h.UpdateConfigs)

	payroll.Get("/employees-compensation", h.ListEmployeeCompensation)
	payroll.Put("/employees-compensation/:employeeId", h.UpdateEmployeeCompensation)

	payroll.Get("/shipment-bonuses", h.ListShipmentBonuses)
	payroll.Post("/shipment-bonuses", h.CreateShipmentBonus)
	payroll.Put("/shipment-bonuses/:id", h.UpdateShipmentBonus)
	payroll.Post("/shipment-bonuses/:id/approve", h.ApproveShipmentBonus)
	payroll.Delete("/shipment-bonuses/:id", h.DeleteShipmentBonus)

	payroll.Get("/teladan-rewards", h.ListTeladanRewards)
	payroll.Post("/teladan-rewards/evaluate", h.EvaluateTeladanCandidates)
	payroll.Post("/teladan-rewards/:id/approve", h.ApproveTeladanReward)

	payroll.Post("/runs/calculate-monthly", h.CalculateMonthlyRun)
	payroll.Post("/runs/calculate-weekly", h.CalculateWeeklyRun)

	payroll.Get("/company-regulations", h.ListRegulations)
	payroll.Post("/company-regulations", h.UploadRegulation)
	payroll.Put("/company-regulations/:id", h.UpdateRegulation)
	payroll.Delete("/company-regulations/:id", h.DeleteRegulation)
	payroll.Get("/company-regulations/:id/file", h.DownloadRegulationFile(false))
}
