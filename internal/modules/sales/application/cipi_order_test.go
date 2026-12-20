package application

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/google/uuid"
)

type fakeSalesCIPIRepo struct {
	domain.SalesRepository
	order *domain.SalesOrder
}

func (f *fakeSalesCIPIRepo) CreateOrder(ctx context.Context, order *domain.SalesOrder) error {
	order.ID = uuid.New()
	f.order = order
	return nil
}

func (f *fakeSalesCIPIRepo) GetOrderByID(ctx context.Context, id uuid.UUID) (*domain.SalesOrder, error) {
	if f.order != nil && f.order.ID == id {
		return f.order, nil
	}
	return nil, nil
}

func (f *fakeSalesCIPIRepo) UpdateOrder(ctx context.Context, order *domain.SalesOrder) error {
	f.order = order
	return nil
}

func TestSalesOrder_CIPILogic(t *testing.T) {
	prodID := uuid.New()

	t.Run("CreateOrder stays draft and SubmitOrder without DP routes to pending_approval", func(t *testing.T) {
		repo := &fakeSalesCIPIRepo{}
		uc := NewSalesUseCase(repo, nil, nil, nil)

		dto := CreateSalesOrderDTO{
			OrderNumber:  "SO-NODP-001",
			CustomerName: "PT Maju Jaya",
			TotalAmount:  5_000_000,
			DPPaid:       false,
			Lines: []SalesOrderLineDTO{
				{ProductID: prodID, Quantity: 5, UnitPrice: 1_000_000},
			},
		}

		res, err := uc.CreateOrder(context.Background(), dto)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Status != "draft" {
			t.Fatalf("expected newly created order to have status draft, got %s", res.Status)
		}
		submitted, err := uc.SubmitOrder(context.Background(), res.ID)
		if err != nil {
			t.Fatalf("unexpected error submitting order: %v", err)
		}
		if submitted.Status != "pending_approval" {
			t.Fatalf("expected submitted order without DP to have status pending_approval, got %s", submitted.Status)
		}
	})

	t.Run("SubmitOrder without DP and without workflow routes to pending_approval", func(t *testing.T) {
		orderID := uuid.New()
		order := &domain.SalesOrder{
			OrderNumber: "SO-DRAFT-NODP-001",
			Status:      "draft",
			DPPaid:      false,
		}
		order.ID = orderID
		repo := &fakeSalesCIPIRepo{order: order}
		uc := NewSalesUseCase(repo, nil, nil, nil)

		res, err := uc.SubmitOrder(context.Background(), orderID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Status != "pending_approval" {
			t.Fatalf("expected draft order without DP to submit to pending_approval, got %s", res.Status)
		}
	})

	t.Run("AttachInvoiceDocument successfully attaches CI or PI", func(t *testing.T) {
		orderID := uuid.New()
		order := &domain.SalesOrder{
			OrderNumber:  "SO-CONFIRMED-001",
			CustomerName: "PT Sukses",
			Status:       "Confirmed",
		}
		order.ID = orderID
		repo := &fakeSalesCIPIRepo{order: order}
		uc := NewSalesUseCase(repo, nil, nil, nil)

		dto := AttachInvoiceDocDTO{
			InvoiceDocType:       "CI",
			InvoiceDocNumber:     "CI-2026/001",
			InvoiceDocAttachment: "sales/orders/ci-document.pdf",
		}

		res, err := uc.AttachInvoiceDocument(context.Background(), orderID, dto)
		if err != nil {
			t.Fatalf("unexpected error attaching invoice document: %v", err)
		}
		if res.InvoiceDocType != "CI" {
			t.Fatalf("expected CI, got %s", res.InvoiceDocType)
		}
		if res.InvoiceDocAttachment != "sales/orders/ci-document.pdf" {
			t.Fatalf("expected attachment key to match, got %s", res.InvoiceDocAttachment)
		}
		if res.InvoiceDocNumber != "CI-2026/001" {
			t.Fatalf("expected doc number CI-2026/001, got %s", res.InvoiceDocNumber)
		}
	})

	t.Run("AttachInvoiceDocument rejects invalid doc type", func(t *testing.T) {
		orderID := uuid.New()
		order := &domain.SalesOrder{
			OrderNumber: "SO-CONFIRMED-001",
			Status:      "Confirmed",
		}
		order.ID = orderID
		repo := &fakeSalesCIPIRepo{order: order}
		uc := NewSalesUseCase(repo, nil, nil, nil)

		dto := AttachInvoiceDocDTO{
			InvoiceDocType:       "INVALID_DOC",
			InvoiceDocAttachment: "sales/orders/test.pdf",
		}

		_, err := uc.AttachInvoiceDocument(context.Background(), orderID, dto)
		if err == nil {
			t.Fatal("expected error for invalid invoice doc type, got nil")
		}
		if !strings.Contains(err.Error(), "must be CI") {
			t.Fatalf("unexpected error message: %v", err)
		}
	})

	t.Run("AttachInvoiceDocument rejects empty attachment", func(t *testing.T) {
		orderID := uuid.New()
		order := &domain.SalesOrder{
			OrderNumber: "SO-CONFIRMED-001",
			Status:      "Confirmed",
		}
		order.ID = orderID
		repo := &fakeSalesCIPIRepo{order: order}
		uc := NewSalesUseCase(repo, nil, nil, nil)

		dto := AttachInvoiceDocDTO{
			InvoiceDocType:       "PI",
			InvoiceDocAttachment: "   ",
		}

		_, err := uc.AttachInvoiceDocument(context.Background(), orderID, dto)
		if err == nil {
			t.Fatal("expected error for empty attachment key, got nil")
		}
	})
}

func TestSalesOrder_PendingApprovalReadinessUpdate(t *testing.T) {
	prodID := uuid.New()

	newPendingOrder := func() *domain.SalesOrder {
		order := &domain.SalesOrder{
			OrderNumber:           "SO-PEND-001",
			CustomerName:          "PT Maju Jaya",
			Status:                "pending_approval",
			PackagingAvailability: "pending",
			COAStatus:             "pending",
			ProductionStatus:      "not_started",
			TotalAmount:           5_000_000,
			Lines: []domain.SalesOrderLine{
				{ProductID: prodID, Quantity: 5, UnitPrice: 1_000_000, Subtotal: 5_000_000},
			},
		}
		order.ID = uuid.New()
		return order
	}

	t.Run("allows packaging, COA, production status, and DP updates while pending_approval", func(t *testing.T) {
		order := newPendingOrder()
		repo := &fakeSalesCIPIRepo{order: order}
		uc := NewSalesUseCase(repo, nil, nil, nil)

		pkg := "available"
		coa := "ready"
		prod := "in_production"
		dpPaid := true
		dpPercent := 30.0
		dpAmount := 1_500_000.0

		res, err := uc.UpdateOrder(context.Background(), order.ID, UpdateSalesOrderDTO{
			CustomerName:          "PT Maju Jaya",
			Lines:                 []SalesOrderLineDTO{{ProductID: prodID, Quantity: 5, UnitPrice: 1_000_000}},
			PackagingAvailability: &pkg,
			COAStatus:             &coa,
			ProductionStatus:      &prod,
			DPPaid:                &dpPaid,
			DPPercent:             &dpPercent,
			DPAmount:              &dpAmount,
		})
		if err != nil {
			t.Fatalf("expected readiness/DP update on pending_approval order to succeed, got: %v", err)
		}
		if res.Status != "pending_approval" {
			t.Fatalf("expected status to stay pending_approval, got %s", res.Status)
		}
		if res.PackagingAvailability != "available" || res.COAStatus != "ready" || res.ProductionStatus != "in_production" || !res.DPPaid {
			t.Fatalf("expected readiness & DP fields updated, got pkg=%s coa=%s prod=%s dpPaid=%v",
				res.PackagingAvailability, res.COAStatus, res.ProductionStatus, res.DPPaid)
		}
	})

	t.Run("rejects customer or line edits while pending_approval even when readiness is set", func(t *testing.T) {
		order := newPendingOrder()
		repo := &fakeSalesCIPIRepo{order: order}
		uc := NewSalesUseCase(repo, nil, nil, nil)

		pkg := "available"
		_, err := uc.UpdateOrder(context.Background(), order.ID, UpdateSalesOrderDTO{
			CustomerName:          "PT Berubah",
			Lines:                 []SalesOrderLineDTO{{ProductID: prodID, Quantity: 5, UnitPrice: 1_000_000}},
			PackagingAvailability: &pkg,
		})
		if err == nil || !strings.Contains(err.Error(), "Order is awaiting approval and cannot be edited") {
			t.Fatalf("expected pending_approval rejection on customer rename, got: %v", err)
		}

		_, err = uc.UpdateOrder(context.Background(), order.ID, UpdateSalesOrderDTO{
			CustomerName:          "PT Maju Jaya",
			Lines:                 []SalesOrderLineDTO{{ProductID: prodID, Quantity: 9, UnitPrice: 1_000_000}},
			PackagingAvailability: &pkg,
		})
		if err == nil || !strings.Contains(err.Error(), "Order is awaiting approval and cannot be edited") {
			t.Fatalf("expected pending_approval rejection on line change, got: %v", err)
		}
	})
}
