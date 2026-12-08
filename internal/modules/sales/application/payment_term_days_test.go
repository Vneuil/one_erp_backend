package application

import "testing"

// Regression (UAT feedback #7): export terms such as CAD are due on the invoice date,
// not +30 days (unknown names used to fall through to the 30-day default).
func TestImmediateTermsHaveZeroDays(t *testing.T) {
	for _, term := range []string{"COD", "CAD (Cash Against Documents)", "LC at Sight", "TT in Advance", "Tunai"} {
		if !isImmediateTerm(term) || parseDaysFromTerm(term) != 0 {
			t.Errorf("%q should be an immediate (0 day) term", term)
		}
	}
	for term, want := range map[string]int{"Net 30": 30, "Net 7": 7, "45": 45} {
		if got := parseDaysFromTerm(term); got != want {
			t.Errorf("parseDaysFromTerm(%q)=%d want %d", term, got, want)
		}
	}
	if isImmediateTerm("Net 30") {
		t.Error("Net 30 is not immediate")
	}
}
