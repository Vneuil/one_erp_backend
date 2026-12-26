package application

import (
	"math"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	"github.com/divinecoid/one-backend/internal/modules/sales/domain"
)

// OrderTax exposes orderTax to other modules that preview an order's invoice.
func OrderTax(o *domain.SalesOrder) (dpp float64, vat financeApp.VATInput, gross float64) {
	return orderTax(o)
}

// orderTax splits an order into the DPP and PPN method its invoices must use,
// and returns the grand total they must add up to, in the order's currency.
//
// TotalAmount has two shapes: the order form stores it with PPN included, while
// orders converted from a quotation or edited later store it without.
// Mirrored by lib/utils/order-tax.ts in the frontend.
func orderTax(o *domain.SalesOrder) (dpp float64, vat financeApp.VATInput, gross float64) {
	if o.VATExempt || o.VATAmount <= 0 {
		return o.TotalAmount, vat, o.TotalAmount
	}
	vat = financeApp.VATInput{Apply: true, Rate: o.VATRate}
	if vat.Rate <= 0 {
		vat.Rate = financeApp.StatutoryVATRate
	}
	// Take whichever reading of TotalAmount reproduces the PPN on the order.
	best := math.Inf(1)
	for _, otherValue := range []bool{false, true} {
		for _, base := range []float64{o.TotalAmount, round2(o.TotalAmount - o.VATAmount)} {
			in := financeApp.VATInput{Apply: true, Rate: vat.Rate, OtherValueBase: otherValue}
			calc, err := financeApp.ComputeVAT(base, in)
			if diff := math.Abs(calc.Amount - o.VATAmount); err == nil && diff <= 1 && diff < best {
				best, dpp, vat = diff, base, in
			}
		}
	}
	if !math.IsInf(best, 1) {
		return dpp, vat, round2(dpp + o.VATAmount)
	}
	// Neither fits: the lines were edited after PPN was stored, which leaves the
	// total without PPN and the stored PPN stale.
	calc, _ := financeApp.ComputeVAT(o.TotalAmount, vat)
	return o.TotalAmount, vat, round2(o.TotalAmount + calc.Amount)
}
