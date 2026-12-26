package rbac

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/gofiber/fiber/v2"
)

func priceApp(module string, perms map[string]actor.ModulePermission, seen *string) *fiber.App {
	app := fiber.New()
	app.All("/*", func(c *fiber.Ctx) error {
		return guardPrices(c, module, "me@x.id", perms)
	}, func(c *fiber.Ctx) error {
		*seen = string(c.Body())
		return c.JSON(fiber.Map{
			"meta": fiber.Map{"total": 9},
			"data": []fiber.Map{
				{"amount": 5000, "qty": 3, "costPrice": 7, "sellingPrice": 8, "totals": fiber.Map{"IDR": 4}},
				{"amount": 100, "requesterEmail": "me@x.id"},
			},
		})
	})
	return app
}

func call(t *testing.T, app *fiber.App, method, path, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(raw)
}

func TestGuardPricesMasksWithoutHarga(t *testing.T) {
	var seen string
	_, out := call(t, priceApp("finance", nil, &seen), "GET", "/api/v1/finance/x", "")
	for _, want := range []string{`"amount":0`, `"qty":3`, `"total":9`, `"IDR":0`, `"amount":100`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
}

func TestGuardPricesLeavesHargaHolderAlone(t *testing.T) {
	var seen string
	perms := map[string]actor.ModulePermission{"finance": {CanViewPrices: true}}
	_, out := call(t, priceApp("finance", perms, &seen), "GET", "/api/v1/finance/x", "")
	if !strings.Contains(out, `"amount":5000`) {
		t.Fatal(out)
	}
}

func TestGuardPricesWrites(t *testing.T) {
	var seen string
	app := priceApp("finance", nil, &seen)
	if code, _ := call(t, app, "PUT", "/api/v1/finance/x", `{"amount":0}`); code == 200 {
		t.Fatal("update carrying a masked amount must be refused")
	}
	if code, _ := call(t, app, "POST", "/api/v1/finance/x", `{"lines":[{"unitCost":"12"}]}`); code == 200 {
		t.Fatal("create carrying an amount must be refused")
	}
	if code, _ := call(t, app, "POST", "/api/v1/finance/x", `{"note":"a","amount":0}`); code != 200 {
		t.Fatal("create without amounts must pass", code)
	}
}

func TestGuardPricesProduct(t *testing.T) {
	var seen string
	perms := map[string]actor.ModulePermission{"sales": {CanViewPrices: true}}
	app := priceApp("product", perms, &seen)
	_, out := call(t, app, "GET", "/api/v1/products", "")
	if !strings.Contains(out, `"sellingPrice":8`) || !strings.Contains(out, `"costPrice":0`) {
		t.Fatal(out)
	}
	call(t, app, "PUT", "/api/v1/products/1", `{"name":"a","costPrice":0}`)
	if seen != `{"name":"a"}` {
		t.Fatal("price key must be dropped, got", seen)
	}
}
