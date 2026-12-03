package errors

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// AppError represents a standardized application error
type AppError struct {
	StatusCode int    `json:"statusCode"`
	ErrorCode  string `json:"errorCode,omitempty"`
	Message    string `json:"message"`
	Details    any    `json:"details,omitempty"`
	RawError   error  `json:"-"`
}

func (e *AppError) Error() string {
	if e.RawError != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.RawError)
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.RawError
}

func New(statusCode int, errorCode, message string, details any, rawErr error) *AppError {
	return &AppError{
		StatusCode: statusCode,
		ErrorCode:  errorCode,
		Message:    message,
		Details:    details,
		RawError:   rawErr,
	}
}

func NewBadRequest(message string, details ...any) *AppError {
	var d any
	if len(details) > 0 {
		d = details[0]
	}
	return &AppError{
		StatusCode: http.StatusBadRequest,
		ErrorCode:  "BAD_REQUEST",
		Message:    message,
		Details:    d,
	}
}

func NewNotFound(message string) *AppError {
	return &AppError{
		StatusCode: http.StatusNotFound,
		ErrorCode:  "NOT_FOUND",
		Message:    message,
	}
}

func NewUnauthorized(message string) *AppError {
	if message == "" {
		message = "Sesi Anda tidak valid atau telah berakhir. Silakan login kembali."
	}
	return &AppError{
		StatusCode: http.StatusUnauthorized,
		ErrorCode:  "UNAUTHORIZED",
		Message:    message,
	}
}

func NewForbidden(message string) *AppError {
	if message == "" {
		message = "Anda tidak memiliki izin untuk melakukan tindakan ini."
	}
	return &AppError{
		StatusCode: http.StatusForbidden,
		ErrorCode:  "FORBIDDEN",
		Message:    message,
	}
}

func NewConflict(message string) *AppError {
	return &AppError{
		StatusCode: http.StatusConflict,
		ErrorCode:  "CONFLICT",
		Message:    message,
	}
}

func NewValidation(details any, message ...string) *AppError {
	msg := "Data yang dimasukkan tidak valid. Silakan periksa kembali formulir Anda."
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	return &AppError{
		StatusCode: http.StatusUnprocessableEntity,
		ErrorCode:  "VALIDATION_ERROR",
		Message:    msg,
		Details:    details,
	}
}

func NewServiceUnavailable(message string) *AppError {
	if message == "" {
		message = "Layanan sedang tidak tersedia sementara. Silakan coba lagi nanti."
	}
	return &AppError{
		StatusCode: http.StatusServiceUnavailable,
		ErrorCode:  "SERVICE_UNAVAILABLE",
		Message:    message,
	}
}

func NewPaymentRequired(message string) *AppError {
	if message == "" {
		message = "Masa berlaku langganan perusahaan Anda telah berakhir. Silakan perpanjang langganan untuk melanjutkan."
	}
	return &AppError{
		StatusCode: http.StatusPaymentRequired,
		ErrorCode:  "LICENSE_EXPIRED",
		Message:    message,
	}
}

func NewInternal(rawErr error, message ...string) *AppError {
	msg := "Terjadi kesalahan pada server. Silakan coba lagi beberapa saat."
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	return &AppError{
		StatusCode: http.StatusInternalServerError,
		ErrorCode:  "INTERNAL_ERROR",
		Message:    msg,
		RawError:   rawErr,
	}
}

// SafeMessage extracts a user-facing message from err only when err is a
// client-level (non-5xx) AppError; otherwise it returns fallback so internal
// or raw errors never leak into user messages.
func SafeMessage(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	var appErr *AppError
	if errors.As(err, &appErr) {
		if appErr.StatusCode < http.StatusInternalServerError && strings.TrimSpace(appErr.Message) != "" {
			return appErr.Message
		}
	}
	return fallback
}
