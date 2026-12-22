package rbac

import (
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/rbac/domain"
)

func TestPackingListModuleIsolation(t *testing.T) {
	if got := moduleFromPath("/api/v1/sales/packing-lists"); got != "packing-lists" {
		t.Fatalf("expected packing-lists, got %q", got)
	}
	if got := moduleFromPath("/api/v1/sales/packing-lists/1234/issue"); got != "packing-lists" {
		t.Fatalf("expected packing-lists for nested route, got %q", got)
	}
	if parent, ok := domain.ModuleParentFallback["packing-lists"]; ok {
		t.Fatalf("packing-lists must not have a parent fallback (got %q)", parent)
	}
}
