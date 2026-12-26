package withholding

import "testing"

func TestNormalizeType(t *testing.T) {
	cases := map[string]string{
		"":                 TypeNone,
		"none":             TypeNone,
		"pph21":            TypePPh21Commission,
		"PPh 21":           TypePPh21Commission,
		"pph21_commission": TypePPh21Commission,
		"pph_22":           TypePPh22,
		"PPh23":            TypePPh23,
	}
	for in, want := range cases {
		if got := NormalizeType(in); got != want {
			t.Errorf("NormalizeType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCalculatePPh21Commission(t *testing.T) {
	base, rate, amt := Calculate("pph21_commission", 10_000_000, 9_000_000, 0)
	if base != 5_000_000 || rate != 5 || amt != 250_000 {
		t.Fatalf("got base=%.2f rate=%.2f amt=%.2f; want 5000000, 5, 250000", base, rate, amt)
	}
}

func TestCalculatePPh22And23(t *testing.T) {
	base22, rate22, amt22 := Calculate("pph22", 11_100_000, 10_000_000, 0)
	if base22 != 10_000_000 || rate22 != 1.5 || amt22 != 150_000 {
		t.Fatalf("PPh22 got base=%.2f rate=%.2f amt=%.2f; want 10000000, 1.5, 150000", base22, rate22, amt22)
	}
	base23, rate23, amt23 := Calculate("pph23", 11_100_000, 10_000_000, 2)
	if base23 != 10_000_000 || rate23 != 2 || amt23 != 200_000 {
		t.Fatalf("PPh23 got base=%.2f rate=%.2f amt=%.2f; want 10000000, 2, 200000", base23, rate23, amt23)
	}
	// Fallback to totalInvoice when taxBase is 0
	baseFallback, _, amtFallback := Calculate("pph23", 5_000_000, 0, 2)
	if baseFallback != 5_000_000 || amtFallback != 100_000 {
		t.Fatalf("PPh23 fallback got base=%.2f amt=%.2f; want 5000000, 100000", baseFallback, amtFallback)
	}
}

func TestAccountCode(t *testing.T) {
	if AccountCode(TypePPh21Commission) != "2210" {
		t.Fatal("expected 2210 for PPh 21")
	}
	if AccountCode(TypePPh22) != "2220" {
		t.Fatal("expected 2220 for PPh 22")
	}
	if AccountCode(TypePPh23) != "2230" {
		t.Fatal("expected 2230 for PPh 23")
	}
	if AccountCode(TypeNone) != "2200" {
		t.Fatal("expected 2200 fallback")
	}
}
