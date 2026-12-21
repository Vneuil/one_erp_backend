package application

import (
	"context"
	"errors"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/inventory/domain"
	productDomain "github.com/divinecoid/one-backend/internal/modules/product/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type whMemRepo struct {
	*memRepo
	warehouses map[uuid.UUID]*domain.Warehouse
}

func newWHMemRepo() *whMemRepo {
	return &whMemRepo{
		memRepo:    newMem(),
		warehouses: make(map[uuid.UUID]*domain.Warehouse),
	}
}

func (r *whMemRepo) WithTransaction(_ context.Context, fn func(domain.InventoryRepository) error) error {
	return fn(r)
}

func (r *whMemRepo) CreateWarehouse(_ context.Context, w *domain.Warehouse) error {
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	cp := *w
	r.warehouses[cp.ID] = &cp
	return nil
}

func (r *whMemRepo) GetWarehouseByID(_ context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	w, ok := r.warehouses[id]
	if !ok {
		return nil, nil
	}
	cp := *w
	return &cp, nil
}

func (r *whMemRepo) UpdateWarehouse(_ context.Context, w *domain.Warehouse) error {
	cp := *w
	r.warehouses[cp.ID] = &cp
	return nil
}

func (r *whMemRepo) ListWarehouses(_ context.Context, query types.PaginationQuery, includeInactive bool) ([]domain.Warehouse, int64, error) {
	var out []domain.Warehouse
	for _, w := range r.warehouses {
		if !includeInactive && !w.IsActive {
			continue
		}
		out = append(out, *w)
	}
	return out, int64(len(out)), nil
}

func (r *whMemRepo) CountWarehouses(_ context.Context) (int64, error) {
	return int64(len(r.warehouses)), nil
}

func (r *whMemRepo) WarehouseCodes(_ context.Context) ([]string, error) {
	var out []string
	for _, w := range r.warehouses {
		out = append(out, w.Code)
	}
	return out, nil
}

