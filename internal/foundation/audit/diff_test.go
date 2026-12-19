package audit

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestComputeDiffNumericAndIgnoredFields(t *testing.T) {
	before := map[string]any{
		"name":          "Gula Semut",
		"unit_price":    "15000.00",
		"stock":         int64(100),
		"updated_at":    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		"password_hash": "oldhash",
		"notes":         nil,
	}
	after := map[string]any{
		"name":          "Gula Semut",
		"unit_price":    float64(15000),
		"stock":         float64(125),
		"updated_at":    time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		"password_hash": "newhash",
		"notes":         "",
	}

	changes := ComputeDiff(before, after)
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes (password_hash, stock), got %d: %+v", len(changes), changes)
	}

	// Sorted alphabetically: password_hash, stock
	if changes[0].Field != "password_hash" || changes[0].OldValue != RedactedValue || changes[0].NewValue != RedactedChanged {
		t.Fatalf("unexpected redaction diff: %+v", changes[0])
	}
	if changes[1].Field != "stock" || changes[1].OldValue != int64(100) || changes[1].NewValue != float64(125) {
		t.Fatalf("unexpected stock diff: %+v", changes[1])
	}
}

func TestNormalizeAndTruncation(t *testing.T) {
	longStr := strings.Repeat("a", MaxStringLen+50)
	got := NormalizeValue(longStr).(string)
	if !strings.HasSuffix(got, "... [truncated]") {
		t.Fatalf("expected truncated suffix, got len=%d", len(got))
	}

	if IsSensitiveField("client_secret") != true || IsSensitiveField("product_name") != false {
		t.Fatalf("sensitive field detection mismatch")
	}

	if !IsIgnoredTable("activity_logs") || !IsIgnoredTable("public.hrops_notifications") || IsIgnoredTable("products") {
		t.Fatalf("ignored table detection mismatch")
	}
}

func TestExtractRecordLabel(t *testing.T) {
	row := map[string]any{
		"id":           "1234",
		"name":         "PT Contoh",
		"order_number": "SO-2026-001",
	}
	if got := ExtractRecordLabel(row); got != "SO-2026-001" {
		t.Fatalf("expected SO-2026-001, got %q", got)
	}
	row2 := map[string]any{"id": "1234", "name": "PT Contoh"}
	if got := ExtractRecordLabel(row2); got != "PT Contoh" {
		t.Fatalf("expected PT Contoh, got %q", got)
	}
}

func TestCollectorConcurrencyAndCap(t *testing.T) {
	c := NewCollector()
	var wg sync.WaitGroup
	for i := 0; i < MaxEventsPerRequest+50; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			c.Add(ChangeEvent{Action: ActionCreate, Table: "products", RecordID: fmt.Sprintf("%d", n)})
		}(i)
	}
	wg.Wait()
	events := c.Events()
	if len(events) != MaxEventsPerRequest {
		t.Fatalf("expected cap %d, got %d", MaxEventsPerRequest, len(events))
	}
}
