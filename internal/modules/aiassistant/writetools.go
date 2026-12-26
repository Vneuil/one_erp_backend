package aiassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// chatOnlyTools need the caller's identity to call the REST API, so they are
// offered in chat but never through MCP.
var chatOnlyTools []tool

func init() {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	// Append, never assign: invoicetools.go registers its tools in an earlier init().
	chatOnlyTools = append(chatOnlyTools, []tool{
		{Name: "find_customers", Description: "Cari pelanggan berdasarkan nama/kode/telepon. Wajib dipakai untuk mendapatkan customerId sebelum mengubah atau menghapus pelanggan.",
			InputSchema: schema(map[string]any{"query": str("Kata kunci pencarian"), "limit": map[string]any{"type": "integer", "description": "Maks 20 (default 10)"}}),
			Annotations: readOnly, exec: findCustomers},
		{Name: "propose_create_customer", write: true,
			Description: "Usulkan pembuatan pelanggan baru. TIDAK langsung membuat data: pengguna harus menekan Konfirmasi pada kartu. Tanyakan dulu semua field wajib ke pengguna; jangan menebak.",
			InputSchema: map[string]any{"type": "object", "required": []string{"name", "customerType"}, "properties": map[string]any{
				"name": str("Nama pelanggan"), "customerType": map[string]any{"type": "string", "enum": []string{"B2B", "B2C"}, "description": "B2B = perusahaan, B2C = perorangan"},
				"email": str("Email"), "phone": str("Telepon"), "address": str("Alamat"), "city": str("Kota"),
				"contactPerson": str("Nama kontak (wajib untuk B2B)"), "contactPhone": str("Telepon kontak"),
				"allowDuplicate": map[string]any{"type": "boolean", "description": "true hanya jika pengguna secara eksplisit tetap ingin membuat meski nama sudah ada"},
			}}, exec: proposeCreateCustomer},
		{Name: "propose_update_customer", write: true,
			Description: "Usulkan perubahan data pelanggan yang sudah ada (cari customerId dengan find_customers). TIDAK langsung mengubah data; perlu konfirmasi pengguna. Hanya kirim field yang berubah.",
			InputSchema: map[string]any{"type": "object", "required": []string{"customerId"}, "properties": map[string]any{
				"customerId": str("UUID pelanggan dari find_customers"),
				"name":       str("Nama baru"), "email": str("Email baru"), "phone": str("Telepon baru"), "address": str("Alamat baru"),
				"city": str("Kota baru"), "contactPerson": str("Kontak baru"), "contactPhone": str("Telepon kontak baru"),
			}}, exec: proposeUpdateCustomer},
		{Name: "propose_delete_customer", write: true,
			Description: "Usulkan penghapusan pelanggan (cari customerId dengan find_customers). Berisiko tinggi: pengguna harus mengetik ulang kode pelanggan untuk mengonfirmasi. Tidak langsung menghapus.",
			InputSchema: map[string]any{"type": "object", "required": []string{"customerId"}, "properties": map[string]any{
				"customerId": str("UUID pelanggan dari find_customers"),
			}}, exec: proposeDeleteCustomer},
	}...)
}

func argStr(a map[string]any, k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

func lenOK(label, v string, max int) error {
	if len([]rune(v)) > max {
		return fmt.Errorf("%s terlalu panjang (maks %d karakter)", label, max)
	}
	return nil
}

type custView struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	CustomerType  string `json:"customerType"`
	Email         string `json:"email"`
	Phone         string `json:"phone"`
	Address       string `json:"address"`
	City          string `json:"city"`
	ContactPerson string `json:"contactPerson"`
	ContactPhone  string `json:"contactPhone"`
	Status        string `json:"status"`
}

