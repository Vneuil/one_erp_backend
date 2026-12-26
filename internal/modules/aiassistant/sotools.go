package aiassistant

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/google/uuid"
)

// The assistant prepares a DRAFT Sales Order, computing the totals the same way
// the Sales Order form does (export orders carry no PPN and use the customer's
// currency). Submitting and approving it, discounts, extra costs, down payments
// and attachments stay in the form.

const maxOrderLines = 20

func init() {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	chatOnlyTools = append(chatOnlyTools,
		tool{Name: "find_products", Description: "Cari produk berdasarkan nama atau SKU. Wajib dipakai untuk mendapatkan productId dan satuan sebelum membuat Sales Order.",
			InputSchema: schema(map[string]any{"query": str("Nama atau SKU"), "limit": map[string]any{"type": "integer", "description": "Maks 20 (default 10)"}}),
			Annotations: readOnly, exec: findProducts},
		tool{Name: "propose_create_sales_order", write: true,
			Description: "Usulkan pembuatan DRAFT Sales Order, lokal maupun ekspor. TIDAK langsung membuat data: pengguna harus menekan Konfirmasi pada kartu. " +
				"Cari pelanggan dengan find_customers dan produk dengan find_products dulu. " +
				"Pelanggan ekspor (saleType export atau mata uang bukan IDR): applyVat=false dan harga dalam mata uang pelanggan.",
			InputSchema: map[string]any{"type": "object", "required": []string{"customerId", "lines", "applyVat"}, "properties": map[string]any{
				"customerId": str("UUID pelanggan dari find_customers"),
				"lines": map[string]any{"type": "array", "description": "Barang yang dipesan", "items": map[string]any{
					"type": "object", "required": []string{"productId", "quantity"}, "properties": map[string]any{
						"productId": str("UUID produk dari find_products"),
						"quantity":  map[string]any{"type": "integer", "description": "Jumlah dalam satuan produk"},
						"unitPrice": map[string]any{"type": "number", "description": "Harga per satuan sebelum PPN, dalam mata uang pelanggan. Kosongkan untuk memakai harga terakhir (tidak bisa untuk mata uang selain IDR)"},
					}}},
				"applyVat":         map[string]any{"type": "boolean", "description": "true bila ditambah PPN; tanyakan ke pengguna"},
				"warehouseName":    str("Gudang pemenuhan (boleh kosong bila hanya ada satu)"),
				"paymentTerm":      str("Nama termin pembayaran (opsional, default termin pelanggan)"),
				"deliveryDate":     str("Tanggal kirim YYYY-MM-DD (opsional)"),
				"shippingAddress":  str("Alamat kirim (opsional)"),
				"customerPoNumber": str("Nomor PO pelanggan (opsional)"),
			}}, exec: proposeCreateSalesOrder},
	)
}

type productView struct {
	ID   string `json:"id"`
	SKU  string `json:"sku"`
	Name string `json:"name"`
	Unit string `json:"unit"`
}

type namedView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type taxRateView struct {
	ID        string  `json:"id"`
	Rate      float64 `json:"rate"`
	IsDefault bool    `json:"isDefault"`
}

func findProducts(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	q := argStr(args, "query")
	if q == "" {
		return nil, fmt.Errorf("query wajib diisi")
	}
	limit := 10
	if f, ok := args["limit"].(float64); ok && f >= 1 && f <= 20 {
		limit = int(f)
	}
	var out []productView
	err := getAPI(ctx, env, fmt.Sprintf("/products?search=%s&perPage=%d", url.QueryEscape(q), limit), "pencarian produk", &out)
	return out, err
}

// latestRate is the rate the order will be converted with when it is created.
func latestRate(ctx context.Context, env *toolEnv, currency string) (float64, string, error) {
	var rates []struct {
		RateDate   string  `json:"rateDate"`
		RateToBase float64 `json:"rateToBase"`
	}
	if err := getAPI(ctx, env, "/exchange-rates?currencyCode="+url.QueryEscape(currency), "pembacaan kurs", &rates); err != nil {
		return 0, "", err
	}
	today := time.Now().Format("2006-01-02")
	var rate float64
	var date string
	for _, r := range rates {
		if r.RateDate <= today && r.RateDate > date {
			rate, date = r.RateToBase, r.RateDate
		}
	}
	if date == "" {
		return 0, "", fmt.Errorf("kurs %s belum diisi di master mata uang; minta pengguna mengisinya dulu", currency)
	}
	return rate, date, nil
}

// maySetPrices mirrors what POST /sales/orders will allow: the API stores zero
// prices for other users, which would make the confirmation card wrong.
func maySetPrices(ctx context.Context) bool {
	if ctx == nil {
		return true
	}
	if actor.IsRBACActive(ctx) {
		perms, _ := actor.PermissionsFrom(ctx)
		return perms["sales"].CanEditPrices
	}
	return actor.MaySetPrices(ctx)
}

