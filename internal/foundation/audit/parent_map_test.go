package audit

import "testing"

func TestResolveParent(t *testing.T) {
	cases := []struct {
		name        string
		table       string
		row         map[string]any
		wantTable   string
		wantID      string
	}{
		{
			name:      "sales_order_lines primary fk",
			table:     "sales_order_lines",
			row:       map[string]any{"sales_order_id": "so-123"},
			wantTable: "sales_orders",
			wantID:    "so-123",
		},
		{
			name:      "finance_journal_lines fallback fk with schema prefix",
			table:     `public."finance_journal_lines"`,
			row:       map[string]any{"entry_id": "je-456"},
			wantTable: "finance_journal_entries",
			wantID:    "je-456",
		},
		{
			name:      "qc_inspection_items",
			table:     "qc_inspection_items",
			row:       map[string]any{"inspection_id": "ins-789"},
			wantTable: "qc_inspections",
			wantID:    "ins-789",
		},
		{
			name:      "empty or nil uuid ignored",
			table:     "sales_order_lines",
			row:       map[string]any{"sales_order_id": "00000000-0000-0000-0000-000000000000"},
			wantTable: "",
			wantID:    "",
		},
		{
			name:      "unknown root table",
			table:     "products",
			row:       map[string]any{"id": "p-1"},
			wantTable: "",
			wantID:    "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotTable, gotID := ResolveParent(tc.table, tc.row)
			if gotTable != tc.wantTable || gotID != tc.wantID {
				t.Fatalf("ResolveParent(%q) = (%q, %q), want (%q, %q)", tc.table, gotTable, gotID, tc.wantTable, tc.wantID)
			}
		})
	}
}
