package application

import (
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
)

func TestNormalizeRequestDate(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	if got, err := normalizeRequestDate("  "); err != nil || got != today {
		t.Fatalf("blank should default to today, got %q err %v", got, err)
	}
	if got, err := normalizeRequestDate("2026-12-18"); err != nil || got != "2026-12-18" {
		t.Fatalf("valid date changed: %q err %v", got, err)
	}
	if _, err := normalizeRequestDate("18/12/2026"); err == nil {
		t.Fatal("expected error for non ISO date")
	}
}

func TestRequestDateOfFallsBackToCreatedAt(t *testing.T) {
	pr := &domain.PurchaseRequest{}
	pr.CreatedAt = time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	if got := requestDateOf(pr); got != "2026-11-03" {
		t.Fatalf("got %q", got)
	}
	pr.RequestDate = "2026-11-01"
	if got := requestDateOf(pr); got != "2026-11-01" {
		t.Fatalf("got %q", got)
	}
}
