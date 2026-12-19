package application

import (
	"fmt"
	"math"
	"strings"

	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

// receiptTolerancePct is the allowed over/under delivery, in percent of the
// ordered quantity, for lines ordered in a unit other than the product's base
// unit (e.g. VCO ordered in Jerigen, weighed in Kg). Lines ordered in the base
// unit keep the strict check.
const receiptTolerancePct = 5.0

// lineFactor returns how many base units one order unit is worth. Missing or
// non-positive values mean "same as base unit".
func lineFactor(f float64) float64 {
	if f <= 0 {
		return 1
	}
	return f
}

// normalizeLineUnit validates a line's order unit. A blank unit means the
// product's base unit (factor 1); a named unit needs a positive factor.
func normalizeLineUnit(unit string, factor float64) (string, float64, error) {
	unit = strings.TrimSpace(unit)
	if unit == "" {
		return "", 1, nil
	}
	if len(unit) > 20 {
		return "", 0, apperrors.NewBadRequest("Unit name is too long (max 20 characters)")
	}
	if factor <= 0 {
		return "", 0, apperrors.NewBadRequest(fmt.Sprintf("Unit %q needs a conversion factor greater than zero (value of 1 %s in the product's base unit)", unit, unit))
	}
	return unit, factor, nil
}

// isConvertedLine reports whether a line is ordered in a non-base unit.
func isConvertedLine(factor float64) bool {
	return math.Abs(lineFactor(factor)-1) > 1e-9
}

// receiptLimit is the largest total received quantity (in order units) a PO
// line accepts without an override reason.
func receiptLimit(ordered, factor float64) float64 {
	if isConvertedLine(factor) {
		return ordered * (1 + receiptTolerancePct/100)
	}
	return ordered
}

// receiptFulfilled reports whether received (order units) closes the line.
func receiptFulfilled(ordered, received, factor float64) bool {
	if isConvertedLine(factor) {
		return received >= ordered*(1-receiptTolerancePct/100)-1e-9
	}
	return received >= ordered
}
