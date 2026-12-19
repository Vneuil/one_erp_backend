package http

import (
	"context"

	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	financeInfra "github.com/divinecoid/one-backend/internal/modules/finance/infrastructure"
	inventoryInfra "github.com/divinecoid/one-backend/internal/modules/inventory/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/manufacturing/application"
	"github.com/divinecoid/one-backend/internal/modules/manufacturing/infrastructure"
	productInfra "github.com/divinecoid/one-backend/internal/modules/product/infrastructure"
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

// resolve builds a use-case bound to the caller's own tenant database. The
// schema is migrated and seeded once, at tenant-provision time (see
// module.go's registration with foundation/tenant.RegisterSchema).
// Manufacturing depends on Inventory's and Product's repositories. Since all
// three repositories are stateless wrappers around a *gorm.DB, they are
// simply built fresh against the same tenant database here rather than
// injected once at startup.
func (h *Handler) resolve(c *fiber.Ctx) (application.ManufacturingUseCase, error) {
	tenantDB := middleware.TenantDB(c)
	if tenantDB == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	repo := infrastructure.NewManufacturingRepository(tenantDB)
	inventoryRepo := inventoryInfra.NewInventoryRepository(tenantDB)
	productRepo := productInfra.NewProductRepository(tenantDB)
	finRepo := financeInfra.NewFinanceRepository(tenantDB)
	return application.NewManufacturingUseCase(repo, inventoryRepo, productRepo,
		application.WithLedger(financeApp.NewLedgerPoster(finRepo)),
		application.WithWIPReader(infrastructure.LedgerWIPReader{Repo: finRepo}),
		application.WithQCGateReader(infrastructure.NewQCGateReader(tenantDB))), nil
}

// ctx returns the request context with the active Tenant ID (see
// modules/workspace) attached, so tenant-aware repository queries can read
// it via tenantctx.FromContext without every usecase method needing an
// extra parameter. A nil tenant ID (the common case) means "no filter".
func (h *Handler) ctx(c *fiber.Ctx) context.Context {
	return tenantctx.WithTenantID(c.UserContext(), middleware.CurrentTenantID(c))
}

// BOM

func (h *Handler) CreateBOM(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateBOMDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	b, err := uc.CreateBOM(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "BOM created successfully", b)
}

func (h *Handler) GetBOMByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	b, err := uc.GetBOMByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "BOM retrieved successfully", b)
}

func (h *Handler) ListBOMs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListBOMs(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "BOMs retrieved successfully", items, meta)
}

func (h *Handler) UpdateBOM(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateBOMDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	b, err := uc.UpdateBOM(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "BOM updated successfully", b)
}

// Production orders

func (h *Handler) CreateOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var dto application.CreateProductionOrderDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	o, err := uc.CreateOrder(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Production order created successfully", o)
}

func (h *Handler) GetOrderByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	o, err := uc.GetOrderByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Production order retrieved successfully", o)
}

func (h *Handler) ListOrders(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	var query types.PaginationQuery
	if err := c.QueryParser(&query); err != nil {
		return apperrors.NewBadRequest("Invalid query parameters")
	}
	items, meta, err := uc.ListOrders(h.ctx(c), query)
	if err != nil {
		return err
	}
	return response.SuccessWithMeta(c, fiber.StatusOK, "Production orders retrieved successfully", items, meta)
}

func (h *Handler) ReleaseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	o, err := uc.ReleaseOrder(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Production order released successfully", o)
}

func (h *Handler) PauseOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	o, err := uc.PauseOrder(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Production order paused successfully", o)
}

func (h *Handler) ResumeOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	o, err := uc.ResumeOrder(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Production order resumed successfully", o)
}

