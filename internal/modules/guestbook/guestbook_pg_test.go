package guestbook

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/config"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	tenantdomain "github.com/divinecoid/one-backend/internal/modules/tenant/domain"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type fakeTenantRepo struct {
	tenantdomain.TenantDatabaseRepository
	dbName string
}

func (f fakeTenantRepo) GetByCompanyID(_ context.Context, id uuid.UUID) (*tenantdomain.TenantDatabase, error) {
	return &tenantdomain.TenantDatabase{CompanyID: id, DatabaseName: f.dbName, Status: "active"}, nil
}

// End to end against real Postgres. Set GUESTBOOK_CONTROL_DB and GUESTBOOK_TENANT_DB to two scratch databases.
func TestPublicGuestBookEndToEnd(t *testing.T) {
	controlName, tenantName := os.Getenv("GUESTBOOK_CONTROL_DB"), os.Getenv("GUESTBOOK_TENANT_DB")
	if controlName == "" || tenantName == "" {
		t.Skip("GUESTBOOK_CONTROL_DB / GUESTBOOK_TENANT_DB not set")
	}
	dbCfg := &config.DatabaseConfig{Host: "localhost", Port: 5432, User: os.Getenv("USER"), SSLMode: "disable", MaxOpenConns: 5, MaxIdleConns: 2}
	open := func(name string) *gorm.DB {
		db, err := gorm.Open(postgres.Open(dbCfg.DSNForDatabase(name)), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err != nil {
			t.Fatal(err)
		}
		return db
	}
	control, tenant := open(controlName), open(tenantName)
	if err := tenant.AutoMigrate(&Book{}, &Entry{}); err != nil {
		t.Fatal(err)
	}
	if err := control.AutoMigrate(&BookIndex{}); err != nil {
		t.Fatal(err)
	}
	manager := tenantMgr.NewManager(dbCfg, fakeTenantRepo{dbName: tenantName})
	defer manager.Close()
	h := &handler{reg: &registry{db: control}, manager: manager}
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	pub := app.Group("/public/guestbook")
	pub.Get("/:key", h.info)
	pub.Post("/:key/submit", h.submit)
	pub.Post("/:key/checkout", h.publicCheckout)

	svc := h.svc(tenant)
	book, err := svc.createBook(context.Background(), uuid.New(), nil, BookInput{Name: "Resepsionis"})
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path string, body any) int {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		res, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	base := "/public/guestbook/" + book.Key
	if got := call("GET", base, nil); got != 200 {
		t.Fatalf("info = %d", got)
	}
	if got := call("GET", "/public/guestbook/nope", nil); got != 404 {
		t.Fatalf("unknown key = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "Budi", "idNumber": "3171234567890001", "company": "PT X", "meetWho": "Ibu Sari", "purpose": "Meeting", "phone": "081234567890", "notes": "bawa laptop", "hasAppointment": true, "acknowledged": true}); got != 200 {
		t.Fatalf("valid submit = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "Budi", "idNumber": "3171234567890001", "meetWho": "Ibu Sari", "purpose": "Meeting"}); got != 400 {
		t.Fatalf("missing phone = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "Bot", "website": "spam"}); got != 200 {
		t.Fatalf("honeypot = %d", got)
	}
	rows, total, err := svc.repo.listEntries(context.Background(), entryFilter{Search: "budi", Limit: 10, From: time.Now().Format("2006-01-02"), To: time.Now().Format("2006-01-02")})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].MeetWho != "Ibu Sari" {
		t.Fatalf("entries = %v total=%d err=%v", rows, total, err)
	}
	if rows[0].Phone != "081234567890" || rows[0].Notes != "bawa laptop" {
		t.Fatalf("phone/notes = %q %q", rows[0].Phone, rows[0].Notes)
	}
	if rows[0].Number != 1 || rows[0].Approval != ApprovalPending || !rows[0].HasAppointment || rows[0].AcknowledgedAt == nil {
		t.Fatalf("entry fields = %+v", rows[0])
	}
	if err := svc.decide(context.Background(), rows[0].ID, ApprovalApproved, "Ibu Sari"); err != nil {
		t.Fatal(err)
	}
	if e, _ := svc.repo.getEntry(context.Background(), rows[0].ID); e.Approval != ApprovalApproved || e.ApprovedBy != "Ibu Sari" || e.ApprovedAt == nil {
		t.Fatalf("approval = %+v", e)
	}
	if b, _ := svc.repo.getBook(context.Background(), book.ID); b.Entries != 1 {
		t.Fatalf("entries counter = %d", b.Entries)
	}
	// Check-out is off by default: no token is handed out and the endpoint refuses.
	if got := call("POST", base+"/checkout", map[string]string{"token": "x"}); got != 404 {
		t.Fatalf("checkout while disabled = %d", got)
	}
	on := true
	if _, err := svc.updateBook(context.Background(), book.ID, BookInput{EnableCheckout: &on}); err != nil {
		t.Fatal(err)
	}
	tok, err := svc.accept(context.Background(), &Book{BaseEntity: book.BaseEntity, Name: book.Name, IsActive: true, EnableCheckout: true}, Submission{Name: "Sari", Phone: "081234567891", IDNumber: "1234567890", MeetWho: "Pak A", Purpose: "Antar barang", Acknowledged: true})
	if err != nil || tok == "" {
		t.Fatalf("token=%q err=%v", tok, err)
	}
	if got := call("POST", base+"/checkout", map[string]string{"token": "wrong"}); got != 404 {
		t.Fatalf("wrong token = %d", got)
	}
	if got := call("POST", base+"/checkout", map[string]string{"token": tok}); got != 200 {
		t.Fatalf("checkout = %d", got)
	}
	var out Entry
	if err := tenant.Where("checkout_token = ?", tok).First(&out).Error; err != nil || out.CheckedOutAt == nil {
		t.Fatalf("not checked out: %v", err)
	}
	if _, err := svc.updateBook(context.Background(), book.ID, BookInput{IsActive: new(bool)}); err != nil {
		t.Fatal(err)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "Budi", "idNumber": "3171234567890001", "meetWho": "x", "purpose": "y", "acknowledged": true}); got != 404 {
		t.Fatalf("inactive submit = %d", got)
	}
}
