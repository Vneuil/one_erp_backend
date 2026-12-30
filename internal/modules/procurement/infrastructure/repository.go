package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type procurementRepository struct {
	db *gorm.DB
}

func NewProcurementRepository(db *gorm.DB) domain.ProcurementRepository {
	return &procurementRepository{db: db}
}

// Purchase requests

func (r *procurementRepository) CreatePurchaseRequest(ctx context.Context, pr *domain.PurchaseRequest) error {
	tenantctx.SetTenantID(ctx, &pr.TenantID)
	return r.db.WithContext(ctx).Create(pr).Error
}

func (r *procurementRepository) GetPurchaseRequestByID(ctx context.Context, id uuid.UUID) (*domain.PurchaseRequest, error) {
	var pr domain.PurchaseRequest
	err := r.db.WithContext(ctx).Preload("Lines").Where("id = ?", id).First(&pr).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &pr, nil
}

func (r *procurementRepository) ListPurchaseRequests(ctx context.Context, query types.PaginationQuery) ([]domain.PurchaseRequest, int64, error) {
	var items []domain.PurchaseRequest
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PurchaseRequest{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("request_no ILIKE ? OR requested_by ILIKE ?", pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Preload("Lines").Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&items).Error
	return items, total, err
}

func (r *procurementRepository) UpdatePurchaseRequest(ctx context.Context, pr *domain.PurchaseRequest) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(pr.Lines) > 0 {
			if err := tx.Where("purchase_request_id = ?", pr.ID).Delete(&domain.PurchaseRequestLine{}).Error; err != nil {
				return err
			}
			for i := range pr.Lines {
				pr.Lines[i].PurchaseRequestID = pr.ID
				pr.Lines[i].ID = uuid.Nil
			}
			if err := tx.Create(&pr.Lines).Error; err != nil {
				return err
			}
		}
		return tx.Omit(clause.Associations).Save(pr).Error
	})
}

func (r *procurementRepository) DeletePurchaseRequest(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("purchase_request_id = ?", id).Delete(&domain.PurchaseRequestLine{}).Error; err != nil {
			return err
		}
		return tx.Delete(&domain.PurchaseRequest{}, id).Error
	})
}

func (r *procurementRepository) CountPurchaseRequests(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.PurchaseRequest{}).Count(&total).Error
	return total, err
}

// Purchase orders

func (r *procurementRepository) CreatePurchaseOrder(ctx context.Context, po *domain.PurchaseOrder) error {
	tenantctx.SetTenantID(ctx, &po.TenantID)
	return r.db.WithContext(ctx).Create(po).Error
}

func (r *procurementRepository) GetPurchaseOrderByID(ctx context.Context, id uuid.UUID) (*domain.PurchaseOrder, error) {
	var po domain.PurchaseOrder
	err := r.db.WithContext(ctx).Preload("Lines").Where("id = ?", id).First(&po).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &po, nil
}

func (r *procurementRepository) ListPurchaseOrders(ctx context.Context, query types.PaginationQuery) ([]domain.PurchaseOrder, int64, error) {
	var items []domain.PurchaseOrder
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PurchaseOrder{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("order_no ILIKE ? OR supplier_so_number ILIKE ? OR supplier_invoice_number ILIKE ? OR supplier_ref_no ILIKE ?", pattern, pattern, pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Preload("Lines").Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&items).Error
	return items, total, err
}

func (r *procurementRepository) PurchaseOrderInUse(ctx context.Context, id uuid.UUID) (bool, error) {
	for _, model := range []any{&domain.GoodsReceipt{}, &domain.PurchaseInvoice{}, &domain.PurchaseDownPayment{}} {
		var n int64
		if err := r.db.WithContext(ctx).Model(model).Where("purchase_order_id = ?", id).Count(&n).Error; err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (r *procurementRepository) DeletePurchaseOrder(ctx context.Context, po *domain.PurchaseOrder) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("purchase_order_id = ?", po.ID).Delete(&domain.PurchaseOrderLine{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&domain.PurchaseOrder{}, po.ID).Error; err != nil {
			return err
		}
		if po.PurchaseRequestID == nil {
			return nil
		}
		var others int64
		if err := tx.Model(&domain.PurchaseOrder{}).Where("purchase_request_id = ?", *po.PurchaseRequestID).Count(&others).Error; err != nil {
			return err
		}
		if others > 0 {
			return nil
		}
		return tx.Model(&domain.PurchaseRequest{}).
			Where("id = ? AND status = ?", *po.PurchaseRequestID, "converted").
			Update("status", "approved").Error
	})
}

func (r *procurementRepository) UpdatePurchaseOrder(ctx context.Context, po *domain.PurchaseOrder) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(po.Lines) > 0 {
			if err := tx.Where("purchase_order_id = ?", po.ID).Delete(&domain.PurchaseOrderLine{}).Error; err != nil {
				return err
			}
			for i := range po.Lines {
				po.Lines[i].PurchaseOrderID = po.ID
				po.Lines[i].ID = uuid.Nil
			}
			if err := tx.Create(&po.Lines).Error; err != nil {
				return err
			}
		}
		return tx.Omit(clause.Associations).Save(po).Error
	})
}

