package guestbook

import (
	"testing"
)

func TestValidateGuestbookSubmission(t *testing.T) {
	t.Run("requires name and phone and acknowledgment", func(t *testing.T) {
		if err := validate(&Submission{Phone: "08123456789", Acknowledged: true}); err == nil {
			t.Fatal("expected error when name is empty")
		}
		if err := validate(&Submission{Name: "Budi", Acknowledged: true}); err == nil {
			t.Fatal("expected error when phone is empty")
		}
		if err := validate(&Submission{Name: "Budi", Phone: "abc", Acknowledged: true}); err == nil {
			t.Fatal("expected error for invalid phone")
		}
		if err := validate(&Submission{Name: "Budi", Phone: "08123456789"}); err == nil {
			t.Fatal("expected error when acknowledged is false")
		}
	})

	t.Run("allows optional company email idNumber meetWho purpose", func(t *testing.T) {
		in := Submission{Name: "Budi", Phone: "08123456789", Acknowledged: true}
		if err := validate(&in); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		inWithEmail := Submission{Name: "Budi", Phone: "08123456789", Company: "PT Maju", Email: "budi@example.com", Acknowledged: true}
		if err := validate(&inWithEmail); err != nil {
			t.Fatalf("unexpected error with valid email: %v", err)
		}
	})

	t.Run("rejects invalid optional email", func(t *testing.T) {
		in := Submission{Name: "Budi", Phone: "08123456789", Email: "not-an-email", Acknowledged: true}
		if err := validate(&in); err == nil {
			t.Fatal("expected error for invalid email")
		}
	})
}
