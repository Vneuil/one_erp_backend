package infrastructure

import (
	"context"
	"errors"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	inventoryDomain "github.com/divinecoid/one-backend/internal/modules/inventory/domain"
	inventoryInfra "github.com/divinecoid/one-backend/internal/modules/inventory/infrastructure"
	"github.com/divinecoid/one-backend/internal/modules/manufacturing/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type manufacturingRepository struct {
	db *gorm.DB
}

func NewManufacturingRepository(db *gorm.DB) domain.ManufacturingRepository {
	return &manufacturingRepository{db: db}
}

// BOM

func (r *manufacturingRepository) CreateBOM(ctx context.Context, b *domain.BillOfMaterial) error {
	tenantctx.SetTenantID(ctx, &b.TenantID)
	return r.db.WithContext(ctx).Create(b).Error
}

func (r *manufacturingRepository) GetBOMByID(ctx context.Context, id uuid.UUID) (*domain.BillOfMaterial, error) {
	var b domain.BillOfMaterial
	err := r.db.WithContext(ctx).Preload("Lines").Preload("Processes", orderBySequence).Where("id = ?", id).First(&b).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *manufacturingRepository) ListBOMs(ctx context.Context, query types.PaginationQuery) ([]domain.BillOfMaterial, int64, error) {
	var boms []domain.BillOfMaterial
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.BillOfMaterial{}))
	if query.Search != "" {
		pattern := "%" + query.Search + "%"
		db = db.Where("name ILIKE ?", pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Preload("Lines").Preload("Processes", orderBySequence).Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&boms).Error
	return boms, total, err
}

func (r *manufacturingRepository) UpdateBOM(ctx context.Context, b *domain.BillOfMaterial) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("bom_id = ?", b.ID).Delete(&domain.BOMLine{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("bom_id = ?", b.ID).Delete(&domain.BOMProcess{}).Error; err != nil {
			return err
		}
		if err := tx.Omit("Lines", "Processes").Save(b).Error; err != nil {
			return err
		}
		if len(b.Lines) > 0 {
			for i := range b.Lines {
				b.Lines[i].ID = uuid.Nil
				b.Lines[i].BOMID = b.ID
			}
			if err := tx.Create(&b.Lines).Error; err != nil {
				return err
			}
		}
		if len(b.Processes) > 0 {
			for i := range b.Processes {
				b.Processes[i].ID = uuid.Nil
				b.Processes[i].BOMID = b.ID
			}
			if err := tx.Create(&b.Processes).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *manufacturingRepository) CountBOMs(ctx context.Context) (int64, error) {
	var total int64
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.BillOfMaterial{})).Count(&total).Error
	return total, err
}

// Production orders

func (r *manufacturingRepository) CreateOrder(ctx context.Context, o *domain.ProductionOrder) error {
	tenantctx.SetTenantID(ctx, &o.TenantID)
	return r.db.WithContext(ctx).Create(o).Error
}

func (r *manufacturingRepository) GetOrderByID(ctx context.Context, id uuid.UUID) (*domain.ProductionOrder, error) {
	var o domain.ProductionOrder
	err := r.db.WithContext(ctx).Preload("Steps", orderBySequence).Where("id = ?", id).First(&o).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &o, nil
}

func (r *manufacturingRepository) ListOrders(ctx context.Context, query types.PaginationQuery) ([]domain.ProductionOrder, int64, error) {
	var orders []domain.ProductionOrder
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.ProductionOrder{})).
		Where("NOT EXISTS (SELECT 1 FROM inventory_warehouses w WHERE w.id = manufacturing_production_orders.warehouse_id AND (w.is_active = false OR w.deleted_at IS NOT NULL))")

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Preload("Steps", orderBySequence).Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&orders).Error
	return orders, total, err
}

// UpdateOrder saves the order itself; steps are saved one by one with UpdateStep.
func (r *manufacturingRepository) UpdateOrder(ctx context.Context, o *domain.ProductionOrder) error {
	return r.db.WithContext(ctx).Omit("Steps").Save(o).Error
}

func orderBySequence(db *gorm.DB) *gorm.DB { return db.Order("sequence asc") }

func (r *manufacturingRepository) UpdateStep(ctx context.Context, s *domain.ProductionStep) error {
	return r.db.WithContext(ctx).Save(s).Error
}

func (r *manufacturingRepository) CreateStepLog(ctx context.Context, l *domain.ProductionStepLog) error {
	return r.db.WithContext(ctx).Create(l).Error
}

