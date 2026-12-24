package application

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type StockBalanceRow struct {
	SKU       string  `json:"sku"`
	Product   string  `json:"product"`
	Category  string  `json:"category"`
	Warehouse string  `json:"warehouse"`
	Quantity  int     `json:"quantity"`
	UnitCost  float64 `json:"unitCost"`
	Value     float64 `json:"value"`
}

type StockBalanceDTO struct {
	Rows         []StockBalanceRow `json:"rows"`
	PricesHidden bool              `json:"pricesHidden"`
}

// buildStockBalance values each stock level at the product's current cost price.
// Without price access, cost and value are left out of the result.
func buildStockBalance(levels []stockLevelRow, showPrices bool) *StockBalanceDTO {
	out := &StockBalanceDTO{Rows: []StockBalanceRow{}, PricesHidden: !showPrices}
	for _, l := range levels {
		row := StockBalanceRow{SKU: l.SKU, Product: l.ProductName, Category: l.Category, Warehouse: l.WarehouseName, Quantity: l.Quantity}
		if showPrices {
			row.UnitCost = l.CostPrice
			row.Value = round2(float64(l.Quantity) * l.CostPrice)
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

// StockBalance lists the stock on hand now, per product and warehouse.
func (q *ReportQuery) StockBalance(ctx context.Context, warehouseID *uuid.UUID) (*StockBalanceDTO, error) {
	db := scope(ctx, q.db.WithContext(ctx).Table("inventory_stock_levels sl").
		Joins("JOIN products p ON p.id = sl.product_id AND p.deleted_at IS NULL").
		Joins("LEFT JOIN inventory_warehouses w ON w.id = sl.warehouse_id").
		Where("sl.deleted_at IS NULL AND sl.quantity <> 0").
		Where("NOT EXISTS (SELECT 1 FROM inventory_warehouses iw WHERE iw.id = sl.warehouse_id AND (iw.is_active = false OR iw.deleted_at IS NOT NULL))"), "sl")
	if warehouseID != nil {
		db = db.Where("sl.warehouse_id = ?", *warehouseID)
	}
	var levels []stockLevelRow
	if err := db.Select(`sl.product_id, p.sku, p.name AS product_name, p.category, p.cost_price, sl.warehouse_id, COALESCE(w.name,'') AS warehouse_name, sl.quantity`).
		Order("p.name asc, warehouse_name asc").Scan(&levels).Error; err != nil {
		return nil, apperrors.NewInternal(err, "Failed to load stock balance")
	}
	return buildStockBalance(levels, actor.CanViewPricesFrom(ctx)), nil
}