func TestWarehouseActiveToggleAndGuards(t *testing.T) {
	ctx := context.Background()
	repo := newWHMemRepo()
	prodID := uuid.New()
	pRepo := productRepoMap{
		byID: products{
			prodID: &productDomain.Product{
				BaseEntity: types.BaseEntity{ID: prodID},
				SKU:        "SKU-1",
				Name:       "Produk Uji",
				CostPrice:  1000,
			},
		},
	}
	uc := &inventoryUseCase{repo: repo, productRepo: pRepo}

	activeWH, err := uc.CreateWarehouse(ctx, CreateWarehouseDTO{Code: " IGNORED ", Name: " Gudang Aktif ", Address: " Jl. A "})
	if err != nil {
		t.Fatalf("CreateWarehouse active failed: %v", err)
	}
	if !activeWH.IsActive || activeWH.Code != "WH-01" || activeWH.Name != "Gudang Aktif" {
		t.Fatalf("unexpected active warehouse: %+v", activeWH)
	}

	inactiveFlag := false
	inactiveWH, err := uc.CreateWarehouse(ctx, CreateWarehouseDTO{Name: "Gudang Tutup", Address: "Jl. B", IsActive: &inactiveFlag})
	if err != nil {
		t.Fatalf("CreateWarehouse inactive failed: %v", err)
	}
	if inactiveWH.IsActive {
		t.Fatalf("expected inactive warehouse, got active")
	}

	// Partial update {isActive: false} must preserve Code, Name, Address
	updated, err := uc.UpdateWarehouse(ctx, activeWH.ID, CreateWarehouseDTO{IsActive: &inactiveFlag})
	if err != nil {
		t.Fatalf("UpdateWarehouse toggle failed: %v", err)
	}
	if updated.IsActive || updated.Code != "WH-01" || updated.Name != "Gudang Aktif" || updated.Address != "Jl. A" {
		t.Fatalf("partial update corrupted fields: %+v", updated)
	}

	// Reactivate first warehouse so we have one active and one inactive
	activeFlag := true
	if _, err := uc.UpdateWarehouse(ctx, activeWH.ID, CreateWarehouseDTO{IsActive: &activeFlag}); err != nil {
		t.Fatalf("UpdateWarehouse reactivate failed: %v", err)
	}

	// ListWarehouses filters inactive unless includeInactive=true
	onlyActive, metaActive, err := uc.ListWarehouses(ctx, types.PaginationQuery{Page: 1, PerPage: 10}, false)
	if err != nil || metaActive.TotalItems != 1 || len(onlyActive) != 1 || onlyActive[0].ID != activeWH.ID {
		t.Fatalf("ListWarehouses activeOnly unexpected: len=%d total=%d err=%v", len(onlyActive), metaActive.TotalItems, err)
	}
	allWH, metaAll, err := uc.ListWarehouses(ctx, types.PaginationQuery{Page: 1, PerPage: 10}, true)
	if err != nil || metaAll.TotalItems != 2 || len(allWH) != 2 {
		t.Fatalf("ListWarehouses includeInactive unexpected: len=%d total=%d err=%v", len(allWH), metaAll.TotalItems, err)
	}

	// EnsureActiveWarehouse
	if err := uc.EnsureActiveWarehouse(ctx, activeWH.ID); err != nil {
		t.Fatalf("expected active warehouse to pass EnsureActiveWarehouse, got %v", err)
	}
	if err := uc.EnsureActiveWarehouse(ctx, inactiveWH.ID); err == nil {
		t.Fatalf("expected inactive warehouse to fail EnsureActiveWarehouse")
	} else {
		var appErr *apperrors.AppError
		if !errors.As(err, &appErr) || appErr.StatusCode != 400 {
			t.Fatalf("expected 400 AppError, got %v", err)
		}
	}

	// Seed stock in activeWH so CreateTransfer reaches warehouse checks without failing on stock check
	repo.levels[[2]uuid.UUID{prodID, activeWH.ID}] = &domain.StockLevel{ProductID: prodID, WarehouseID: activeWH.ID, Quantity: 50}
	repo.levels[[2]uuid.UUID{prodID, inactiveWH.ID}] = &domain.StockLevel{ProductID: prodID, WarehouseID: inactiveWH.ID, Quantity: 50}

	// Reject inactive warehouse in CreateTransfer (both From and To)
	if _, err := uc.CreateTransfer(ctx, CreateTransferDTO{ProductID: prodID, FromWarehouseID: inactiveWH.ID, ToWarehouseID: activeWH.ID, Quantity: 5}); err == nil {
		t.Fatalf("expected CreateTransfer from inactive warehouse to fail")
	}
	if _, err := uc.CreateTransfer(ctx, CreateTransferDTO{ProductID: prodID, FromWarehouseID: activeWH.ID, ToWarehouseID: inactiveWH.ID, Quantity: 5}); err == nil {
		t.Fatalf("expected CreateTransfer to inactive warehouse to fail")
	}

	// Reject inactive warehouse in CreateOpname
	if _, err := uc.CreateOpname(ctx, CreateOpnameDTO{WarehouseID: inactiveWH.ID}); err == nil {
		t.Fatalf("expected CreateOpname on inactive warehouse to fail")
	}

	// Reject inactive warehouse in CreateStockDocument
	if _, err := uc.CreateStockDocument(ctx, CreateStockDocumentDTO{
		Type:        domain.DocMemoIn,
		WarehouseID: inactiveWH.ID,
		Reason:      "test",
		Lines:       []StockDocumentLineInput{{ProductID: prodID, Quantity: 1}},
	}); err == nil {
		t.Fatalf("expected CreateStockDocument on inactive warehouse to fail")
	}

	// Reject inactive warehouse in SetBufferStock
	if _, err := uc.SetBufferStock(ctx, SetBufferStockDTO{ProductID: prodID, WarehouseID: inactiveWH.ID, MinStock: 1, MaxStock: 10}); err == nil {
		t.Fatalf("expected SetBufferStock on inactive warehouse to fail")
	}

	// Reject inactive warehouse in ReceiveBatch
	if _, err := uc.ReceiveBatch(ctx, ReceiveBatchDTO{ProductID: prodID, WarehouseID: inactiveWH.ID, BatchNo: "LOT-1", Quantity: 5}); err == nil {
		t.Fatalf("expected ReceiveBatch on inactive warehouse to fail")
	}
}
