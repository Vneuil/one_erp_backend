package domain

import "testing"

func TestNormalizePaymentSchedule(t *testing.T) {
	ok := []PaymentTermStep{{Label: "DP", Percent: 30}, {Label: "Tahap 2", Percent: 30}, {Label: "Pelunasan", Percent: 40}}
	if got, err := NormalizePaymentSchedule(ok); err != nil || len(got) != 3 {
		t.Fatalf("30-30-40 harus diterima: %v", err)
	}
	if got, err := NormalizePaymentSchedule(nil); err != nil || len(got) != 0 {
		t.Fatalf("jadwal kosong harus diterima: %v", err)
	}
	bad := [][]PaymentTermStep{
		{{Label: "DP", Percent: 100}},
		{{Label: "DP", Percent: 30}, {Label: "Pelunasan", Percent: 60}},
		{{Label: "", Percent: 50}, {Label: "Pelunasan", Percent: 50}},
		{{Label: "DP", Percent: 0}, {Label: "Pelunasan", Percent: 100}},
	}
	for i, steps := range bad {
		if _, err := NormalizePaymentSchedule(steps); err == nil {
			t.Errorf("kasus %d harus ditolak", i)
		}
	}
}
