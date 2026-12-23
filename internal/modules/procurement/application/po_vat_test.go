package application

import "testing"

func TestPurchaseOrderVAT(t *testing.T) {
	for _, c := range []struct{ base, rate, want float64 }{
		{10000, 0, 0},
		{10000, 12, 1100},
		{10000, 11, 1100},
		{5000000, 12, 550000},
	} {
		got, err := purchaseOrderVAT(c.base, c.rate)
		if err != nil || got != c.want {
			t.Errorf("purchaseOrderVAT(%v, %v) = %v, %v; want %v", c.base, c.rate, got, err, c.want)
		}
	}
	if _, err := purchaseOrderVAT(10000, -1); err == nil {
		t.Error("a negative rate must be rejected")
	}
}
