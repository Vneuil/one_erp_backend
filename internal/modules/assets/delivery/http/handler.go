package http

import (
	"context"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	approvalApp "github.com/divinecoid/one-backend/internal/modules/approval/application"
	approvalInfra "github.com/divinecoid/one-backend/internal/modules/approval/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/assets/application"
	"github.com/divinecoid/one-backend/internal/modules/assets/infrastructure"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

func parseID(c *fiber.Ctx, param string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(param))
	if err != nil {
		return uuid.Nil, apperrors.NewBadRequest("Invalid " + param + " format")
	}
	return id, nil
}

// resolveRead builds a lightweight read-only use-case bound to the caller's
// tenant database without constructing ledger or approval collaborators.
func (h *Handler) resolveRead(c *fiber.Ctx) (application.AssetsUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewAssetsRepository(tenantDB)
	return application.NewAssetsUseCase(repo), nil
}

// resolve builds a use-case bound to the caller's own tenant database. The
// schema is migrated and seeded once, at tenant-provision time (see
// module.go's registration with foundation/tenant.RegisterSchema).
func (h *Handler) resolve(c *fiber.Ctx) (application.AssetsUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewAssetsRepository(tenantDB)
	ledger := financeApp.NewLedgerPoster(financeInfra.NewFinanceRepository(tenantDB))
	approvalRepo := approvalInfra.NewApprovalRepository(tenantDB)
	approvalUC := approvalApp.NewApprovalUseCase(approvalRepo)
	uc := application.NewAssetsUseCase(repo, application.WithLedger(ledger), application.WithApproval(approvalUC))
	approvalUC.RegisterCallback(application.AssetReassessmentDocumentType, application.NewAssetReassessmentApprovalCallback(uc))
	return uc, nil
}

// ctx returns the request context with the active Tenant ID attached.
func (h *Handler) ctx(c *fiber.Ctx) context.Context {
	return tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
}

func (h *Handler) CreateAsset(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateAssetDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	a, err := uc.CreateAsset(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Asset created successfully", a)
}

func (h *Handler) GetAssetByID(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	a, err := uc.GetAssetByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset retrieved successfully", a)
}

func (h *Handler) ListAssets(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListAssets(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Assets retrieved successfully", items, meta)
}

func (h *Handler) UpdateAsset(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateAssetDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	a, err := uc.UpdateAsset(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset updated successfully", a)
}

func (h *Handler) UpdateAssetStatus(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateAssetStatusDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	a, err := uc.UpdateAssetStatus(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset status updated successfully", a)
}

func (h *Handler) RecalculateDepreciation(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	a, err := uc.RecalculateDepreciation(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Depreciation recalculated successfully", a)
}

func (h *Handler) RecalculateAllDepreciation(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	items, err := uc.RecalculateAllDepreciation(h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, "Depreciation recalculated for all assets successfully", items)
}

func (h *Handler) PostDepreciation(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var in struct {
		BookType string `json:"bookType"`
		Period   string `json:"period"`
		CatchUp  bool   `json:"catchUp"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.PostDepreciationForBook(h.ctx(c), in.BookType, in.Period, in.CatchUp)
	if err != nil {
		return err
	}
	return response.OK(c, "Depreciation posted", res)
}

func (h *Handler) DepreciationReport(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	res, err := uc.DepreciationReportForBook(h.ctx(c), c.Query("book"), c.Query("period"))
	if err != nil {
		return err
	}
	return response.OK(c, "Depreciation report retrieved successfully", res)
}

func (h *Handler) DepreciationComparisonReport(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	res, err := uc.DepreciationComparisonReport(h.ctx(c), c.Query("period"))
	if err != nil {
		return err
	}
	return response.OK(c, "Depreciation comparison report retrieved successfully", res)
}

func (h *Handler) GetDepreciationSchedule(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	items, err := uc.GetDepreciationSchedule(h.ctx(c), id, c.Query("book"))
	if err != nil {
		return err
	}
	return response.OK(c, "Depreciation schedule retrieved successfully", items)
}

func (h *Handler) ListAssetAuditLogs(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	items, err := uc.ListAssetAuditLogs(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset audit logs retrieved successfully", items)
}

func (h *Handler) SimulateReassessment(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.CreateReassessmentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.SimulateReassessment(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Reassessment impact simulated", res)
}

func (h *Handler) CreateReassessment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.CreateReassessmentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.CreateReassessment(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Asset reassessment created", res)
}

func (h *Handler) ListReassessments(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	var assetID *uuid.UUID
	if raw := c.Query("assetId"); raw != "" {
		parsed, pErr := uuid.Parse(raw)
		if pErr != nil {
			return apperrors.NewBadRequest("Invalid assetId format")
		}
		assetID = &parsed
	}
	items, err := uc.ListReassessments(h.ctx(c), assetID, c.Query("bookType"), c.Query("status"))
	if err != nil {
		return err
	}
	return response.OK(c, "Asset reassessments retrieved successfully", items)
}

func (h *Handler) GetReassessmentByID(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "reassessmentId")
	if err != nil {
		return err
	}
	item, err := uc.GetReassessmentByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset reassessment retrieved successfully", item)
}

func (h *Handler) SubmitReassessment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "reassessmentId")
	if err != nil {
		return err
	}
	res, err := uc.SubmitReassessment(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset reassessment submitted", res)
}

func (h *Handler) UpdateReassessment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "reassessmentId")
	if err != nil {
		return err
	}
	var dto application.CreateReassessmentDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	res, err := uc.UpdateReassessment(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset reassessment updated", res)
}

func (h *Handler) ApproveReassessment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "reassessmentId")
	if err != nil {
		return err
	}
	var in struct {
		Comments string `json:"comments"`
	}
	_ = c.BodyParser(&in)
	res, err := uc.ApproveReassessment(h.ctx(c), id, in.Comments)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset reassessment approved", res)
}

func (h *Handler) RejectReassessment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "reassessmentId")
	if err != nil {
		return err
	}
	var in struct {
		Reason   string `json:"reason"`
		Comments string `json:"comments"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	reason := in.Reason
	if reason == "" {
		reason = in.Comments
	}
	res, err := uc.RejectReassessment(h.ctx(c), id, reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset reassessment rejected", res)
}

func (h *Handler) CancelReassessment(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "reassessmentId")
	if err != nil {
		return err
	}
	res, err := uc.CancelReassessment(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset reassessment cancelled", res)
}

func (h *Handler) PostAcquisition(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.PostAcquisitionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	a, err := uc.PostAcquisition(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset acquisition posted", a)
}

func (h *Handler) DisposeAsset(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.DisposeAssetDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	a, err := uc.DisposeAsset(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Asset disposed", a)
}

func (h *Handler) ListCategories(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	items, err := uc.ListCategories(h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, "Categories retrieved successfully", items)
}

func (h *Handler) CreateCategory(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	var dto application.CategoryInputDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.CreateCategory(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Category created successfully", item)
}

func (h *Handler) UpdateCategory(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.CategoryInputDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	item, err := uc.UpdateCategory(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Category updated successfully", item)
}

func (h *Handler) DeleteCategory(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteCategory(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Category deleted successfully", nil)
}

func (h *Handler) ListCategoryAssets(c *fiber.Ctx) error {
	uc, err := h.resolveRead(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	items, err := uc.ListCategoryAssets(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Category assets retrieved successfully", items)
}
