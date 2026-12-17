// Package taxid normalises and validates Indonesian taxpayer identifiers.
package taxid

import (
	"strings"

	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

// Digits strips everything but digits, so "01.234.567.8-901.000" and
// "012345678901000" are the same NPWP.
func Digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NPWP returns the digits of an NPWP and validates that it only contains digits
// and formatting separators ('.', '-', ' ') and has 15 digits (old format) or
// 16 digits (new format). Empty input is allowed and returns "".
func NPWP(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' && r != '-' && r != ' ' {
			return "", apperrors.NewBadRequest("NPWP hanya boleh berisi angka dan pemisah titik/strip/spasi")
		}
	}
	d := Digits(s)
	if len(d) != 15 && len(d) != 16 {
		return "", apperrors.NewBadRequest("NPWP harus terdiri dari 15 digit (format lama) atau 16 digit (format baru/NIK)")
	}
	return d, nil
}

// NIK returns the digits of a NIK and validates that it only contains digits and
// separators ('-', ' ') and has 16 digits. Empty input is allowed and returns "".
func NIK(s string) (string, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '-' && r != ' ' {
			return "", apperrors.NewBadRequest("NIK hanya boleh berisi angka dan pemisah spasi/strip")
		}
	}
	d := Digits(s)
	if len(d) != 16 {
		return "", apperrors.NewBadRequest("NIK harus terdiri dari 16 digit angka")
	}
	return d, nil
}

// NPWP16 strips formatting and pads a 15-digit NPWP with a leading 0 to the
// 16-digit form used by Coretax; 16-digit input is returned as digits.
func NPWP16(d string) string {
	d = Digits(d)
	if len(d) == 15 {
		return "0" + d
	}
	return d
}
