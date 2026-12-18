package infrastructure

import (
	"strings"
	"testing"
)

func TestLimitedBufferCapsMemory(t *testing.T) {
	lb := newLimitedBuffer(64)
	payload := strings.Repeat("A", 500)
	if n, err := lb.Write([]byte(payload)); err != nil || n != 500 {
		t.Fatalf("expected full logical write count 500, got n=%d err=%v", n, err)
	}
	out := lb.String()
	if !strings.HasSuffix(out, "...[truncated]") {
		t.Fatalf("expected truncated suffix, got %q", out)
	}
	if len(out) > 64+len("\n...[truncated]") {
		t.Fatalf("buffer exceeded cap: len=%d", len(out))
	}
}
