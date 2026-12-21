package application

import "testing"

func TestNextVendorSeqPerType(t *testing.T) {
	existing := []string{"VD-PRD-001", "PRD-00004", "VD-PCK-007", "SUP-099"}
	if got := nextVendorSeq("PRD", existing); got != 5 {
		t.Fatalf("PRD next = %d, want 5 (legacy and new codes both count)", got)
	}
	if got := nextVendorSeq("PCK", existing); got != 8 {
		t.Fatalf("PCK next = %d, want 8", got)
	}
	if got := nextVendorSeq("ATK", existing); got != 1 {
		t.Fatalf("ATK next = %d, want 1", got)
	}
	if formatVendorCode("ATK", 1) != "ATK-00001" {
		t.Fatal("bad format")
	}
}

func TestVendorCodeValidation(t *testing.T) {
	for _, ok := range []string{"ATK-00001", "VD-PRD-001"} {
		if _, valid := vendorCodeType(ok); !valid {
			t.Fatalf("%s must be valid", ok)
		}
	}
	for _, bad := range []string{"PCK-1", "V-PCK-001", "VD-PRD-1", "vd-prd-001"} {
		if _, ok := vendorCodeType(bad); ok {
			t.Fatalf("%s must be invalid", bad)
		}
	}
	if _, ok := normalizeVendorType("p1"); ok {
		t.Fatal("digits are not a valid type")
	}
}

func TestVendorGroupAndDates(t *testing.T) {
	if g, err := normalizeVendorGroup("", VendorGroupNew); err != nil || g != "baru" {
		t.Fatalf("default group: %q %v", g, err)
	}
	if g, err := normalizeVendorGroup("Lama", VendorGroupNew); err != nil || g != "lama" {
		t.Fatalf("lama: %q %v", g, err)
	}
	if _, err := normalizeVendorGroup("x", VendorGroupNew); err == nil {
		t.Fatal("unknown group must fail")
	}
	if _, err := normalizeVendorDate("d", "2026-13-01"); err == nil {
		t.Fatal("bad date must fail")
	}
}
