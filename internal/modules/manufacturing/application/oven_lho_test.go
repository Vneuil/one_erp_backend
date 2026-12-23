package application

import (
	"math"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/manufacturing/domain"
)

func TestBuildOvenCycles_PaperWeightManualNetWetAndSusut(t *testing.T) {
	cycles, totalWet, totalDry, avgLoss := buildOvenCycles([16]byte{}, []OvenCycleLineDTO{
		{
			CycleNumber:      1,
			Temperature:      65,
			FinalTemperature: 70,
			TrayCount:        10, // auto paper weight = 10 * 0.02 = 0.20 kg
			TrayWeight:       5.0,
			GrossOutWeight:   23.2, // netDry = 23.2 - 5.0 - 0.2 = 18.0
			NetWetWeight:     20.0, // manual berat awal
		},
	})
	if len(cycles) != 1 {
		t.Fatalf("expected 1 cycle, got %d", len(cycles))
	}
	c := cycles[0]
	if math.Abs(c.PaperWeight-0.2) > 1e-6 {
		t.Fatalf("paperWeight = %v, want 0.2", c.PaperWeight)
	}
	if math.Abs(c.NetWetWeight-20.0) > 1e-6 || math.Abs(totalWet-20.0) > 1e-6 {
		t.Fatalf("manual netWet not preserved: %v / %v", c.NetWetWeight, totalWet)
	}
	if math.Abs(c.NetDryWeight-18.0) > 1e-6 || math.Abs(totalDry-18.0) > 1e-6 {
		t.Fatalf("netDry = %v, want 18.0", c.NetDryWeight)
	}
	if math.Abs(c.MoistureLossPercent-10.0) > 1e-6 || math.Abs(avgLoss-10.0) > 1e-6 {
		t.Fatalf("susut = %v / %v, want 10.0%%", c.MoistureLossPercent, avgLoss)
	}
	if c.FinalTemperature != 70 {
		t.Fatalf("finalTemperature = %v, want 70", c.FinalTemperature)
	}
}

// Angka dari contoh LHO kertas: 28 loyang, kotor 355,85 kg, loyang 82,8 kg, berat awal 364 kg.
func TestBuildOvenCycles_PerTray(t *testing.T) {
	trays := make([]domain.OvenTray, 28)
	for i := range trays {
		trays[i] = domain.OvenTray{GrossOutWeight: 12.70, TrayWeight: 2.95}
	}
	trays[0] = domain.OvenTray{GrossOutWeight: 12.95, TrayWeight: 3.15}

	cycles, totalWet, totalDry, _ := buildOvenCycles([16]byte{}, []OvenCycleLineDTO{
		{CycleNumber: 1, NetWetWeight: 364, Trays: trays},
	})
	c := cycles[0]
	if c.TrayCount != 28 || c.GrossOutWeight != 355.85 || c.TrayWeight != 82.8 || c.PaperWeight != 0.56 {
		t.Fatalf("totals = %d / %v / %v / %v", c.TrayCount, c.GrossOutWeight, c.TrayWeight, c.PaperWeight)
	}
	if totalDry != 272.49 || totalWet != 364 {
		t.Fatalf("netDry = %v, netWet = %v, want 272.49 / 364", totalDry, totalWet)
	}
}

func TestValidateOvenCycles_Trays(t *testing.T) {
	bad := []OvenCycleLineDTO{
		{NetWetWeight: 13, Trays: []domain.OvenTray{{GrossOutWeight: 12.7}}},                    // loyang kosong
		{NetWetWeight: 13, Trays: []domain.OvenTray{{GrossOutWeight: 12.7, TrayWeight: 310}}},   // lupa koma
		{Trays: []domain.OvenTray{{GrossOutWeight: 12.7, TrayWeight: 3.1}}},                     // tanpa berat awal
	}
	for i, c := range bad {
		if validateOvenCycles([]OvenCycleLineDTO{c}) == nil {
			t.Fatalf("case %d: expected error", i)
		}
	}
}
