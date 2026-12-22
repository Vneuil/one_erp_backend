package application

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	inventoryDomain "github.com/divinecoid/one-backend/internal/modules/inventory/domain"
	"github.com/divinecoid/one-backend/internal/modules/manufacturing/domain"
	productDomain "github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/doclock"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type ManufacturingUseCase interface {
	// BOM
	CreateBOM(ctx context.Context, dto CreateBOMDTO) (*BOMResponseDTO, error)
	GetBOMByID(ctx context.Context, id uuid.UUID) (*BOMResponseDTO, error)
	ListBOMs(ctx context.Context, query types.PaginationQuery) ([]BOMResponseDTO, types.PaginationMeta, error)
	UpdateBOM(ctx context.Context, id uuid.UUID, dto UpdateBOMDTO) (*BOMResponseDTO, error)

	// Production orders
	CreateOrder(ctx context.Context, dto CreateProductionOrderDTO) (*ProductionOrderResponseDTO, error)
	GetOrderByID(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error)
	ListOrders(ctx context.Context, query types.PaginationQuery) ([]ProductionOrderResponseDTO, types.PaginationMeta, error)
	ReleaseOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error)
	PauseOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error)
	ResumeOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error)
	CancelOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error)
	CompleteBatch(ctx context.Context, orderID uuid.UUID, dto CompleteBatchDTO) (*ProductionOrderResponseDTO, error)
	VoidBatch(ctx context.Context, orderID, batchID uuid.UUID, reason string) (*ProductionOrderResponseDTO, error)
	ListBatches(ctx context.Context, orderID uuid.UUID) ([]domain.ProductionBatch, error)
	LogStep(ctx context.Context, orderID, stepID uuid.UUID, dto LogStepDTO) (*ProductionOrderResponseDTO, error)
	ListStepLogs(ctx context.Context, orderID uuid.UUID) ([]domain.ProductionStepLog, error)
	VoidStepLog(ctx context.Context, orderID, logID uuid.UUID, reason string) (*ProductionOrderResponseDTO, error)
	EvaluateOrderRouting(ctx context.Context, orderID uuid.UUID, conditionField string, value float64) (*ProductionOrderResponseDTO, error)
	SetStepQCPass(ctx context.Context, orderID, stepID, qcInspectionID uuid.UUID, isPassed bool) (*ProductionOrderResponseDTO, error)
	GetBackwardTraceability(ctx context.Context, fgBatchNo string) ([]domain.BatchGenealogy, error)
	GetForwardTraceability(ctx context.Context, materialBatchNo string) ([]domain.BatchGenealogy, error)

	// Requisitions (BPB, PBPK, LPC)
	CreateRequisition(ctx context.Context, dto CreateMaterialRequisitionDTO) (*domain.MaterialRequisition, error)
	GetRequisitionByID(ctx context.Context, id uuid.UUID) (*domain.MaterialRequisition, error)
	ListRequisitions(ctx context.Context, reqType string, status string) ([]domain.MaterialRequisition, error)
	UpdateRequisition(ctx context.Context, id uuid.UUID, dto UpdateMaterialRequisitionDTO) (*domain.MaterialRequisition, error)
	UpdateRequisitionStatus(ctx context.Context, id uuid.UUID, dto UpdateRequisitionStatusDTO) error
	ApproveRequisitionByWarehouse(ctx context.Context, id uuid.UUID, dto ApproveRequisitionByWarehouseDTO) (*domain.MaterialRequisition, error)
	EnterProductionFromRequisition(ctx context.Context, id uuid.UUID, dto EnterProductionDTO) (*domain.MaterialRequisition, error)
	RejectRequisition(ctx context.Context, id uuid.UUID, dto RejectRequisitionDTO) (*domain.MaterialRequisition, error)

	// LBB (Laporan Permintaan Bahan Baku — GDG-007-LBB)
	CreateLBBReport(ctx context.Context, dto CreateLBBReportDTO) (*domain.RawMaterialRequestReport, error)
	GetLBBReportByID(ctx context.Context, id uuid.UUID) (*domain.RawMaterialRequestReport, error)
	ListLBBReports(ctx context.Context, requisitionID *uuid.UUID, variantType, status string) ([]domain.RawMaterialRequestReport, error)
	UpdateLBBReport(ctx context.Context, id uuid.UUID, dto UpdateLBBReportDTO) (*domain.RawMaterialRequestReport, error)
	DeleteLBBReport(ctx context.Context, id uuid.UUID) error
	PostLBBReport(ctx context.Context, id uuid.UUID) (*domain.RawMaterialRequestReport, error)

	// Oven Logs (LHO)
	CreateOvenLog(ctx context.Context, dto CreateOvenLogDTO) (*domain.OvenProductionLog, error)
	GetOvenLogByID(ctx context.Context, id uuid.UUID) (*domain.OvenProductionLog, error)
	ListOvenLogs(ctx context.Context, date string, ovenNumber string) ([]domain.OvenProductionLog, error)
	UpdateOvenLog(ctx context.Context, id uuid.UUID, dto UpdateOvenLogDTO) (*domain.OvenProductionLog, error)
	DeleteOvenLog(ctx context.Context, id uuid.UUID) error
	PostOvenLog(ctx context.Context, id uuid.UUID) (*domain.OvenProductionLog, error)

	// LHP (PRO-002-LHP)
	CreateLHP(ctx context.Context, input CreateLHPInput) (*domain.ProductionOutputReport, error)
	GetLHP(ctx context.Context, id uuid.UUID) (*domain.ProductionOutputReport, error)
	ListLHP(ctx context.Context, orderID *uuid.UUID, batchNo, status string) ([]domain.ProductionOutputReport, error)
	UpdateLHP(ctx context.Context, id uuid.UUID, input UpdateLHPInput) (*domain.ProductionOutputReport, error)
	DeleteLHP(ctx context.Context, id uuid.UUID) error
	PostLHP(ctx context.Context, id uuid.UUID) (*domain.ProductionOutputReport, error)

	// LST (GDG-009-LST)
	CreateLST(ctx context.Context, input CreateLSTInput) (*domain.HandoverReport, error)
	GetLST(ctx context.Context, id uuid.UUID) (*domain.HandoverReport, error)
	ListLST(ctx context.Context, lhpID *uuid.UUID, batchNo, status string) ([]domain.HandoverReport, error)
	UpdateLST(ctx context.Context, id uuid.UUID, input UpdateLSTInput) (*domain.HandoverReport, error)
	VerifyLSTByQC(ctx context.Context, id uuid.UUID, qcName string) (*domain.HandoverReport, error)
	AcceptLSTByWarehouse(ctx context.Context, id uuid.UUID, warehouseName string) (*domain.HandoverReport, error)
	DeleteLST(ctx context.Context, id uuid.UUID) error
	PostLST(ctx context.Context, id uuid.UUID) (*domain.HandoverReport, error)
	GenerateLSTFromLHP(ctx context.Context, lhpID uuid.UUID, createdBy string) (*domain.HandoverReport, error)
	GenerateSerialNumbers(ctx context.Context, dto GenerateSerialNumbersDTO) (*SerialNumbersResponseDTO, error)

	// Reports
	DailyReport(ctx context.Context, from, to string) (*DailyReportDTO, error)
	OrderSummary(ctx context.Context, from, to string) (*OrderSummaryDTO, error)
	ProcessSummary(ctx context.Context, from, to string) (*ProcessSummaryDTO, error)
	WIPReport(ctx context.Context) (*WIPReportDTO, error)

	GetDashboardSummary(ctx context.Context) (*DashboardSummaryDTO, error)

	SeedInitialData(ctx context.Context) error
}

