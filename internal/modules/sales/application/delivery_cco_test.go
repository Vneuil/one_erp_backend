package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/divinecoid/one-backend/internal/shared/docseq"
	"github.com/google/uuid"
)

type deliveryCCORepo struct {
	domain.SalesRepository
	order      *domain.SalesOrder
	ccoRefs    map[uuid.UUID]*domain.ContainerChecklistRef
	deliveries []*domain.Delivery
}

func (r *deliveryCCORepo) GetOrderByID(_ context.Context, id uuid.UUID) (*domain.SalesOrder, error) {
	if r.order != nil && r.order.ID == id {
		return r.order, nil
	}
	return nil, nil
}

func (r *deliveryCCORepo) ListDeliveriesByOrderID(_ context.Context, _ uuid.UUID) ([]domain.Delivery, error) {
	return nil, nil
}

func (r *deliveryCCORepo) GetContainerChecklistRef(_ context.Context, id uuid.UUID) (*domain.ContainerChecklistRef, error) {
	if r.ccoRefs != nil {
		return r.ccoRefs[id], nil
	}
	return nil, nil
}

func (r *deliveryCCORepo) CreateDelivery(_ context.Context, d *domain.Delivery) error {
	d.ID = uuid.New()
	r.deliveries = append(r.deliveries, d)
	return nil
}

func TestCreateDelivery_CCORequiredAndSnapshot(t *testing.T) {
	prodID := uuid.New()
	soID := uuid.New()
	order := &domain.SalesOrder{
		OrderNumber:  "SO-202612-0001",
		CustomerName: "Eco Organic BV",
		Status:       "confirmed",
		Lines: []domain.SalesOrderLine{
			{ProductID: prodID, Quantity: 100, UnitPrice: 50000, Subtotal: 5000000},
		},
	}
	order.ID = soID

	passedCcoID := uuid.New()
	rejectedCcoID := uuid.New()

	repo := &deliveryCCORepo{
		order: order,
		ccoRefs: map[uuid.UUID]*domain.ContainerChecklistRef{
			passedCcoID: {
				ID:                  passedCcoID,
				DocumentNo:          "CCO-001-1226",
				CheckDate:           "2026-12-14",
				DriverName:          "Budi Santoso",
				TransporterCompany:  "PT Logistik Ekspor",
				VehicleLicensePlate: "H 9182 AB",
				ContainerNumber:     "MSCU1234567",
				SealNumber:          "SEAL-8899",
				OverallDecision:     "lolos",
				DocumentStatus:      "posted",
			},
			rejectedCcoID: {
				ID:                  rejectedCcoID,
				DocumentNo:          "CCO-002-1226",
				CheckDate:           "2026-12-14",
				DriverName:          "Slamet",
				TransporterCompany:  "PT Logistik B",
				VehicleLicensePlate: "B 1122 CD",
				ContainerNumber:     "TEMU9999999",
				SealNumber:          "SEAL-0000",
				OverallDecision:     "ditolak",
				DocumentStatus:      "draft",
			},
		},
	}

	uc := NewSalesUseCase(repo, nil, nil, nil)
	ctx := docseq.WithMemory(context.Background(), docseq.NewMemorySequencer())

	t.Run("allows delivery creation without CCO for non-container shipments", func(t *testing.T) {
		res, err := uc.CreateDelivery(ctx, CreateDeliveryDTO{
			SalesOrderID: soID,
			CustomerName: "Eco Organic BV",
			DeliveryDate: "2026-12-22",
			Carrier:      "Kurir Lokal",
			Lines:        []DeliveryLineDTO{{ProductID: prodID, Quantity: 25}},
		})
		if err != nil {
			t.Fatalf("expected delivery without CCO to succeed, got: %v", err)
		}
		if res.CCODocumentNo != "" || res.ContainerNumber != "" {
			t.Fatalf("expected empty CCO snapshot fields, got cco=%q container=%q", res.CCODocumentNo, res.ContainerNumber)
		}
		if res.Carrier != "Kurir Lokal" || res.DeliveryDate != "2026-12-22" {
			t.Fatalf("unexpected carrier/date: %q / %q", res.Carrier, res.DeliveryDate)
		}
	})

	t.Run("rejects delivery creation when CCO decision is ditolak", func(t *testing.T) {
		_, err := uc.CreateDelivery(ctx, CreateDeliveryDTO{
			SalesOrderID:         soID,
			ContainerChecklistID: &rejectedCcoID,
			CustomerName:         "Eco Organic BV",
			Lines:                []DeliveryLineDTO{{ProductID: prodID, Quantity: 50}},
		})
		if err == nil || !strings.Contains(err.Error(), "LOLOS") {
			t.Fatalf("expected CCO LOLOS error, got: %v", err)
		}
	})

	t.Run("creates Surat Jalan linked to passed CCO and inherits transporter/date", func(t *testing.T) {
		res, err := uc.CreateDelivery(ctx, CreateDeliveryDTO{
			SalesOrderID:         soID,
			ContainerChecklistID: &passedCcoID,
			CustomerName:         "Eco Organic BV",
			Lines:                []DeliveryLineDTO{{ProductID: prodID, Quantity: 50}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.CCODocumentNo != "CCO-001-1226" {
			t.Fatalf("expected CCODocumentNo CCO-001-1226, got %q", res.CCODocumentNo)
		}
		if res.ContainerNumber != "MSCU1234567" || res.SealNumber != "SEAL-8899" {
			t.Fatalf("expected container & seal snapshot, got container=%q seal=%q", res.ContainerNumber, res.SealNumber)
		}
		if res.DriverName != "Budi Santoso" || res.VehicleLicensePlate != "H 9182 AB" {
			t.Fatalf("expected driver & plate snapshot, got driver=%q plate=%q", res.DriverName, res.VehicleLicensePlate)
		}
		if res.Carrier != "PT Logistik Ekspor" {
			t.Fatalf("expected carrier inherited from CCO transporter, got %q", res.Carrier)
		}
		if res.DeliveryDate != "2026-12-14" {
			t.Fatalf("expected deliveryDate inherited from CCO checkDate, got %q", res.DeliveryDate)
		}
	})
}
