package application

import (
	"math"
	"testing"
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