// WIPReader reads the Work in Process balance from the general ledger.
type WIPReader interface {
	WIPBalance(ctx context.Context) (float64, error)
}

type manufacturingUseCase struct {
	repo          domain.ManufacturingRepository
	inventoryRepo inventoryDomain.InventoryRepository
	productRepo   productDomain.ProductRepository
	ledger        financeApp.LedgerPoster // optional: books finished goods out of WIP
	wip           WIPReader               // optional: shown on the WIP report
	qcGateReader  QCGateReader            // optional: enforces QC/QA gates (SSO, VMD, PJD, PJC, QCInspection)
}

// Option configures optional collaborators.
type Option func(*manufacturingUseCase)

// WithLedger posts finished goods out of Work in Process for orders whose
// materials were issued beforehand.
func WithLedger(l financeApp.LedgerPoster) Option {
	return func(uc *manufacturingUseCase) { uc.ledger = l }
}

// WithWIPReader adds the ledger's Work in Process balance to the WIP report.
func WithWIPReader(r WIPReader) Option {
	return func(uc *manufacturingUseCase) { uc.wip = r }
}

func NewManufacturingUseCase(repo domain.ManufacturingRepository, inventoryRepo inventoryDomain.InventoryRepository, productRepo productDomain.ProductRepository, opts ...Option) ManufacturingUseCase {
	uc := &manufacturingUseCase{repo: repo, inventoryRepo: inventoryRepo, productRepo: productRepo}
	for _, o := range opts {
		o(uc)
	}
	return uc
}

func (uc *manufacturingUseCase) productInfo(ctx context.Context, id uuid.UUID) (sku, name string) {
	if uc.productRepo == nil {
		return "", ""
	}
	p, err := uc.productRepo.GetByID(ctx, id)
	if err != nil || p == nil {
		return "", ""
	}
	return p.SKU, p.Name
}

func (uc *manufacturingUseCase) warehouseName(ctx context.Context, id uuid.UUID) string {
	if uc.inventoryRepo == nil {
		return ""
	}
	w, err := uc.inventoryRepo.GetWarehouseByID(ctx, id)
	if err != nil || w == nil {
		return ""
	}
	return w.Name
}

// BOM

func (uc *manufacturingUseCase) toBOMResponse(ctx context.Context, b *domain.BillOfMaterial) *BOMResponseDTO {
	sku, name := uc.productInfo(ctx, b.ProductID)
	lines := make([]BOMLineResponseDTO, len(b.Lines))
	for i, l := range b.Lines {
		csku, cname := uc.productInfo(ctx, l.ComponentProductID)
		lines[i] = ToBOMLineResponse(&l, csku, cname)
	}
	processes := make([]BOMProcessResponseDTO, len(b.Processes))
	for i, p := range b.Processes {
		processes[i] = BOMProcessResponseDTO{
			ID:                  p.ID,
			Sequence:            p.Sequence,
			Name:                p.Name,
			StandardMinutes:     p.StandardMinutes,
			LaborRatePerHour:    p.LaborRatePerHour,
			OverheadRatePerHour: p.OverheadRatePerHour,
			Notes:               p.Notes,
			IsConditional:       p.IsConditional,
			ConditionField:      p.ConditionField,
			ConditionOperator:   p.ConditionOperator,
			ConditionValue:      p.ConditionValue,
			ActionOnCondition:   p.ActionOnCondition,
			RequiresQCPass:      p.RequiresQCPass,
			QCProcessCode:       p.QCProcessCode,
		}
	}
	return &BOMResponseDTO{
		ID: b.ID, ProductID: b.ProductID, ProductSKU: sku, ProductName: name,
		Name: b.Name, Version: b.Version, IsActive: b.IsActive, Lines: lines, Processes: processes,
		CreatedAt: b.CreatedAt, CreatedBy: b.CreatedBy, UpdatedAt: b.UpdatedAt, UpdatedBy: b.UpdatedBy,
	}
}

func buildBOMLines(dtos []BOMLineDTO) ([]domain.BOMLine, error) {
	if len(dtos) == 0 {
		return nil, apperrors.NewBadRequest("At least one BOM line is required")
	}
	lines := make([]domain.BOMLine, 0, len(dtos))
	for _, l := range dtos {
		if l.ComponentProductID == uuid.Nil || l.QuantityRequired <= 0 {
			return nil, apperrors.NewBadRequest("Each BOM line requires a componentProductId and a positive quantityRequired")
		}
		lines = append(lines, domain.BOMLine{
			ComponentProductID: l.ComponentProductID,
			QuantityRequired:   l.QuantityRequired,
			Unit:               l.Unit,
		})
	}
	return lines, nil
}

