package aiassistant

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const testSO = "22222222-2222-2222-2222-222222222222"

type fakeSales struct {
	status   string
	terms    []fiber.Map
	invoices []fiber.Map
	exempt   bool
	hidden   bool
	total    float64
	vat      float64
}

func (f fakeSales) env(t *testing.T) *toolEnv {
	t.Helper()
	app := fiber.New()
	ok := func(c *fiber.Ctx, data any) error { return c.JSON(fiber.Map{"success": true, "data": data}) }
	app.Use(func(c *fiber.Ctx) error {
		if c.Method() != http.MethodGet {
			t.Errorf("proposing issued a %s request", c.Method())
		}
		return c.Next()
	})
	app.Get("/api/v1/sales/orders/:id", func(c *fiber.Ctx) error {
		total := f.total
		if total == 0 {
			total = 1000000
		}
		return ok(c, fiber.Map{"vatAmount": f.vat, "vatRate": 11, "id": testSO, "orderNumber": "SO-001", "customerName": "PT Contoh", "totalAmount": total,
			"currency": "IDR", "status": f.status, "paymentTerm": "NET 30", "vatExempt": f.exempt, "pricesHidden": f.hidden})
	})
	app.Get("/api/v1/sales/orders/:id/billing-schedule", func(c *fiber.Ctx) error { return ok(c, f.terms) })
	app.Get("/api/v1/sales/invoices", func(c *fiber.Ctx) error { return ok(c, f.invoices) })
	old, oldS := loopbackApp, loopbackSecret
	t.Cleanup(func() { loopbackApp, loopbackSecret = old, oldS })
	SetLoopback(app, "s")
	uid := uuid.New()
	return &toolEnv{cl: Caller{UserID: uid, Channel: "web", Claims: &utils.JWTClaims{UserID: uid}}}
}

func TestInvoicePlanFromSalesOrder(t *testing.T) {
	env := fakeSales{status: "approved"}.env(t)
	p, err := buildInvoicePlan(context.Background(), env, map[string]any{"salesOrderId": testSO, "applyVat": true})
	if err != nil {
		t.Fatal(err)
	}
	if p.Method != "POST" || p.Path != "/sales/invoices" || p.Module != "sales" {
		t.Fatalf("unexpected target: %+v", p)
	}
	body := p.Body.(map[string]any)
	if body["totalAmount"] != 1000000.0 || body["customerName"] != "PT Contoh" || body["salesOrderId"] != testSO {
		t.Fatalf("unexpected body: %v", body)
	}
	// PPN 12% on DPP nilai lain 11/12 = effective 11%.
	text := linesToText(p.Lines)
	for _, want := range []string{"PPN: 110.000", "Total: IDR 1.110.000", "Draft"} {
		if !strings.Contains(text, want) {
			t.Errorf("preview missing %q:\n%s", want, text)
		}
	}
}

// PPN already on the order must be billed once, however the order stored it.
func TestInvoicePlanDoesNotDoubleVAT(t *testing.T) {
	for name, total := range map[string]float64{"total includes PPN": 1110000, "PPN kept apart": 1000000} {
		env := fakeSales{status: "approved", total: total, vat: 110000}.env(t)
		p, err := buildInvoicePlan(context.Background(), env, map[string]any{"salesOrderId": testSO, "applyVat": true})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := p.Body.(map[string]any)["totalAmount"]; got != 1000000.0 {
			t.Errorf("%s: subtotal %v, want 1000000", name, got)
		}
		if text := linesToText(p.Lines); !strings.Contains(text, "Total: IDR 1.110.000") {
			t.Errorf("%s: wrong total:\n%s", name, text)
		}
	}
}

// Lines edited after PPN was stored: the total is without PPN and PPN is recomputed.
func TestInvoicePlanRecomputesStalePPN(t *testing.T) {
	env := fakeSales{status: "approved", total: 2000000, vat: 110000}.env(t)
	p, err := buildInvoicePlan(context.Background(), env, map[string]any{"salesOrderId": testSO, "applyVat": true})
	if err != nil {
		t.Fatal(err)
	}
	if text := linesToText(p.Lines); !strings.Contains(text, "PPN: 220.000") || !strings.Contains(text, "Total: IDR 2.220.000") {
		t.Errorf("wrong amounts:\n%s", text)
	}
}

