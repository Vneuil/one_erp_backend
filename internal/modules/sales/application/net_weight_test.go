package application

import "testing"

func TestDefaultNetWeightKg(t *testing.T) {
	cases := []struct {
		qty             float64
		unit, sku, name string
		want            float64
	}{
		{5, "Kg", "", "", 5},
		{2, "MT", "", "", 2000},
		{10, "Jer", "FG-GCKN-1", "Gula Cair Kelapa Natural 7 kg", 70},
		{100, "Pcs", "FG-BJ-1", "Natural Coconut Sugar - 1x25 kg (Plastic + Paper Bag)", 2500},
		{4, "Box", "FG-BJ-2", "Coconut Sugar 12,5 kg", 50},
		{4, "Pcs", "FG-BJ-3", "Coconut Sugar 250 gr", 1},
		{4, "Pcs", "SCD-KM-1", "Box 12,5 kg Polos", 0},
		{1, "Pcs", "ALT-BP-1", "Kalibrasi Timbangan (0-300 kg)", 0},
		{4, "Liter", "FG-VCO-1", "VCO 1 kg", 0},
		{4, "Jer", "FG-X", "Tanpa ukuran", 0},
	}
	for _, c := range cases {
		if got := defaultNetWeightKg(c.qty, c.unit, c.sku, c.name); got != c.want {
			t.Errorf("%v %s %q = %v, want %v", c.qty, c.unit, c.name, got, c.want)
		}
	}
}
