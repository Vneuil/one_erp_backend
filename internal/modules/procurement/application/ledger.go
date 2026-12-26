package application

import (
	"fmt"
	"math"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	"github.com/divinecoid/one-backend/internal/shared/withholding"
)

// Source-document key prefixes for procurement postings.
const (
	PurchaseInvoiceSourcePrefix        = "purchase-invoice:"
	PurchaseInvoicePaymentSourcePrefix = "purchase-invoice-payment:"
	PurchaseDownPaymentSourcePrefix    = "purchase-dp:"
)

// PurchaseInvoiceLedgerEntry is Dr Inventory / Cr Accounts Payable. Multi-currency
// purchase invoices are booked in IDR at inv.ExchangeRate while preserving FC values.
func PurchaseInvoiceLedgerEntry(inv *domain.PurchaseInvoice) financeApp.LedgerEntry {
	curr := inv.Currency
	if curr == "" {
		curr = "IDR"
	}
	rate := inv.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	conv := func(fc float64) float64 {
		if rate == 1 {
			return fc
		}
		return math.Round(fc*rate*100) / 100
	}

	inputVATFC := 0.0
	if inv.VATCreditable {
		inputVATFC = inv.VATAmount
	}
	totalIDR := conv(inv.TotalAmount)
	roundIDR := conv(inv.RoundingAmount)
	inputVATIDR := conv(inputVATFC)
	pphFC := math.Round(inv.PPhAmount*100) / 100
	pphIDR := conv(pphFC)
	apFC := math.Round((inv.TotalAmount-pphFC)*100) / 100
	apIDR := math.Round((totalIDR-pphIDR)*100) / 100
	invCostFC := math.Round((inv.TotalAmount-inv.RoundingAmount-inputVATFC)*100) / 100
	invCostIDR := math.Round((totalIDR-roundIDR-inputVATIDR)*100) / 100
	supID := inv.SupplierID

	lines := []financeApp.LedgerLine{
		{AccountCode: financeApp.AccountInventory, Debit: invCostIDR, Currency: curr, ExchangeRate: rate, DebitFC: invCostFC, Description: inv.SupplierName},
		{AccountCode: financeApp.AccountPayable, Credit: apIDR, Currency: curr, ExchangeRate: rate, CreditFC: apFC, PartyType: "supplier", PartyID: &supID, PartyName: inv.SupplierName, Description: inv.InvoiceNumber},
	}
	if pphIDR > 0 {
		lines = append(lines, financeApp.LedgerLine{
			AccountCode:  withholding.AccountCode(inv.PPhType),
			Credit:       pphIDR,
			Currency:     curr,
			ExchangeRate: rate,
			CreditFC:     pphFC,
			PartyType:    "supplier",
			PartyID:      &supID,
			PartyName:    inv.SupplierName,
			Description:  withholding.Label(inv.PPhType) + " " + inv.InvoiceNumber,
		})
	}
	if roundIDR > 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountRounding, Debit: roundIDR, Currency: curr, ExchangeRate: rate, DebitFC: inv.RoundingAmount, Description: inv.InvoiceNumber})
	} else if roundIDR < 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountRounding, Credit: -roundIDR, Currency: curr, ExchangeRate: rate, CreditFC: -inv.RoundingAmount, Description: inv.InvoiceNumber})
	}
	if inputVATIDR != 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountInputVAT, Debit: inputVATIDR, Currency: curr, ExchangeRate: rate, DebitFC: inputVATFC, Description: "PPN Masukan " + inv.InvoiceNumber})
	}
	return financeApp.LedgerEntry{
		SourceDoc: PurchaseInvoiceSourcePrefix + inv.ID.String(),
		Memo:      "Purchase invoice " + inv.InvoiceNumber,
		Lines:     lines,
	}
}

// PurchaseInvoicePaymentPrefix is the source-doc prefix shared by all payments of one invoice.
func PurchaseInvoicePaymentPrefix(inv *domain.PurchaseInvoice) string {
	return PurchaseInvoicePaymentSourcePrefix + inv.ID.String() + ":"
}

// PurchaseInvoicePaymentLedgerEntry is Dr Accounts Payable / Cr Cash. The
// cumulative paid amount in the key keeps it unique per payment while staying
// idempotent on retry.
func PurchaseInvoicePaymentLedgerEntry(inv *domain.PurchaseInvoice, amount float64) financeApp.LedgerEntry {
	return financeApp.LedgerEntry{
		SourceDoc: fmt.Sprintf("%s%.2f", PurchaseInvoicePaymentPrefix(inv), inv.PaidAmount),
		Memo:      "Payment for purchase invoice " + inv.InvoiceNumber,
		Lines: []financeApp.LedgerLine{
			{AccountCode: financeApp.AccountPayable, Debit: amount, Description: inv.InvoiceNumber},
			{AccountCode: financeApp.AccountCash, Credit: amount, Description: inv.SupplierName},
		},
	}
}

// DownPaymentLedgerEntry is Dr Supplier Advances / Cr Cash.
func DownPaymentLedgerEntry(dp *domain.PurchaseDownPayment) financeApp.LedgerEntry {
	return financeApp.LedgerEntry{
		SourceDoc: PurchaseDownPaymentSourcePrefix + dp.ID.String(),
		Memo:      "Purchase down payment " + dp.DPNumber,
		Lines: []financeApp.LedgerLine{
			{AccountCode: financeApp.AccountSupplierAdvance, Debit: dp.Amount, Description: dp.SupplierName},
			{AccountCode: financeApp.AccountCash, Credit: dp.Amount, Description: dp.DPNumber},
		},
	}
}

// PurchaseInvoiceSubledgerDoc mirrors a purchase invoice into finance's payables in IDR.
func PurchaseInvoiceSubledgerDoc(inv *domain.PurchaseInvoice) financeApp.SubledgerDoc {
	supplierID := inv.SupplierID
	rate := inv.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	totalIDR := math.Round((inv.TotalAmount-inv.PPhAmount-inv.CreditedAmount)*rate*100) / 100
	paidIDR := math.Round(inv.PaidAmount*rate*100) / 100
	return financeApp.SubledgerDoc{
		SourceDoc:    PurchaseInvoiceSourcePrefix + inv.ID.String(),
		PartyID:      &supplierID,
		PartyName:    inv.SupplierName,
		DocNo:        inv.InvoiceNumber,
		IssueDate:    inv.InvoiceDate,
		DueDate:      inv.DueDate,
		PaymentTerms: inv.PaymentTerm,
		Total:        totalIDR,
		Paid:         paidIDR,
	}
}
