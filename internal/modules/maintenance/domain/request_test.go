package domain

import "testing"

func TestRequestFlow(t *testing.T) {
	r := &Request{Status: RequestSubmitted}
	pass := Verification{true, true, true, true, true}

	if err := r.Complete("x", "2026-12-01", "", "", "Rangga"); err != ErrNotAccepted {
		t.Fatalf("complete before accept: %v", err)
	}
	if err := r.Accept("internal", "Segera", "Rangga", "2026-12-01", "09:00"); err != nil {
		t.Fatal(err)
	}
	if err := r.Accept("internal", "", "Rangga", "2026-12-01", ""); err != ErrNotSubmitted {
		t.Fatalf("second accept: %v", err)
	}
	if err := r.Complete("Ganti mesh", "2026-12-01", "10:00", "Bengkel", "Rangga"); err != nil {
		t.Fatal(err)
	}

	failed := pass
	failed.NoOilSpill = false
	if err := r.Verify(failed, "", "SPV", "2026-12-01"); err != ErrNoteRequired {
		t.Fatalf("failed check without note: %v", err)
	}
	if err := r.Verify(failed, "masih ada oli", "SPV", "2026-12-01"); err != nil {
		t.Fatal(err)
	}
	if r.Status != RequestAccepted {
		t.Fatalf("failed verification must return to maintenance, got %s", r.Status)
	}
	if err := r.Complete("Bersihkan oli", "2026-12-02", "", "", "Rangga"); err != nil {
		t.Fatal(err)
	}
	if err := r.Verify(pass, "", "SPV", "2026-12-02"); err != nil {
		t.Fatal(err)
	}
	if r.Status != RequestVerified {
		t.Fatalf("status %s", r.Status)
	}
	if err := r.Complete("x", "2026-12-03", "", "", "Rangga"); err != ErrNotAccepted {
		t.Fatalf("verified request must be closed: %v", err)
	}
}

func TestTemplatePointKeysAreUnique(t *testing.T) {
	for _, tpl := range Templates() {
		seen := map[string]bool{}
		for _, p := range tpl.Points {
			if seen[p.Key] {
				t.Errorf("%s: duplicate key %s", tpl.Code, p.Key)
			}
			seen[p.Key] = true
		}
	}
}
