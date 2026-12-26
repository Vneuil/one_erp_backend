package application

import (
	"github.com/google/uuid"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/divinecoid/one-backend/internal/modules/customer/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

const (
	CustomerTypeB2B  = "B2B"     // perusahaan
	CustomerTypeB2C  = "B2C"     // perorangan
	CustomerTypeBoth = "B2B&B2C" // campuran: membeli sebagai perusahaan dan perorangan
)

// CustomerTypes are the selectable options of the Tipe Pelanggan dropdown.
var CustomerTypes = []CustomerTypeInfo{
	{Value: CustomerTypeB2B, Label: "B2B (Perusahaan)", CodePrefix: "B2B"},
	{Value: CustomerTypeB2C, Label: "B2C (Perorangan)", CodePrefix: "B2C"},
	{Value: CustomerTypeBoth, Label: "B2B & B2C (Campuran)", CodePrefix: customerCodePrefixBoth},
}

type CustomerTypeInfo struct {
	Value      string `json:"value"`
	Label      string `json:"label"`
	CodePrefix string `json:"codePrefix"`
}

// customerCodePrefixBoth is the code prefix of the mixed type: an "&" does not
// belong in a code, so B2B&B2C customers are numbered MIX-0001.
// customerCodePrefixLegacyBoth is the earlier prefix of that type; codes already
// issued keep it and still count towards the running number.
const (
	customerCodePrefixBoth       = "MIX"
	customerCodePrefixLegacyBoth = "B2BC"
)

// customerCodeDigits is the width of the running number: B2B-0001.
const customerCodeDigits = 4

var customerCodeRe = regexp.MustCompile(`^(MIX|B2BC|B2B|B2C)-(\d{4,})$`)

// customerCodePrefix maps a customer type onto the prefix of its code.
func customerCodePrefix(ctype string) string {
	if ctype == CustomerTypeBoth {
		return customerCodePrefixBoth
	}
	return ctype
}

// customerTypeFromPrefix is the inverse of customerCodePrefix.
func customerTypeFromPrefix(prefix string) string {
	if prefix == customerCodePrefixBoth || prefix == customerCodePrefixLegacyBoth {
		return CustomerTypeBoth
	}
	return prefix
}

// normalizeCustomerType validates the chosen type; an empty value defaults to B2B.
// It accepts "B2B&B2C" with or without spaces / "dan" spellings of the mixed type.
func normalizeCustomerType(t string) (string, error) {
	t = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(t), " ", ""))
	switch t {
	case "":
		return CustomerTypeB2B, nil
	case CustomerTypeB2B, CustomerTypeB2C, CustomerTypeBoth:
		return t, nil
	case "MIX", "B2BC", "B2B/B2C", "B2B+B2C", "B2B&C":
		return CustomerTypeBoth, nil
	}
	return "", apperrors.NewBadRequest("Tipe pelanggan harus B2B, B2C, atau B2B&B2C")
}

// validateB2BContact: a customer that buys as a company (B2B or mixed) needs a
// contact person and at least one phone channel.
func validateB2BContact(ctype, person, phone, mobile, wa string) error {
	if ctype != CustomerTypeB2B && ctype != CustomerTypeBoth {
		return nil
	}
	if strings.TrimSpace(person) == "" {
		return apperrors.NewBadRequest("B2B customers require a Contact Person name")
	}
	if strings.TrimSpace(phone) == "" && strings.TrimSpace(mobile) == "" && strings.TrimSpace(wa) == "" {
		return apperrors.NewBadRequest("B2B customers require at least one of phone, mobile or WhatsApp")
	}
	return nil
}

func nextCustomerSeq(ctype string, existing []string) int {
	max := 0
	for _, c := range existing {
		m := customerCodeRe.FindStringSubmatch(strings.ToUpper(c))
		if m == nil || customerTypeFromPrefix(m[1]) != ctype {
			continue
		}
		if n, err := strconv.Atoi(m[2]); err == nil && n > max {
			max = n
		}
	}
	return max + 1
}

func formatCustomerCode(ctype string, seq int) string {
	return fmt.Sprintf("%s-%0*d", customerCodePrefix(ctype), customerCodeDigits, seq)
}

func normalizeStatus(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "active":
		return "Active", nil
	case "inactive":
		return "Inactive", nil
	}
	return "", apperrors.NewBadRequest("Status must be Active or Inactive")
}

// defaultCity falls back to Semarang when no city is given.
func defaultCity(c string) string {
	if c = strings.TrimSpace(c); c != "" {
		return c
	}
	return "Semarang"
}

// cityOrDefault keeps the Semarang fallback only for customers without a country;
// a customer from another country is never silently placed in Semarang.
func cityOrDefault(c string, countryID *uuid.UUID) string {
	if strings.TrimSpace(c) == "" && countryID != nil {
		return ""
	}
	return defaultCity(c)
}

func toAddressEntities(in []AddressDTO) []domain.CustomerAddress {
	out := make([]domain.CustomerAddress, 0, len(in))
	hasDefault := false
	for _, a := range in {
		if strings.TrimSpace(a.Address) == "" {
			continue
		}
		e := domain.CustomerAddress{
			Label: strings.TrimSpace(a.Label), RecipientName: a.RecipientName, Phone: a.Phone,
			Address: strings.TrimSpace(a.Address), City: a.City, Province: a.Province, PostalCode: a.PostalCode,
			ShipToParty: strings.TrimSpace(a.ShipToParty), CountryID: a.CountryID, CountryName: strings.TrimSpace(a.CountryName),
			IsDefault: a.IsDefault && !hasDefault,
		}
		hasDefault = hasDefault || e.IsDefault
		out = append(out, e)
	}
	if len(out) > 0 && !hasDefault {
		out[0].IsDefault = true
	}
	return out
}