func (r *procurementRepository) GetLastPOPrice(ctx context.Context, supplierID, productID uuid.UUID) (float64, error) {
	var line domain.PurchaseOrderLine
	err := r.db.WithContext(ctx).
		Table("procurement_purchase_order_lines").
		Joins("JOIN procurement_purchase_orders ON procurement_purchase_orders.id = procurement_purchase_order_lines.purchase_order_id").
		Where("procurement_purchase_orders.supplier_id = ? AND procurement_purchase_order_lines.product_id = ? AND procurement_purchase_orders.status != 'cancelled'", supplierID, productID).
		Order("procurement_purchase_orders.created_at DESC").
		Select("procurement_purchase_order_lines.unit_price").
		Limit(1).
		Scan(&line.UnitPrice).Error
	if err != nil {
		return 0, err
	}
	return line.UnitPrice, nil
}

func (r *procurementRepository) GetLastPurchasePrice(ctx context.Context, productID uuid.UUID) (float64, error) {
	var price float64
	err := r.db.WithContext(ctx).
		Table("procurement_purchase_order_lines AS l").
		Joins("JOIN procurement_purchase_orders AS o ON o.id = l.purchase_order_id").
		Where("l.product_id = ? AND o.status != 'cancelled' AND o.deleted_at IS NULL AND l.deleted_at IS NULL", productID).
		Order("o.created_at DESC").
		Select("l.unit_price / COALESCE(NULLIF(l.unit_factor, 0), 1)").
		Limit(1).
		Scan(&price).Error
	return price, err
}

func (r *procurementRepository) CountPurchaseOrders(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.PurchaseOrder{}).Count(&total).Error
	return total, err
}

// Goods receipts

func (r *procurementRepository) CreateGoodsReceipt(ctx context.Context, gr *domain.GoodsReceipt) error {
	tenantctx.SetTenantID(ctx, &gr.TenantID)
	return r.db.WithContext(ctx).Create(gr).Error
}

func (r *procurementRepository) GetGoodsReceiptByID(ctx context.Context, id uuid.UUID) (*domain.GoodsReceipt, error) {
	var gr domain.GoodsReceipt
	err := r.db.WithContext(ctx).Preload("Lines").Preload("Lines.BagEntries", func(db *gorm.DB) *gorm.DB {
		return db.Order("row_number asc")
	}).Where("id = ?", id).First(&gr).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &gr, nil
}

func (r *procurementRepository) ListGoodsReceipts(ctx context.Context, query types.PaginationQuery) ([]domain.GoodsReceipt, int64, error) {
	var items []domain.GoodsReceipt
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.GoodsReceipt{})).
		Where("NOT EXISTS (SELECT 1 FROM inventory_warehouses w WHERE w.id = procurement_goods_receipts.warehouse_id AND (w.is_active = false OR w.deleted_at IS NOT NULL))")
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("receipt_no ILIKE ?", pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Preload("Lines").Preload("Lines.BagEntries", func(db *gorm.DB) *gorm.DB {
		return db.Order("row_number asc")
	}).Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&items).Error
	return items, total, err
}

func (r *procurementRepository) CountGoodsReceipts(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.GoodsReceipt{}).Count(&total).Error
	return total, err
}

func (r *procurementRepository) UpdateGoodsReceipt(ctx context.Context, gr *domain.GoodsReceipt) error {
	tenantctx.SetTenantID(ctx, &gr.TenantID)
	return r.db.WithContext(ctx).Save(gr).Error
}

func (r *procurementRepository) GetGoodsReceiptLineByID(ctx context.Context, lineID uuid.UUID) (*domain.GoodsReceiptLine, error) {
	var line domain.GoodsReceiptLine
	err := r.db.WithContext(ctx).Preload("BagEntries", func(db *gorm.DB) *gorm.DB {
		return db.Order("row_number asc")
	}).Where("id = ?", lineID).First(&line).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &line, nil
}

