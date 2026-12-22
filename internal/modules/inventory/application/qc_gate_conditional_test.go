package application

import "testing"

func TestValidateSmartQCGate_ConditionalByProductType(t *testing.T) {
	// Bahan Baku (!isPackaging): CAS + PBD required, PBK optional
	if err := validateSmartQCGate("lbm", "cleared", "passed", "missing", "available", false); err != nil {
		t.Fatalf("raw material with CAS cleared + PBD passed + PBK missing should pass: %v", err)
	}
	if err := validateSmartQCGate("lbm", "cleared", "missing", "passed", "available", false); err == nil {
		t.Fatal("raw material missing PBD must fail")
	}
	if err := validateSmartQCGate("lbm", "missing", "passed", "passed", "available", false); err == nil {
		t.Fatal("raw material missing CAS must fail")
	}

	// Bahan Kemas (isPackaging): CAS + PBK required, PBD optional
	if err := validateSmartQCGate("lbm", "cleared", "missing", "passed", "available", true); err != nil {
		t.Fatalf("packaging with CAS cleared + PBK passed + PBD missing should pass: %v", err)
	}
	if err := validateSmartQCGate("lbm", "cleared", "passed", "missing", "available", true); err == nil {
		t.Fatal("packaging missing PBK must fail")
	}
	if err := validateSmartQCGate("lbm", "missing", "passed", "passed", "available", true); err == nil {
		t.Fatal("packaging missing CAS must fail")
	}
	if err := validateSmartQCGate("lbm", "cleared", "missing", "failed", "available", true); err == nil {
		t.Fatal("packaging failed PBK must fail")
	}
}
