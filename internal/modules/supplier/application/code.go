package application

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

// VendorTypes are the vendor categories Manna uses; the category is the prefix of
// the vendor code: PRD-00001, PCK-00001, ATK-00001. Other 2-4 letter categories
// are accepted but these are the listed defaults.
var VendorTypes = []VendorTypeInfo{
	{Code: "PRD", Label: "Produk / Bahan Baku"},
	{Code: "PCK", Label: "Kemasan (Packaging)"},
	{Code: "ATK", Label: "Alat Tulis Kantor"},
}

type VendorTypeInfo struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// vendorCodeDigits is the width of the running number: ATK-00001.
const vendorCodeDigits = 5

// legacyVendorCodePrefix was used by the old scheme (VD-PRD-001). Old codes stay
// valid and still count towards the running number, but new codes drop the prefix.
const legacyVendorCodePrefix = "VD-"

var vendorCodeRe = regexp.MustCompile(`^(?:VD-)?([A-Z]{2,4})-(\d{3,})$`)
var vendorTypeRe = regexp.MustCompile(`^[A-Z]{2,4}$`)

// Vendor group: manual grouping of new vs. existing vendors.
const (
	VendorGroupNew = "baru"
	VendorGroupOld = "lama"
)

// VendorGroups are the options of the vendor-group dropdown.
var VendorGroups = []VendorTypeInfo{
	{Code: VendorGroupNew, Label: "Vendor Baru"},
	{Code: VendorGroupOld, Label: "Vendor Lama"},
}

// normalizeVendorGroup validates the group; empty falls back to def.
func normalizeVendorGroup(g, def string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(g)) {
	case "":
		return def, nil
	case VendorGroupNew, "new", "vendor baru":
		return VendorGroupNew, nil
	case VendorGroupOld, "old", "vendor lama":
		return VendorGroupOld, nil
	}
	return "", apperrors.NewBadRequest("Grup vendor harus 'baru' atau 'lama'")
}

// normalizeVendorDate validates an optional YYYY-MM-DD date.
func normalizeVendorDate(label, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return "", apperrors.NewBadRequest(label + " harus berformat YYYY-MM-DD")
	}
	return v, nil
}

// normalizeVendorType uppercases and validates a vendor type; empty stays empty.
func normalizeVendorType(t string) (string, bool) {
	t = strings.ToUpper(strings.TrimSpace(t))
	if t == "" {
		return "", true
	}
	return t, vendorTypeRe.MatchString(t)
}

// vendorCodeType extracts the type from a well-formed <TYPE>-<seq> (or legacy VD-<TYPE>-<seq>) code.
func vendorCodeType(code string) (string, bool) {
	m := vendorCodeRe.FindStringSubmatch(code)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// nextVendorSeq returns the highest sequence among codes of the given type plus one.
func nextVendorSeq(vendorType string, existing []string) int {
	max := 0
	for _, c := range existing {
		m := vendorCodeRe.FindStringSubmatch(strings.ToUpper(c))
		if m == nil || m[1] != vendorType {
			continue
		}
		if n, err := strconv.Atoi(m[2]); err == nil && n > max {
			max = n
		}
	}
	return max + 1
}

func formatVendorCode(vendorType string, seq int) string {
	return fmt.Sprintf("%s-%0*d", vendorType, vendorCodeDigits, seq)
}
