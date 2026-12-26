package aiassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	financeApp "github.com/divinecoid/one-backend/internal/modules/finance/application"
	salesApp "github.com/divinecoid/one-backend/internal/modules/sales/application"
	salesDomain "github.com/divinecoid/one-backend/internal/modules/sales/domain"
	"github.com/google/uuid"
)

// The assistant can only prepare a DRAFT sales invoice. Submitting and
// approving it (which posts the journal) stays with the user.

const (
	invoicePageSize = 100
	invoiceMaxPages = 10
)

func init() {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	num := func(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
	chatOnlyTools = append(chatOnlyTools,
		tool{Name: "find_sales_orders", Description: "Cari Sales Order berdasarkan nomor SO atau nama pelanggan. Wajib dipakai untuk mendapatkan salesOrderId sebelum membuat invoice dari SO.",
			InputSchema: schema(map[string]any{"query": str("Nomor SO atau nama pelanggan"), "limit": map[string]any{"type": "integer", "description": "Maks 20 (default 10)"}}),
			Annotations: readOnly, exec: findSalesOrders},
		tool{Name: "propose_create_invoice", write: true,
			Description: "Usulkan pembuatan DRAFT invoice penjualan. TIDAK langsung membuat data: pengguna harus menekan Konfirmasi pada kartu. " +
				"Dari Sales Order: isi salesOrderId (nilai dan pelanggan diambil dari SO). Tanpa SO: isi customerId dan amount. " +
				"Selalu tanyakan apakah kena PPN. Invoice hanya berisi nilai total, bukan rincian barang.",
			InputSchema: map[string]any{"type": "object", "required": []string{"applyVat"}, "properties": map[string]any{
				"salesOrderId":    str("UUID Sales Order dari find_sales_orders"),
				"customerId":      str("UUID pelanggan dari find_customers (hanya tanpa SO)"),
				"amount":          num("Nilai sebelum diskon dan PPN (hanya tanpa SO)"),
				"applyVat":        map[string]any{"type": "boolean", "description": "true bila invoice ditambah PPN; tanyakan ke pengguna"},
				"discountPercent": num("Diskon persen (opsional, jangan bersamaan dengan discountAmount)"),
				"discountAmount":  num("Diskon nominal (opsional)"),
				"additionalCost":  num("Biaya tambahan (opsional)"),
				"invoiceDate":     str("Tanggal invoice YYYY-MM-DD (opsional, default hari ini)"),
				"dueDate":         str("Jatuh tempo YYYY-MM-DD (opsional, default mengikuti termin)"),
				"notes":           str("Catatan (opsional)"),
				"allowDuplicate":  map[string]any{"type": "boolean", "description": "true hanya jika pengguna secara eksplisit tetap ingin membuat invoice lagi untuk SO yang sudah ditagih"},
			}}, exec: proposeCreateInvoice},
	)
}

type soView struct {
	ID           string  `json:"id"`
	OrderNumber  string  `json:"orderNumber"`
	CustomerID   *string `json:"customerId,omitempty"`
	CustomerName string  `json:"customerName"`
	TotalAmount  float64 `json:"totalAmount"`
	Currency     string  `json:"currency"`
	Status       string  `json:"status"`
	PaymentTerm  string  `json:"paymentTerm,omitempty"`
	VATAmount    float64 `json:"vatAmount"`
	VATRate      float64 `json:"vatRate"`
	VATExempt    bool    `json:"vatExempt"`
	PricesHidden bool    `json:"pricesHidden,omitempty"`
}

type invoiceRef struct {
	InvoiceNumber string  `json:"invoiceNumber"`
	SalesOrderID  *string `json:"salesOrderId"`
	Status        string  `json:"status"`
}

// getAPI reads one endpoint as the caller and decodes its data.
func getAPI(ctx context.Context, env *toolEnv, path, what string, out any) error {
	res, err := callAPI(ctx, env.cl, "", "GET", path, nil)
	if err != nil {
		return err
	}
	if !res.ok() {
		return fmt.Errorf("%s ditolak (%d): %s", what, res.Status, res.Message)
	}
	if len(res.Data) == 0 {
		return nil
	}
	return json.Unmarshal(res.Data, out)
}

func findSalesOrders(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	q := argStr(args, "query")
	if q == "" {
		return nil, fmt.Errorf("query wajib diisi")
	}
	limit := 10
	if f, ok := args["limit"].(float64); ok && f >= 1 && f <= 20 {
		limit = int(f)
	}
	var out []soView
	err := getAPI(ctx, env, fmt.Sprintf("/sales/orders?search=%s&perPage=%d", url.QueryEscape(q), limit), "pencarian Sales Order", &out)
	return out, err
}

// existingInvoice returns the number of a live invoice already billing the order.
func existingInvoice(ctx context.Context, env *toolEnv, so soView) (string, error) {
	for page := 1; page <= invoiceMaxPages; page++ {
		var list []invoiceRef
		path := fmt.Sprintf("/sales/invoices?search=%s&perPage=%d&page=%d", url.QueryEscape(so.CustomerName), invoicePageSize, page)
		if err := getAPI(ctx, env, path, "pemeriksaan invoice yang sudah ada", &list); err != nil {
			return "", err
		}
		for _, inv := range list {
			s := strings.ToLower(inv.Status)
			if inv.SalesOrderID != nil && *inv.SalesOrderID == so.ID && s != "cancelled" && s != "rejected" {
				return inv.InvoiceNumber, nil
			}
		}
		if len(list) < invoicePageSize {
			return "", nil
		}
	}
	return "", fmt.Errorf("invoice pelanggan ini terlalu banyak untuk diperiksa; buat invoice dari menu Penjualan")
}

func argNum(a map[string]any, k string) float64 {
	f, _ := a[k].(float64)
	return f
}

func money(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	if frac != "00" {
		whole += "," + frac
	}
	if neg {
		whole = "-" + whole
	}
	return whole
}

// buildInvoicePlan resolves and validates a draft invoice. It only reads.
func buildInvoicePlan(ctx context.Context, env *toolEnv, args map[string]any) (plan, error) {
	var none plan
	applyVAT, ok := args["applyVat"].(bool)
	if !ok {
		return none, fmt.Errorf("applyVat wajib diisi; tanyakan ke pengguna apakah invoice kena PPN")
	}
	body := map[string]any{}
	var lines []previewLine
	var customerName, currency, term string
	var amount float64
	vat := financeApp.VATInput{Apply: applyVAT, OtherValueBase: true}

	if soID := argStr(args, "salesOrderId"); soID != "" {
		if _, err := uuid.Parse(soID); err != nil {
			return none, fmt.Errorf("salesOrderId bukan UUID valid; gunakan find_sales_orders")
		}
		if argNum(args, "amount") != 0 {
			return none, fmt.Errorf("amount tidak boleh diisi bila memakai Sales Order; nilainya diambil dari SO. Untuk tagihan sebagian, minta pengguna membuatnya dari menu Penjualan")
		}
		var so soView
		if err := getAPI(ctx, env, "/sales/orders/"+soID, "pembacaan Sales Order", &so); err != nil {
			return none, err
		}
		switch strings.ToLower(strings.TrimSpace(so.Status)) {
		case "draft", "revised", "pending_approval", "rejected", "cancelled":
			return none, fmt.Errorf("Sales Order %s belum disetujui (status: %s) sehingga belum bisa dibuatkan invoice", so.OrderNumber, so.Status)
		}
		if so.PricesHidden {
			return none, fmt.Errorf("peran pengguna tidak boleh melihat harga, sehingga invoice tidak bisa dibuat lewat asisten")
		}
		var terms []json.RawMessage
		if err := getAPI(ctx, env, "/sales/orders/"+soID+"/billing-schedule", "pembacaan jadwal termin", &terms); err != nil {
			return none, err
		}
		if len(terms) > 0 {
			return none, fmt.Errorf("Sales Order %s punya jadwal termin; invoicenya harus dibuat per termin dari halaman Sales Order", so.OrderNumber)
		}
		if dup, _ := args["allowDuplicate"].(bool); !dup {
			num, err := existingInvoice(ctx, env, so)
			if err != nil {
				return none, err
			}
			if num != "" {
				return none, fmt.Errorf("Sales Order %s sudah punya invoice %s. Tanyakan ke pengguna apakah tetap ingin membuat lagi; jika ya ulangi dengan allowDuplicate=true", so.OrderNumber, num)
			}
		}
		customerName, currency, term = so.CustomerName, so.Currency, so.PaymentTerm
		// Same rule the billing terms use, so PPN is never counted twice.
		dpp, orderPPN, _ := salesApp.OrderTax(&salesDomain.SalesOrder{
			TotalAmount: so.TotalAmount, VATAmount: so.VATAmount, VATRate: so.VATRate, VATExempt: so.VATExempt,
		})
		amount = dpp
		if orderPPN.Apply {
			if !applyVAT {
				return none, fmt.Errorf("Sales Order %s sudah memakai PPN; ulangi dengan applyVat=true. Invoice tanpa PPN harus dibuat dari menu Penjualan", so.OrderNumber)
			}
			vat = orderPPN
		}
		body["salesOrderId"] = so.ID
		if so.CustomerID != nil {
			body["customerId"] = *so.CustomerID
		}
		if so.VATExempt && applyVAT {
			return none, fmt.Errorf("Sales Order %s bebas PPN; ulangi dengan applyVat=false dan beri tahu pengguna", so.OrderNumber)
		}
		lines = append(lines, previewLine{Label: "Sales Order", After: so.OrderNumber})
	} else {
		id := argStr(args, "customerId")
		if id == "" {
			return none, fmt.Errorf("isi salesOrderId, atau customerId dan amount")
		}
		cur, err := getCustomer(ctx, env, id)
		if err != nil {
			return none, err
		}
		customerName, amount = cur.Name, argNum(args, "amount")
		body["customerId"] = cur.ID
	}

	calc, err := financeApp.ComputeInvoiceAmounts(financeApp.InvoiceAdjustmentInput{
		Subtotal: amount, DiscountPercent: argNum(args, "discountPercent"), DiscountAmount: argNum(args, "discountAmount"),
		AdditionalCost: argNum(args, "additionalCost"), VAT: vat,
	})
	if err != nil {
		return none, fmt.Errorf("nilai invoice tidak valid: %w", err)
	}
	body["customerName"], body["totalAmount"], body["applyVat"] = customerName, amount, applyVAT
	for _, k := range []string{"discountPercent", "discountAmount", "additionalCost"} {
		if v := argNum(args, k); v != 0 {
			body[k] = v
		}
	}
	if currency != "" {
		body["currency"] = currency
	}
	if applyVAT && !vat.OtherValueBase {
		body["vatRate"], body["vatOtherValueBase"] = vat.Rate, false
	}

	for _, k := range []string{"invoiceDate", "dueDate"} {
		if v := argStr(args, k); v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return none, fmt.Errorf("%s harus berformat YYYY-MM-DD", k)
			}
			body[k] = v
		}
	}
	notes := argStr(args, "notes")
	if err := lenOK("Catatan", notes, 500); err != nil {
		return none, err
	}
	if notes != "" {
		body["notes"] = notes
	}

	cur := currency
	if cur == "" {
		cur = "(mata uang pelanggan)"
	}
	lines = append([]previewLine{{Label: "Pelanggan", After: customerName}}, lines...)
	lines = append(lines, previewLine{Label: "Nilai", After: cur + " " + money(calc.Subtotal)})
	if calc.Discount != 0 {
		lines = append(lines, previewLine{Label: "Diskon", After: money(calc.Discount)})
	}
	if calc.AdditionalCost != 0 {
		lines = append(lines, previewLine{Label: "Biaya tambahan", After: money(calc.AdditionalCost)})
	}
	ppn := "Tidak dikenakan"
	if applyVAT {
		ppn = money(calc.VAT.Amount)
	}
	due := argStr(args, "dueDate")
	if due == "" {
		due = "Mengikuti termin"
		if term != "" {
			due += " (" + term + ")"
		}
	}
	date := argStr(args, "invoiceDate")
	if date == "" {
		date = "Hari ini"
	}
	lines = append(lines,
		previewLine{Label: "PPN", After: ppn},
		previewLine{Label: "Total", After: cur + " " + money(calc.Total)},
		previewLine{Label: "Tanggal", After: date},
		previewLine{Label: "Jatuh tempo", After: due},
	)
	if notes != "" {
		lines = append(lines, previewLine{Label: "Catatan", After: notes})
	}
	lines = append(lines, previewLine{Label: "Status", After: "Draft (belum diajukan/disetujui)"})

	return plan{
		Module: "sales", Action: "create", Risk: "normal",
		Summary: fmt.Sprintf("Buat draft invoice untuk %s, total %s %s", customerName, cur, money(calc.Total)),
		Lines:   lines, Method: "POST", Path: "/sales/invoices", Body: body,
		EntityTable: "sales_invoices", EntityLabel: customerName,
	}, nil
}

func proposeCreateInvoice(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	p, err := buildInvoicePlan(ctx, env, args)
	if err != nil {
		return nil, err
	}
	a, err := createPending(ctx, env, "propose_create_invoice", p)
	if err != nil {
		return nil, err
	}
	return proposalReply(a), nil
}
