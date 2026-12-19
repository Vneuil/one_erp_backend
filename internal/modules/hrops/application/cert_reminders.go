package application

import (
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/modules/hrops/domain"
	"github.com/google/uuid"
)

// CertReminderLeadMonths is hardcoded to 1 calendar month before expiry.
const CertReminderLeadMonths = 1

type CompanyCertReminderInput struct {
	ID         uuid.UUID
	Code       string
	Name       string
	ValidUntil string
	IsActive   bool
}

type SupplierCertReminderInput struct {
	ID           uuid.UUID
	SupplierName string
	Scheme       string
	Number       string
	ValidUntil   string
	Status       string
}

func formatCertDaysLeftID(days int) string {
	if days <= 0 {
		return "berakhir hari ini"
	}
	return fmt.Sprintf("sisa %d hari", days)
}

func certCalendarDaysLeft(todayStr, validUntil string, loc *time.Location) int {
	today, err1 := time.ParseInLocation("2006-01-02", todayStr, loc)
	end, err2 := time.ParseInLocation("2006-01-02", validUntil, loc)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(end.Sub(today).Hours() / 24)
}

// BuildCertificationReminderNotifications builds idempotent notification items
// for active company and supplier certificates expiring within 1 calendar month
// (or already expired).
func BuildCertificationReminderNotifications(
	recipientEmail string,
	companyCerts []CompanyCertReminderInput,
	supplierCerts []SupplierCertReminderInput,
	now time.Time,
) []domain.Notification {
	email := strings.TrimSpace(recipientEmail)
	if email == "" {
		return nil
	}

	loc := zone
	if loc == nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	localNow := now.In(loc)
	today := localNow.Format("2006-01-02")
	threshold := localNow.AddDate(0, CertReminderLeadMonths, 0).Format("2006-01-02")

	var out []domain.Notification

	for _, c := range companyCerts {
		validUntil := strings.TrimSpace(c.ValidUntil)
		if !c.IsActive || validUntil == "" || validUntil > threshold {
			continue
		}
		daysLeft := certCalendarDaysLeft(today, validUntil, loc)
		if validUntil < today {
			out = append(out, domain.Notification{
				RecipientEmail: email,
				DedupeKey:      fmt.Sprintf("cert_expired:company:%s:%s", c.ID, validUntil),
				Title:          "Sertifikasi Sudah Kedaluwarsa",
				Body:           fmt.Sprintf("Sertifikasi %s (%s) telah berakhir pada %s (lewat %d hari). Segera lakukan perpanjangan.", c.Name, c.Code, validUntil, -daysLeft),
				Link:           "/master-data/certifications",
			})
		} else {
			out = append(out, domain.Notification{
				RecipientEmail: email,
				DedupeKey:      fmt.Sprintf("cert_expiring:company:%s:%s", c.ID, validUntil),
				Title:          "Reminder Sertifikasi Segera Berakhir",
				Body:           fmt.Sprintf("Sertifikasi %s (%s) akan berakhir pada %s (%s). Segera siapkan perpanjangan.", c.Name, c.Code, validUntil, formatCertDaysLeftID(daysLeft)),
				Link:           "/master-data/certifications",
			})
		}
	}

	for _, c := range supplierCerts {
		validUntil := strings.TrimSpace(c.ValidUntil)
		if c.Status != "active" || validUntil == "" || validUntil > threshold {
			continue
		}
		vendor := strings.TrimSpace(c.SupplierName)
		if vendor == "" {
			vendor = "Vendor"
		}
		daysLeft := certCalendarDaysLeft(today, validUntil, loc)
		if validUntil < today {
			out = append(out, domain.Notification{
				RecipientEmail: email,
				DedupeKey:      fmt.Sprintf("cert_expired:supplier:%s:%s", c.ID, validUntil),
				Title:          "Sertifikat Vendor Kedaluwarsa",
				Body:           fmt.Sprintf("Sertifikat %s (%s) milik %s telah berakhir pada %s (lewat %d hari). Segera tindak lanjuti perpanjangan.", c.Scheme, c.Number, vendor, validUntil, -daysLeft),
				Link:           "/master-data/supplier-certificates",
			})
		} else {
			out = append(out, domain.Notification{
				RecipientEmail: email,
				DedupeKey:      fmt.Sprintf("cert_expiring:supplier:%s:%s", c.ID, validUntil),
				Title:          "Reminder Sertifikat Vendor Segera Berakhir",
				Body:           fmt.Sprintf("Sertifikat %s (%s) milik %s akan berakhir pada %s (%s). Segera siapkan perpanjangan.", c.Scheme, c.Number, vendor, validUntil, formatCertDaysLeftID(daysLeft)),
				Link:           "/master-data/supplier-certificates",
			})
		}
	}

	return out
}
