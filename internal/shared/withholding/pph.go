package withholding

import (
	"math"
	"strings"
)

const (
	TypeNone            = ""
	TypePPh21Commission = "pph21_commission"
	TypePPh22           = "pph22"
	TypePPh23           = "pph23"
)

const (
	AccountPPh21Payable = "2210"
	AccountPPh22Payable = "2220"
	AccountPPh23Payable = "2230"
	AccountTaxFallback  = "2200"
)

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// NormalizeType normalises client-supplied PPh type aliases to canonical codes.
func NormalizeType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "pph21", "pph_21", "pph 21", "pph21_commission", "pph21_komisi":
		return TypePPh21Commission
	case "pph22", "pph_22", "pph 22":
		return TypePPh22
	case "pph23", "pph_23", "pph 23":
		return TypePPh23
	default:
		return TypeNone
	}
}

// Label returns a human-readable Indonesian label for a PPh type code.
func Label(pphType string) string {
	switch NormalizeType(pphType) {
	case TypePPh21Commission:
		return "PPh 21 (Komisi: Total ÷ 2 × 5%)"
	case TypePPh22:
		return "PPh 22"
	case TypePPh23:
		return "PPh 23"
	default:
		return "Tanpa PPh"
	}
}

// DefaultRate returns the default withholding percentage rate for a PPh type.
func DefaultRate(pphType string) float64 {
	switch NormalizeType(pphType) {
	case TypePPh21Commission:
		return 5
	case TypePPh22:
		return 1.5
	case TypePPh23:
		return 2
	default:
		return 0
	}
}

// AccountCode returns the COA liability account code for a PPh type.
func AccountCode(pphType string) string {
	switch NormalizeType(pphType) {
	case TypePPh21Commission:
		return AccountPPh21Payable
	case TypePPh22:
		return AccountPPh22Payable
	case TypePPh23:
		return AccountPPh23Payable
	default:
		return AccountTaxFallback
	}
}

// Calculate computes (taxBase, usedRate, withholdingAmount) for the given PPh type.
//
// For pph21_commission, per UAT Sprint 3 (S3-07):
//   base = Total Invoice / 2
//   amount = base * rate% (default rate = 5%, effective 2.5% of Total Invoice)
//
// For pph22 and pph23:
//   base = taxBase (falls back to totalInvoice when taxBase <= 0)
//   amount = base * rate% (default 1.5% for PPh 22, 2% for PPh 23)
func Calculate(pphType string, totalInvoice, taxBase, rate float64) (base, usedRate, amount float64) {
	t := NormalizeType(pphType)
	if t == TypeNone {
		return 0, 0, 0
	}
	if rate <= 0 {
		rate = DefaultRate(t)
	}
	switch t {
	case TypePPh21Commission:
		if totalInvoice <= 0 {
			return 0, rate, 0
		}
		base = round2(totalInvoice / 2)
		amount = round2(base * rate / 100)
		return base, rate, amount
	case TypePPh22, TypePPh23:
		b := taxBase
		if b <= 0 {
			b = totalInvoice
		}
		if b <= 0 {
			return 0, rate, 0
		}
		base = round2(b)
		amount = round2(base * rate / 100)
		return base, rate, amount
	default:
		return 0, 0, 0
	}
}
