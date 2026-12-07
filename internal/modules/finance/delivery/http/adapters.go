package http

import (
	"context"
	"math"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/finance/domain"
	procApp "github.com/divinecoid/one-backend/internal/modules/procurement/application"
	procInfra "github.com/divinecoid/one-backend/internal/modules/procurement/infrastructure"
	salesApp "github.com/divinecoid/one-backend/internal/modules/sales/application"
	salesInfra "github.com/divinecoid/one-backend/internal/modules/sales/infrastructure"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type invoiceAdjusterAdapter struct {
	db      *gorm.DB
	finRepo domain.FinanceRepository
}

func newInvoiceAdjuster(db *gorm.DB, finRepo domain.FinanceRepository) application.InvoiceAdjuster {
	return &invoiceAdjusterAdapter{db: db, finRepo: finRepo}
}

func (a *invoiceAdjusterAdapter) GetInvoiceForNote(ctx context.Context, invType string, invoiceID uuid.UUID) (*application.InvoiceNoteRef, error) {
	switch invType {
	case "sales_invoice":
		inv, err := salesInfra.NewSalesRepository(a.db).GetInvoiceByID(ctx, invoiceID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat invoice penjualan")
		}
		if inv == nil {
			return nil, nil
		}
		curr := inv.Currency
		if curr == "" {
			curr = "IDR"
		}
		rate := inv.ExchangeRate
		if rate <= 0 {
			rate = 1
		}
		return &application.InvoiceNoteRef{
			InvoiceID:     inv.ID,
			InvoiceNumber: inv.InvoiceNumber,
			PartyID:       inv.CustomerID,
			PartyName:     inv.CustomerName,
			Currency:      curr,
			ExchangeRate:  rate,
			Outstanding:   math.Round((inv.TotalAmount-inv.CreditedAmount-inv.PaidAmount)*100) / 100,
		}, nil
	case "purchase_invoice":
		inv, err := procInfra.NewProcurementRepository(a.db).GetPurchaseInvoiceByID(ctx, invoiceID)
		if err != nil {
			return nil, apperrors.NewInternal(err, "Gagal memuat invoice pembelian")
		}
		if inv == nil {
			return nil, nil
		}
		curr := inv.Currency
		if curr == "" {
			curr = "IDR"
		}
		rate := inv.ExchangeRate
		if rate <= 0 {
			rate = 1
		}
		supID := inv.SupplierID
		return &application.InvoiceNoteRef{
			InvoiceID:     inv.ID,
			InvoiceNumber: inv.InvoiceNumber,
			PartyID:       &supID,
			PartyName:     inv.SupplierName,
			Currency:      curr,
			ExchangeRate:  rate,
			Outstanding:   math.Round((inv.TotalAmount-inv.CreditedAmount-inv.PaidAmount)*100) / 100,
		}, nil
	default:
		return nil, apperrors.NewBadRequest("Tipe invoice referensi tidak valid")
	}
}

func deriveNoteInvoiceStatus(totalMinusCredited, paid float64, dueDate, unpaidDefault string) string {
	if paid >= totalMinusCredited-0.005 {
		return "paid"
	}
	if paid > 0 {
		if due, err := time.Parse("2006-01-02", dueDate); err == nil && time.Now().After(due) {
			return "overdue"
		}
		return "partial"
	}
	if due, err := time.Parse("2006-01-02", dueDate); err == nil && time.Now().After(due) {
		return "overdue"
	}
	return unpaidDefault
}

func (a *invoiceAdjusterAdapter) ApplyNoteCredit(ctx context.Context, invType string, invoiceID uuid.UUID, amount float64) error {
	return a.adjust(ctx, invType, invoiceID, amount)
}

func (a *invoiceAdjusterAdapter) RevertNoteCredit(ctx context.Context, invType string, invoiceID uuid.UUID, amount float64) error {
	return a.adjust(ctx, invType, invoiceID, -amount)
}

func (a *invoiceAdjusterAdapter) adjust(ctx context.Context, invType string, invoiceID uuid.UUID, delta float64) error {
	poster := application.NewLedgerPoster(a.finRepo)
	switch invType {
	case "sales_invoice":
		repo := salesInfra.NewSalesRepository(a.db)
		inv, err := repo.GetInvoiceByID(ctx, invoiceID)
		if err != nil {
			return apperrors.NewInternal(err, "Gagal memuat invoice penjualan")
		}
		if inv == nil {
			return apperrors.NewNotFound("Invoice penjualan tidak ditemukan")
		}
		inv.CreditedAmount = math.Round((inv.CreditedAmount+delta)*100) / 100
		if inv.CreditedAmount < 0 {
			inv.CreditedAmount = 0
		}
		inv.Status = deriveNoteInvoiceStatus(inv.TotalAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate, "pending")
		if err := repo.UpdateInvoice(ctx, inv); err != nil {
			return apperrors.NewInternal(err, "Gagal memperbarui sisa tagihan invoice penjualan")
		}
		_ = poster.UpsertReceivable(ctx, salesApp.InvoiceSubledgerDoc(inv))
		return nil
	case "purchase_invoice":
		repo := procInfra.NewProcurementRepository(a.db)
		inv, err := repo.GetPurchaseInvoiceByID(ctx, invoiceID)
		if err != nil {
			return apperrors.NewInternal(err, "Gagal memuat invoice pembelian")
		}
		if inv == nil {
			return apperrors.NewNotFound("Invoice pembelian tidak ditemukan")
		}
		inv.CreditedAmount = math.Round((inv.CreditedAmount+delta)*100) / 100
		if inv.CreditedAmount < 0 {
			inv.CreditedAmount = 0
		}
		inv.Status = deriveNoteInvoiceStatus(inv.TotalAmount-inv.CreditedAmount, inv.PaidAmount, inv.DueDate, "unpaid")
		if err := repo.UpdatePurchaseInvoice(ctx, inv); err != nil {
			return apperrors.NewInternal(err, "Gagal memperbarui sisa tagihan invoice pembelian")
		}
		_ = poster.UpsertPayable(ctx, procApp.PurchaseInvoiceSubledgerDoc(inv))
		return nil
	default:
		return apperrors.NewBadRequest("Tipe invoice referensi tidak valid")
	}
}
