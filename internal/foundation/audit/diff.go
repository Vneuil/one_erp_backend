package audit

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxStringLen      = 1000
	MaxSnapshotFields = 30
	RedactedValue     = "[REDACTED]"
	RedactedChanged   = "[REDACTED (diubah)]"
)

// IgnoredTables are internal/log/notification tables excluded from audit capture
// to prevent noise and infinite loops.
var IgnoredTables = map[string]bool{
	"activity_logs":                  true,
	"data_change_notification_rules": true,
	"hrops_notifications":            true,
	"doc_sequences":                  true,
	"document_sequences":             true,
	"schema_migrations":              true,
	"tenant_databases":               true,
	"platform_subscriptions":         true,
	// Todos can be private to their owner; no before/after snapshots.
	"todos":                    true,
	"todo_comments":            true,
	"todo_comment_attachments": true,
	"todo_revisions":           true,
}

// IgnoredDiffFields are timestamp columns ignored when computing UPDATE diffs.
var IgnoredDiffFields = map[string]bool{
	"updated_at": true,
	"created_at": true,
	"deleted_at": true,
}

// IgnoredSnapshotFields are housekeeping columns omitted from CREATE/DELETE field summaries.
var IgnoredSnapshotFields = map[string]bool{
	"id":         true,
	"tenant_id":  true,
	"company_id": true,
	"created_at": true,
	"updated_at": true,
	"deleted_at": true,
}

var sensitiveExact = map[string]bool{
	"password":       true,
	"password_hash":  true,
	"secret":         true,
	"token":          true,
	"access_token":   true,
	"refresh_token":  true,
	"api_key":        true,
	"private_key":    true,
	"credential":     true,
	"credentials":    true,
	"client_secret":  true,
	"webhook_secret": true,
	"otp":            true,
}

var fieldLabels = map[string]string{
	"status":          "Status",
	"total_amount":    "Total",
	"base_amount":     "Total Dasar",
	"subtotal":        "Subtotal",
	"tax_amount":      "Pajak",
	"discount_amount": "Diskon",
	"unit_price":      "Harga Satuan",
	"price":           "Harga",
	"cost":            "Biaya",
	"amount":          "Nominal",
	"quantity":        "Jumlah",
	"qty":             "Jumlah",
	"name":            "Nama",
	"title":           "Judul",
	"email":           "Email",
	"phone":           "Telepon",
	"address":         "Alamat",
	"is_active":       "Status Aktif",
	"notes":           "Catatan",
	"description":     "Deskripsi",
	"code":            "Kode",
	"sku":             "SKU",
	"category":        "Kategori",
	"currency":        "Mata Uang",
	"payment_status":  "Status Pembayaran",
	"payment_term":    "Termin",
	"order_number":    "No. Order",
	"order_date":      "Tanggal Order",
	"invoice_number":  "No. Invoice",
	"due_date":        "Jatuh Tempo",
	"role":            "Role",
	"role_id":         "Role ID",
	"department":      "Departemen",
	"position":        "Jabatan",
	"basic_salary":    "Gaji Pokok",
	"net_salary":      "Gaji Bersih",
	"nip":             "NIP",
	"npwp":            "NPWP",
	"tax_id":          "NPWP / Tax ID",
	"document_status": "Status Dokumen",
	"approval_status": "Status Approval",
	"warehouse_id":    "Gudang ID",
	"product_id":      "Produk ID",
	"customer_id":     "Pelanggan ID",
	"supplier_id":     "Vendor ID",
	"employee_id":     "Karyawan ID",
	"batch_number":    "No. Batch",
	"lot_number":      "No. Lot",
	"approved_by":     "Disetujui Oleh",
	"rejected_by":     "Ditolak Oleh",
	"posted_by":       "Diposting Oleh",
	"verified_by":     "Diverifikasi Oleh",
	"created_by":      "Dibuat Oleh",
	"updated_by":      "Diubah Oleh",
	"start_date":      "Tanggal Mulai",
	"end_date":        "Tanggal Selesai",
	"join_date":       "Tanggal Bergabung",
	"bank_name":       "Nama Bank",
	"account_number":  "No. Rekening",
}

var recordLabelKeys = []string{
	"order_number",
	"invoice_number",
	"pr_number",
	"po_number",
	"so_number",
	"quotation_number",
	"quote_number",
	"delivery_number",
	"do_number",
	"return_number",
	"grn_number",
	"journal_number",
	"voucher_number",
	"transfer_number",
	"note_number",
	"opname_number",
	"doc_number",
	"document_number",
	"asset_code",
	"asset_number",
	"batch_number",
	"lot_number",
	"wo_number",
	"production_number",
	"requisition_number",
	"report_number",
	"coa_number",
	"inspection_number",
	"ticket_number",
	"contract_number",
	"letter_number",
	"receipt_number",
	"transaction_number",
	"wave_number",
	"shipment_number",
	"serial_number",
	"serial",
	"number",
	"code",
	"sku",
	"nip",
	"employee_name",
	"full_name",
	"guest_name",
	"visitor_name",
	"candidate_name",
	"name",
	"title",
	"subject",
	"email",
	"buyer_name",
	"customer_name",
	"supplier_name",
}

