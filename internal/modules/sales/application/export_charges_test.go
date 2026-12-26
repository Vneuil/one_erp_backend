package application

import (
	"math"
	"testing"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/google/uuid"
)

func sumSalesLedger(e financeApp.LedgerEntry) (debit, credit float64) {
	for _, l := range e.Lines {
		debit += l.Debit
		credit += l.Credit
	}
	return math.Round(debit*100) / 100, math.Round(credit*100) / 100
}

func TestInvoiceLedgerEntryExportChargesUSD(t *testing.T) {
	cid := uuid.New()
	inv := &domain.Invoice{
		InvoiceNumber:  "INV-EXP-001",
		CustomerID:     &cid,
		CustomerName:   "Global Buyer LLC",
		SaleType:       "export",
		Currency:       "USD",
		ExchangeRate:   16000,
		Subtotal:       1000,
		EMKLCost:       150,
		FreightCost:    400,
		TransportCost:  50,
		AdditionalCost: 25,
		VATAmount:      0,
		TotalAmount:    1625,
	}
	e := InvoiceLedgerEntry(inv)
	d, c := sumSalesLedger(e)
	wantIDR := 1625.0 * 16000.0
	if d != c || d != wantIDR {
		t.Fatalf("unbalanced USD invoice entry: debit=%.2f credit=%.2f want=%.2f", d, c, wantIDR)
	}
	got := map[string]float64{}
	for _, l := range e.Lines {
		if l.Credit > 0 {
			got[l.AccountCode] += l.Credit
		}
	}
	if got[financeApp.AccountEMKLIncome] != 150*16000 ||
		got[financeApp.AccountFreightIncome] != 400*16000 ||
		got[financeApp.AccountTransportIncome] != 50*16000 ||
		got[financeApp.AccountRevenue] != 1000*16000 {
		t.Fatalf("unexpected credit split: %+v", got)
	}
}

func TestDeliveryCostLedgerEntryUSD(t *testing.T) {
	d := &domain.Delivery{
		DeliveryNumber: "SJ-EXP-001",
		Currency:       "USD",
		ExchangeRate:   16000,
		ShippingCost:   600,
		EMKLCost:       200,
		FreightCost:    300,
		TransportCost:  100,
		ShippingPaid:   false,
	}
	e := DeliveryCostLedgerEntry(d)
	deb, cred := sumSalesLedger(e)
	if deb != cred || deb != 600*16000 {
		t.Fatalf("unbalanced delivery cost entry: debit=%.2f credit=%.2f", deb, cred)
	}
	got := map[string]float64{}
	for _, l := range e.Lines {
		if l.Debit > 0 {
			got[l.AccountCode] += l.Debit
		}
	}
	if got[financeApp.AccountEMKLExpense] != 200*16000 ||
		got[financeApp.AccountFreightExpense] != 300*16000 ||
		got[financeApp.AccountTransportExpense] != 100*16000 {
		t.Fatalf("unexpected debit split: %+v", got)
	}
}