func buildBOMProcesses(dtos []BOMProcessDTO) ([]domain.BOMProcess, error) {
	if len(dtos) > 20 {
		return nil, apperrors.NewBadRequest("A BOM can have at most 20 process steps")
	}
	processes := make([]domain.BOMProcess, 0, len(dtos))
	for i, p := range dtos {
		name := strings.TrimSpace(p.Name)
		if name == "" || p.StandardMinutes < 0 {
			return nil, apperrors.NewBadRequest("Each process step needs a name and a non-negative standard time")
		}
		if p.LaborRatePerHour < 0 || p.OverheadRatePerHour < 0 {
			return nil, apperrors.NewBadRequest("Labour and overhead rates cannot be negative")
		}
		if (p.LaborRatePerHour > 0 || p.OverheadRatePerHour > 0) && p.StandardMinutes <= 0 {
			return nil, apperrors.NewBadRequest("Step " + name + " has a labour/overhead rate but no standard time to apply it to")
		}
		processes = append(processes, domain.BOMProcess{
			Sequence:            i + 1,
			Name:                name,
			StandardMinutes:     p.StandardMinutes,
			LaborRatePerHour:    p.LaborRatePerHour,
			OverheadRatePerHour: p.OverheadRatePerHour,
			Notes:               strings.TrimSpace(p.Notes),
			IsConditional:       p.IsConditional,
			ConditionField:      strings.TrimSpace(p.ConditionField),
			ConditionOperator:   strings.TrimSpace(p.ConditionOperator),
			ConditionValue:      p.ConditionValue,
			ActionOnCondition:   strings.TrimSpace(p.ActionOnCondition),
			RequiresQCPass:      p.RequiresQCPass,
			QCProcessCode:       strings.ToUpper(strings.TrimSpace(p.QCProcessCode)),
		})
	}
	return processes, nil
}

func (uc *manufacturingUseCase) CreateBOM(ctx context.Context, dto CreateBOMDTO) (*BOMResponseDTO, error) {
	if dto.ProductID == uuid.Nil || strings.TrimSpace(dto.Name) == "" {
		return nil, apperrors.NewBadRequest("productId and name are required")
	}
	lines, err := buildBOMLines(dto.Lines)
	if err != nil {
		return nil, err
	}
	processes, err := buildBOMProcesses(dto.Processes)
	if err != nil {
		return nil, err
	}
	version := strings.TrimSpace(dto.Version)
	if version == "" {
		version = "v1.0"
	}
	isActive := true
	if dto.IsActive != nil {
		isActive = *dto.IsActive
	}
	b := &domain.BillOfMaterial{
		ProductID: dto.ProductID,
		Name:      strings.TrimSpace(dto.Name),
		Version:   version,
		IsActive:  isActive,
		Lines:     lines,
		Processes: processes,
	}
	if err := uc.repo.CreateBOM(ctx, b); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create BOM")
	}
	return uc.toBOMResponse(ctx, b), nil
}

func (uc *manufacturingUseCase) UpdateBOM(ctx context.Context, id uuid.UUID, dto UpdateBOMDTO) (*BOMResponseDTO, error) {
	existing, err := uc.repo.GetBOMByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get BOM")
	}
	if existing == nil {
		return nil, apperrors.NewNotFound("BOM not found")
	}

	if dto.ProductID != nil {
		if *dto.ProductID == uuid.Nil {
			return nil, apperrors.NewBadRequest("productId is required")
		}
		existing.ProductID = *dto.ProductID
	}
	if dto.Name != nil {
		trimmed := strings.TrimSpace(*dto.Name)
		if trimmed == "" {
			return nil, apperrors.NewBadRequest("name is required")
		}
		existing.Name = trimmed
	}
	if dto.Version != nil {
		trimmed := strings.TrimSpace(*dto.Version)
		if trimmed == "" {
			trimmed = "v1.0"
		}
		existing.Version = trimmed
	}
	if dto.IsActive != nil {
		existing.IsActive = *dto.IsActive
	}
	if dto.Lines != nil {
		lines, err := buildBOMLines(*dto.Lines)
		if err != nil {
			return nil, err
		}
		for i := range lines {
			lines[i].BOMID = existing.ID
		}
		existing.Lines = lines
	}
	if dto.Processes != nil {
		processes, err := buildBOMProcesses(*dto.Processes)
		if err != nil {
			return nil, err
		}
		for i := range processes {
			processes[i].BOMID = existing.ID
		}
		existing.Processes = processes
	}

	if err := uc.repo.UpdateBOM(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update BOM")
	}
	return uc.toBOMResponse(ctx, existing), nil
}

func (uc *manufacturingUseCase) GetBOMByID(ctx context.Context, id uuid.UUID) (*BOMResponseDTO, error) {
	b, err := uc.repo.GetBOMByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get BOM")
	}
	if b == nil {
		return nil, apperrors.NewNotFound("BOM not found")
	}
	return uc.toBOMResponse(ctx, b), nil
}

func (uc *manufacturingUseCase) ListBOMs(ctx context.Context, query types.PaginationQuery) ([]BOMResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListBOMs(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list BOMs")
	}
	result := make([]BOMResponseDTO, len(items))
	for i, b := range items {
		result[i] = *uc.toBOMResponse(ctx, &b)
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return result, meta, nil
}

// Production orders

func (uc *manufacturingUseCase) toOrderResponse(ctx context.Context, o *domain.ProductionOrder) *ProductionOrderResponseDTO {
	bom, err := uc.repo.GetBOMByID(ctx, o.BOMID)
	bomName := ""
	var productID uuid.UUID
	if err == nil && bom != nil {
		bomName = bom.Name
		productID = bom.ProductID
	}
	sku, name := uc.productInfo(ctx, productID)
	wName := uc.warehouseName(ctx, o.WarehouseID)
	return ToProductionOrderResponse(o, bomName, productID, sku, name, wName)
}

func (uc *manufacturingUseCase) CreateOrder(ctx context.Context, dto CreateProductionOrderDTO) (*ProductionOrderResponseDTO, error) {
	if dto.BOMID == uuid.Nil || dto.WarehouseID == uuid.Nil || dto.QuantityToProduce <= 0 {
		return nil, apperrors.NewBadRequest("bomId, warehouseId and a positive quantityToProduce are required")
	}
	bom, err := uc.repo.GetBOMByID(ctx, dto.BOMID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get BOM")
	}
	if bom == nil {
		return nil, apperrors.NewNotFound("BOM not found")
	}
	warehouse, err := uc.inventoryRepo.GetWarehouseByID(ctx, dto.WarehouseID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get warehouse")
	}
	if warehouse == nil {
		return nil, apperrors.NewNotFound("Warehouse not found")
	}
	if !warehouse.IsActive {
		return nil, apperrors.NewBadRequest("Gudang tidak aktif")
	}

	mode := dto.MaterialMode
	if mode == "" {
		mode = domain.MaterialBackflush
	}
	if mode != domain.MaterialBackflush && mode != domain.MaterialIssued {
		return nil, apperrors.NewBadRequest("materialMode must be backflush or issued")
	}
	if dto.PlannedDate != "" {
		if _, err := time.Parse("2006-01-02", dto.PlannedDate); err != nil {
			return nil, apperrors.NewBadRequest("plannedDate must be YYYY-MM-DD")
		}
	}
	orderNo, err := docseq.Next(ctx, uc.repo, "PRD", dto.PlannedDate)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to number the production order")
	}
	steps := make([]domain.ProductionStep, len(bom.Processes))
	for i, p := range bom.Processes {
		steps[i] = domain.ProductionStep{
			Sequence:            i + 1,
			Name:                p.Name,
			StandardMinutes:     p.StandardMinutes,
			LaborRatePerHour:    p.LaborRatePerHour,
			OverheadRatePerHour: p.OverheadRatePerHour,
			Status:              domain.StepPending,
			RequiresQCPass:      p.RequiresQCPass,
			QCProcessCode:       p.QCProcessCode,
		}
	}
	o := &domain.ProductionOrder{
		BOMID:             dto.BOMID,
		WarehouseID:       dto.WarehouseID,
		QuantityToProduce: dto.QuantityToProduce,
		Status:            domain.OrderPlanned,
		PlannedDate:       dto.PlannedDate,
		OrderNumber:       orderNo,
		MaterialMode:      mode,
		Steps:             steps,
	}
	if err := uc.repo.CreateOrder(ctx, o); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create production order")
	}
	return uc.toOrderResponse(ctx, o), nil
}