// IsIgnoredTable reports whether table should be skipped by the audit plugin.
func IsIgnoredTable(table string) bool {
	clean := strings.ToLower(strings.TrimSpace(table))
	// Strip schema prefix if present (e.g. "public.products" -> "products").
	if idx := strings.LastIndex(clean, "."); idx >= 0 {
		clean = clean[idx+1:]
	}
	clean = strings.Trim(clean, `"`)
	return IgnoredTables[clean]
}

// IsSensitiveField reports whether field contains secret/credential material
// that must be redacted before storage or display.
func IsSensitiveField(field string) bool {
	f := strings.ToLower(strings.TrimSpace(field))
	if f == "" {
		return false
	}
	if sensitiveExact[f] {
		return true
	}
	for _, kw := range []string{"password", "secret", "private_key", "api_key", "access_token", "refresh_token"} {
		if strings.Contains(f, kw) {
			return true
		}
	}
	if strings.HasSuffix(f, "_token") || strings.HasSuffix(f, "_otp") || strings.HasPrefix(f, "otp_") {
		return true
	}
	return false
}

// NormalizeValue converts driver-specific values into JSON-friendly primitives.
func NormalizeValue(v any) any {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case time.Time:
		if x.IsZero() {
			return nil
		}
		return x.UTC().Format(time.RFC3339)
	case *time.Time:
		if x == nil || x.IsZero() {
			return nil
		}
		return x.UTC().Format(time.RFC3339)
	case []byte:
		if len(x) == 0 {
			return ""
		}
		if !utf8.Valid(x) {
			return fmt.Sprintf("[binary %d bytes]", len(x))
		}
		return truncateString(string(x))
	case string:
		return truncateString(x)
	case fmt.Stringer:
		return truncateString(x.String())
	case json.Number:
		return x.String()
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Ptr {
			if rv.IsNil() {
				return nil
			}
			return NormalizeValue(rv.Elem().Interface())
		}
		return v
	}
}

func truncateString(s string) string {
	runes := []rune(s)
	if len(runes) <= MaxStringLen {
		return s
	}
	return string(runes[:MaxStringLen]) + "... [truncated]"
}

// RedactAndNormalizeMap returns a shallow-cloned map with normalized values
// and sensitive fields redacted.
func RedactAndNormalizeMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		if IsSensitiveField(k) {
			if isEmptyValue(v) {
				out[k] = nil
			} else {
				out[k] = RedactedValue
			}
			continue
		}
		out[k] = NormalizeValue(v)
	}
	return out
}

func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case string:
		return x == ""
	case []byte:
		return len(x) == 0
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr && rv.IsNil() {
		return true
	}
	return false
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int8:
		return float64(x), true
	case int16:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint:
		return float64(x), true
	case uint8:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

// ValuesEqual compares two normalized values with tolerance for nil/empty string
// equivalence and numeric formatting differences (e.g. "15000.00" vs 15000).
func ValuesEqual(a, b any) bool {
	na := NormalizeValue(a)
	nb := NormalizeValue(b)

	// Treat nil and empty string as equivalent to prevent noisy diffs.
	if isEmptyValue(na) && isEmptyValue(nb) {
		return true
	}
	if na == nil || nb == nil {
		return false
	}

	// Bool equality.
	ba, oka := na.(bool)
	bb, okb := nb.(bool)
	if oka && okb {
		return ba == bb
	}

	// Numeric equality (handles Postgres decimal strings like "15000.00" vs float64(15000)).
	fa, okfa := toFloat64(na)
	fb, okfb := toFloat64(nb)
	if okfa && okfb {
		// Guard against accidentally comparing leading-zero identifier strings like "0123" vs "123".
		sa, isSA := na.(string)
		sb, isSB := nb.(string)
		if isSA && isSB && (hasLeadingZeroInt(sa) || hasLeadingZeroInt(sb)) {
			return sa == sb
		}
		return math.Abs(fa-fb) < 1e-9
	}

	// String equality fallback.
	if sa, ok := na.(string); ok {
		if sb, ok2 := nb.(string); ok2 {
			return sa == sb
		}
	}

	return reflect.DeepEqual(na, nb)
}

func hasLeadingZeroInt(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) > 1 && s[0] == '0' && s[1] >= '0' && s[1] <= '9'
}

