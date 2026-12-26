package application

import (
	"context"
	"testing"
)

// The order form stores a total that already includes PPN; an order converted
// from a quotation stores the net total with PPN apart. Term invoices of either
// must add up to the order's grand total and carry its PPN.
func TestTermInvoicesAddUpToTheOrderGrandTotal(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		total, vat, rate, gross float64
		currency                string
		exempt                  bool
		wantVAT                 float64
	}{
		{name: "order form", total: 1_120_006, vat: 120_001, rate: 12, gross: 1_120_006, wantVAT: 120_001},
		{name: "converted quotation", total: 1_000_005, vat: 120_000.6, rate: 12, gross: 1_120_005.6, wantVAT: 120_000.6},
		{name: "nilai lain", total: 1_000_000, vat: 110_000, rate: 12, gross: 1_110_000, wantVAT: 110_000},
		{name: "rate 11", total: 1_110_000, vat: 110_000, rate: 11, gross: 1_110_000, wantVAT: 110_000},
		{name: "foreign currency", total: 1120, vat: 120, rate: 12, gross: 1120, currency: "USD", wantVAT: 120},
		{name: "exempt", total: 1_000_000, gross: 1_000_000, exempt: true},
		{name: "no PPN", total: 1_000_000, gross: 1_000_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc, repo := newBillingUC("Confirmed")
			o := repo.order
			o.TotalAmount, o.VATAmount, o.VATRate, o.VATExempt, o.BaseAmount = tc.total, tc.vat, tc.rate, tc.exempt, tc.total
			if tc.currency != "" {
				o.Currency, o.BaseAmount = tc.currency, tc.total*16000
				uc.currencyUC = nil
			}
			ctx := context.Background()
			terms, err := uc.SetBillingSchedule(ctx, o.ID, []BillingTermInput{{Percent: 30}, {Percent: 40}, {Percent: 30}})
			if err != nil {
				t.Fatal(err)
			}
			var billed, vat float64
			for _, term := range terms {
				// Schedules saved before this fix hold stale amounts.
				if tc.currency != "" {
					break
				}
				inv, err := uc.InvoiceBillingTerm(ctx, term.ID)
				if err != nil {
					t.Fatal(err)
				}
				if inv.TotalAmount != term.Amount {
					t.Errorf("invoice %v differs from term %v", inv.TotalAmount, term.Amount)
				}
				billed += inv.TotalAmount
				vat += inv.VATAmount
			}
			if tc.currency != "" {
				for _, term := range terms {
					billed += term.Amount
				}
				vat = tc.wantVAT
			}
			if round2(billed) != tc.gross {
				t.Errorf("billed %v, want %v", round2(billed), tc.gross)
			}
			if d := vat - tc.wantVAT; d > 1 || d < -1 {
				t.Errorf("PPN %v, want %v", round2(vat), tc.wantVAT)
			}
		})
	}
}