func (uc *manufacturingUseCase) GetOrderByID(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error) {
	o, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}
	return uc.toOrderResponse(ctx, o), nil
}

func (uc *manufacturingUseCase) ListOrders(ctx context.Context, query types.PaginationQuery) ([]ProductionOrderResponseDTO, types.PaginationMeta, error) {
	query.SetDefaults()
	items, total, err := uc.repo.ListOrders(ctx, query)
	if err != nil {
		return nil, types.PaginationMeta{}, apperrors.NewInternal(err, "Failed to list production orders")
	}
	result := make([]ProductionOrderResponseDTO, len(items))
	for i, o := range items {
		result[i] = *uc.toOrderResponse(ctx, &o)
	}
	meta := types.NewPaginationMeta(total, query.Page, query.PerPage)
	return result, meta, nil
}

func (uc *manufacturingUseCase) ReleaseOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error) {
	o, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}
	if o.Status != domain.OrderPlanned {
		return nil, apperrors.NewConflict("Only planned production orders can be released")
	}
	if uc.qcGateReader != nil {
		checkDate := strings.TrimSpace(o.PlannedDate)
		if checkDate == "" {
			checkDate = time.Now().Format("2006-01-02")
		}
		if err := uc.qcGateReader.CheckPreOpSanitationForDate(ctx, checkDate); err != nil {
			return nil, err
		}
	}
	o.Status = domain.OrderReleased
	if err := uc.repo.UpdateOrder(ctx, o); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to release production order")
	}
	return uc.toOrderResponse(ctx, o), nil
}

func (uc *manufacturingUseCase) PauseOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error) {
	o, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}
	if o.Status != domain.OrderReleased && o.Status != domain.OrderInProgress {
		return nil, apperrors.NewConflict("Only released or in-progress production orders can be paused")
	}
	o.Status = domain.OrderPaused
	if err := uc.repo.UpdateOrder(ctx, o); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to pause production order")
	}
	return uc.toOrderResponse(ctx, o), nil
}

func (uc *manufacturingUseCase) ResumeOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error) {
	o, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}
	if o.Status != domain.OrderPaused {
		return nil, apperrors.NewConflict("Only paused production orders can be resumed")
	}
	o.Status = domain.OrderInProgress
	if err := uc.repo.UpdateOrder(ctx, o); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to resume production order")
	}
	return uc.toOrderResponse(ctx, o), nil
}

// CancelOrder cancels a production order that has not yet completed. Since
// inventory is only ever touched at successful batch completion (see
// CompleteBatch), cancelling here makes no inventory changes — materials are
// only consumed once a batch has actually been produced.
func (uc *manufacturingUseCase) CancelOrder(ctx context.Context, id uuid.UUID) (*ProductionOrderResponseDTO, error) {
	o, err := uc.repo.GetOrderByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}
	if o.Status == domain.OrderCompleted {
		return nil, apperrors.NewConflict("Completed production orders cannot be cancelled")
	}
	if o.Status == domain.OrderCancelled {
		return nil, apperrors.NewConflict("Production order is already cancelled")
	}
	o.Status = domain.OrderCancelled
	if err := uc.repo.UpdateOrder(ctx, o); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to cancel production order")
	}
	return uc.toOrderResponse(ctx, o), nil
}