func TestInvoicePlanRefusals(t *testing.T) {
	billed := []fiber.Map{{"invoiceNumber": "INV-9", "salesOrderId": testSO, "status": "draft"}}
	base := map[string]any{"salesOrderId": testSO, "applyVat": false}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for key, val := range base {
			m[key] = val
		}
		m[k] = v
		return m
	}
	cases := []struct {
		name string
		f    fakeSales
		args map[string]any
		want string
	}{
		{"PPN not asked", fakeSales{status: "approved"}, map[string]any{"salesOrderId": testSO}, "applyVat"},
		{"unapproved order", fakeSales{status: "draft"}, base, "belum disetujui"},
		{"billing schedule", fakeSales{status: "approved", terms: []fiber.Map{{"seq": 1}}}, base, "propose_invoice_term"},
		{"already invoiced", fakeSales{status: "approved", invoices: billed}, base, "INV-9"},
		{"prices hidden", fakeSales{status: "approved", hidden: true}, base, "harga"},
		{"VAT exempt", fakeSales{status: "approved", exempt: true}, with("applyVat", true), "bebas PPN"},
		{"model overrides amount", fakeSales{status: "approved"}, with("amount", 5.0), "amount"},
		{"drops the order's PPN", fakeSales{status: "approved", total: 1110000, vat: 110000}, base, "sudah memakai PPN"},
		{"bad due date", fakeSales{status: "approved"}, with("dueDate", "besok"), "YYYY-MM-DD"},
		{"nothing to bill", fakeSales{status: "approved"}, map[string]any{"applyVat": false}, "salesOrderId"},
	}
	for _, c := range cases {
		_, err := buildInvoicePlan(context.Background(), c.f.env(t), c.args)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want error containing %q", c.name, err, c.want)
		}
	}

	env := fakeSales{status: "approved", invoices: billed}.env(t)
	if _, err := buildInvoicePlan(context.Background(), env, with("allowDuplicate", true)); err != nil {
		t.Errorf("explicit duplicate should be allowed: %v", err)
	}
}

func TestTermPlanBillsNextInstalment(t *testing.T) {
	const deposit, rest = "33333333-3333-3333-3333-333333333333", "44444444-4444-4444-4444-444444444444"
	schedule := func(firstStatus string) []fiber.Map {
		first := fiber.Map{"id": deposit, "seq": 1, "label": "Deposit", "percent": 50, "currency": "IDR", "dueDate": "2026-12-26", "status": firstStatus}
		if firstStatus == "invoiced" {
			first["invoiceId"] = "inv-1"
		}
		// returned out of order on purpose
		return []fiber.Map{{"id": rest, "seq": 2, "label": "Pelunasan", "percent": 50, "currency": "IDR", "dueDate": "2027-01-02", "status": "scheduled"}, first}
	}
	args := map[string]any{"salesOrderId": testSO}
	f := fakeSales{status: "approved", total: 20125000, vat: 2213750, terms: schedule("scheduled")}

	p, err := buildTermPlan(context.Background(), f.env(t), args)
	if err != nil {
		t.Fatal(err)
	}
	if p.Method != "POST" || p.Path != "/sales/billing-terms/"+deposit+"/invoice" || p.Body != nil {
		t.Fatalf("unexpected target: %+v", p)
	}
	for _, want := range []string{"1 dari 2: Deposit (50%)", "Nilai: IDR 10.062.500", "PPN: 1.106.875", "Total: IDR 11.169.375"} {
		if text := linesToText(p.Lines); !strings.Contains(text, want) {
			t.Errorf("preview missing %q:\n%s", want, text)
		}
	}

	// The deposit's own invoice must not count as a duplicate.
	f.terms = schedule("invoiced")
	f.invoices = []fiber.Map{{"id": "inv-1", "invoiceNumber": "INV-001-T1", "salesOrderId": testSO, "status": "draft"}}
	p, err = buildTermPlan(context.Background(), f.env(t), args)
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != "/sales/billing-terms/"+rest+"/invoice" {
		t.Errorf("should bill the second term, got %s", p.Path)
	}

	f.invoices = append(f.invoices, fiber.Map{"id": "inv-9", "invoiceNumber": "INV-9", "salesOrderId": testSO, "status": "draft"})
	if _, err := buildTermPlan(context.Background(), f.env(t), args); err == nil || !strings.Contains(err.Error(), "INV-9") {
		t.Errorf("invoice outside the schedule should be reported, got %v", err)
	}
	if _, err := buildTermPlan(context.Background(), fakeSales{status: "approved"}.env(t), args); err == nil || !strings.Contains(err.Error(), "propose_create_invoice") {
		t.Errorf("order without schedule: got %v", err)
	}
}

func TestInvoiceToolPermissions(t *testing.T) {
	ai := actor.ModulePermission{CanView: true, CanCreate: true}
	full := rbacCtx(map[string]actor.ModulePermission{"ai-assistant": ai, "sales": {CanView: true, CanCreate: true}})
	viewOnly := rbacCtx(map[string]actor.ModulePermission{"ai-assistant": ai, "sales": canView()})
	if !canUseTool(full, "propose_create_invoice") || !canUseTool(full, "find_sales_orders") {
		t.Error("sales create role should get the invoice tools")
	}
	if !canUseTool(full, "propose_invoice_term") || canUseTool(viewOnly, "propose_invoice_term") {
		t.Error("term invoices need the sales create right")
	}
	if canUseTool(viewOnly, "propose_create_invoice") {
		t.Error("view-only sales role must not propose invoices")
	}
}

func TestMemoryNeverBelowMinimum(t *testing.T) {
	for in, want := range map[int]int{0: 8, 5: 8, 8: 8, 20: 20, 99: 30} {
		if got := clampMemory(in); got != want {
			t.Errorf("clampMemory(%d) = %d, want %d", in, got, want)
		}
	}
}