func (h *Handler) CancelOrder(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	o, err := uc.CancelOrder(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Production order cancelled successfully", o)
}

func (h *Handler) CompleteBatch(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}

	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.CompleteBatchDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	o, err := uc.CompleteBatch(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Batch completion logged successfully", o)
}

func (h *Handler) GetDashboardSummary(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	summary, err := uc.GetDashboardSummary(h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, "Manufacturing dashboard summary retrieved successfully", summary)
}

func (h *Handler) LogStep(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	orderID, err := parseID(c, "id")
	if err != nil {
		return err
	}
	stepID, err := parseID(c, "stepId")
	if err != nil {
		return err
	}
	var dto application.LogStepDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	o, err := uc.LogStep(h.ctx(c), orderID, stepID, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Process output logged", o)
}

func (h *Handler) ListBatches(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	orderID, err := parseID(c, "id")
	if err != nil {
		return err
	}
	out, err := uc.ListBatches(h.ctx(c), orderID)
	if err != nil {
		return err
	}
	return response.OK(c, "Batches retrieved", out)
}

func (h *Handler) VoidBatch(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	orderID, err := parseID(c, "id")
	if err != nil {
		return err
	}
	batchID, err := parseID(c, "batchId")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	o, err := uc.VoidBatch(h.ctx(c), orderID, batchID, in.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Batch voided", o)
}

func (h *Handler) ListStepLogs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	orderID, err := parseID(c, "id")
	if err != nil {
		return err
	}
	logs, err := uc.ListStepLogs(h.ctx(c), orderID)
	if err != nil {
		return err
	}
	return response.OK(c, "Process logs retrieved", logs)
}

func (h *Handler) VoidStepLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	orderID, err := parseID(c, "id")
	if err != nil {
		return err
	}
	logID, err := parseID(c, "logId")
	if err != nil {
		return err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	o, err := uc.VoidStepLog(h.ctx(c), orderID, logID, in.Reason)
	if err != nil {
		return err
	}
	return response.OK(c, "Process log voided", o)
}

// report resolves the use-case, runs fn and wraps the result as 200 OK.
func report[T any](h *Handler, c *fiber.Ctx, message string, fn func(application.ManufacturingUseCase, context.Context) (T, error)) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	data, err := fn(uc, h.ctx(c))
	if err != nil {
		return err
	}
	return response.OK(c, message, data)
}

func (h *Handler) DailyReport(c *fiber.Ctx) error {
	return report(h, c, "Daily production report retrieved", func(uc application.ManufacturingUseCase, ctx context.Context) (*application.DailyReportDTO, error) {
		return uc.DailyReport(ctx, c.Query("from"), c.Query("to"))
	})
}

func (h *Handler) OrderSummary(c *fiber.Ctx) error {
	return report(h, c, "Production order summary retrieved", func(uc application.ManufacturingUseCase, ctx context.Context) (*application.OrderSummaryDTO, error) {
		return uc.OrderSummary(ctx, c.Query("from"), c.Query("to"))
	})
}

func (h *Handler) ProcessSummary(c *fiber.Ctx) error {
	return report(h, c, "Process summary retrieved", func(uc application.ManufacturingUseCase, ctx context.Context) (*application.ProcessSummaryDTO, error) {
		return uc.ProcessSummary(ctx, c.Query("from"), c.Query("to"))
	})
}

func (h *Handler) WIPReport(c *fiber.Ctx) error {
	return report(h, c, "Work in process report retrieved", func(uc application.ManufacturingUseCase, ctx context.Context) (*application.WIPReportDTO, error) {
		return uc.WIPReport(ctx)
	})
}

type EvaluateConditionsRequest struct {
	ConditionField string  `json:"conditionField"`
	Value          float64 `json:"value"`
}

func (h *Handler) EvaluateConditions(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var req EvaluateConditionsRequest
	if err := c.BodyParser(&req); err != nil {
		return apperrors.NewBadRequest("Format payload kondisi tidak valid")
	}
	res, err := uc.EvaluateOrderRouting(h.ctx(c), id, req.ConditionField, req.Value)
	if err != nil {
		return err
	}
	return response.OK(c, "Kondisi routing berhasil dievaluasi", res)
}

type SetStepQCPassRequest struct {
	QCInspectionID uuid.UUID `json:"qcInspectionId"`
	IsPassed       bool      `json:"isPassed"`
}

func (h *Handler) SetStepQCPass(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	stepID, err := parseID(c, "stepId")
	if err != nil {
		return err
	}
	var req SetStepQCPassRequest
	if err := c.BodyParser(&req); err != nil {
		return apperrors.NewBadRequest("Format payload status QC tidak valid")
	}
	res, err := uc.SetStepQCPass(h.ctx(c), id, stepID, req.QCInspectionID, req.IsPassed)
	if err != nil {
		return err
	}
	return response.OK(c, "Status QC tahap produksi berhasil diperbarui", res)
}

func (h *Handler) GetBackwardTraceability(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	fgBatchNo := c.Params("fgBatchNo")
	records, err := uc.GetBackwardTraceability(h.ctx(c), fgBatchNo)
	if err != nil {
		return err
	}
	return response.OK(c, "Data ketertelusuran batch (backward) berhasil dimuat", records)
}

// ─────────────────────────────────────────────────────────────────────────────
// Requisitions (BPB, PBPK, LPC) Handlers
// ─────────────────────────────────────────────────────────────────────────────

func (h *Handler) ListRequisitions(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	reqType := c.Query("type")
	status := c.Query("status")
	list, err := uc.ListRequisitions(h.ctx(c), reqType, status)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar permintaan bahan berhasil dimuat", list)
}

func (h *Handler) GetRequisitionByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	req, err := uc.GetRequisitionByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Detail permintaan bahan berhasil dimuat", req)
}