// CompleteBatch consumes raw materials per the BOM and produces finished goods,
// writing stock movements through the inventory module's repository so the
// movement ledger stays consistent with the rest of the system.
func (uc *manufacturingUseCase) CompleteBatch(ctx context.Context, orderID uuid.UUID, dto CompleteBatchDTO) (*ProductionOrderResponseDTO, error) {
	if dto.QuantityCompleted <= 0 {
		return nil, apperrors.NewBadRequest("quantityCompleted must be positive")
	}

	o, err := uc.repo.GetOrderByID(ctx, orderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}
	if o.Status != domain.OrderReleased && o.Status != domain.OrderInProgress {
		return nil, apperrors.NewConflict("Only released or in-progress production orders can log batch completions")
	}
	if dto.QuantityCompleted > o.RemainingQuantity() {
		return nil, apperrors.NewBadRequest(fmt.Sprintf("Cannot complete %d units; only %d remaining on this production order", dto.QuantityCompleted, o.RemainingQuantity()))
	}

	if len(o.Steps) > 0 {
		lastNonSkippedIdx := -1
		for i := len(o.Steps) - 1; i >= 0; i-- {
			if !o.Steps[i].IsSkipped && o.Steps[i].Status != domain.StepSkipped {
				lastNonSkippedIdx = i
				break
			}
		}
		if lastNonSkippedIdx >= 0 {
			passed := o.Steps[lastNonSkippedIdx].QuantityDone - o.QuantityCompleted
			if passed < 0 {
				passed = 0
			}
			if dto.QuantityCompleted > passed {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Hanya %d unit yang telah melewati seluruh proses aktif; selesaikan proses sebelum menyelesaikan batch", passed))
			}
		}
	}

	// QC Gate Enforcement (BRL-03, BRL-04)
	for _, s := range o.Steps {
		if s.RequiresQCPass && !s.IsSkipped && !s.QCPassed {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Batch tidak boleh masuk FG: Tahap '%s' memerlukan hasil uji QC LULUS (BRL-03)", s.Name))
		}
	}
	if uc.qcGateReader != nil {
		if err := uc.qcGateReader.CheckBatchReleaseGates(ctx, o.OrderNumber, &o.ID); err != nil {
			return nil, err
		}
	}

	bom, err := uc.repo.GetBOMByID(ctx, o.BOMID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get BOM")
	}
	if bom == nil {
		return nil, apperrors.NewNotFound("BOM not found")
	}

	// With materials issued beforehand nothing is consumed here; the batch only
	// needs the issued materials to cover every unit completed so far.
	issuedMode := o.MaterialMode == domain.MaterialIssued
	consumeLines := bom.Lines
	if issuedMode {
		consumeLines = nil
	}

	completionDate := dto.CompletionDate
	if completionDate == "" {
		completionDate = time.Now().Format("2006-01-02")
	}

	// Consume raw materials, produce finished goods, record the production
	// batch, and update the order's completed-quantity/status all inside a
	// SINGLE database transaction, so a failure partway through can never
	// leave inventory adjusted without the order reflecting completion (or
	// vice versa).
	var result *domain.ProductionOrder
	var batchID uuid.UUID
	err = uc.repo.WithTransactionAndInventory(ctx, func(txRepo domain.ManufacturingRepository, txInv inventoryDomain.InventoryRepository) error {
		if issuedMode {
			issued, err := txInv.SumIssuedByOrder(ctx, o.ID)
			if err != nil {
				return apperrors.NewInternal(err, "Failed to load the materials issued to this order")
			}
			for _, line := range bom.Lines {
				required := int(math.Ceil(line.QuantityRequired*float64(o.QuantityCompleted+dto.QuantityCompleted) - 1e-9))
				if issued[line.ComponentProductID] < required {
					sku, name := uc.productInfo(ctx, line.ComponentProductID)
					return apperrors.NewBadRequest(fmt.Sprintf("Materials issued to this order do not cover %d completed units: %s (%s) needs %d, only %d issued",
						o.QuantityCompleted+dto.QuantityCompleted, name, sku, required, issued[line.ComponentProductID]))
				}
			}
		}

		// Validate sufficient raw material stock before mutating anything.
		for _, line := range consumeLines {
			required := int(line.QuantityRequired * float64(dto.QuantityCompleted))
			level, err := txInv.GetStockLevel(ctx, line.ComponentProductID, o.WarehouseID)
			if err != nil {
				return apperrors.NewInternal(err, "Failed to get component stock level")
			}
			available := 0
			if level != nil {
				available = level.Available()
			}
			if required > available {
				sku, name := uc.productInfo(ctx, line.ComponentProductID)
				return apperrors.NewBadRequest(fmt.Sprintf("Insufficient stock of %s (%s): need %d, only %d available", name, sku, required, available))
			}
		}

		// Consume raw materials.
		for _, line := range consumeLines {
			required := int(line.QuantityRequired * float64(dto.QuantityCompleted))
			if required <= 0 {
				continue
			}
			level, err := txInv.GetStockLevel(ctx, line.ComponentProductID, o.WarehouseID)
			if err != nil {
				return apperrors.NewInternal(err, "Failed to get component stock level")
			}
			if level == nil {
				level = &inventoryDomain.StockLevel{ProductID: line.ComponentProductID, WarehouseID: o.WarehouseID}
			}
			level.Quantity -= required
			if level.Quantity < 0 {
				return apperrors.NewBadRequest("Adjustment would result in negative stock")
			}
			if err := txInv.UpsertStockLevel(ctx, level); err != nil {
				return apperrors.NewInternal(err, "Failed to update component stock level")
			}
			movement := &inventoryDomain.StockMovement{
				ProductID: line.ComponentProductID, WarehouseID: o.WarehouseID,
				Type: inventoryDomain.MovementOut, Quantity: -required, Balance: level.Quantity,
				Reference: o.ID.String(), Reason: "Manufacturing consumption",
			}
			if err := txInv.CreateMovement(ctx, movement); err != nil {
				return apperrors.NewInternal(err, "Failed to record consumption movement")
			}
		}

		// Produce finished goods.
		outLevel, err := txInv.GetStockLevel(ctx, bom.ProductID, o.WarehouseID)
		if err != nil {
			return apperrors.NewInternal(err, "Failed to get finished goods stock level")
		}
		if outLevel == nil {
			outLevel = &inventoryDomain.StockLevel{ProductID: bom.ProductID, WarehouseID: o.WarehouseID}
		}
		outLevel.Quantity += dto.QuantityCompleted
		if err := txInv.UpsertStockLevel(ctx, outLevel); err != nil {
			return apperrors.NewInternal(err, "Failed to update finished goods stock level")
		}
		outMovement := &inventoryDomain.StockMovement{
			ProductID: bom.ProductID, WarehouseID: o.WarehouseID,
			Type: inventoryDomain.MovementIn, Quantity: dto.QuantityCompleted, Balance: outLevel.Quantity,
			Reference: o.ID.String(), Reason: "Manufacturing production",
		}
		if err := txInv.CreateMovement(ctx, outMovement); err != nil {
			return apperrors.NewInternal(err, "Failed to record production movement")
		}

		// Record the production batch and update the order's status, in the
		// same transaction as the inventory mutations above.
		batch := &domain.ProductionBatch{
			ProductionOrderID: o.ID,
			QuantityCompleted: dto.QuantityCompleted,
			CompletionDate:    completionDate,
			Notes:             dto.Notes,
		}
		if err := txRepo.CreateBatch(ctx, batch); err != nil {
			return apperrors.NewInternal(err, "Failed to record production batch")
		}
		batchID = batch.ID

		// Record batch genealogy (BR-62)
		fgBatchNo := OrderLabel(o) + "-" + completionDate
		_, prodName := uc.productInfo(ctx, bom.ProductID)
		for _, line := range bom.Lines {
			csku, cname := uc.productInfo(ctx, line.ComponentProductID)
			rawBatchNo := "RAW-" + csku + "-" + completionDate
			_ = txRepo.CreateGenealogy(ctx, &domain.BatchGenealogy{
				ParentBatchNo:     rawBatchNo,
				ParentProductID:   line.ComponentProductID,
				ParentProductName: cname,
				ChildBatchNo:      fgBatchNo,
				ChildProductID:    bom.ProductID,
				ChildProductName:  prodName,
				ProductionOrderID: o.ID,
				OrderNumber:       OrderLabel(o),
				QuantityUsed:      line.QuantityRequired * float64(dto.QuantityCompleted),
				UoM:               line.Unit,
				RecordedAt:        time.Now(),
			})
		}

		o.QuantityCompleted += dto.QuantityCompleted
		if o.QuantityCompleted >= o.QuantityToProduce {
			o.Status = domain.OrderCompleted
			o.ActualCompletionDate = completionDate
		} else {
			o.Status = domain.OrderInProgress
		}
		if err := txRepo.UpdateOrder(ctx, o); err != nil {
			return apperrors.NewInternal(err, "Failed to update production order")
		}
		result = o
		return nil
	})
	if err != nil {
		return nil, err
	}
	uc.postFinishedGoods(ctx, result, bom, batchID, dto.QuantityCompleted, completionDate, issuedMode)
	return uc.toOrderResponse(ctx, result), nil
}