// HumanizeFieldLabel converts a snake_case column name into a readable label.
func HumanizeFieldLabel(field string) string {
	clean := strings.ToLower(strings.TrimSpace(field))
	if lbl, ok := fieldLabels[clean]; ok {
		return lbl
	}
	if clean == "" {
		return field
	}
	parts := strings.Split(clean, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		switch p {
		case "id", "sku", "nip", "npwp", "po", "so", "grn", "qc", "qa", "ppn", "pph", "top", "coa", "uom", "bbm", "ip", "url":
			parts[i] = strings.ToUpper(p)
		default:
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// ComputeDiff compares raw before/after row maps and returns a deterministic
// slice of field-level changes with sensitive values redacted.
func ComputeDiff(before, after map[string]any) []FieldChange {
	keySet := make(map[string]struct{}, len(before)+len(after))
	for k := range before {
		keySet[k] = struct{}{}
	}
	for k := range after {
		keySet[k] = struct{}{}
	}

	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		if IgnoredDiffFields[strings.ToLower(k)] {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var changes []FieldChange
	for _, k := range keys {
		oldRaw := before[k]
		newRaw := after[k]
		if ValuesEqual(oldRaw, newRaw) {
			continue
		}
		if IsSensitiveField(k) {
			changes = append(changes, FieldChange{
				Field:    k,
				Label:    HumanizeFieldLabel(k),
				OldValue: RedactedValue,
				NewValue: RedactedChanged,
			})
			continue
		}
		changes = append(changes, FieldChange{
			Field:    k,
			Label:    HumanizeFieldLabel(k),
			OldValue: NormalizeValue(oldRaw),
			NewValue: NormalizeValue(newRaw),
		})
	}
	return changes
}

// BuildCreateChanges builds a capped list of meaningful fields for a CREATE event.
func BuildCreateChanges(after map[string]any) []FieldChange {
	return buildSnapshotChanges(after, false)
}

// BuildDeleteChanges builds a capped list of meaningful fields for a DELETE event.
func BuildDeleteChanges(before map[string]any) []FieldChange {
	return buildSnapshotChanges(before, true)
}

func buildSnapshotChanges(row map[string]any, isDelete bool) []FieldChange {
	if len(row) == 0 {
		return nil
	}
	keys := make([]string, 0, len(row))
	for k := range row {
		if IgnoredSnapshotFields[strings.ToLower(k)] {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var changes []FieldChange
	for _, k := range keys {
		if len(changes) >= MaxSnapshotFields {
			break
		}
		raw := row[k]
		if isEmptyValue(raw) {
			continue
		}
		var val any
		if IsSensitiveField(k) {
			val = RedactedValue
		} else {
			val = NormalizeValue(raw)
		}
		if isDelete {
			changes = append(changes, FieldChange{
				Field:    k,
				Label:    HumanizeFieldLabel(k),
				OldValue: val,
				NewValue: nil,
			})
		} else {
			changes = append(changes, FieldChange{
				Field:    k,
				Label:    HumanizeFieldLabel(k),
				OldValue: nil,
				NewValue: val,
			})
		}
	}
	return changes
}

// ExtractRecordLabel picks a human-readable identifier from a row map.
func ExtractRecordLabel(row map[string]any) string {
	for _, k := range recordLabelKeys {
		if v, ok := row[k]; ok && !isEmptyValue(v) {
			s := strings.TrimSpace(fmt.Sprintf("%v", NormalizeValue(v)))
			if s != "" && s != "<nil>" {
				return s
			}
		}
	}
	if v, ok := row["id"]; ok && !isEmptyValue(v) {
		return strings.TrimSpace(fmt.Sprintf("%v", NormalizeValue(v)))
	}
	return ""
}

// FormatValueShort renders a field value compactly for notification/summary text.
func FormatValueShort(v any) string {
	if isEmptyValue(v) {
		return "-"
	}
	s := fmt.Sprintf("%v", v)
	runes := []rune(s)
	if len(runes) > 40 {
		return string(runes[:40]) + "…"
	}
	return s
}

// ActionLabelID returns the Indonesian verb label for an audit action.
func ActionLabelID(action string) string {
	switch strings.ToUpper(strings.TrimSpace(action)) {
	case ActionCreate:
		return "Tambah"
	case ActionRead:
		return "Baca"
	case ActionUpdate:
		return "Ubah"
	case ActionDelete:
		return "Hapus"
	case ActionAuth:
		return "Autentikasi"
	default:
		return "Perubahan"
	}
}

// FormatChangesSummary builds a concise Indonesian description of a ChangeEvent.
func FormatChangesSummary(action, table, label string, changes []FieldChange) string {
	prefix := ActionLabelID(action)
	target := table
	if label != "" && label != table {
		target = fmt.Sprintf("%s (%s)", table, label)
	}

	switch strings.ToUpper(strings.TrimSpace(action)) {
	case ActionUpdate:
		if len(changes) == 0 {
			return fmt.Sprintf("%s %s", prefix, target)
		}
		first := changes[0]
		detail := fmt.Sprintf("%s %s → %s", first.Label, FormatValueShort(first.OldValue), FormatValueShort(first.NewValue))
		if len(changes) > 1 {
			return fmt.Sprintf("%s %s: %s (+%d field)", prefix, target, detail, len(changes)-1)
		}
		return fmt.Sprintf("%s %s: %s", prefix, target, detail)
	case ActionCreate:
		if len(changes) > 0 {
			return fmt.Sprintf("%s %s (%d field)", prefix, target, len(changes))
		}
		return fmt.Sprintf("%s %s", prefix, target)
	case ActionDelete:
		if len(changes) > 0 {
			return fmt.Sprintf("%s %s (%d field tersimpan)", prefix, target, len(changes))
		}
		return fmt.Sprintf("%s %s", prefix, target)
	default:
		return fmt.Sprintf("%s %s", prefix, target)
	}
}
