package application

import "testing"

func TestNormalizeLineUnit(t *testing.T) {
	if u, f, err := normalizeLineUnit("  ", 0); err != nil || u != "" || f != 1 {
		t.Fatalf("blank unit should be base unit, got %q %v %v", u, f, err)
	}
	if u, f, err := normalizeLineUnit("Jerigen", 20); err != nil || u != "Jerigen" || f != 20 {
		t.Fatalf("got %q %v %v", u, f, err)
	}
	if _, _, err := normalizeLineUnit("Jerigen", 0); err == nil {
		t.Fatal("named unit without factor must fail")
	}
}

// VCO: 10 jerigen x 20 kg = 200 kg. Weighing 195-210 kg is within +-5%.
func TestReceiptToleranceVCO(t *testing.T) {
	const factor = 20.0
	if got := receiptLimit(10, factor); got < 10.49 || got > 10.51 {
		t.Fatalf("limit = %v, want 10.5", got)
	}
	if got := receiptLimit(10, 1); got != 10 {
		t.Fatalf("base-unit line must stay strict, got %v", got)
	}
	if !receiptFulfilled(10, 9.75, factor) {
		t.Fatal("195 kg of 200 kg should close the line")
	}
	if receiptFulfilled(10, 9.4, factor) {
		t.Fatal("188 kg of 200 kg is more than 5% short")
	}
	if receiptFulfilled(10, 9.75, 1) {
		t.Fatal("base-unit line must be received in full")
	}
}