// FinishedGoodsLedgerEntry moves the material cost of finished units out of
// Work in Process into Inventory (Dr Inventory / Cr Work in Process).
func FinishedGoodsLedgerEntry(batchID uuid.UUID, orderNumber string, cost float64) financeApp.LedgerEntry {
	cost = math.Round(cost*100) / 100
	return financeApp.LedgerEntry{
		SourceDoc: "production-batch:" + batchID.String(),
		Memo:      "Finished goods from " + orderNumber,
		Lines: []financeApp.LedgerLine{
			{AccountCode: financeApp.AccountInventory, Debit: cost, Description: orderNumber},
			{AccountCode: financeApp.AccountWIP, Credit: cost, Description: orderNumber},
		},
	}
}

// materialCostPerUnit is what the BOM's components cost for one finished unit.
func (uc *manufacturingUseCase) materialCostPerUnit(ctx context.Context, bom *domain.BillOfMaterial) float64 {
	var cost float64
	for _, l := range bom.Lines {
		if p, err := uc.productRepo.GetByID(ctx, l.ComponentProductID); err == nil && p != nil {
			cost += l.QuantityRequired * p.CostPrice
		}
	}
	return cost
}

// postFinishedGoods books a batch out of WIP into Inventory: the issued
// materials (orders whose materials were issued beforehand) plus the labour and
// overhead the batch's units collected on their way through the routing. A
// failure is logged and does not undo the production.
func (uc *manufacturingUseCase) postFinishedGoods(ctx context.Context, o *domain.ProductionOrder, bom *domain.BillOfMaterial, batchID uuid.UUID, qty int, date string, issuedMode bool) {
	labor, overhead := o.ConversionPerUnit()
	conversion := labor + overhead
	material := uc.materialCostPerUnit(ctx, bom)
	if conversion > 0 {
		applied := uc.updateProductCost(ctx, bom.ProductID, qty, material+conversion)
		if err := uc.repo.SetBatchCost(ctx, batchID, round2(material+conversion), applied); err != nil {
			slog.Error("manufacturing: failed to record the batch unit cost", "batch", batchID, "error", err)
		}
	}
	if uc.ledger == nil {
		return
	}
	cost := conversion * float64(qty)
	if issuedMode {
		cost += material * float64(qty)
	}
	if cost <= 0 {
		return
	}
	e := FinishedGoodsLedgerEntry(batchID, OrderLabel(o), cost)
	if err := uc.ledger.PostEntryOn(ctx, date, e.SourceDoc, e.Memo, e.Lines); err != nil {
		slog.Error("manufacturing: failed to post finished goods", "order", o.ID, "error", err)
	}
}

func (uc *manufacturingUseCase) GetDashboardSummary(ctx context.Context) (*DashboardSummaryDTO, error) {
	activeBOMs, err := uc.repo.CountActiveBOMs(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to count active BOMs")
	}

	ordersByStatus, err := uc.repo.CountOrdersByStatus(ctx)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to count orders by status")
	}

	monthStart := time.Now().Format("2006-01") + "-01"
	unitsCompleted, err := uc.repo.SumQuantityCompletedSince(ctx, monthStart)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to sum completed quantity")
	}

	upcoming, err := uc.repo.ListUpcomingOrders(ctx, 5)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list upcoming orders")
	}
	upcomingDTOs := make([]ProductionOrderResponseDTO, len(upcoming))
	for i := range upcoming {
		upcomingDTOs[i] = *uc.toOrderResponse(ctx, &upcoming[i])
	}

	return &DashboardSummaryDTO{
		ActiveBOMs:              activeBOMs,
		OrdersByStatus:          ordersByStatus,
		UnitsCompletedThisMonth: unitsCompleted,
		UpcomingOrders:          upcomingDTOs,
	}, nil
}

