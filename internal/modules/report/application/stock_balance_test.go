package application

import "testing"

func TestBuildStockBalance(t *testing.T) {
	levels := []stockLevelRow{{SKU: "A", Quantity: 3, CostPrice: 1250.5}, {SKU: "B", Quantity: -2, CostPrice: 100}}

	shown := buildStockBalance(levels, true)
	if shown.PricesHidden || shown.Rows[0].UnitCost != 1250.5 || shown.Rows[0].Value != 3751.5 || shown.Rows[1].Value != -200 {
		t.Fatalf("unexpected rows: %+v", shown)
	}

	hidden := buildStockBalance(levels, false)
	if !hidden.PricesHidden || hidden.Rows[0].UnitCost != 0 || hidden.Rows[0].Value != 0 || hidden.Rows[0].Quantity != 3 {
		t.Fatalf("prices must be left out: %+v", hidden)
	}
}