func (r *procurementRepository) UpdateGoodsReceiptLine(ctx context.Context, line *domain.GoodsReceiptLine) error {
	return r.db.WithContext(ctx).Save(line).Error
}

func (r *procurementRepository) DeleteBagEntriesForLine(ctx context.Context, lineID uuid.UUID) error {
	return r.db.WithContext(ctx).Where("goods_receipt_line_id = ?", lineID).Delete(&domain.GoodsReceiptBagEntry{}).Error
}

func (r *procurementRepository) CreateBagEntries(ctx context.Context, entries []domain.GoodsReceiptBagEntry) error {
	if len(entries) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Create(&entries).Error
}

func (r *procurementRepository) SaveBagEntries(ctx context.Context, lineID uuid.UUID, entries []domain.GoodsReceiptBagEntry) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, e := range entries {
			var existing domain.GoodsReceiptBagEntry
			err := tx.Where("goods_receipt_line_id = ? AND row_number = ?", lineID, e.RowNumber).First(&existing).Error
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					e.GoodsReceiptLineID = lineID
					if err := tx.Create(&e).Error; err != nil {
						return err
					}
					continue
				}
				return err
			}
			existing.WeightActual = e.WeightActual
			if err := tx.Save(&existing).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *procurementRepository) ListBagEntriesForLine(ctx context.Context, lineID uuid.UUID) ([]domain.GoodsReceiptBagEntry, error) {
	var entries []domain.GoodsReceiptBagEntry
	err := r.db.WithContext(ctx).Where("goods_receipt_line_id = ?", lineID).Order("row_number asc").Find(&entries).Error
	return entries, err
}

// Purchase invoices

func (r *procurementRepository) CreatePurchaseInvoice(ctx context.Context, inv *domain.PurchaseInvoice) error {
	tenantctx.SetTenantID(ctx, &inv.TenantID)
	return r.db.WithContext(ctx).Create(inv).Error
}

func (r *procurementRepository) GetPurchaseInvoiceByID(ctx context.Context, id uuid.UUID) (*domain.PurchaseInvoice, error) {
	var inv domain.PurchaseInvoice
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&inv).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &inv, nil
}

func (r *procurementRepository) ListPurchaseInvoices(ctx context.Context, query types.PaginationQuery) ([]domain.PurchaseInvoice, int64, error) {
	var items []domain.PurchaseInvoice
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PurchaseInvoice{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("invoice_number ILIKE ? OR supplier_invoice_number ILIKE ? OR supplier_so_number ILIKE ?", pattern, pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Order("due_date asc").Offset(offset).Limit(query.PerPage).Find(&items).Error
	return items, total, err
}

func (r *procurementRepository) UpdatePurchaseInvoice(ctx context.Context, inv *domain.PurchaseInvoice) error {
	return r.db.WithContext(ctx).Save(inv).Error
}

func (r *procurementRepository) DeletePurchaseInvoice(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Delete(&domain.PurchaseInvoice{}, id).Error
}

func (r *procurementRepository) CountPurchaseInvoices(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.PurchaseInvoice{}).Count(&total).Error
	return total, err
}

// Purchase down payments

func (r *procurementRepository) CreateDownPayment(ctx context.Context, dp *domain.PurchaseDownPayment) error {
	tenantctx.SetTenantID(ctx, &dp.TenantID)
	return r.db.WithContext(ctx).Create(dp).Error
}

func (r *procurementRepository) GetDownPaymentByID(ctx context.Context, id uuid.UUID) (*domain.PurchaseDownPayment, error) {
	var dp domain.PurchaseDownPayment
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&dp).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &dp, nil
}

func (r *procurementRepository) ListDownPayments(ctx context.Context, query types.PaginationQuery) ([]domain.PurchaseDownPayment, int64, error) {
	var items []domain.PurchaseDownPayment
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PurchaseDownPayment{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("dp_number ILIKE ? OR supplier_name ILIKE ?", pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&items).Error
	return items, total, err
}

func (r *procurementRepository) ListDownPaymentsByOrder(ctx context.Context, poID uuid.UUID) ([]domain.PurchaseDownPayment, error) {
	var items []domain.PurchaseDownPayment
	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PurchaseDownPayment{}))
	err := db.Where("purchase_order_id = ?", poID).Order("created_at asc").Find(&items).Error
	return items, err
}

func (r *procurementRepository) UpdateDownPayment(ctx context.Context, dp *domain.PurchaseDownPayment) error {
	return r.db.WithContext(ctx).Save(dp).Error
}

func (r *procurementRepository) CountDownPayments(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.PurchaseDownPayment{}).Count(&total).Error
	return total, err
}

// Purchase returns

