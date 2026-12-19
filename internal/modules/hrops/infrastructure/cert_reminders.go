package infrastructure

import (
	"context"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/hrops/application"
	"github.com/divinecoid/one-backend/internal/modules/hrops/domain"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SyncCertificationReminders ensures the recipient's notification inbox has
// idempotent reminders for active company and supplier certificates expiring
// within 1 calendar month (or already expired).
func SyncCertificationReminders(ctx context.Context, db *gorm.DB, recipientEmail string, now time.Time) error {
	email := strings.TrimSpace(recipientEmail)
	if email == "" || db == nil {
		return nil
	}
	if !db.Migrator().HasTable("hrops_notifications") {
		return nil
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	threshold := now.In(loc).AddDate(0, application.CertReminderLeadMonths, 0).Format("2006-01-02")

	var companyCerts []application.CompanyCertReminderInput
	if db.Migrator().HasTable("product_certifications") {
		type companyRow struct {
			ID         uuid.UUID
			Code       string
			Name       string
			ValidUntil string
			IsActive   bool
		}
		var rows []companyRow
		q := db.WithContext(ctx).Table("product_certifications").
			Select("id, code, name, valid_until, is_active").
			Where("deleted_at IS NULL AND is_active = ? AND valid_until <> '' AND valid_until <= ?", true, threshold)
		if tid := tenantctx.FromContext(ctx); tid != nil && *tid != uuid.Nil {
			q = q.Where("tenant_id = ? OR tenant_id IS NULL", *tid)
		}
		if err := q.Find(&rows).Error; err != nil {
			return err
		}
		companyCerts = make([]application.CompanyCertReminderInput, len(rows))
		for i, r := range rows {
			companyCerts[i] = application.CompanyCertReminderInput{
				ID:         r.ID,
				Code:       r.Code,
				Name:       r.Name,
				ValidUntil: r.ValidUntil,
				IsActive:   r.IsActive,
			}
		}
	}

	var supplierCerts []application.SupplierCertReminderInput
	if db.Migrator().HasTable("certifications") {
		type supplierRow struct {
			ID           uuid.UUID
			SupplierName string
			Scheme       string
			Number       string
			ValidUntil   string
			Status       string
		}
		var rows []supplierRow
		hasSuppliers := db.Migrator().HasTable("suppliers")
		q := db.WithContext(ctx).Table("certifications c").
			Where("c.deleted_at IS NULL AND c.status = 'active' AND c.valid_until <> '' AND c.valid_until <= ?", threshold)
		if hasSuppliers {
			q = q.Select("c.id, COALESCE(s.name, '') AS supplier_name, c.scheme, c.number, c.valid_until, c.status").
				Joins("LEFT JOIN suppliers s ON s.id = c.supplier_id")
		} else {
			q = q.Select("c.id, '' AS supplier_name, c.scheme, c.number, c.valid_until, c.status")
		}
		if tid := tenantctx.FromContext(ctx); tid != nil && *tid != uuid.Nil {
			q = q.Where("c.tenant_id = ? OR c.tenant_id IS NULL", *tid)
		}
		if err := q.Find(&rows).Error; err != nil {
			return err
		}
		supplierCerts = make([]application.SupplierCertReminderInput, len(rows))
		for i, r := range rows {
			supplierCerts[i] = application.SupplierCertReminderInput{
				ID:           r.ID,
				SupplierName: r.SupplierName,
				Scheme:       r.Scheme,
				Number:       r.Number,
				ValidUntil:   r.ValidUntil,
				Status:       r.Status,
			}
		}
	}

	candidates := application.BuildCertificationReminderNotifications(email, companyCerts, supplierCerts, now)
	if len(candidates) == 0 {
		return nil
	}

	keys := make([]string, len(candidates))
	for i, c := range candidates {
		keys[i] = c.DedupeKey
	}

	var existingKeys []string
	if err := db.WithContext(ctx).Model(&domain.Notification{}).
		Where("LOWER(recipient_email) = LOWER(?) AND dedupe_key IN ?", email, keys).
		Pluck("dedupe_key", &existingKeys).Error; err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(existingKeys))
	for _, k := range existingKeys {
		seen[k] = struct{}{}
	}

	tid := tenantctx.FromContext(ctx)
	var toInsert []domain.Notification
	for _, c := range candidates {
		if _, exists := seen[c.DedupeKey]; exists {
			continue
		}
		if tid != nil && *tid != uuid.Nil {
			t := *tid
			c.TenantID = &t
		}
		toInsert = append(toInsert, c)
	}

	if len(toInsert) == 0 {
		return nil
	}
	return db.WithContext(ctx).CreateInBatches(&toInsert, 100).Error
}