// SeedInitialData creates a sample BOM referencing the first available product, if any.
func (uc *manufacturingUseCase) SeedInitialData(ctx context.Context) error {
	count, err := uc.repo.CountBOMs(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	products, _, err := uc.productRepo.List(ctx, types.PaginationQuery{Page: 1, PerPage: 2})
	if err != nil || len(products) < 2 {
		return nil
	}

	b := &domain.BillOfMaterial{
		ProductID: products[0].ID,
		Name:      products[0].Name + " Recipe",
		Version:   "v1.0",
		IsActive:  true,
		Lines: []domain.BOMLine{
			{
				ComponentProductID: products[1].ID,
				QuantityRequired:   1,
				Unit:               products[1].Unit,
			},
		},
	}
	return uc.repo.CreateBOM(ctx, b)
}

func (uc *manufacturingUseCase) EvaluateOrderRouting(ctx context.Context, orderID uuid.UUID, conditionField string, value float64) (*ProductionOrderResponseDTO, error) {
	o, err := uc.repo.GetOrderByID(ctx, orderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}

	now := time.Now()
	isMoisture := strings.EqualFold(conditionField, "moisture_content") || strings.EqualFold(conditionField, "kadar_air") || strings.EqualFold(conditionField, "air")

	for i := range o.Steps {
		s := &o.Steps[i]
		stepNameLower := strings.ToLower(s.Name)

		// Rule BRL-01: Kadar Air <= 2.0% -> skip Ayak 1, Oven, Pendinginan; > 2.0% -> required
		if isMoisture {
			if strings.Contains(stepNameLower, "ayak 1") || strings.Contains(stepNameLower, "oven") || strings.Contains(stepNameLower, "pendinginan") {
				if value <= 2.0 {
					s.IsSkipped = true
					s.Status = domain.StepSkipped
					s.SkipReason = fmt.Sprintf("Dilewati otomatis karena kadar air %.2f%% <= 2.0%% (BRL-01)", value)
					s.SkippedAt = &now
				} else {
					if s.IsSkipped || s.Status == domain.StepSkipped {
						s.IsSkipped = false
						s.Status = domain.StepPending
						s.SkipReason = ""
						s.SkippedAt = nil
					}
				}
				if err := uc.repo.UpdateStep(ctx, s); err != nil {
					return nil, apperrors.NewInternal(err, "Failed to update process step")
				}
			}
		}
	}

	updated, err := uc.repo.GetOrderByID(ctx, orderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to reload production order")
	}
	return uc.toOrderResponse(ctx, updated), nil
}

func (uc *manufacturingUseCase) SetStepQCPass(ctx context.Context, orderID, stepID, qcInspectionID uuid.UUID, isPassed bool) (*ProductionOrderResponseDTO, error) {
	o, err := uc.repo.GetOrderByID(ctx, orderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to get production order")
	}
	if o == nil {
		return nil, apperrors.NewNotFound("Production order not found")
	}

	if isPassed && uc.qcGateReader != nil && qcInspectionID != uuid.Nil {
		if err := uc.qcGateReader.VerifyInspectionPassed(ctx, qcInspectionID); err != nil {
			return nil, err
		}
	}

	for i := range o.Steps {
		s := &o.Steps[i]
		if s.ID == stepID {
			s.RequiresQCPass = true
			s.QCPassed = isPassed
			s.QCInspectionID = &qcInspectionID
			if isPassed && s.QuantityDone == 0 {
				s.QuantityDone = o.QuantityToProduce
				s.Status = domain.StepDone
				s.CompletedDate = time.Now().Format("2006-01-02")
			}
			if err := uc.repo.UpdateStep(ctx, s); err != nil {
				return nil, apperrors.NewInternal(err, "Failed to update process step")
			}
			break
		}
	}

	updated, err := uc.repo.GetOrderByID(ctx, orderID)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to reload production order")
	}
	return uc.toOrderResponse(ctx, updated), nil
}

func (uc *manufacturingUseCase) GetBackwardTraceability(ctx context.Context, fgBatchNo string) ([]domain.BatchGenealogy, error) {
	records, err := uc.repo.GetBackwardTraceability(ctx, strings.TrimSpace(fgBatchNo))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load backward traceability")
	}
	return records, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Requisitions (BPB, PBPK, LPC) and LBB are implemented in bpb_lbb.go
// ─────────────────────────────────────────────────────────────────────────────

// ─────────────────────────────────────────────────────────────────────────────
// Oven Logs (LHO) Implementation
// ─────────────────────────────────────────────────────────────────────────────

func (uc *manufacturingUseCase) CreateOvenLog(ctx context.Context, dto CreateOvenLogDTO) (*domain.OvenProductionLog, error) {
	logNo, err := docseq.Next(ctx, uc.repo, "LHO", dto.Date)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to generate oven log number")
	}

	var totalWet, totalDry float64
	cycles := make([]domain.OvenCycleLine, 0, len(dto.Cycles))
	for _, c := range dto.Cycles {
		if c.MoistureContent > 2.0 {
			return nil, apperrors.NewBadRequest(fmt.Sprintf("Siklus #%d memiliki kadar air %.2f%% melebihi batas maksimal LHO 2.0%%; lakukan re-oven sebelum menyimpan", c.CycleNumber, c.MoistureContent))
		}
		paperWeight := c.PaperWeight
		if c.TrayCount > 0 {
			paperWeight = math.Round(float64(c.TrayCount)*0.02*10000) / 10000
		}
		netWet := c.NetWetWeight
		if netWet <= 0 {
			netWet = c.GrossInWeight - c.TrayWeight - paperWeight
			if netWet < 0 {
				netWet = 0
			}
		}
		netDry := c.GrossOutWeight - c.TrayWeight - paperWeight
		if netDry < 0 {
			netDry = 0
		}
		var lossPct float64
		if netWet > 0 {
			lossPct = math.Round((((netWet-netDry)/netWet)*100)*100) / 100
		}
		totalWet += netWet
		totalDry += netDry

		cycles = append(cycles, domain.OvenCycleLine{
			CycleNumber:         c.CycleNumber,
			TimeIn:              c.TimeIn,
			TimeOut:             c.TimeOut,
			Temperature:         c.Temperature,
			FinalTemperature:    c.FinalTemperature,
			TrayCount:           c.TrayCount,
			TrayWeight:          c.TrayWeight,
			PaperWeight:         paperWeight,
			GrossInWeight:       c.GrossInWeight,
			GrossOutWeight:      c.GrossOutWeight,
			NetWetWeight:        netWet,
			NetDryWeight:        netDry,
			MoistureLossPercent: lossPct,
			MoistureContent:     c.MoistureContent,
			Notes:               c.Notes,
		})
	}

	var avgLoss float64
	if totalWet > 0 {
		avgLoss = ((totalWet - totalDry) / totalWet) * 100
	}

	log := &domain.OvenProductionLog{
		DocumentLockFields: types.DocumentLockFields{DocumentStatus: types.DocStatusDraft},
		LogNo:              logNo,
		ProductionOrderID:  dto.ProductionOrderID,
		OrderNumber:        dto.OrderNumber,
		ProductCode:        strings.TrimSpace(dto.ProductCode),
		Date:               dto.Date,
		OvenNumber:         dto.OvenNumber,
		OperatorName:       dto.OperatorName,
		Shift:              dto.Shift,
		TotalCycles:        len(cycles),
		TotalWetWeight:     totalWet,
		TotalDryWeight:     totalDry,
		AvgMoistureLoss:    avgLoss,
		Notes:              dto.Notes,
		Cycles:             cycles,
	}

	if err := uc.repo.CreateOvenLog(ctx, log); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to create oven production log")
	}
	return log, nil
}

