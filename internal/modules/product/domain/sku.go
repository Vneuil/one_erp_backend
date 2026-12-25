package domain

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Item types ("Kategori 2"): what a product is in the production chain. The
// 2-letter code is the middle part of the product code.
const (
	ItemTypeRawMaterial = "BM" // Bahan Mentah
	ItemTypeSemiFinish  = "SJ" // Setengah Jadi
	ItemTypeFinished    = "BJ" // Barang Jadi
	ItemTypeAuxiliary   = "BP" // Bahan Penolong
	ItemTypePackaging   = "KM" // Kemasan
)

// ItemType is one option of the former fixed Kategori 2.
type ItemType struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

var ItemTypes = []ItemType{
	{ItemTypeRawMaterial, "Bahan Mentah"},
	{ItemTypeSemiFinish, "Setengah Jadi"},
	{ItemTypeFinished, "Barang Jadi"},
	{ItemTypeAuxiliary, "Bahan Penolong"},
	{ItemTypePackaging, "Kemasan"},
}

// NormalizeItemType accepts a code ("SJ") or a label ("Setengah Jadi") and returns the code.
func NormalizeItemType(v string) (string, bool) {
	v = strings.ToUpper(strings.TrimSpace(v))
	for _, t := range ItemTypes {
		if v == t.Code || v == strings.ToUpper(t.Label) {
			return t.Code, true
		}
	}
	return "", false
}

// ItemTypeLabel returns the display label for a code ("" when unknown).
func ItemTypeLabel(code string) string {
	for _, t := range ItemTypes {
		if t.Code == code {
			return t.Label
		}
	}
	return ""
}

// SKUDigits is the width of the running number: GS-SJ-20261221-00001.
const SKUDigits = 5

// SKUPrefix builds "<KATEGORI>-<KATEGORI2>-<yyyymmdd>" (the part before the running
// number). The Kategori 2 part is left out for a category without sub categories.
func SKUPrefix(categoryCode, subCategoryCode string, at time.Time) string {
	if subCategoryCode != "" {
		categoryCode += "-" + subCategoryCode
	}
	return fmt.Sprintf("%s-%s", categoryCode, at.Format("20060102"))
}

// NextSKU returns prefix + "-" + the next 5-digit number after the highest one
// already used under that prefix.
func NextSKU(prefix string, existing []string) string {
	re := regexp.MustCompile("^" + regexp.QuoteMeta(strings.ToUpper(prefix)) + `-(\d+)$`)
	max := 0
	for _, s := range existing {
		if m := re.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(s))); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > max {
				max = n
			}
		}
	}
	return fmt.Sprintf("%s-%0*d", prefix, SKUDigits, max+1)
}

var categoryCodeRe = regexp.MustCompile(`^[A-Z0-9]{1,5}$`)

// NormalizeCategoryCode uppercases and validates a category code (1-5 letters/digits).
func NormalizeCategoryCode(c string) (string, bool) {
	c = strings.ToUpper(strings.TrimSpace(c))
	return c, categoryCodeRe.MatchString(c)
}

// DeriveCategoryCode builds a code from a category name for categories that have
// none yet: the initials of the words ("Raw Material" -> "RM"), or the first
// three letters of a single word ("Electronics" -> "ELE").
func DeriveCategoryCode(name string) string {
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool {
		return !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9')
	}) {
		words = append(words, w)
	}
	switch {
	case len(words) == 0:
		return "XX"
	case len(words) == 1:
		w := words[0]
		if len(w) > 3 {
			w = w[:3]
		}
		return w
	}
	code := ""
	for _, w := range words {
		code += w[:1]
		if len(code) == 5 {
			break
		}
	}
	return code
}
