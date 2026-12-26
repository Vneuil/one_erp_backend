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

// TOPReminderScope controls which AR sources produce TOP reminders for a caller.
type TOPReminderScope struct {
	CanViewSales   bool
	CanViewFinance bool
}

// SyncTOPReminders ensures the recipient's notification inbox has idempotent,
// non-blocking reminders for open AR invoices due within 7 days (or overdue).
func SyncTOPReminders(ctx context.Context, db *gorm.DB, recipientEmail string, scope TOPReminderScope, now time.Time) error {
	email := strings.TrimSpace(recipientEmail)
	if email == "" || db == nil {
		return nil
	}
	if !scope.CanViewSales && !scope.CanViewFinance {
		return nil
	}
	if !db.Migrator().HasTable("hrops_notifications") {
		return nil
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	threshold := now.In(loc).AddDate(0, 0, application.TOPReminderLeadDays).Format("2006-01-02")
	tid := tenantctx.FromContext(ctx)

	var inputs []application.TOPReceivableReminderInput
	seenSalesInvIDs := make(map[string]struct{})

	if db.Migrator().HasTable("sales_invoices") {
		type salesInvoiceRow struct {
			ID             uuid.UUID
			InvoiceNumber  string
			CustomerName   string
			PaymentTerm    string
			DueDate        string
			TotalAmount    float64
			PaidAmount     float64
			CreditedAmount float64
			Status         string
		}
		var rows []salesInvoiceRow
		q := db.WithContext(ctx).Table("sales_invoices").
			Select("id, invoice_number, customer_name, payment_term, due_date, total_amount, paid_amount, COALESCE(credited_amount, 0) AS credited_amount, status").
			Where("deleted_at IS NULL AND due_date <> '' AND SUBSTRING(due_date, 1, 10) <= ? AND LOWER(status) NOT IN ('paid','cancelled','void','rejected','draft','pending_approval') AND (total_amount - COALESCE(credited_amount, 0) - paid_amount) > 0.01", threshold)
		if tid != nil && *tid != uuid.Nil {
			q = q.Where("tenant_id = ? OR tenant_id IS NULL", *tid)
		}
		if err := q.Find(&rows).Error; err != nil {
			return err
		}
		link := "/finance/receivables"
		if scope.CanViewSales {
			link = "/sales/invoices"
		}
		for _, r := range rows {
			seenSalesInvIDs[r.ID.String()] = struct{}{}
			inputs = append(inputs, application.TOPReceivableReminderInput{
				ID:           r.ID,
				Kind:         "sales_invoice",
				InvoiceNo:    r.InvoiceNumber,
				CustomerName: r.CustomerName,
				PaymentTerm:  r.PaymentTerm,
				DueDate:      r.DueDate,
				Outstanding:  r.TotalAmount - r.CreditedAmount - r.PaidAmount,
				Status:       r.Status,
				Link:         link,
			})
		}
	}

	if scope.CanViewFinance && db.Migrator().HasTable("finance_receivables") {
		type receivableRow struct {
			ID           uuid.UUID
			InvoiceNo    string
			CustomerName string
			PaymentTerms string
			DueDate      string
			TotalInvoice float64
			PaidAmount   float64
			Status       string
			SourceDoc    string
		}
		var rows []receivableRow
		q := db.WithContext(ctx).Table("finance_receivables").
			Select("id, invoice_no, customer_name, payment_terms, due_date, total_invoice, paid_amount, status, source_doc").
			Where("deleted_at IS NULL AND due_date <> '' AND SUBSTRING(due_date, 1, 10) <= ? AND LOWER(status) NOT IN ('paid','cancelled','void') AND (total_invoice - paid_amount) > 0.01", threshold)
		if tid != nil && *tid != uuid.Nil {
			q = q.Where("tenant_id = ? OR tenant_id IS NULL", *tid)
		}
		if err := q.Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			if strings.HasPrefix(r.SourceDoc, "sales-invoice:") {
				invID := strings.TrimPrefix(r.SourceDoc, "sales-invoice:")
				if _, dup := seenSalesInvIDs[invID]; dup {
					continue
				}
			}
			inputs = append(inputs, application.TOPReceivableReminderInput{
				ID:           r.ID,
				Kind:         "receivable",
				InvoiceNo:    r.InvoiceNo,
				CustomerName: r.CustomerName,
				PaymentTerm:  r.PaymentTerms,
				DueDate:      r.DueDate,
				Outstanding:  r.TotalInvoice - r.PaidAmount,
				Status:       r.Status,
				Link:         "/finance/receivables",
			})
		}
	}

	candidates := application.BuildTOPReminderNotifications(email, inputs, now)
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
