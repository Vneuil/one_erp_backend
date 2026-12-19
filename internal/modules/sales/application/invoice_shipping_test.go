package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

type shippingInvoiceRepo struct {
	domain.SalesRepository
	orders      map[uuid.UUID]*domain.SalesOrder
	invoices    []domain.Invoice
	orderLookups int
}

func (r *shippingInvoiceRepo) GetOrderByID(_ context.Context, id uuid.UUID) (*domain.SalesOrder, error) {
	r.orderLookups++
	return r.orders[id], nil
}

func (r *shippingInvoiceRepo) CreateInvoice(_ context.Context, inv *domain.Invoice) error {
	inv.ID = uuid.New()
	r.invoices = append(r.invoices, *inv)
	return nil
}

func (r *shippingInvoiceRepo) GetInvoiceByID(_ context.Context, id uuid.UUID) (*domain.Invoice, error) {
	for i := range r.invoices {
		if r.invoices[i].ID == id {
			cp := r.invoices[i]
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *shippingInvoiceRepo) ListInvoices(_ context.Context, _ types.PaginationQuery) ([]domain.Invoice, int64, error) {
	cp := make([]domain.Invoice, len(r.invoices))
	copy(cp, r.invoices)
	return cp, int64(len(cp)), nil
}

func TestInvoiceShippingCourier(t *testing.T) {
	ctx := context.Background()

	t.Run("explicit shippingCourier is stored and returned", func(t *testing.T) {
		repo := &shippingInvoiceRepo{orders: map[uuid.UUID]*domain.SalesOrder{}}
		uc := &salesUseCase{repo: repo}

		resp, err := uc.CreateInvoice(ctx, CreateInvoiceDTO{
			InvoiceNumber:   "INV-SHIP-1",
			CustomerName:    "PT Maju",
			TotalAmount:     1_000_000,
			ShippingCourier: "  SiCepat Cargo  ",
		})
		if err != nil {
			t.Fatalf("CreateInvoice failed: %v", err)
		}
		if resp.ShippingCourier != "SiCepat Cargo" {
			t.Fatalf("expected ShippingCourier %q, got %q", "SiCepat Cargo", resp.ShippingCourier)
		}
		if len(repo.invoices) != 1 || repo.invoices[0].ShippingCourier != "SiCepat Cargo" {
			t.Fatalf("expected persisted ShippingCourier %q, got %+v", "SiCepat Cargo", repo.invoices)
		}
	})

	t.Run("inherits shippingCourier from linked sales order when empty", func(t *testing.T) {
		soID := uuid.New()
		repo := &shippingInvoiceRepo{
			orders: map[uuid.UUID]*domain.SalesOrder{
				soID: {
					BaseEntity:      types.BaseEntity{ID: soID},
					OrderNumber:     "SO-001",
					CustomerName:    "PT Sukses",
					ShippingCourier: "JNE Trucking",
					Status:          "confirmed",
				},
			},
		}
		uc := &salesUseCase{repo: repo}

		resp, err := uc.CreateInvoice(ctx, CreateInvoiceDTO{
			InvoiceNumber: "INV-SHIP-2",
			CustomerName:  "PT Sukses",
			TotalAmount:   2_000_000,
			SalesOrderID:  &soID,
		})
		if err != nil {
			t.Fatalf("CreateInvoice failed: %v", err)
		}
		if resp.ShippingCourier != "JNE Trucking" {
			t.Fatalf("expected inherited ShippingCourier %q, got %q", "JNE Trucking", resp.ShippingCourier)
		}
	})

	t.Run("GetInvoiceByID and ListInvoices backfill courier from linked sales order", func(t *testing.T) {
		soID := uuid.New()
		inv1ID := uuid.New()
		inv2ID := uuid.New()
		repo := &shippingInvoiceRepo{
			orders: map[uuid.UUID]*domain.SalesOrder{
				soID: {
					BaseEntity:      types.BaseEntity{ID: soID},
					OrderNumber:     "SO-LEGACY",
					CustomerName:    "PT Lama",
					ShippingCourier: "Truk Pabrik",
				},
			},
			invoices: []domain.Invoice{
				{
					BaseEntity:    types.BaseEntity{ID: inv1ID},
					InvoiceNumber: "INV-OLD-1",
					CustomerName:  "PT Lama",
					TotalAmount:   500_000,
					SalesOrderID:  &soID,
				},
				{
					BaseEntity:    types.BaseEntity{ID: inv2ID},
					InvoiceNumber: "INV-OLD-2",
					CustomerName:  "PT Lama",
					TotalAmount:   750_000,
					SalesOrderID:  &soID,
				},
			},
		}
		uc := &salesUseCase{repo: repo}

		got, err := uc.GetInvoiceByID(ctx, inv1ID)
		if err != nil {
			t.Fatalf("GetInvoiceByID failed: %v", err)
		}
		if got.ShippingCourier != "Truk Pabrik" {
			t.Fatalf("GetInvoiceByID expected %q, got %q", "Truk Pabrik", got.ShippingCourier)
		}

		repo.orderLookups = 0
		list, _, err := uc.ListInvoices(ctx, types.PaginationQuery{Page: 1, PerPage: 20})
		if err != nil {
			t.Fatalf("ListInvoices failed: %v", err)
		}
		if len(list) != 2 {
			t.Fatalf("expected 2 invoices, got %d", len(list))
		}
		for _, item := range list {
			if item.ShippingCourier != "Truk Pabrik" {
				t.Fatalf("ListInvoices item %s expected %q, got %q", item.InvoiceNumber, "Truk Pabrik", item.ShippingCourier)
			}
		}
		if repo.orderLookups != 1 {
			t.Fatalf("expected cached order lookup count 1, got %d", repo.orderLookups)
		}
	})
}
