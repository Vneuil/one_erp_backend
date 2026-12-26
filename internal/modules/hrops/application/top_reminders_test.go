package application

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBuildTOPReminderNotifications(t *testing.T) {
	loc := zone
	if loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	now := time.Date(2026, 12, 26, 9, 0, 0, 0, loc)

	idH7 := uuid.New()
	idH8 := uuid.New()
	idToday := uuid.New()
	idOverdue := uuid.New()
	idISO := uuid.New()

	items := []TOPReceivableReminderInput{
		{ID: idH7, Kind: "sales_invoice", InvoiceNo: "INV-H7", CustomerName: "PT A", PaymentTerm: "Net 30", DueDate: "2027-01-02", Outstanding: 1_000_000, Status: "pending", Link: "/sales/invoices"},
		{ID: idH8, Kind: "sales_invoice", InvoiceNo: "INV-H8", CustomerName: "PT B", PaymentTerm: "Net 30", DueDate: "2027-01-03", Outstanding: 1_000_000, Status: "pending", Link: "/sales/invoices"},
		{ID: idToday, Kind: "sales_invoice", InvoiceNo: "INV-TODAY", CustomerName: "PT C", PaymentTerm: "COD", DueDate: "2026-12-26", Outstanding: 500_000, Status: "partial", Link: "/sales/invoices"},
		{ID: idOverdue, Kind: "receivable", InvoiceNo: "AR-LATE", CustomerName: "PT D", PaymentTerm: "Net 14", DueDate: "2026-12-20", Outstanding: 2_000_000, Status: "overdue", Link: "/finance/receivables"},
		{ID: idISO, Kind: "sales_invoice", InvoiceNo: "INV-ISO", CustomerName: "PT E", PaymentTerm: "Net 7", DueDate: "2026-12-22T00:00:00Z", Outstanding: 300_000, Status: "pending", Link: "/sales/invoices"},
		// Excluded cases
		{ID: uuid.New(), Kind: "sales_invoice", InvoiceNo: "INV-PAID", CustomerName: "PT F", DueDate: "2026-12-20", Outstanding: 100_000, Status: "paid"},
		{ID: uuid.New(), Kind: "sales_invoice", InvoiceNo: "INV-DRAFT", CustomerName: "PT G", DueDate: "2026-12-20", Outstanding: 100_000, Status: "draft"},
		{ID: uuid.New(), Kind: "sales_invoice", InvoiceNo: "INV-CANCEL", CustomerName: "PT H", DueDate: "2026-12-20", Outstanding: 100_000, Status: "cancelled"},
		{ID: uuid.New(), Kind: "sales_invoice", InvoiceNo: "INV-REJ", CustomerName: "PT I", DueDate: "2026-12-20", Outstanding: 100_000, Status: "rejected"},
		{ID: uuid.New(), Kind: "sales_invoice", InvoiceNo: "INV-PA", CustomerName: "PT J", DueDate: "2026-12-20", Outstanding: 100_000, Status: "pending_approval"},
		{ID: uuid.New(), Kind: "sales_invoice", InvoiceNo: "INV-ZERO", CustomerName: "PT K", DueDate: "2026-12-20", Outstanding: 0.01, Status: "pending"},
		{ID: uuid.New(), Kind: "sales_invoice", InvoiceNo: "INV-EMPTY", CustomerName: "PT L", DueDate: "", Outstanding: 100_000, Status: "pending"},
	}

	notes := BuildTOPReminderNotifications("finance@manna.id", items, now)
	if len(notes) != 4 {
		t.Fatalf("expected 4 TOP reminder notifications, got %d: %+v", len(notes), notes)
	}

	byKey := map[string]string{}
	for _, n := range notes {
		// Ensure monetary values are not leaked in notification text.
		if strings.Contains(n.Body, "Rp") || strings.Contains(n.Body, "1000000") || strings.Contains(n.Body, "2000000") {
			t.Fatalf("notification body must not include monetary values: %q", n.Body)
		}
		byKey[n.DedupeKey] = n.Title + " | " + n.Body + " | " + n.Link
	}

	wantH7 := "top_ar_due:sales_invoice:" + idH7.String() + ":2027-01-02"
	if v, ok := byKey[wantH7]; !ok || !strings.Contains(v, "sisa 7 hari") || !strings.Contains(v, "TOP: Net 30") {
		t.Fatalf("missing/wrong H-7 reminder: %q", v)
	}

	wantToday := "top_ar_due:sales_invoice:" + idToday.String() + ":2026-12-26"
	if v, ok := byKey[wantToday]; !ok || !strings.Contains(v, "jatuh tempo hari ini") {
		t.Fatalf("missing/wrong due-today reminder: %q", v)
	}

	wantOverdue := "top_ar_overdue:receivable:" + idOverdue.String() + ":2026-12-20"
	if v, ok := byKey[wantOverdue]; !ok || !strings.Contains(v, "lewat 6 hari") || !strings.Contains(v, "/finance/receivables") {
		t.Fatalf("missing/wrong overdue reminder: %q", v)
	}

	wantISO := "top_ar_overdue:sales_invoice:" + idISO.String() + ":2026-12-22"
	if v, ok := byKey[wantISO]; !ok || !strings.Contains(v, "lewat 4 hari") {
		t.Fatalf("missing/wrong ISO-normalized overdue reminder: %q", v)
	}

	// Changing DueDate generates a different DedupeKey.
	rescheduled := BuildTOPReminderNotifications(
		"finance@manna.id",
		[]TOPReceivableReminderInput{{
			ID: idH7, Kind: "sales_invoice", InvoiceNo: "INV-H7", CustomerName: "PT A",
			PaymentTerm: "Net 30", DueDate: "2026-12-30", Outstanding: 1_000_000, Status: "pending",
		}},
		now,
	)
	if len(rescheduled) != 1 || rescheduled[0].DedupeKey == wantH7 {
		t.Fatalf("expected different DedupeKey when DueDate changes, got %+v", rescheduled)
	}
}
