package application

import (
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/procurement/domain"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
)

const requestDateLayout = "2006-01-02"

// normalizeRequestDate validates a YYYY-MM-DD request date; blank means today.
func normalizeRequestDate(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Now().Format(requestDateLayout), nil
	}
	if _, err := time.Parse(requestDateLayout, raw); err != nil {
		return "", apperrors.NewBadRequest("requestDate must be in YYYY-MM-DD format")
	}
	return raw, nil
}

// requestDateOf falls back to the creation date for requests saved before RequestDate existed.
func requestDateOf(pr *domain.PurchaseRequest) string {
	if pr.RequestDate != "" {
		return pr.RequestDate
	}
	return pr.CreatedAt.Format(requestDateLayout)
}
