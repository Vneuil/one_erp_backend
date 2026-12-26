package application

import (
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/hrops/domain"
	"github.com/google/uuid"
)

// TOPReminderLeadDays is the lead time before AR due date to start showing reminders.
const TOPReminderLeadDays = 7

// TOPReceivableReminderInput represents a single open sales invoice or manual AR
// receivable evaluated for Term of Payment (TOP) due-date reminder notifications.
type TOPReceivableReminderInput struct {
	ID           uuid.UUID
	Kind         string // "sales_invoice" or "receivable"
	InvoiceNo    string
	CustomerName string
	PaymentTerm  string
	DueDate      string
	Outstanding  float64
	Status       string
	Link         string
}

func normalizeDateYYYYMMDD(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) < 10 {
		return ""
	}
	candidate := s[:10]
	if _, err := time.Parse("2006-01-02", candidate); err != nil {
		return ""
	}
	return candidate
}

func isTOPStatusExcluded(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "paid", "cancelled", "void", "rejected", "draft", "pending_approval":
		return true
	default:
		return false
	}
}

// BuildTOPReminderNotifications builds idempotent, non-blocking notification items
// for open receivables due within TOPReminderLeadDays (or already overdue).
// Monetary amounts are intentionally omitted so users without price permissions
// never see confidential figures.
func BuildTOPReminderNotifications(
	recipientEmail string,
	items []TOPReceivableReminderInput,
	now time.Time,
) []domain.Notification {
	email := strings.TrimSpace(recipientEmail)
	if email == "" || len(items) == 0 {
		return nil
	}

	loc := zone
	if loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	localNow := now.In(loc)
	today := localNow.Format("2006-01-02")
	threshold := localNow.AddDate(0, 0, TOPReminderLeadDays).Format("2006-01-02")

	var out []domain.Notification
	for _, item := range items {
		dueDate := normalizeDateYYYYMMDD(item.DueDate)
		if dueDate == "" || dueDate > threshold {
			continue
		}
		if item.Outstanding <= 0.01 {
			continue
		}
		if isTOPStatusExcluded(item.Status) {
			continue
		}

		kind := strings.TrimSpace(item.Kind)
		if kind == "" {
			kind = "receivable"
		}
		link := strings.TrimSpace(item.Link)
		if link == "" {
			link = "/finance/receivables"
		}
		invNo := strings.TrimSpace(item.InvoiceNo)
		if invNo == "" {
			invNo = "-"
		}
		custName := strings.TrimSpace(item.CustomerName)
		if custName == "" {
			custName = "-"
		}
		termPart := ""
		if t := strings.TrimSpace(item.PaymentTerm); t != "" {
			termPart = " · TOP: " + t
		}

		daysLeft := certCalendarDaysLeft(today, dueDate, loc)
		if dueDate < today {
			out = append(out, domain.Notification{
				RecipientEmail: email,
				DedupeKey:      fmt.Sprintf("top_ar_overdue:%s:%s:%s", kind, item.ID, dueDate),
				Title:          "Piutang Melewati Jatuh Tempo (TOP)",
				Body:           fmt.Sprintf("Invoice %s (%s)%s telah melewati jatuh tempo pada %s (lewat %d hari).", invNo, custName, termPart, dueDate, -daysLeft),
				Link:           link,
			})
		} else {
			daysText := fmt.Sprintf("sisa %d hari", daysLeft)
			if daysLeft <= 0 {
				daysText = "jatuh tempo hari ini"
			}
			out = append(out, domain.Notification{
				RecipientEmail: email,
				DedupeKey:      fmt.Sprintf("top_ar_due:%s:%s:%s", kind, item.ID, dueDate),
				Title:          "Pengingat Jatuh Tempo Piutang (TOP)",
				Body:           fmt.Sprintf("Invoice %s (%s)%s akan jatuh tempo pada %s (%s).", invNo, custName, termPart, dueDate, daysText),
				Link:           link,
			})
		}
	}

	return out
}