func buildOvenCycles(ovenLogID uuid.UUID, rawCycles []OvenCycleLineDTO) ([]domain.OvenCycleLine, float64, float64, float64) {
	var totalWet, totalDry float64
	cycles := make([]domain.OvenCycleLine, 0, len(rawCycles))
	for _, c := range rawCycles {
		paperWeight := c.PaperWeight
		if c.TrayCount > 0 {
			paperWeight = math.Round(float64(c.TrayCount)*0.02*10000) / 10000
		}
		netWet := c.NetWetWeight
		if netWet <= 0 {
			netWet = c.GrossInWeight - c.TrayWeight - paperWeight
			if netWet < 0 {
				netWet = 0
			}
		}
		netDry := c.GrossOutWeight - c.TrayWeight - paperWeight
		if netDry < 0 {
			netDry = 0
		}
		var lossPct float64
		if netWet > 0 {
			lossPct = math.Round((((netWet-netDry)/netWet)*100)*100) / 100
		}
		totalWet += netWet
		totalDry += netDry

		cycles = append(cycles, domain.OvenCycleLine{
			OvenLogID:           ovenLogID,
			CycleNumber:         c.CycleNumber,
			TimeIn:              c.TimeIn,
			TimeOut:             c.TimeOut,
			Temperature:         c.Temperature,
			FinalTemperature:    c.FinalTemperature,
			TrayCount:           c.TrayCount,
			TrayWeight:          c.TrayWeight,
			PaperWeight:         paperWeight,
			GrossInWeight:       c.GrossInWeight,
			GrossOutWeight:      c.GrossOutWeight,
			NetWetWeight:        netWet,
			NetDryWeight:        netDry,
			MoistureLossPercent: lossPct,
			MoistureContent:     c.MoistureContent,
			Notes:               c.Notes,
		})
	}
	var avgLoss float64
	if totalWet > 0 {
		avgLoss = ((totalWet - totalDry) / totalWet) * 100
	}
	return cycles, totalWet, totalDry, avgLoss
}

func (uc *manufacturingUseCase) UpdateOvenLog(ctx context.Context, id uuid.UUID, dto UpdateOvenLogDTO) (*domain.OvenProductionLog, error) {
	existing, err := uc.repo.GetOvenLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Oven log not found")
	}
	if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
		return nil, err
	}

	if dto.OrderNumber != "" {
		existing.OrderNumber = dto.OrderNumber
	}
	if dto.ProductCode != "" {
		existing.ProductCode = strings.TrimSpace(dto.ProductCode)
	}
	if dto.Date != "" {
		existing.Date = dto.Date
	}
	if dto.OvenNumber != "" {
		existing.OvenNumber = dto.OvenNumber
	}
	if dto.OperatorName != "" {
		existing.OperatorName = dto.OperatorName
	}
	if dto.Shift != "" {
		existing.Shift = dto.Shift
	}
	if dto.Notes != "" {
		existing.Notes = dto.Notes
	}

	if dto.Cycles != nil {
		for _, c := range dto.Cycles {
			if c.MoistureContent > 2.0 {
				return nil, apperrors.NewBadRequest(fmt.Sprintf("Siklus #%d memiliki kadar air %.2f%% melebihi batas maksimal LHO 2.0%%; lakukan re-oven sebelum menyimpan", c.CycleNumber, c.MoistureContent))
			}
		}
		cycles, totalWet, totalDry, avgLoss := buildOvenCycles(existing.ID, dto.Cycles)
		existing.Cycles = cycles
		existing.TotalCycles = len(cycles)
		existing.TotalWetWeight = totalWet
		existing.TotalDryWeight = totalDry
		existing.AvgMoistureLoss = avgLoss
	}

	if err := uc.repo.UpdateOvenLog(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to update oven production log")
	}
	return uc.repo.GetOvenLogByID(ctx, existing.ID)
}

func (uc *manufacturingUseCase) DeleteOvenLog(ctx context.Context, id uuid.UUID) error {
	existing, err := uc.repo.GetOvenLogByID(ctx, id)
	if err != nil {
		return apperrors.NewNotFound("Oven log not found")
	}
	if err := doclock.CheckModificationCtx(ctx, existing.DocumentStatus); err != nil {
		return err
	}
	if err := uc.repo.DeleteOvenLog(ctx, id); err != nil {
		return apperrors.NewInternal(err, "Failed to delete oven production log")
	}
	return nil
}

func (uc *manufacturingUseCase) PostOvenLog(ctx context.Context, id uuid.UUID) (*domain.OvenProductionLog, error) {
	existing, err := uc.repo.GetOvenLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Oven log not found")
	}
	if existing.IsPosted() {
		return nil, apperrors.NewConflict("Laporan harian oven sudah diposting (final)")
	}
	existing.MarkPosted(actor.DisplayNameFrom(ctx))
	if err := uc.repo.UpdateOvenLog(ctx, existing); err != nil {
		return nil, apperrors.NewInternal(err, "Failed to post oven production log")
	}
	return uc.repo.GetOvenLogByID(ctx, existing.ID)
}

func (uc *manufacturingUseCase) GetOvenLogByID(ctx context.Context, id uuid.UUID) (*domain.OvenProductionLog, error) {
	log, err := uc.repo.GetOvenLogByID(ctx, id)
	if err != nil {
		return nil, apperrors.NewNotFound("Oven log not found")
	}
	return log, nil
}

func (uc *manufacturingUseCase) ListOvenLogs(ctx context.Context, date string, ovenNumber string) ([]domain.OvenProductionLog, error) {
	logs, err := uc.repo.ListOvenLogs(ctx, date, ovenNumber)
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to list oven logs")
	}
	return logs, nil
}

func (uc *manufacturingUseCase) GetForwardTraceability(ctx context.Context, materialBatchNo string) ([]domain.BatchGenealogy, error) {
	records, err := uc.repo.GetForwardTraceability(ctx, strings.TrimSpace(materialBatchNo))
	if err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load forward traceability")
	}
	return records, nil
}

func (uc *manufacturingUseCase) GenerateSerialNumbers(ctx context.Context, dto GenerateSerialNumbersDTO) (*SerialNumbersResponseDTO, error) {
	if dto.Quantity <= 0 {
		return nil, apperrors.NewBadRequest("Kuantitas serial barcode harus lebih dari 0")
	}
	if dto.Quantity > 5000 {
		return nil, apperrors.NewBadRequest("Maksimal 5000 barcode serial per generate")
	}
	suppCode := strings.TrimSpace(dto.SupplierCode)
	if suppCode == "" {
		suppCode = "PW"
	}
	serials := make([]string, dto.Quantity)
	for i := 1; i <= dto.Quantity; i++ {
		serials[i-1] = fmt.Sprintf("26N48%s%03d", suppCode, i)
	}
	return &SerialNumbersResponseDTO{
		BatchNo: dto.BatchNo,
		Serials: serials,
		Count:   len(serials),
	}, nil
}
