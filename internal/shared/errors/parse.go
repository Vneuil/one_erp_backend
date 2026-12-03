package errors

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
)

// ParseBodyError logs the underlying request body parse failure and translates
// technical Go/JSON/UUID unmarshal errors into a user-friendly Bahasa Indonesia
// BadRequest AppError without exposing Go struct or field type details.
func ParseBodyError(err error) *AppError {
	if err == nil {
		return NewBadRequest("Format data yang dikirim tidak valid. Silakan periksa kembali isian formulir Anda.")
	}

	slog.Warn("invalid request body", "error", err)

	var unmarshalErr *json.UnmarshalTypeError
	if errors.As(err, &unmarshalErr) {
		field := strings.ToLower(unmarshalErr.Field)
		if idx := strings.LastIndex(field, "."); idx >= 0 {
			field = field[idx+1:]
		}

		switch field {
		case "unitpcs", "quantitypcs", "quantity", "qty", "jumlah":
			return NewBadRequest("Format jumlah unit tidak valid. Pastikan diisi dengan angka yang benar.")
		}

		if unmarshalErr.Type != nil {
			kind := unmarshalErr.Type.Kind()
			switch kind {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
				reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
				reflect.Float32, reflect.Float64:
				return NewBadRequest("Format angka tidak valid. Pastikan kolom angka diisi dengan angka yang benar.")
			}
			if strings.Contains(unmarshalErr.Type.String(), "UUID") {
				return NewBadRequest("Format pilihan data tidak valid. Silakan pilih ulang dari daftar.")
			}
		}

		return NewBadRequest("Format data yang dikirim tidak sesuai. Silakan periksa kembali isian formulir Anda.")
	}

	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return NewBadRequest("Data yang dikirim tidak lengkap atau formatnya tidak valid. Silakan coba lagi.")
	}

	if strings.Contains(strings.ToLower(err.Error()), "invalid uuid") {
		return NewBadRequest("Format data referensi tidak valid. Silakan pilih ulang data yang sesuai.")
	}

	return NewBadRequest("Format data yang dikirim tidak valid. Silakan periksa kembali isian formulir Anda.")
}