func (r *procurementRepository) CreatePurchaseReturn(ctx context.Context, ret *domain.PurchaseReturn) error {
	tenantctx.SetTenantID(ctx, &ret.TenantID)
	return r.db.WithContext(ctx).Create(ret).Error
}

func (r *procurementRepository) GetPurchaseReturnByID(ctx context.Context, id uuid.UUID) (*domain.PurchaseReturn, error) {
	var ret domain.PurchaseReturn
	err := r.db.WithContext(ctx).Preload("Lines").Where("id = ?", id).First(&ret).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &ret, nil
}

func (r *procurementRepository) ListPurchaseReturns(ctx context.Context, query types.PaginationQuery) ([]domain.PurchaseReturn, int64, error) {
	var items []domain.PurchaseReturn
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.PurchaseReturn{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("return_no ILIKE ? OR supplier_name ILIKE ?", pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Preload("Lines").Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&items).Error
	return items, total, err
}

func (r *procurementRepository) CountPurchaseReturns(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.PurchaseReturn{}).Count(&total).Error
	return total, err
}

// Invoice receipts

func (r *procurementRepository) CreateInvoiceReceipt(ctx context.Context, ir *domain.InvoiceReceipt) error {
	tenantctx.SetTenantID(ctx, &ir.TenantID)
	return r.db.WithContext(ctx).Create(ir).Error
}

func (r *procurementRepository) GetInvoiceReceiptByID(ctx context.Context, id uuid.UUID) (*domain.InvoiceReceipt, error) {
	var ir domain.InvoiceReceipt
	err := r.db.WithContext(ctx).Preload("Lines").Where("id = ?", id).First(&ir).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &ir, nil
}

func (r *procurementRepository) ListInvoiceReceipts(ctx context.Context, query types.PaginationQuery) ([]domain.InvoiceReceipt, int64, error) {
	var items []domain.InvoiceReceipt
	var total int64

	db := tenantctx.Scope(ctx, r.db.WithContext(ctx).Model(&domain.InvoiceReceipt{}))
	if query.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", query.Search)
		db = db.Where("receipt_no ILIKE ? OR supplier_name ILIKE ?", pattern, pattern)
	}

	if err := db.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (query.Page - 1) * query.PerPage
	err := db.Preload("Lines").Order("created_at desc").Offset(offset).Limit(query.PerPage).Find(&items).Error
	return items, total, err
}

func (r *procurementRepository) UpdateInvoiceReceipt(ctx context.Context, ir *domain.InvoiceReceipt) error {
	return r.db.WithContext(ctx).Save(ir).Error
}

func (r *procurementRepository) CountInvoiceReceipts(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&domain.InvoiceReceipt{}).Count(&total).Error
	return total, err
}

func (r *procurementRepository) ListPurchaseReturnsByReceipt(ctx context.Context, goodsReceiptID uuid.UUID) ([]domain.PurchaseReturn, error) {
	var out []domain.PurchaseReturn
	err := r.db.WithContext(ctx).Preload("Lines").Where("goods_receipt_id = ?", goodsReceiptID).Find(&out).Error
	return out, err
}

func (r *procurementRepository) ListPurchaseInvoicesByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.PurchaseInvoice, error) {
	var out []domain.PurchaseInvoice
	err := r.db.WithContext(ctx).Where("purchase_order_id = ?", orderID).Order("invoice_date asc, created_at asc").Find(&out).Error
	return out, err
}

func (r *procurementRepository) ListSupplierUnitSizes(ctx context.Context, supplierID uuid.UUID) ([]domain.SupplierUnitSize, error) {
	var items []domain.SupplierUnitSize
	err := r.db.WithContext(ctx).Where("supplier_id = ?", supplierID).Order("updated_at DESC").Find(&items).Error
	return items, err
}

func (r *procurementRepository) UpsertSupplierUnitSize(ctx context.Context, s *domain.SupplierUnitSize) error {
	var existing domain.SupplierUnitSize
	err := r.db.WithContext(ctx).Where("supplier_id = ? AND product_id = ?", s.SupplierID, s.ProductID).First(&existing).Error
	if err == nil {
		existing.Unit, existing.UnitFactor = s.Unit, s.UnitFactor
		return r.db.WithContext(ctx).Save(&existing).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return r.db.WithContext(ctx).Create(s).Error
}

func (r *procurementRepository) DeleteSupplierUnitSize(ctx context.Context, supplierID, productID uuid.UUID) error {
	return r.db.WithContext(ctx).Where("supplier_id = ? AND product_id = ?", supplierID, productID).Delete(&domain.SupplierUnitSize{}).Error
}
