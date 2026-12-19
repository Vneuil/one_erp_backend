package infrastructure

import (
	"context"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/qc/application"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type traceReader struct{ db *gorm.DB }

func NewTraceReader(db *gorm.DB) application.TraceReader { return &traceReader{db: db} }

// tolerateMissing returns nil rows when a module's table was never migrated for this tenant.
func tolerateMissing(err error) error {
	if err != nil && strings.Contains(err.Error(), "does not exist") {
		return nil
	}
	return err
}

func (r *traceReader) Receipts(ctx context.Context, lot string) ([]application.TraceReceipt, error) {
	var out []application.TraceReceipt
	err := r.db.WithContext(ctx).Table("procurement_goods_receipt_lines AS l").
		Select("g.receipt_no, g.received_date, p.order_no, p.supplier_id, p.supplier_name, l.product_id, l.quantity_received AS quantity, l.lot_number").
		Joins("JOIN procurement_goods_receipts g ON g.id = l.goods_receipt_id").
		Joins("LEFT JOIN procurement_purchase_orders p ON p.id = g.purchase_order_id").
		Where("UPPER(l.lot_number) = ?", lot).Scan(&out).Error
	return out, tolerateMissing(err)
}

func (r *traceReader) Inspections(ctx context.Context, batchNos []string) ([]application.TraceInspection, error) {
	type row struct {
		InspectionNo, BatchNo, TargetType, OverallStatus string
		InspectedAt                                      time.Time
		IsVoided                                         bool
	}
	var rows []row
	err := r.db.WithContext(ctx).Table("qc_inspections").
		Select("inspection_no, batch_no, target_type, overall_status, inspected_at, is_voided").
		Where("batch_no IN ?", batchNos).Order("inspected_at asc").Scan(&rows).Error
	if err := tolerateMissing(err); err != nil {
		return nil, err
	}
	out := make([]application.TraceInspection, len(rows))
	for i, x := range rows {
		out[i] = application.TraceInspection{
			InspectionNo:  x.InspectionNo,
			BatchNo:       x.BatchNo,
			TargetType:    x.TargetType,
			OverallStatus: x.OverallStatus,
			InspectedAt:   x.InspectedAt.Format("2006-01-02 15:04"),
			IsVoided:      x.IsVoided,
		}
	}
	return out, nil
}

func (r *traceReader) Usage(ctx context.Context, lot string) ([]application.TraceUsage, error) {
	type row struct {
		OrderNumber, ChildBatchNo, ChildProductName string
		QuantityUsed                                float64
		RecordedAt                                  time.Time
	}
	var rows []row
	err := r.db.WithContext(ctx).Table("manufacturing_batch_genealogy").
		Select("order_number, child_batch_no, child_product_name, quantity_used, recorded_at").
		Where("UPPER(parent_batch_no) = ?", lot).Order("recorded_at asc").Scan(&rows).Error
	if err := tolerateMissing(err); err != nil {
		return nil, err
	}
	out := make([]application.TraceUsage, len(rows))
	for i, x := range rows {
		out[i] = application.TraceUsage{
			OrderNumber:  x.OrderNumber,
			ChildBatchNo: x.ChildBatchNo,
			ChildProduct: x.ChildProductName,
			QuantityUsed: x.QuantityUsed,
			RecordedAt:   x.RecordedAt.Format("2006-01-02"),
		}
	}
	return out, nil
}

type certRow struct {
	ID         uuid.UUID  `gorm:"column:id"`
	Scheme     string     `gorm:"column:scheme"`
	Number     string     `gorm:"column:number"`
	Issuer     string     `gorm:"column:issuer"`
	SupplierID *uuid.UUID `gorm:"column:supplier_id"`
	ValidFrom  string     `gorm:"column:valid_from"`
	ValidUntil string     `gorm:"column:valid_until"`
	Status     string     `gorm:"column:status"`
}

func (r *traceReader) SupplierCerts(ctx context.Context, ids []uuid.UUID) ([]application.SupplierCertInfo, error) {
	var rows []certRow
	if err := r.db.WithContext(ctx).Table("certifications").
		Where("supplier_id IN ?", ids).
		Order("valid_until asc").
		Find(&rows).Error; err != nil {
		return nil, tolerateMissing(err)
	}
	today := time.Now().Format("2006-01-02")
	out := make([]application.SupplierCertInfo, len(rows))
	for i, c := range rows {
		effectiveStatus := c.Status
		if c.Status != "revoked" && c.Status != "suspended" {
			if c.ValidFrom != "" && today < c.ValidFrom {
				effectiveStatus = "not_yet_valid"
			} else if c.ValidUntil != "" && today > c.ValidUntil {
				effectiveStatus = "expired"
			} else {
				effectiveStatus = "active"
			}
		}
		out[i] = application.SupplierCertInfo{
			ID:              c.ID,
			Scheme:          c.Scheme,
			Number:          c.Number,
			Issuer:          c.Issuer,
			SupplierID:      c.SupplierID,
			ValidFrom:       c.ValidFrom,
			ValidUntil:      c.ValidUntil,
			Status:          c.Status,
			EffectiveStatus: effectiveStatus,
		}
	}
	return out, nil
}

func (r *traceReader) Deliveries(ctx context.Context, batchNos []string) ([]application.TraceDelivery, error) {
	if len(batchNos) == 0 {
		return nil, nil
	}
	upperBatches := make([]string, 0, len(batchNos))
	for _, b := range batchNos {
		if trimmed := strings.ToUpper(strings.TrimSpace(b)); trimmed != "" {
			upperBatches = append(upperBatches, trimmed)
		}
	}
	if len(upperBatches) == 0 {
		return nil, nil
	}
	var out []application.TraceDelivery
	err := r.db.WithContext(ctx).Table("sales_delivery_lines AS dl").
		Select("d.delivery_number, d.delivery_date, d.so_number, d.customer_name, dl.batch_no, dl.quantity, d.status, d.cco_document_no, d.container_number, d.seal_number").
		Joins("JOIN sales_deliveries d ON d.id = dl.delivery_id").
		Where("dl.deleted_at IS NULL AND d.deleted_at IS NULL AND UPPER(dl.batch_no) IN ?", upperBatches).
		Order("d.delivery_date ASC, d.created_at ASC").
		Scan(&out).Error
	return out, tolerateMissing(err)
}