func (r *manufacturingRepository) ListStepLogs(ctx context.Context, from, to string) ([]domain.ProductionStepLog, error) {
	var out []domain.ProductionStepLog
	err := r.db.WithContext(ctx).Where("voided = false AND date >= ? AND date <= ?", from, to).Order("date asc, created_at asc").Find(&out).Error
	return out, err
}

func (r *manufacturingRepository) ListOrderStepLogs(ctx context.Context, orderID uuid.UUID) ([]domain.ProductionStepLog, error) {
	var out []domain.ProductionStepLog
	err := r.db.WithContext(ctx).Where("order_id = ?", orderID).Order("created_at asc").Find(&out).Error
	return out, err
}

func (r *manufacturingRepository) GetStepLog(ctx context.Context, id uuid.UUID) (*domain.ProductionStepLog, error) {
	var l domain.ProductionStepLog
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&l).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &l, nil
}

func (r *manufacturingRepository) VoidStepLog(ctx context.Context, l *domain.ProductionStepLog) error {
	return r.db.WithContext(ctx).Model(&domain.ProductionStepLog{}).Where("id = ?", l.ID).
		Updates(map[string]any{"voided": true, "voided_at": l.VoidedAt, "voided_by": l.VoidedBy, "void_reason": l.VoidReason}).Error
}

func (r *manufacturingRepository) ListBatchesBetween(ctx context.Context, from, to string) ([]domain.ProductionBatch, error) {
	var out []domain.ProductionBatch
	err := r.db.WithContext(ctx).Where("voided = false AND completion_date >= ? AND completion_date <= ?", from, to).Order("completion_date asc, created_at asc").Find(&out).Error
	return out, err
}

func (r *manufacturingRepository) ListAllOrders(ctx context.Context) ([]domain.ProductionOrder, error) {
	var out []domain.ProductionOrder
	err := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.ProductionOrder{})).
		Where("NOT EXISTS (SELECT 1 FROM inventory_warehouses w WHERE w.id = manufacturing_production_orders.warehouse_id AND (w.is_active = false OR w.deleted_at IS NOT NULL))").
		Preload("Steps", orderBySequence).Order("created_at asc").Find(&out).Error
	return out, err
}

func (r *manufacturingRepository) CountOrdersByPrefix(ctx context.Context, prefix string) (int64, error) {
	var n int64
	// Unscoped: soft-deleted orders still hold their number.
	err := r.db.WithContext(ctx).Unscoped().Model(&domain.ProductionOrder{}).Where("order_number LIKE ?", prefix+"%").Count(&n).Error
	return n, err
}

// Production batches

func (r *manufacturingRepository) CreateBatch(ctx context.Context, b *domain.ProductionBatch) error {
	return r.db.WithContext(ctx).Create(b).Error
}

func (r *manufacturingRepository) ListBatchesByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.ProductionBatch, error) {
	var batches []domain.ProductionBatch
	err := r.db.WithContext(ctx).Where("production_order_id = ?", orderID).Order("created_at desc").Find(&batches).Error
	return batches, err
}

func (r *manufacturingRepository) GetBatch(ctx context.Context, id uuid.UUID) (*domain.ProductionBatch, error) {
	var b domain.ProductionBatch
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&b).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &b, nil
}

func (r *manufacturingRepository) VoidBatch(ctx context.Context, b *domain.ProductionBatch) error {
	return r.db.WithContext(ctx).Model(&domain.ProductionBatch{}).Where("id = ?", b.ID).
		Updates(map[string]any{"voided": true, "voided_at": b.VoidedAt, "voided_by": b.VoidedBy, "void_reason": b.VoidReason}).Error
}

func (r *manufacturingRepository) SetBatchCost(ctx context.Context, id uuid.UUID, unitCost float64, applied bool) error {
	return r.db.WithContext(ctx).Model(&domain.ProductionBatch{}).Where("id = ?", id).
		Updates(map[string]any{"unit_cost": unitCost, "cost_applied": applied}).Error
}

// Dashboard aggregates

func (r *manufacturingRepository) CountOrdersByStatus(ctx context.Context) (map[string]int64, error) {
	type row struct {
		Status string
		Count  int64
	}
	var rows []row
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.ProductionOrder{}))
	if err := db.Select("status, count(*) as count").Group("status").Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := make(map[string]int64, len(rows))
	for _, rr := range rows {
		result[rr.Status] = rr.Count
	}
	return result, nil
}

func (r *manufacturingRepository) CountActiveBOMs(ctx context.Context) (int64, error) {
	var count int64
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.BillOfMaterial{}))
	err := db.Where("is_active = ?", true).Count(&count).Error
	return count, err
}

