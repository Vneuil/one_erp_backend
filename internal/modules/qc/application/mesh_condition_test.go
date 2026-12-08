package application

import "testing"

func TestMeshConditionOK(t *testing.T) {
	ok := []string{"", "Baik", "Utuh & Bersih Bebas Karat", "Baik & Bersih"}
	bad := []string{"Robek", "Berkarat", "Kotor", "Tidak utuh", "Bolong kecil"}
	for _, c := range ok {
		if !meshConditionOK(c) {
			t.Errorf("%q should be OK", c)
		}
	}
	for _, c := range bad {
		if meshConditionOK(c) {
			t.Errorf("%q should need action", c)
		}
	}
}
