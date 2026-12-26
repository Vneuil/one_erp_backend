package application

import (
	"math"
	"testing"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/divinecoid/one-backend/internal/shared/withholding"
	"github.com/google/uuid"
)

func sumLedger(e financeApp.LedgerEntry) (debit, credit float64) {
	for _, l := range e.Lines {
		debit += l.Debit
		credit += l.Credit
	}
	return math.Round(debit*100) / 100, math.Round(credit*100) / 100
}

func TestPurchaseInvoiceLedgerEntryWithPPh(t *testing.T) {
	base, rate, pph := withholding.Calculate(withholding.TypePPh21Commission, 11_100_000, 10_000_000, 0)
	inv := &domain.PurchaseInvoice{
		InvoiceNumber: "PINV-TEST-001",
		SupplierID:    uuid.New(),
		SupplierName:  "Vendor Komisi",
		Currency:      "IDR",
		ExchangeRate:  1,
		Subtotal:      10_000_000,
		TaxBase:       10_000_000,
		VATAmount:     1_100_000,
		VATCreditable: true,
		TotalAmount:   11_100_000,
		PPhType:       withholding.TypePPh21Commission,
		PPhBase:       base,
		PPhRate:       rate,
		PPhAmount:     pph, // (11,100,000 / 2) * 5% = 277,500
	}
	entry := PurchaseInvoiceLedgerEntry(inv)
	d, c := sumLedger(entry)
	if d != c || d != 11_100_000 {
		t.Fatalf("unbalanced invoice entry: debit=%.2f credit=%.2f", d, c)
	}
	var apCredit, pphCredit float64
	for _, l := range entry.Lines {
		if l.AccountCode == financeApp.AccountPayable {
			apCredit += l.Credit
		}
		if l.AccountCode == financeApp.AccountPPh21Payable {
			pphCredit += l.Credit
		}
	}
	if pphCredit != 277_500 || apCredit != 10_822_500 {
		t.Fatalf("unexpected credits: ap=%.2f pph21=%.2f", apCredit, pphCredit)
	}
}

func TestPurchaseReturnLedgerEntryWithPPh(t *testing.T) {
	ret := &domain.PurchaseReturn{
		ReturnNo:            "PRET-TEST-001",
		SupplierName:        "Vendor Jasa",
		CreditedAmount:      5_550_000,
		VATAmount:           550_000,
		CreditableVATAmount: 550_000,
		PPhType:             withholding.TypePPh23,
		PPhRate:             2,
		PPhBase:             5_000_000,
		PPhAmount:           100_000,
	}
	entry := PurchaseReturnLedgerEntry(ret, 550_000)
	d, c := sumLedger(entry)
	if d != c || d != 5_550_000 {
		t.Fatalf("unbalanced return entry: debit=%.2f credit=%.2f", d, c)
	}
	var apDebit, pphDebit float64
	for _, l := range entry.Lines {
		if l.AccountCode == financeApp.AccountPayable {
			apDebit += l.Debit
		}
		if l.AccountCode == financeApp.AccountPPh23Payable {
			pphDebit += l.Debit
		}
	}
	if apDebit != 5_450_000 || pphDebit != 100_000 {
		t.Fatalf("unexpected debits: ap=%.2f pph23=%.2f", apDebit, pphDebit)
	}
}
