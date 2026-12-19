package application

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBuildCertificationReminderNotifications(t *testing.T) {
	loc := zone
	if loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	now := time.Date(2026, 12, 19, 9, 0, 0, 0, loc)

	cExact := uuid.New()
	cAfter := uuid.New()
	cExpired := uuid.New()
	cInactive := uuid.New()
	cOpen := uuid.New()

	sExact := uuid.New()
	sSuspended := uuid.New()
	sRevoked := uuid.New()
	sExpired := uuid.New()

	companyCerts := []CompanyCertReminderInput{
		{ID: cExact, Code: "HALAL", Name: "Halal BPJPH", ValidUntil: "2027-01-19", IsActive: true},
		{ID: cAfter, Code: "ISO", Name: "ISO 22000", ValidUntil: "2027-01-20", IsActive: true},
		{ID: cExpired, Code: "SNI", Name: "SNI Gula", ValidUntil: "2026-12-15", IsActive: true},
		{ID: cInactive, Code: "OLD", Name: "Old Cert", ValidUntil: "2026-12-20", IsActive: false},
		{ID: cOpen, Code: "OPEN", Name: "Open Ended", ValidUntil: "", IsActive: true},
	}

	supplierCerts := []SupplierCertReminderInput{
		{ID: sExact, SupplierName: "PT Sumber Manis", Scheme: "Organik EU", Number: "EU-01", ValidUntil: "2027-01-19", Status: "active"},
		{ID: sSuspended, SupplierName: "PT A", Scheme: "Halal", Number: "H-1", ValidUntil: "2026-12-25", Status: "suspended"},
		{ID: sRevoked, SupplierName: "PT B", Scheme: "Kosher", Number: "K-1", ValidUntil: "2026-12-25", Status: "revoked"},
		{ID: sExpired, SupplierName: "PT Lama", Scheme: "FSSC 22000", Number: "F-9", ValidUntil: "2026-12-10", Status: "active"},
	}

	notes := BuildCertificationReminderNotifications("admin@manna.id", companyCerts, supplierCerts, now)
	if len(notes) != 4 {
		t.Fatalf("expected 4 reminder notifications, got %d: %+v", len(notes), notes)
	}

	byKey := map[string]string{}
	for _, n := range notes {
		byKey[n.DedupeKey] = n.Title + " | " + n.Body + " | " + n.Link
	}

	wantExactCompany := "cert_expiring:company:" + cExact.String() + ":2027-01-19"
	if _, ok := byKey[wantExactCompany]; !ok {
		t.Fatalf("missing exact 1-month company cert reminder key %s", wantExactCompany)
	}
	wantExpiredCompany := "cert_expired:company:" + cExpired.String() + ":2026-12-15"
	if v, ok := byKey[wantExpiredCompany]; !ok || !strings.Contains(v, "lewat 4 hari") {
		t.Fatalf("missing/wrong expired company cert reminder: %q", v)
	}
	wantExactSupplier := "cert_expiring:supplier:" + sExact.String() + ":2027-01-19"
	if v, ok := byKey[wantExactSupplier]; !ok || !strings.Contains(v, "PT Sumber Manis") {
		t.Fatalf("missing/wrong supplier cert reminder: %q", v)
	}
	wantExpiredSupplier := "cert_expired:supplier:" + sExpired.String() + ":2026-12-10"
	if v, ok := byKey[wantExpiredSupplier]; !ok || !strings.Contains(v, "lewat 9 hari") {
		t.Fatalf("missing/wrong expired supplier cert reminder: %q", v)
	}

	// Renewing validUntil generates a different DedupeKey so user gets reminded on the new cycle.
	renewed := BuildCertificationReminderNotifications(
		"admin@manna.id",
		[]CompanyCertReminderInput{{ID: cExact, Code: "HALAL", Name: "Halal BPJPH", ValidUntil: "2027-01-10", IsActive: true}},
		nil,
		now,
	)
	if len(renewed) != 1 || renewed[0].DedupeKey == wantExactCompany {
		t.Fatalf("expected different DedupeKey when validUntil changes, got %+v", renewed)
	}
}