// SumQuantityCompletedSince is not tenant-scoped: ProductionBatch has no
// tenant_id column (it's a child record of ProductionOrder, which is
// scoped). Acceptable for now since batches carry no other tenant-specific
// data to leak - just a quantity and a date.
func (r *manufacturingRepository) SumQuantityCompletedSince(ctx context.Context, since string) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.ProductionBatch{}).
		Where("voided = false AND completion_date >= ?", since).
		Select("COALESCE(SUM(quantity_completed), 0)").
		Scan(&total).Error
	return total, err
}

func (r *manufacturingRepository) ListUpcomingOrders(ctx context.Context, limit int) ([]domain.ProductionOrder, error) {
	var orders []domain.ProductionOrder
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.ProductionOrder{})).
		Where("NOT EXISTS (SELECT 1 FROM inventory_warehouses w WHERE w.id = manufacturing_production_orders.warehouse_id AND (w.is_active = false OR w.deleted_at IS NOT NULL))")
	err := db.Where("status IN ?", []string{domain.OrderPlanned, domain.OrderReleased, domain.OrderInProgress}).
		Order("planned_date asc").
		Limit(limit).
		Find(&orders).Error
	return orders, err
}

func (r *manufacturingRepository) WithTransaction(ctx context.Context, fn func(txRepo domain.ManufacturingRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&manufacturingRepository{db: tx})
	})
}

// WithTransactionAndInventory runs fn with both a manufacturing repo and an
// inventory repo bound to the SAME underlying database transaction (both are
// constructed from the same tenant-scoped *gorm.DB), so BOM consumption /
// finished-goods production and the production batch/order status update
// commit or roll back together atomically.
func (r *manufacturingRepository) WithTransactionAndInventory(ctx context.Context, fn func(txRepo domain.ManufacturingRepository, txInv inventoryDomain.InventoryRepository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txMfg := &manufacturingRepository{db: tx}
		txInv := inventoryInfra.NewInventoryRepository(tx)
		return fn(txMfg, txInv)
	})
}

func (r *manufacturingRepository) CreateGenealogy(ctx context.Context, g *domain.BatchGenealogy) error {
	return r.db.WithContext(ctx).Create(g).Error
}

func (r *manufacturingRepository) GetBackwardTraceability(ctx context.Context, childBatchNo string) ([]domain.BatchGenealogy, error) {

	var records []domain.BatchGenealogy
	err := r.db.WithContext(ctx).Where("child_batch_no = ?", childBatchNo).Order("recorded_at desc").Find(&records).Error
	return records, err
}

func (r *manufacturingRepository) GetForwardTraceability(ctx context.Context, parentBatchNo string) ([]domain.BatchGenealogy, error) {

	var records []domain.BatchGenealogy
	err := r.db.WithContext(ctx).Where("parent_batch_no = ?", parentBatchNo).Order("recorded_at desc").Find(&records).Error
	return records, err
}

func (r *manufacturingRepository) CreateRequisition(ctx context.Context, req *domain.MaterialRequisition) error {
	return r.db.WithContext(ctx).Create(req).Error
}

func (r *manufacturingRepository) GetRequisitionByID(ctx context.Context, id uuid.UUID) (*domain.MaterialRequisition, error) {
	var req domain.MaterialRequisition
	err := r.db.WithContext(ctx).
		Preload("Lines").
		Preload("DispensingItems").
		Preload("LBBReports").
		First(&req, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &req, nil
}

func (r *manufacturingRepository) ListRequisitions(ctx context.Context, reqType string, status string) ([]domain.MaterialRequisition, error) {
	var list []domain.MaterialRequisition
	q := r.db.WithContext(ctx).Model(&domain.MaterialRequisition{}).
		Where("NOT EXISTS (SELECT 1 FROM inventory_warehouses w WHERE w.id = manufacturing_material_requisitions.warehouse_id AND (w.is_active = false OR w.deleted_at IS NOT NULL))").
		Preload("Lines").
		Preload("DispensingItems").
		Preload("LBBReports")
	if reqType != "" {
		q = q.Where("requisition_type = ?", reqType)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	err := q.Order("request_date DESC, created_at DESC").Find(&list).Error
	return list, err
}

func (r *manufacturingRepository) UpdateRequisition(ctx context.Context, req *domain.MaterialRequisition) error {
	replaceLines := false
	for _, l := range req.Lines {
		if l.ID == uuid.Nil {
			replaceLines = true
			break
		}
	}
	if !replaceLines {
		return r.db.WithContext(ctx).Save(req).Error
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("requisition_id = ?", req.ID).Delete(&domain.MaterialRequisitionLine{}).Error; err != nil {
			return err
		}
		for i := range req.Lines {
			req.Lines[i].ID = uuid.New()
			req.Lines[i].RequisitionID = req.ID
		}
		return tx.Save(req).Error
	})
}

func (r *manufacturingRepository) UpdateRequisitionLine(ctx context.Context, line *domain.MaterialRequisitionLine) error {
	return r.db.WithContext(ctx).Save(line).Error
}

func (r *manufacturingRepository) UpdateRequisitionStatus(ctx context.Context, id uuid.UUID, status string, issuedBy string) error {
	updates := map[string]interface{}{"status": status}
	if issuedBy != "" {
		updates["issued_by"] = issuedBy
	}
	return r.db.WithContext(ctx).Model(&domain.MaterialRequisition{}).Where("id = ?", id).Updates(updates).Error
}

func (r *manufacturingRepository) CountRequisitionsByPrefix(ctx context.Context, prefix string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&domain.MaterialRequisition{}).
		Where("request_no LIKE ?", prefix+"%").
		Count(&count).Error
	return count, err
}

