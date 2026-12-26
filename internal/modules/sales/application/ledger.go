package application

import (
	"fmt"
	"math"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
)

// Source-document key prefixes for sales postings.
const (
	SalesInvoiceSourcePrefix        = "sales-invoice:"
	SalesInvoicePaymentSourcePrefix = "sales-invoice-payment:"
	SalesDownPaymentSourcePrefix    = "sales-dp:"
)

// InvoiceLedgerEntry is Dr Accounts Receivable (final total) and Dr Sales
// Discounts / Cr Sales Revenue (gross amount), Cr Additional Charges Income and
// Cr PPN Keluaran (Sales Tax Payable), with any rounding difference to the
// Rounding Adjustment account. Multi-currency invoices are converted to IDR at
// inv.ExchangeRate while preserving FC values on each line.
func InvoiceLedgerEntry(inv *domain.Invoice) financeApp.LedgerEntry {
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

	grossFC := inv.TotalAmount + inv.DiscountAmount - inv.AdditionalCost - inv.EMKLCost - inv.FreightCost - inv.TransportCost - inv.VATAmount - inv.RoundingAmount
	totalIDR := conv(inv.TotalAmount)
	discIDR := conv(inv.DiscountAmount)
	addIDR := conv(inv.AdditionalCost)
	emklIDR := conv(inv.EMKLCost)
	freightIDR := conv(inv.FreightCost)
	transportIDR := conv(inv.TransportCost)
	vatIDR := conv(inv.VATAmount)
	roundIDR := conv(inv.RoundingAmount)
	grossIDR := math.Round((totalIDR+discIDR-addIDR-emklIDR-freightIDR-transportIDR-vatIDR-roundIDR)*100) / 100

	lines := []financeApp.LedgerLine{
		{AccountCode: financeApp.AccountReceivble, Debit: totalIDR, Currency: curr, ExchangeRate: rate, DebitFC: inv.TotalAmount, PartyType: "customer", PartyID: inv.CustomerID, PartyName: inv.CustomerName, Description: inv.CustomerName},
		{AccountCode: financeApp.AccountSalesDiscount, Debit: discIDR, Currency: curr, ExchangeRate: rate, DebitFC: inv.DiscountAmount, Description: inv.InvoiceNumber},
		{AccountCode: financeApp.AccountRevenue, Credit: grossIDR, Currency: curr, ExchangeRate: rate, CreditFC: grossFC, Description: inv.InvoiceNumber},
		{AccountCode: financeApp.AccountAdditionalCharges, Credit: addIDR, Currency: curr, ExchangeRate: rate, CreditFC: inv.AdditionalCost, Description: inv.InvoiceNumber},
		{AccountCode: financeApp.AccountSalesTaxPayable, Credit: vatIDR, Currency: curr, ExchangeRate: rate, CreditFC: inv.VATAmount, Description: "PPN " + inv.InvoiceNumber},
	}
	if emklIDR > 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountEMKLIncome, Credit: emklIDR, Currency: curr, ExchangeRate: rate, CreditFC: inv.EMKLCost, Description: "EMKL " + inv.InvoiceNumber})
	}
	if freightIDR > 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountFreightIncome, Credit: freightIDR, Currency: curr, ExchangeRate: rate, CreditFC: inv.FreightCost, Description: "Freight " + inv.InvoiceNumber})
	}
	if transportIDR > 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountTransportIncome, Credit: transportIDR, Currency: curr, ExchangeRate: rate, CreditFC: inv.TransportCost, Description: "Transport " + inv.InvoiceNumber})
	}
	// Rounding up means the customer pays more than gross-discount+charges: credit the difference.
	if roundIDR > 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountRounding, Credit: roundIDR, Currency: curr, ExchangeRate: rate, CreditFC: inv.RoundingAmount, Description: inv.InvoiceNumber})
	} else if roundIDR < 0 {
		lines = append(lines, financeApp.LedgerLine{AccountCode: financeApp.AccountRounding, Debit: -roundIDR, Currency: curr, ExchangeRate: rate, DebitFC: -inv.RoundingAmount, Description: inv.InvoiceNumber})
	}
	return financeApp.LedgerEntry{
		SourceDoc: SalesInvoiceSourcePrefix + inv.ID.String(),
		Memo:      "Sales invoice " + inv.InvoiceNumber,
		Lines:     lines,
	}
}

// InvoicePaymentPrefix is the source-doc prefix shared by all payments of one invoice.
func InvoicePaymentPrefix(inv *domain.Invoice) string {
	return SalesInvoicePaymentSourcePrefix + inv.ID.String() + ":"
}

// InvoicePaymentLedgerEntry is Dr Cash / Cr Accounts Receivable. The
// cumulative paid amount in the key keeps it unique per payment while staying
// idempotent on retry.
func InvoicePaymentLedgerEntry(inv *domain.Invoice, amount float64) financeApp.LedgerEntry {
	curr := inv.Currency
	if curr == "" {
		curr = "IDR"
	}
	rate := inv.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	amtIDR := amount
	if curr != "IDR" && rate > 1 {
		amtIDR = math.Round(amount*rate*100) / 100
	}
	return financeApp.LedgerEntry{
		SourceDoc: fmt.Sprintf("%s%.2f", InvoicePaymentPrefix(inv), inv.PaidAmount),
		Memo:      "Payment for invoice " + inv.InvoiceNumber,
		Lines: []financeApp.LedgerLine{
			{AccountCode: financeApp.AccountCash, Debit: amtIDR, Currency: curr, ExchangeRate: rate, DebitFC: amount, Description: inv.InvoiceNumber},
			{AccountCode: financeApp.AccountReceivble, Credit: amtIDR, Currency: curr, ExchangeRate: rate, CreditFC: amount, Description: inv.CustomerName},
		},
	}
}

// InvoiceSubledgerDoc mirrors a sales invoice into finance's receivables in IDR.
func InvoiceSubledgerDoc(inv *domain.Invoice) financeApp.SubledgerDoc {
	rate := inv.ExchangeRate
	if rate <= 0 {
		rate = 1
	}
	totalIDR := math.Round((inv.TotalAmount-inv.CreditedAmount)*rate*100) / 100
	paidIDR := math.Round(inv.PaidAmount*rate*100) / 100
	return financeApp.SubledgerDoc{
		SourceDoc:    SalesInvoiceSourcePrefix + inv.ID.String(),
		PartyID:      inv.CustomerID,
		PartyName:    inv.CustomerName,
		DocNo:        inv.InvoiceNumber,
		IssueDate:    inv.InvoiceDate,
		DueDate:      inv.DueDate,
		PaymentTerms: inv.PaymentTerm,
		Total:        totalIDR,
		Paid:         paidIDR,
	}
}
