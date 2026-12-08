package http

import (
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	"github.com/gofiber/fiber/v2"
)

func (h *Handler) RegisterRoutes(router fiber.Router, jwtSecret string, manager *tenantMgr.Manager) {
	protected := middleware.Protected(jwtSecret)
	tenantCtx := middleware.TenantContext(manager)

	assets := router.Group("/assets", protected, tenantCtx)
	assets.Post("/", h.CreateAsset)
	assets.Get("/", h.ListAssets)
	assets.Post("/recalculate-all", h.RecalculateAllDepreciation)
	assets.Post("/depreciation/post", h.PostDepreciation)
	assets.Get("/depreciation/report", h.DepreciationReport)
	assets.Get("/depreciation/comparison", h.DepreciationComparisonReport)

	assets.Get("/categories", h.ListCategories)
	assets.Post("/categories", h.CreateCategory)
	assets.Get("/categories/:id/assets", h.ListCategoryAssets)
	assets.Put("/categories/:id", h.UpdateCategory)
	assets.Delete("/categories/:id", h.DeleteCategory)

	assets.Get("/reassessments", h.ListReassessments)
	assets.Get("/reassessments/:reassessmentId", h.GetReassessmentByID)
	assets.Put("/reassessments/:reassessmentId", h.UpdateReassessment)
	assets.Post("/reassessments/:reassessmentId/submit", h.SubmitReassessment)
	assets.Post("/reassessments/:reassessmentId/approve", h.ApproveReassessment)
	assets.Post("/reassessments/:reassessmentId/reject", h.RejectReassessment)
	assets.Post("/reassessments/:reassessmentId/cancel", h.CancelReassessment)

	assets.Get("/:id", h.GetAssetByID)
	assets.Put("/:id", h.UpdateAsset)
	assets.Put("/:id/status", h.UpdateAssetStatus)
	assets.Post("/:id/post-acquisition", h.PostAcquisition)
	assets.Post("/:id/dispose", h.DisposeAsset)
	assets.Post("/:id/recalculate-depreciation", h.RecalculateDepreciation)
	assets.Get("/:id/schedule", h.GetDepreciationSchedule)
	assets.Get("/:id/audit-logs", h.ListAssetAuditLogs)
	assets.Post("/:id/reassessments/simulate", h.SimulateReassessment)
	assets.Post("/:id/reassessments", h.CreateReassessment)
}
