package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/inventory/domain"
	productDomain "github.com/divinecoid/one-backend/internal/modules/product/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/google/uuid"
)

type opnameFilterInvRepo struct {
	domain.InventoryRepository
	warehouse *domain.Warehouse
	levels    []domain.StockLevel
	created   *domain.StockOpname
}

func (r *opnameFilterInvRepo) GetWarehouseByID(context.Context, uuid.UUID) (*domain.Warehouse, error) {
	return r.warehouse, nil
}
func (r *opnameFilterInvRepo) ListStockLevelsByWarehouse(context.Context, uuid.UUID) ([]domain.StockLevel, error) {
	return r.levels, nil
}
func (r *opnameFilterInvRepo) GetStockLevel(_ context.Context, productID, _ uuid.UUID) (*domain.StockLevel, error) {
	for i := range r.levels {
		if r.levels[i].ProductID == productID {
			return &r.levels[i], nil
		}
	}
	return nil, nil
}
func (r *opnameFilterInvRepo) CreateOpname(_ context.Context, o *domain.StockOpname) error {
	o.ID = uuid.New()
	for i := range o.Lines {
		o.Lines[i].ID = uuid.New()
	}
	r.created = o
	return nil
}

type opnameFilterProductRepo struct {
	productDomain.ProductRepository
	products map[uuid.UUID]*productDomain.Product
}

func (r *opnameFilterProductRepo) GetByID(_ context.Context, id uuid.UUID) (*productDomain.Product, error) {
	return r.products[id], nil
}

func TestCreateOpname_ItemScopeFilter(t *testing.T) {
	whID := uuid.New()
	rawID, fgID, pkgID := uuid.New(), uuid.New(), uuid.New()
	wh := &domain.Warehouse{Code: "WH-01", Name: "Gudang Utama", IsActive: true}
	wh.ID = whID

	rawProd := &productDomain.Product{SKU: "GS-BM-20261221-00001", Name: "Gula Mentah", Category: "Raw Material", ItemType: "BM"}
	rawProd.ID = rawID
	fgProd := &productDomain.Product{SKU: "GS-BJ-20261221-00001", Name: "Gula Jadi", Category: "Finished Goods", ItemType: "BJ"}
	fgProd.ID = fgID
	pkgProd := &productDomain.Product{SKU: "PK-KM-20261221-00001", Name: "Sak Kraft", Category: "Packaging", ItemType: "KM"}
	pkgProd.ID = pkgID

	invRepo := &opnameFilterInvRepo{
		warehouse: wh,
		levels: []domain.StockLevel{
			{ProductID: rawID, WarehouseID: whID, Quantity: 100},
			{ProductID: fgID, WarehouseID: whID, Quantity: 50},
			{ProductID: pkgID, WarehouseID: whID, Quantity: 200},
		},
	}
	prodRepo := &opnameFilterProductRepo{
		products: map[uuid.UUID]*productDomain.Product{rawID: rawProd, fgID: fgProd, pkgID: pkgProd},
	}

	uc := NewInventoryUseCase(invRepo, prodRepo)
	ctx := docseq.WithMemory(context.Background(), docseq.NewMemorySequencer())

	res, err := uc.CreateOpname(ctx, CreateOpnameDTO{WarehouseID: whID, ItemScope: "raw_material"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ItemScope != "raw_material" || len(res.Lines) != 1 || res.Lines[0].ProductID != rawID || res.Lines[0].ItemType != "BM" {
		t.Fatalf("unexpected raw_material opname: %+v", res)
	}

	resFG, err := uc.CreateOpname(ctx, CreateOpnameDTO{WarehouseID: whID, ItemScope: "finished_goods"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resFG.Lines) != 1 || resFG.Lines[0].ProductID != fgID {
		t.Fatalf("unexpected finished_goods opname: %+v", resFG)
	}

	resAll, err := uc.CreateOpname(ctx, CreateOpnameDTO{WarehouseID: whID})
	if err != nil {
		t.Fatal(err)
	}
	if len(resAll.Lines) != 3 {
		t.Fatalf("expected all 3 lines when no scope given, got %d", len(resAll.Lines))
	}
}
