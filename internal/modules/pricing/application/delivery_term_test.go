package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/pricing/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
)

type mockPricingRepo struct {
	deliveryTerms []domain.DeliveryTerm
}

func (m *mockPricingRepo) CreatePaymentTerm(context.Context, *domain.PaymentTerm) error { return nil }
func (m *mockPricingRepo) GetPaymentTermByID(context.Context, uuid.UUID) (*domain.PaymentTerm, error) {
	return nil, nil
}
func (m *mockPricingRepo) ListPaymentTerms(context.Context) ([]domain.PaymentTerm, error) {
	return nil, nil
}
func (m *mockPricingRepo) UpdatePaymentTerm(context.Context, *domain.PaymentTerm) error { return nil }
func (m *mockPricingRepo) DeletePaymentTerm(context.Context, uuid.UUID) error           { return nil }

func (m *mockPricingRepo) CreateCustomerType(context.Context, *domain.CustomerType) error {
	return nil
}
func (m *mockPricingRepo) GetCustomerTypeByID(context.Context, uuid.UUID) (*domain.CustomerType, error) {
	return nil, nil
}
func (m *mockPricingRepo) ListCustomerTypes(context.Context) ([]domain.CustomerType, error) {
	return nil, nil
}
func (m *mockPricingRepo) UpdateCustomerType(context.Context, *domain.CustomerType) error {
	return nil
}
func (m *mockPricingRepo) DeleteCustomerType(context.Context, uuid.UUID) error { return nil }

func (m *mockPricingRepo) CreateTaxRate(context.Context, *domain.TaxRate) error { return nil }
func (m *mockPricingRepo) GetTaxRateByID(context.Context, uuid.UUID) (*domain.TaxRate, error) {
	return nil, nil
}
func (m *mockPricingRepo) ListTaxRates(context.Context) ([]domain.TaxRate, error) { return nil, nil }
func (m *mockPricingRepo) UpdateTaxRate(context.Context, *domain.TaxRate) error   { return nil }
func (m *mockPricingRepo) DeleteTaxRate(context.Context, uuid.UUID) error         { return nil }

func (m *mockPricingRepo) CreateDeliveryTerm(_ context.Context, d *domain.DeliveryTerm) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	m.deliveryTerms = append(m.deliveryTerms, *d)
	return nil
}