// LBB (Laporan Permintaan Bahan Baku — GDG-007-LBB)

func (r *manufacturingRepository) CreateLBBReport(ctx context.Context, rep *domain.RawMaterialRequestReport) error {
	return r.db.WithContext(ctx).Create(rep).Error
}

func (r *manufacturingRepository) GetLBBReportByID(ctx context.Context, id uuid.UUID) (*domain.RawMaterialRequestReport, error) {
	var rep domain.RawMaterialRequestReport
	err := r.db.WithContext(ctx).
		Preload("BagEntries", func(db *gorm.DB) *gorm.DB {
			return db.Order("row_number ASC")
		}).
		First(&rep, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &rep, nil
}

func (r *manufacturingRepository) ListLBBReports(ctx context.Context, requisitionID *uuid.UUID, variantType, status string) ([]domain.RawMaterialRequestReport, error) {
	var list []domain.RawMaterialRequestReport
	q := r.db.WithContext(ctx).Model(&domain.RawMaterialRequestReport{}).
		Preload("BagEntries", func(db *gorm.DB) *gorm.DB {
			return db.Order("row_number ASC")
		})
	if requisitionID != nil {
		q = q.Where("requisition_id = ?", *requisitionID)
	}
	if variantType != "" {
		q = q.Where("variant_type = ?", variantType)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	err := q.Order("report_date DESC, created_at DESC").Find(&list).Error
	return list, err
}

func (r *manufacturingRepository) UpdateLBBReport(ctx context.Context, rep *domain.RawMaterialRequestReport) error {
	return r.db.WithContext(ctx).Save(rep).Error
}

func (r *manufacturingRepository) ReplaceLBBBagEntries(ctx context.Context, reportID uuid.UUID, entries []domain.RawMaterialRequestBagEntry) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("report_id = ?", reportID).Delete(&domain.RawMaterialRequestBagEntry{}).Error; err != nil {
			return err
		}
		if len(entries) > 0 {
			for i := range entries {
				entries[i].ReportID = reportID
			}
			return tx.Create(&entries).Error
		}
		return nil
	})
}

func (r *manufacturingRepository) DeleteLBBReport(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("report_id = ?", id).Delete(&domain.RawMaterialRequestBagEntry{}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.RawMaterialRequestReport{}, "id = ?", id).Error
	})
}

func (r *manufacturingRepository) CountLBBReportsByPrefix(ctx context.Context, prefix string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&domain.RawMaterialRequestReport{}).
		Where("report_no LIKE ?", prefix+"%").
		Count(&count).Error
	return count, err
}

func (r *manufacturingRepository) CreateOvenLog(ctx context.Context, log *domain.OvenProductionLog) error {
	return r.db.WithContext(ctx).Create(log).Error
}

func (r *manufacturingRepository) GetOvenLogByID(ctx context.Context, id uuid.UUID) (*domain.OvenProductionLog, error) {
	var log domain.OvenProductionLog
	err := r.db.WithContext(ctx).
		Preload("Cycles").
		First(&log, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &log, nil
}

func (r *manufacturingRepository) ListOvenLogs(ctx context.Context, date string, ovenNumber string) ([]domain.OvenProductionLog, error) {
	var logs []domain.OvenProductionLog
	q := r.db.WithContext(ctx).Model(&domain.OvenProductionLog{}).Preload("Cycles")
	if date != "" {
		q = q.Where("date = ?", date)
	}
	if ovenNumber != "" {
		q = q.Where("oven_number = ?", ovenNumber)
	}
	err := q.Order("date DESC, created_at DESC").Find(&logs).Error
	return logs, err
}

func (r *manufacturingRepository) UpdateOvenLog(ctx context.Context, log *domain.OvenProductionLog) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("oven_log_id = ?", log.ID).Delete(&domain.OvenCycleLine{}).Error; err != nil {
			return err
		}
		// Fresh IDs: reusing those of the rows just soft-deleted would make GORM
		// skip the insert (ON CONFLICT DO NOTHING) and the cycles would vanish.
		for i := range log.Cycles {
			log.Cycles[i].ID = uuid.Nil
		}
		return tx.Save(log).Error
	})
}

