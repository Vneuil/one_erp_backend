package errors_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

func TestAppErrorConstructors(t *testing.T) {
	t.Run("BadRequest", func(t *testing.T) {
		err := apperrors.NewBadRequest("invalid input", map[string]string{"field": "required"})
		if err.StatusCode != http.StatusBadRequest {
			t.Errorf("expected status %d, got %d", http.StatusBadRequest, err.StatusCode)
		}
		if err.ErrorCode != "BAD_REQUEST" {
			t.Errorf("expected code BAD_REQUEST, got %s", err.ErrorCode)
		}
	})

	t.Run("NotFound", func(t *testing.T) {
		err := apperrors.NewNotFound("item not found")
		if err.StatusCode != http.StatusNotFound {
			t.Errorf("expected status %d, got %d", http.StatusNotFound, err.StatusCode)
		}
		if err.ErrorCode != "NOT_FOUND" {
			t.Errorf("expected code NOT_FOUND, got %s", err.ErrorCode)
		}
	})

	t.Run("Conflict", func(t *testing.T) {
		err := apperrors.NewConflict("resource already exists")
		if err.StatusCode != http.StatusConflict {
			t.Errorf("expected status %d, got %d", http.StatusConflict, err.StatusCode)
		}
	})

	t.Run("Internal", func(t *testing.T) {
		raw := errors.New("db disk failure")
		err := apperrors.NewInternal(raw, "system error")
		if err.StatusCode != http.StatusInternalServerError {
			t.Errorf("expected status %d, got %d", http.StatusInternalServerError, err.StatusCode)
		}
		if !errors.Is(err, raw) {
			t.Errorf("expected errors.Is to match raw error")
		}
	})
}

func TestParseBodyErrorAndSafeMessage(t *testing.T) {
	t.Run("UnmarshalTypeError on unitPcs", func(t *testing.T) {
		rawErr := &json.UnmarshalTypeError{
			Value:  "string",
			Type:   reflect.TypeOf(0),
			Offset: 42,
			Struct: "CreateLHPInput",
			Field:  "items.0.unitPcs",
		}
		appErr := apperrors.ParseBodyError(rawErr)
		if appErr.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", appErr.StatusCode)
		}
		for _, forbidden := range []string{"json:", "unmarshal", "CreateLHPInput", "int", "UUID"} {
			if strings.Contains(strings.ToLower(appErr.Message), strings.ToLower(forbidden)) {
				t.Fatalf("message %q leaked technical token %q", appErr.Message, forbidden)
			}
		}
		if !strings.Contains(appErr.Message, "jumlah unit") {
			t.Fatalf("expected friendly unit message, got %q", appErr.Message)
		}
	})

	t.Run("SyntaxError and EOF", func(t *testing.T) {
		for _, raw := range []error{&json.SyntaxError{Offset: 3}, io.EOF, io.ErrUnexpectedEOF} {
			appErr := apperrors.ParseBodyError(raw)
			if appErr.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", appErr.StatusCode)
			}
			if strings.Contains(strings.ToLower(appErr.Message), "eof") {
				t.Fatalf("message %q leaked EOF", appErr.Message)
			}
		}
	})

	t.Run("UUID parse error", func(t *testing.T) {
		appErr := apperrors.ParseBodyError(errors.New("invalid UUID length: 0"))
		if appErr.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", appErr.StatusCode)
		}
		if strings.Contains(appErr.Message, "UUID") {
			t.Fatalf("message %q leaked UUID", appErr.Message)
		}
	})

	t.Run("SafeMessage", func(t *testing.T) {
		internal := apperrors.NewInternal(errors.New("pq: relation does not exist"), "Failed to insert")
		if got := apperrors.SafeMessage(internal, "fallback"); got != "fallback" {
			t.Fatalf("expected fallback for 500 error, got %q", got)
		}

		badReq := apperrors.NewBadRequest("Stok tidak cukup")
		if got := apperrors.SafeMessage(badReq, "fallback"); got != "Stok tidak cukup" {
			t.Fatalf("expected client message, got %q", got)
		}
	})
}