// pickByName returns the entry called name, or the only one when name is empty.
func pickByName(list []namedView, name, what string) (namedView, error) {
	if name == "" && len(list) == 1 {
		return list[0], nil
	}
	names := make([]string, len(list))
	for i, v := range list {
		if strings.EqualFold(strings.TrimSpace(v.Name), name) {
			return v, nil
		}
		names[i] = v.Name
	}
	return namedView{}, fmt.Errorf("%s belum jelas; minta pengguna memilih salah satu: %s", what, strings.Join(names, ", "))
}

// defaultTaxRate follows pickDefaultTaxRate on the Sales Order form.
func defaultTaxRate(list []taxRateView) (taxRateView, bool) {
	for _, r := range list {
		if r.Rate == 12 {
			return r, true
		}
	}
	for _, r := range list {
		if r.IsDefault {
			return r, true
		}
	}
	if len(list) == 0 {
		return taxRateView{}, false
	}
	return list[0], true
}

func buildOrderPlan(ctx context.Context, env *toolEnv, args map[string]any) (plan, error) {
	var none plan
	applyVAT, ok := args["applyVat"].(bool)
	if !ok {
		return none, fmt.Errorf("applyVat wajib diisi; tanyakan ke pengguna apakah pesanan kena PPN")
	}
	if !maySetPrices(env.userCtx) {
		return none, fmt.Errorf("peran pengguna tidak boleh mengisi harga; minta pengguna membuat Sales Order dari menu Penjualan")
	}
	custID := argStr(args, "customerId")
	if _, err := uuid.Parse(custID); err != nil {
		return none, fmt.Errorf("customerId bukan UUID valid; gunakan find_customers")
	}
	var cust struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		CurrencyCode string `json:"currencyCode"`
		SaleType     string `json:"saleType"`
		Status       string `json:"status"`
	}
	if err := getAPI(ctx, env, "/customers/"+custID, "pembacaan pelanggan", &cust); err != nil {
		return none, err
	}
	if strings.EqualFold(cust.Status, "Inactive") {
		return none, fmt.Errorf("pelanggan %s berstatus nonaktif sehingga tidak bisa dipakai untuk pesanan baru; aktifkan dulu di data pelanggan", cust.Name)
	}
	currency := strings.ToUpper(strings.TrimSpace(cust.CurrencyCode))
	if currency == "" {
		currency = "IDR"
	}
	saleType := "local"
	if currency != "IDR" || strings.EqualFold(cust.SaleType, "export") {
		saleType = "export"
	}
	if saleType == "export" && applyVAT {
		return none, fmt.Errorf("pelanggan %s adalah ekspor sehingga tanpa PPN; beri tahu pengguna lalu ulangi dengan applyVat=false (PPN pada ekspor hanya bisa diatur dari menu Penjualan)", cust.Name)
	}

	items, _ := args["lines"].([]any)
	if len(items) == 0 || len(items) > maxOrderLines {
		return none, fmt.Errorf("lines harus berisi 1 sampai %d barang", maxOrderLines)
	}
	preview := []previewLine{{Label: "Pelanggan", After: cust.Name}}
	var lines []map[string]any
	var subtotal float64
	seen := map[string]bool{}
	for i, raw := range items {
		item, _ := raw.(map[string]any)
		id := argStr(item, "productId")
		if _, err := uuid.Parse(id); err != nil {
			return none, fmt.Errorf("productId barang %d bukan UUID valid; gunakan find_products", i+1)
		}
		if seen[id] {
			return none, fmt.Errorf("produk yang sama ditulis dua kali; gabungkan jumlahnya")
		}
		seen[id] = true
		var p productView
		if err := getAPI(ctx, env, "/products/"+id, "pembacaan produk", &p); err != nil {
			return none, err
		}
		qty := argNum(item, "quantity")
		if qty < 1 || qty != math.Trunc(qty) {
			return none, fmt.Errorf("jumlah %s harus bilangan bulat minimal 1 (satuan %s)", p.Name, p.Unit)
		}
		price, source := argNum(item, "unitPrice"), ""
		if price < 0 {
			return none, fmt.Errorf("harga %s tidak boleh negatif", p.Name)
		}
		if price == 0 {
			// The last price carries no currency, so it is only reused for rupiah.
			if currency != "IDR" {
				return none, fmt.Errorf("tanyakan harga %s dalam %s ke pengguna", p.Name, currency)
			}
			var last struct {
				UnitPrice float64 `json:"unitPrice"`
			}
			path := "/sales/orders/last-price?customerName=" + url.QueryEscape(cust.Name) + "&productId=" + id
			if err := getAPI(ctx, env, path, "pembacaan harga terakhir", &last); err != nil {
				return none, err
			}
			if last.UnitPrice <= 0 {
				return none, fmt.Errorf("belum ada riwayat harga %s untuk %s; tanyakan harganya ke pengguna", p.Name, cust.Name)
			}
			price, source = last.UnitPrice, " (harga terakhir)"
		}
		amount := qty * price
		subtotal += amount
		lines = append(lines, map[string]any{"productId": id, "quantity": qty, "unitPrice": price})
		preview = append(preview, previewLine{Label: fmt.Sprintf("Barang %d", i+1),
			After: fmt.Sprintf("%s: %g %s × %s%s = %s", p.Name, qty, p.Unit, money(price), source, money(amount))})
	}

	var warehouses []namedView
	if err := getAPI(ctx, env, "/warehouses?perPage=100", "pembacaan gudang", &warehouses); err != nil {
		return none, err
	}
	wh, err := pickByName(warehouses, argStr(args, "warehouseName"), "Gudang")
	if err != nil {
		return none, err
	}

	rateLine := ""
	if currency != "IDR" {
		rate, date, err := latestRate(ctx, env, currency)
		if err != nil {
			return none, err
		}
		rateLine = fmt.Sprintf("1 %s = IDR %s (%s)", currency, money(rate), date)
	}

	body := map[string]any{"customerId": cust.ID, "customerName": cust.Name, "channel": "Direct B2B", "currency": currency,
		"saleType": saleType, "status": "draft", "warehouseId": wh.ID, "lines": lines, "vatExempt": !applyVAT}
	var ppn float64
	ppnText := "Tidak dikenakan"
	if saleType == "export" {
		ppnText = "Tidak dikenakan (ekspor)"
	}
	if applyVAT {
		var rates []taxRateView
		if err := getAPI(ctx, env, "/tax-rates", "pembacaan tarif PPN", &rates); err != nil {
			return none, err
		}
		rate, found := defaultTaxRate(rates)
		if !found {
			return none, fmt.Errorf("tarif PPN belum diatur di master data")
		}
		ppn = math.Round(subtotal * rate.Rate / 100)
		body["taxRateId"], body["vatRate"] = rate.ID, rate.Rate
		ppnText = fmt.Sprintf("%s (%g%%)", money(ppn), rate.Rate)
	}
	total := subtotal + ppn
	body["vatAmount"], body["totalAmount"] = ppn, total

	term := "Mengikuti data pelanggan"
	if name := argStr(args, "paymentTerm"); name != "" {
		var terms []namedView
		if err := getAPI(ctx, env, "/payment-terms", "pembacaan termin pembayaran", &terms); err != nil {
			return none, err
		}
		t, err := pickByName(terms, name, "Termin pembayaran")
		if err != nil {
			return none, err
		}
		body["paymentTermId"], body["paymentTerm"], term = t.ID, t.Name, t.Name
	}
	preview = append(preview,
		previewLine{Label: "Subtotal", After: currency + " " + money(subtotal)},
		previewLine{Label: "PPN", After: ppnText},
		previewLine{Label: "Total", After: currency + " " + money(total)},
		previewLine{Label: "Gudang", After: wh.Name},
		previewLine{Label: "Termin", After: term})

	for _, f := range []struct{ key, label string }{
		{"deliveryDate", "Tanggal kirim"}, {"shippingAddress", "Alamat kirim"}, {"customerPoNumber", "No. PO pelanggan"},
	} {
		v := argStr(args, f.key)
		if v == "" {
			continue
		}
		if f.key == "deliveryDate" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return none, fmt.Errorf("deliveryDate harus berformat YYYY-MM-DD")
			}
		}
		if err := lenOK(f.label, v, 255); err != nil {
			return none, err
		}
		body[f.key] = v
		preview = append(preview, previewLine{Label: f.label, After: v})
	}
	if rateLine != "" {
		preview = append(preview, previewLine{Label: "Kurs", After: rateLine})
	}
	preview = append(preview, previewLine{Label: "Status", After: "Draft (belum diajukan/disetujui)"})

	return plan{
		Module: "sales", Action: "create", Risk: "normal",
		Summary: fmt.Sprintf("Buat draft Sales Order untuk %s, total %s %s", cust.Name, currency, money(total)),
		Lines:   preview, Method: "POST", Path: "/sales/orders", Body: body,
		EntityTable: "sales_orders", EntityLabel: cust.Name,
	}, nil
}

func proposeCreateSalesOrder(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	p, err := buildOrderPlan(ctx, env, args)
	if err != nil {
		return nil, err
	}
	a, err := createPending(ctx, env, "propose_create_sales_order", p)
	if err != nil {
		return nil, err
	}
	return proposalReply(a), nil
}