func (m *mockPricingRepo) GetDeliveryTermByID(_ context.Context, id uuid.UUID) (*domain.DeliveryTerm, error) {
	for i := range m.deliveryTerms {
		if m.deliveryTerms[i].ID == id {
			cp := m.deliveryTerms[i]
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *mockPricingRepo) GetDeliveryTermByName(_ context.Context, name string) (*domain.DeliveryTerm, error) {
	target := strings.TrimSpace(name)
	for i := range m.deliveryTerms {
		if strings.EqualFold(strings.TrimSpace(m.deliveryTerms[i].Name), target) {
			cp := m.deliveryTerms[i]
			return &cp, nil
		}
	}
	return nil, nil
}

func (m *mockPricingRepo) ListDeliveryTerms(_ context.Context) ([]domain.DeliveryTerm, error) {
	out := make([]domain.DeliveryTerm, len(m.deliveryTerms))
	copy(out, m.deliveryTerms)
	return out, nil
}

func (m *mockPricingRepo) UpdateDeliveryTerm(_ context.Context, d *domain.DeliveryTerm) error {
	for i := range m.deliveryTerms {
		if m.deliveryTerms[i].ID == d.ID {
			m.deliveryTerms[i] = *d
			return nil
		}
	}
	return nil
}

func (m *mockPricingRepo) DeleteDeliveryTerm(_ context.Context, id uuid.UUID) error {
	for i := range m.deliveryTerms {
		if m.deliveryTerms[i].ID == id {
			m.deliveryTerms = append(m.deliveryTerms[:i], m.deliveryTerms[i+1:]...)
			return nil
		}
	}
	return nil
}

func TestDeliveryTermListLazySeedsDefaults(t *testing.T) {
	repo := &mockPricingRepo{}
	uc := NewPricingUseCase(repo)

	items, err := uc.ListDeliveryTerms(context.Background())
	if err != nil {
		t.Fatalf("ListDeliveryTerms failed: %v", err)
	}
	if len(items) != len(defaultDeliveryTerms) {
		t.Fatalf("got %d seeded delivery terms, want %d", len(items), len(defaultDeliveryTerms))
	}
}

func TestDeliveryTermCRUDAndValidation(t *testing.T) {
	repo := &mockPricingRepo{}
	uc := NewPricingUseCase(repo)
	ctx := context.Background()

	// Empty name -> 400
	if _, err := uc.CreateDeliveryTerm(ctx, CreateDeliveryTermDTO{Name: "   "}); err == nil {
		t.Fatal("expected error for empty name")
	} else if appErr, ok := err.(*apperrors.AppError); !ok || appErr.StatusCode != 400 {
		t.Fatalf("expected 400 BadRequest, got %v", err)
	}

	// Create trims name & description
	created, err := uc.CreateDeliveryTerm(ctx, CreateDeliveryTermDTO{Name: "  FOB Semarang  ", Description: "  Port of Semarang  "})
	if err != nil {
		t.Fatalf("CreateDeliveryTerm failed: %v", err)
	}
	if created.Name != "FOB Semarang" || created.Description != "Port of Semarang" {
		t.Fatalf("unexpected trimmed values: %+v", created)
	}

	// Case-insensitive duplicate -> 409
	if _, err := uc.CreateDeliveryTerm(ctx, CreateDeliveryTermDTO{Name: "fob semarang"}); err == nil {
		t.Fatal("expected conflict error for duplicate name")
	} else if appErr, ok := err.(*apperrors.AppError); !ok || appErr.StatusCode != 409 {
		t.Fatalf("expected 409 Conflict, got %v", err)
	}

	// Create a second term to verify update conflict check
	second, err := uc.CreateDeliveryTerm(ctx, CreateDeliveryTermDTO{Name: "CIF Tokyo"})
	if err != nil {
		t.Fatalf("CreateDeliveryTerm second failed: %v", err)
	}

	// Update keeping own name with different description succeeds
	updated, err := uc.UpdateDeliveryTerm(ctx, created.ID, UpdateDeliveryTermDTO{Name: "fob semarang", Description: "Updated"})
	if err != nil {
		t.Fatalf("UpdateDeliveryTerm same name failed: %v", err)
	}
	if updated.Description != "Updated" {
		t.Fatalf("expected updated description, got %+v", updated)
	}

	// Update conflicting with another record -> 409
	if _, err := uc.UpdateDeliveryTerm(ctx, second.ID, UpdateDeliveryTermDTO{Name: "FOB Semarang"}); err == nil {
		t.Fatal("expected conflict error when renaming to existing name")
	} else if appErr, ok := err.(*apperrors.AppError); !ok || appErr.StatusCode != 409 {
		t.Fatalf("expected 409 Conflict, got %v", err)
	}

	// Update unknown ID -> 404
	if _, err := uc.UpdateDeliveryTerm(ctx, uuid.New(), UpdateDeliveryTermDTO{Name: "DAP"}); err == nil {
		t.Fatal("expected not found error")
	} else if appErr, ok := err.(*apperrors.AppError); !ok || appErr.StatusCode != 404 {
		t.Fatalf("expected 404 NotFound, got %v", err)
	}

	// Delete removes the record
	if err := uc.DeleteDeliveryTerm(ctx, created.ID); err != nil {
		t.Fatalf("DeleteDeliveryTerm failed: %v", err)
	}
	if len(repo.deliveryTerms) != 1 || repo.deliveryTerms[0].ID != second.ID {
		t.Fatalf("unexpected remaining records: %+v", repo.deliveryTerms)
	}
}