func (h *Handler) CreateRequisition(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateMaterialRequisitionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload permohonan bahan tidak valid")
	}
	if dto.RequestedBy == "" {
		claims := middleware.CurrentUser(c)
		if claims != nil {
			dto.RequestedBy = claims.Email
		} else {
			dto.RequestedBy = "Produksi"
		}
	}
	created, err := uc.CreateRequisition(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Dokumen permintaan bahan berhasil dibuat", created)
}

func (h *Handler) UpdateRequisitionStatus(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateRequisitionStatusDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload status tidak valid")
	}
	if dto.IssuedBy == "" {
		if claims := middleware.CurrentUser(c); claims != nil {
			dto.IssuedBy = claims.Email
		}
	}
	if err := uc.UpdateRequisitionStatus(h.ctx(c), id, dto); err != nil {
		return err
	}
	return response.OK(c, "Status dokumen permintaan bahan berhasil diperbarui", fiber.Map{"id": id, "status": dto.Status})
}

func (h *Handler) UpdateRequisition(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateMaterialRequisitionDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload update permintaan bahan tidak valid")
	}
	updated, err := uc.UpdateRequisition(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Dokumen permintaan bahan berhasil diperbarui", updated)
}

// ─────────────────────────────────────────────────────────────────────────────
// Oven Logs (LHO) Handlers
// ─────────────────────────────────────────────────────────────────────────────

func (h *Handler) ListOvenLogs(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	date := c.Query("date")
	ovenNumber := c.Query("ovenNumber")
	logs, err := uc.ListOvenLogs(h.ctx(c), date, ovenNumber)
	if err != nil {
		return err
	}
	return response.OK(c, "Daftar laporan oven (LHO) berhasil dimuat", logs)
}

func (h *Handler) GetOvenLogByID(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	log, err := uc.GetOvenLogByID(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Detail laporan oven berhasil dimuat", log)
}

func (h *Handler) CreateOvenLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.CreateOvenLogDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload laporan oven tidak valid")
	}
	if dto.OperatorName == "" {
		claims := middleware.CurrentUser(c)
		if claims != nil {
			dto.OperatorName = claims.Email
		} else {
			dto.OperatorName = "Operator Oven"
		}
	}
	created, err := uc.CreateOvenLog(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.Created(c, "Laporan harian oven berhasil disimpan", created)
}

func (h *Handler) UpdateOvenLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	var dto application.UpdateOvenLogDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload update laporan oven tidak valid")
	}
	updated, err := uc.UpdateOvenLog(h.ctx(c), id, dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Laporan harian oven berhasil diperbarui", updated)
}

func (h *Handler) DeleteOvenLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	if err := uc.DeleteOvenLog(h.ctx(c), id); err != nil {
		return err
	}
	return response.OK(c, "Laporan harian oven berhasil dihapus", fiber.Map{"id": id})
}

func (h *Handler) PostOvenLog(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}
	posted, err := uc.PostOvenLog(h.ctx(c), id)
	if err != nil {
		return err
	}
	return response.OK(c, "Laporan harian oven berhasil diposting (final)", posted)
}

func (h *Handler) GetForwardTraceability(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	materialBatchNo := c.Params("materialBatchNo")
	records, err := uc.GetForwardTraceability(h.ctx(c), materialBatchNo)
	if err != nil {
		return err
	}
	return response.OK(c, "Data ketertelusuran batch (forward) berhasil dimuat", records)
}

func (h *Handler) GenerateSerialNumbers(c *fiber.Ctx) error {
	uc, err := h.resolve(c)
	if err != nil {
		return err
	}
	var dto application.GenerateSerialNumbersDTO
	if err := c.BodyParser(&dto); err != nil {
		return apperrors.NewBadRequest("Payload serial numbers tidak valid")
	}
	res, err := uc.GenerateSerialNumbers(h.ctx(c), dto)
	if err != nil {
		return err
	}
	return response.OK(c, "Serial barcode berhasil dibuat", res)
}
