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

const (
	testCust = "55555555-5555-5555-5555-555555555555"
	testProd = "66666666-6666-6666-6666-666666666666"
)

func orderEnv(t *testing.T, currency string, lastPrice float64, warehouses ...string) *toolEnv {
	t.Helper()
	return orderEnvStatus(t, "Active", currency, lastPrice, warehouses...)
}

func orderEnvStatus(t *testing.T, status, currency string, lastPrice float64, warehouses ...string) *toolEnv {
	t.Helper()
	app := fiber.New()
	ok := func(c *fiber.Ctx, data any) error { return c.JSON(fiber.Map{"success": true, "data": data}) }
	app.Use(func(c *fiber.Ctx) error {
		if c.Method() != http.MethodGet {
			t.Errorf("proposing issued a %s request", c.Method())
		}
		return c.Next()
	})
	app.Get("/api/v1/customers/:id", func(c *fiber.Ctx) error {
		return ok(c, fiber.Map{"id": testCust, "name": "Shilo", "currencyCode": currency, "status": status})
	})
	app.Get("/api/v1/exchange-rates", func(c *fiber.Ctx) error {
		if c.Query("currencyCode") != "USD" {
			return ok(c, []fiber.Map{})
		}
		// the future rate must be ignored
		return ok(c, []fiber.Map{{"rateDate": "2999-01-01", "rateToBase": 1}, {"rateDate": "2020-01-01", "rateToBase": 16000}})
	})
	app.Get("/api/v1/products/:id", func(c *fiber.Ctx) error {
		return ok(c, fiber.Map{"id": testProd, "sku": "VCO", "name": "VCO", "unit": "Kg"})
	})
	app.Get("/api/v1/sales/orders/last-price", func(c *fiber.Ctx) error { return ok(c, fiber.Map{"unitPrice": lastPrice}) })
	app.Get("/api/v1/warehouses", func(c *fiber.Ctx) error {
		out := []fiber.Map{}
		for _, w := range warehouses {
			out = append(out, fiber.Map{"id": "id-" + w, "name": w})
		}
		return ok(c, out)
	})
	app.Get("/api/v1/tax-rates", func(c *fiber.Ctx) error {
		return ok(c, []fiber.Map{{"id": "t11", "rate": 11, "isDefault": true}})
	})
	old, oldS := loopbackApp, loopbackSecret
	t.Cleanup(func() { loopbackApp, loopbackSecret = old, oldS })
	SetLoopback(app, "s")
	uid := uuid.New()
	return &toolEnv{cl: Caller{UserID: uid, Channel: "web", Claims: &utils.JWTClaims{UserID: uid}}}
}

func orderArgs(line map[string]any) map[string]any {
	line["productId"] = testProd
	return map[string]any{"customerId": testCust, "applyVat": true, "lines": []any{line}}
}

func TestOrderPlanMatchesTheForm(t *testing.T) {
	p, err := buildOrderPlan(context.Background(), orderEnv(t, "IDR", 0, "Utama"), orderArgs(map[string]any{"quantity": 100.0, "unitPrice": 20000.0}))
	if err != nil {
		t.Fatal(err)
	}
	if p.Method != "POST" || p.Path != "/sales/orders" || p.Module != "sales" {
		t.Fatalf("unexpected target: %+v", p)
	}
	body := p.Body.(map[string]any)
	// The form stores totalAmount with PPN included.
	if body["totalAmount"] != 2220000.0 || body["vatAmount"] != 220000.0 || body["warehouseId"] != "id-Utama" || body["status"] != "draft" {
		t.Fatalf("unexpected body: %v", body)
	}
	for _, want := range []string{"VCO: 100 Kg × 20.000 = 2.000.000", "PPN: 220.000 (11%)", "Total: IDR 2.220.000", "Draft"} {
		if text := linesToText(p.Lines); !strings.Contains(text, want) {
			t.Errorf("preview missing %q:\n%s", want, text)
		}
	}
}

func TestOrderPlanExport(t *testing.T) {
	args := orderArgs(map[string]any{"quantity": 100.0, "unitPrice": 2.5})
	args["applyVat"] = false
	p, err := buildOrderPlan(context.Background(), orderEnv(t, "USD", 0, "A"), args)
	if err != nil {
		t.Fatal(err)
	}
	body := p.Body.(map[string]any)
	if body["currency"] != "USD" || body["saleType"] != "export" || body["vatExempt"] != true || body["totalAmount"] != 250.0 {
		t.Fatalf("unexpected body: %v", body)
	}
	for _, want := range []string{"Total: USD 250", "Tidak dikenakan (ekspor)", "Kurs: 1 USD = IDR 16.000 (2020-01-01)"} {
		if text := linesToText(p.Lines); !strings.Contains(text, want) {
			t.Errorf("preview missing %q:\n%s", want, text)
		}
	}
}

func TestOrderPlanUsesLastPrice(t *testing.T) {
	p, err := buildOrderPlan(context.Background(), orderEnv(t, "", 15000, "Utama"), orderArgs(map[string]any{"quantity": 2.0}))
	if err != nil {
		t.Fatal(err)
	}
	if text := linesToText(p.Lines); !strings.Contains(text, "15.000 (harga terakhir)") {
		t.Errorf("last price must be labelled:\n%s", text)
	}
}

func TestOrderPlanRefusals(t *testing.T) {
	priced := func() map[string]any { return orderArgs(map[string]any{"quantity": 1.0, "unitPrice": 10.0}) }
	noVAT := priced()
	delete(noVAT, "applyVat")
	cases := []struct {
		name string
		env  func() *toolEnv
		args map[string]any
		want string
	}{
		{"PPN not asked", func() *toolEnv { return orderEnv(t, "IDR", 0, "A") }, noVAT, "applyVat"},
		{"export with PPN", func() *toolEnv { return orderEnv(t, "USD", 0, "A") }, priced(), "tanpa PPN"},
		{"export without price", func() *toolEnv { return orderEnv(t, "USD", 500, "A") },
			map[string]any{"customerId": testCust, "applyVat": false, "lines": []any{map[string]any{"productId": testProd, "quantity": 1.0}}}, "dalam USD"},
		{"no exchange rate", func() *toolEnv { return orderEnv(t, "EUR", 0, "A") },
			map[string]any{"customerId": testCust, "applyVat": false, "lines": []any{map[string]any{"productId": testProd, "quantity": 1.0, "unitPrice": 5.0}}}, "kurs EUR"},
		{"inactive customer", func() *toolEnv { return orderEnvStatus(t, "inactive", "IDR", 0, "A") }, priced(), "nonaktif"},
		{"no price known", func() *toolEnv { return orderEnv(t, "IDR", 0, "A") }, orderArgs(map[string]any{"quantity": 1.0}), "tanyakan harganya"},
		{"fraction", func() *toolEnv { return orderEnv(t, "IDR", 0, "A") }, orderArgs(map[string]any{"quantity": 1.5, "unitPrice": 10.0}), "bilangan bulat"},
		{"two warehouses", func() *toolEnv { return orderEnv(t, "IDR", 0, "A", "B") }, priced(), "A, B"},
		{"may not set prices", func() *toolEnv {
			env := orderEnv(t, "IDR", 0, "A")
			env.userCtx = rbacCtx(map[string]actor.ModulePermission{"sales": {CanView: true, CanCreate: true}})
			return env
		}, priced(), "harga"},
	}
	for _, c := range cases {
		_, err := buildOrderPlan(context.Background(), c.env(), c.args)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want error containing %q", c.name, err, c.want)
		}
	}
}