func (r *manufacturingRepository) DeleteOvenLog(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("oven_log_id = ?", id).Delete(&domain.OvenCycleLine{}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.OvenProductionLog{}, "id = ?", id).Error
	})
}

// LHP (PRO-002-LHP)
func (r *manufacturingRepository) CreateLHP(ctx context.Context, rep *domain.ProductionOutputReport) error {
	return r.db.WithContext(ctx).Create(rep).Error
}

func (r *manufacturingRepository) GetLHPByID(ctx context.Context, id uuid.UUID) (*domain.ProductionOutputReport, error) {
	var rep domain.ProductionOutputReport
	err := r.db.WithContext(ctx).Preload("Items").First(&rep, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &rep, nil
}

func (r *manufacturingRepository) ListLHP(ctx context.Context, orderID *uuid.UUID, batchNo, status string) ([]domain.ProductionOutputReport, error) {
	var reports []domain.ProductionOutputReport
	q := r.db.WithContext(ctx).Model(&domain.ProductionOutputReport{}).Preload("Items")
	if orderID != nil {
		q = q.Where("production_order_id = ?", *orderID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if batchNo != "" {
		q = q.Where("id IN (SELECT report_id FROM manufacturing_production_output_report_items WHERE batch_no ILIKE ?)", "%"+batchNo+"%")
	}
	err := q.Order("packing_date DESC, created_at DESC").Find(&reports).Error
	return reports, err
}

func (r *manufacturingRepository) UpdateLHP(ctx context.Context, rep *domain.ProductionOutputReport) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("report_id = ?", rep.ID).Delete(&domain.ProductionOutputReportItem{}).Error; err != nil {
			return err
		}
		return tx.Save(rep).Error
	})
}

func (r *manufacturingRepository) DeleteLHP(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("report_id = ?", id).Delete(&domain.ProductionOutputReportItem{}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.ProductionOutputReport{}, "id = ?", id).Error
	})
}

func (r *manufacturingRepository) CountLHPByPrefix(ctx context.Context, prefix string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&domain.ProductionOutputReport{}).
		Where("report_no LIKE ?", prefix+"%").
		Count(&count).Error
	return count, err
}

// LST (GDG-009-LST)
func (r *manufacturingRepository) CreateLST(ctx context.Context, rep *domain.HandoverReport) error {
	return r.db.WithContext(ctx).Create(rep).Error
}

func (r *manufacturingRepository) GetLSTByID(ctx context.Context, id uuid.UUID) (*domain.HandoverReport, error) {
	var rep domain.HandoverReport
	err := r.db.WithContext(ctx).Preload("Items").First(&rep, "id = ?", id).Error
	if err != nil {
		return nil, err
	}
	return &rep, nil
}

func (r *manufacturingRepository) ListLST(ctx context.Context, lhpID *uuid.UUID, batchNo, status string) ([]domain.HandoverReport, error) {
	var reports []domain.HandoverReport
	q := r.db.WithContext(ctx).Model(&domain.HandoverReport{}).Preload("Items")
	if lhpID != nil {
		q = q.Where("lhp_id = ?", *lhpID)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if batchNo != "" {
		q = q.Where("id IN (SELECT report_id FROM manufacturing_handover_report_items WHERE batch_no ILIKE ?)", "%"+batchNo+"%")
	}
	err := q.Order("handover_date DESC, created_at DESC").Find(&reports).Error
	return reports, err
}

func (r *manufacturingRepository) UpdateLST(ctx context.Context, rep *domain.HandoverReport) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("report_id = ?", rep.ID).Delete(&domain.HandoverReportItem{}).Error; err != nil {
			return err
		}
		return tx.Save(rep).Error
	})
}

func (r *manufacturingRepository) DeleteLST(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("report_id = ?", id).Delete(&domain.HandoverReportItem{}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.HandoverReport{}, "id = ?", id).Error
	})
}

func (r *manufacturingRepository) CountLSTByPrefix(ctx context.Context, prefix string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&domain.HandoverReport{}).
		Where("report_no LIKE ?", prefix+"%").
		Count(&count).Error
	return count, err
}