func searchCustomers(ctx context.Context, env *toolEnv, q string, limit int) ([]custView, error) {
	res, err := callAPI(ctx, env.cl, "", "GET", fmt.Sprintf("/customers?search=%s&perPage=%d", url.QueryEscape(q), limit), nil)
	if err != nil {
		return nil, err
	}
	if !res.ok() {
		return nil, fmt.Errorf("pencarian pelanggan ditolak (%d): %s", res.Status, res.Message)
	}
	var out []custView
	if err := json.Unmarshal(res.Data, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func getCustomer(ctx context.Context, env *toolEnv, id string) (*custView, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, fmt.Errorf("customerId bukan UUID valid; gunakan find_customers")
	}
	res, err := callAPI(ctx, env.cl, "", "GET", "/customers/"+id, nil)
	if err != nil {
		return nil, err
	}
	if !res.ok() {
		return nil, fmt.Errorf("pelanggan tidak dapat dibaca (%d): %s", res.Status, res.Message)
	}
	var c custView
	if err := json.Unmarshal(res.Data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func findCustomers(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	q := argStr(args, "query")
	if q == "" {
		return nil, fmt.Errorf("query wajib diisi")
	}
	limit := 10
	if f, ok := args["limit"].(float64); ok && f >= 1 && f <= 20 {
		limit = int(f)
	}
	return searchCustomers(ctx, env, q, limit)
}

func proposeCreateCustomer(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	name, ctype := argStr(args, "name"), strings.ToUpper(argStr(args, "customerType"))
	if name == "" {
		return nil, fmt.Errorf("name wajib diisi; tanyakan ke pengguna")
	}
	if ctype != "B2B" && ctype != "B2C" {
		return nil, fmt.Errorf("customerType harus B2B atau B2C; tanyakan ke pengguna")
	}
	body := map[string]any{"name": name, "customerType": ctype}
	lines := []previewLine{{Label: "Nama", After: name}, {Label: "Tipe", After: ctype}}
	for _, f := range []struct{ key, label string }{
		{"email", "Email"}, {"phone", "Telepon"}, {"address", "Alamat"}, {"city", "Kota"},
		{"contactPerson", "Kontak"}, {"contactPhone", "Telepon kontak"},
	} {
		if v := argStr(args, f.key); v != "" {
			if err := lenOK(f.label, v, 255); err != nil {
				return nil, err
			}
			body[f.key] = v
			lines = append(lines, previewLine{Label: f.label, After: v})
		}
	}
	if err := lenOK("Nama", name, 255); err != nil {
		return nil, err
	}
	if ctype == "B2B" && argStr(args, "contactPerson") == "" {
		return nil, fmt.Errorf("pelanggan B2B wajib memiliki contactPerson; tanyakan ke pengguna")
	}
	// Server-enforced disambiguation: never silently create a likely duplicate.
	if dup, _ := args["allowDuplicate"].(bool); !dup {
		existing, err := searchCustomers(ctx, env, name, 5)
		if err != nil {
			return nil, err
		}
		for _, e := range existing {
			if strings.EqualFold(strings.TrimSpace(e.Name), name) {
				return nil, fmt.Errorf("pelanggan bernama %q sudah ada (kode %s). Tanyakan ke pengguna apakah tetap ingin membuat yang baru; jika ya ulangi dengan allowDuplicate=true", e.Name, e.Code)
			}
		}
	}
	a, err := createPending(ctx, env, "propose_create_customer", plan{
		Module: "customers", Action: "create", Risk: "normal",
		Summary: "Buat pelanggan baru: " + name,
		Lines:   lines, Method: "POST", Path: "/customers", Body: body,
		EntityTable: "customers", EntityLabel: name,
	})
	if err != nil {
		return nil, err
	}
	return proposalReply(a), nil
}

func proposeUpdateCustomer(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	cur, err := getCustomer(ctx, env, argStr(args, "customerId"))
	if err != nil {
		return nil, err
	}
	fields := []struct {
		key, label string
		old        string
	}{
		{"name", "Nama", cur.Name}, {"email", "Email", cur.Email}, {"phone", "Telepon", cur.Phone},
		{"address", "Alamat", cur.Address}, {"city", "Kota", cur.City},
		{"contactPerson", "Kontak", cur.ContactPerson}, {"contactPhone", "Telepon kontak", cur.ContactPhone},
	}
	body := map[string]any{}
	var lines []previewLine
	for _, f := range fields {
		raw, present := args[f.key]
		if !present {
			continue
		}
		v, _ := raw.(string)
		v = strings.TrimSpace(v)
		if v == f.old {
			continue
		}
		if f.key == "name" && v == "" {
			return nil, fmt.Errorf("nama tidak boleh dikosongkan")
		}
		if err := lenOK(f.label, v, 255); err != nil {
			return nil, err
		}
		body[f.key] = v
		lines = append(lines, previewLine{Label: f.label, Before: orDash(f.old), After: orDash(v)})
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("tidak ada perubahan: nilai yang diminta sama dengan data saat ini")
	}
	label := fmt.Sprintf("%s (%s)", cur.Name, cur.Code)
	a, err := createPending(ctx, env, "propose_update_customer", plan{
		Module: "customers", Action: "edit", Risk: "normal",
		Summary: "Ubah data pelanggan " + label,
		Lines:   lines, Method: "PUT", Path: "/customers/" + cur.ID, Body: body,
		EntityTable: "customers", EntityID: cur.ID, EntityLabel: label,
	})
	if err != nil {
		return nil, err
	}
	return proposalReply(a), nil
}

func proposeDeleteCustomer(ctx context.Context, env *toolEnv, args map[string]any) (any, error) {
	cur, err := getCustomer(ctx, env, argStr(args, "customerId"))
	if err != nil {
		return nil, err
	}
	label := fmt.Sprintf("%s (%s)", cur.Name, cur.Code)
	phrase := cur.Code
	if phrase == "" {
		phrase = cur.Name
	}
	a, err := createPending(ctx, env, "propose_delete_customer", plan{
		Module: "customers", Action: "delete", Risk: "high",
		Summary: "HAPUS pelanggan " + label,
		Lines: []previewLine{
			{Label: "Pelanggan", After: label}, {Label: "Telepon", After: orDash(cur.Phone)}, {Label: "Email", After: orDash(cur.Email)},
			{Label: "Peringatan", After: "Data pelanggan akan dihapus dan tidak muncul lagi di daftar."},
		},
		Method: "DELETE", Path: "/customers/" + cur.ID,
		EntityTable: "customers", EntityID: cur.ID, EntityLabel: label, ConfirmPhrase: phrase,
	})
	if err != nil {
		return nil, err
	}
	r := proposalReply(a)
	r["kodeKonfirmasi"] = "ditampilkan di kartu; pengguna harus mengetik ulang kode pelanggan"
	return r, nil
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
