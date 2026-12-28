package docseq

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/google/uuid"
)

type dummyRepo struct{ id int }

func TestFormatAndMonthlyReset(t *testing.T) {
	ctx := WithMemory(context.Background(), NewMemorySequencer())
	repo := &dummyRepo{id: 1}

	n1, err := Next(ctx, repo, "po", "2026-11-24")
	if err != nil || n1 != "PO-001-1126" {
		t.Fatalf("got %q, err=%v", n1, err)
	}
	n2, err := Next(ctx, repo, "PO", "2026-11-25")
	if err != nil || n2 != "PO-002-1126" {
		t.Fatalf("got %q, err=%v", n2, err)
	}
	// Monthly reset in December 2026
	nDec, err := Next(ctx, repo, "PO", "2026-12-01")
	if err != nil || nDec != "PO-001-1226" {
		t.Fatalf("expected reset in 1226, got %q, err=%v", nDec, err)
	}
	// Separate prefix maintains independent sequence
	so1, err := Next(ctx, repo, "SO", "2026-11-24")
	if err != nil || so1 != "SO-001-1126" {
		t.Fatalf("got %q, err=%v", so1, err)
	}
}

func TestFormatExpandsPast999(t *testing.T) {
	ts := time.Date(2026, 11, 24, 10, 0, 0, 0, jakartaLoc)
	if got := Format("LHP", 23, ts); got != "LHP-023-1126" {
		t.Fatalf("got %q", got)
	}
	if got := Format("LHP", 1000, ts); got != "LHP-1000-1126" {
		t.Fatalf("got %q", got)
	}
}

func TestTenantIsolationAndConcurrency(t *testing.T) {
	mem := NewMemorySequencer()
	t1 := uuid.New()
	t2 := uuid.New()
	ctx1 := tenantctx.WithTenantID(WithMemory(context.Background(), mem), &t1)
	ctx2 := tenantctx.WithTenantID(WithMemory(context.Background(), mem), &t2)

	var wg sync.WaitGroup
	var mu sync.Mutex
	seen := make(map[string]bool)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := Next(ctx1, nil, "SO", "2026-11-24")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			if seen[n] {
				t.Errorf("duplicate number %s", n)
			}
			seen[n] = true
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(seen) != 50 {
		t.Fatalf("expected 50 unique numbers, got %d", len(seen))
	}

	// Second tenant starts at 001 independently
	nT2, err := Next(ctx2, nil, "SO", "2026-11-24")
	if err != nil || nT2 != "SO-001-1126" {
		t.Fatalf("expected SO-001-1126 for tenant 2, got %q", nT2)
	}
}

func TestSyncTableValidation(t *testing.T) {
	if err := SyncTable(nil, "qc_metal_detector_verification_logs", "document_no"); err != nil {
		t.Fatalf("expected nil for valid identifier with nil db, got %v", err)
	}

	invalidCases := []struct {
		table  string
		column string
	}{
		{"bad;table", "document_no"},
		{"qc_table", "bad;col"},
		{"123table", "document_no"},
		{"", "document_no"},
		{"qc_table", ""},
		{"QC_Table", "document_no"},
	}
	for _, tc := range invalidCases {
		if err := SyncTable(nil, tc.table, tc.column); err == nil {
			t.Errorf("expected error for invalid identifier %q.%q, got nil", tc.table, tc.column)
		}
	}
}

func TestPerAccountHyphenatedPrefixAndIndependentCounters(t *testing.T) {
	ctx := WithMemory(context.Background(), NewMemorySequencer())
	repo := &dummyRepo{id: 2}

	n1, err := Next(ctx, repo, "MDRUSD-BM", "2026-12-05")
	if err != nil || n1 != "MDRUSD-BM-001-1226" {
		t.Fatalf("got %q, err=%v", n1, err)
	}
	n2, err := Next(ctx, repo, "MDRUSD-BM", "2026-12-20")
	if err != nil || n2 != "MDRUSD-BM-002-1226" {
		t.Fatalf("got %q, err=%v", n2, err)
	}
	// Separate account prefix maintains an independent counter in the same month
	c1, err := Next(ctx, repo, "CIMBUSD-BM", "2026-12-21")
	if err != nil || c1 != "CIMBUSD-BM-001-1226" {
		t.Fatalf("got %q, err=%v", c1, err)
	}
	// Monthly reset in January 2027
	jan, err := Next(ctx, repo, "MDRUSD-BM", "2027-01-02")
	if err != nil || jan != "MDRUSD-BM-001-0127" {
		t.Fatalf("expected reset to 001 in 0127, got %q, err=%v", jan, err)
	}
}

// Data made without a tenant can later be moved into one (CV. Manna, 25 Dec
// 2026), so its numbers must never be handed out again.
func TestTenantAndDefaultCountersNeverCollide(t *testing.T) {
	mem := NewMemorySequencer()
	tenant, other := uuid.New(), uuid.New()
	none := WithMemory(context.Background(), mem)
	own := tenantctx.WithTenantID(none, &tenant)
	sister := tenantctx.WithTenantID(none, &other)

	for _, step := range []struct {
		ctx  context.Context
		want string
	}{
		{none, "PI-001-1226"},
		{own, "PI-002-1226"},
		{own, "PI-003-1226"},
		{none, "PI-004-1226"},
		{own, "PI-005-1226"},
		{sister, "PI-005-1226"}, // tenants stay independent of each other
		{none, "PI-006-1226"},
	} {
		got, err := Next(step.ctx, nil, "PI", "2026-12-10")
		if err != nil || got != step.want {
			t.Fatalf("got %q, err=%v, want %q", got, err, step.want)
		}
	}
}
