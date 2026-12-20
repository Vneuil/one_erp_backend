package activitylog

import (
	"errors"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func TestMatchRecipientsRolesEmailsAndExcludeSelf(t *testing.T) {
	rows := []companyUserRoleRow{
		{Email: "admin@manna.id", UserRole: "admin"},
		{Email: "boss@manna.id", UserRole: "staff", CustomRoleName: "Super_Admin"},
		{Email: "owner@manna.id", MembershipRole: "owner"},
		{Email: "staff@manna.id", UserRole: "staff"},
	}

	rule := domain.DefaultGlobalNotificationRule()
	rule.TargetEmailsJSON = `["audit@manna.id", "ADMIN@MANNA.ID"]`
	got := MatchRecipients(rows, &rule, "admin@manna.id")
	want := []string{"admin@manna.id", "audit@manna.id", "boss@manna.id", "owner@manna.id"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}

	rule.ExcludeSelf = true
	gotNoSelf := MatchRecipients(rows, &rule, "admin@manna.id")
	wantNoSelf := []string{"audit@manna.id", "boss@manna.id", "owner@manna.id"}
	if !reflect.DeepEqual(gotNoSelf, wantNoSelf) {
		t.Fatalf("with ExcludeSelf expected %v, got %v", wantNoSelf, gotNoSelf)
	}
}

func TestShouldNotifyAction(t *testing.T) {
	rule := domain.DefaultGlobalNotificationRule()
	rule.NotifyCreate = false
	if shouldNotifyAction(&rule, audit.ActionCreate) {
		t.Fatal("expected CREATE disabled")
	}
	if !shouldNotifyAction(&rule, audit.ActionUpdate) || !shouldNotifyAction(&rule, audit.ActionDelete) {
		t.Fatal("expected UPDATE and DELETE enabled")
	}
	rule.IsEnabled = false
	if shouldNotifyAction(&rule, audit.ActionUpdate) {
		t.Fatal("expected disabled rule to block notifications")
	}
}

func TestFormatNotificationContent(t *testing.T) {
	id := uuid.New()
	log := &domain.ActivityLog{
		Action:      audit.ActionUpdate,
		Module:      "product",
		EntityLabel: "Gula Semut",
		UserName:    "Nadin",
		UserEmail:   "nadin@manna.id",
		Summary:     "Ubah products (Gula Semut): Harga 45000 → 50000",
	}
	log.ID = id

	title, body, link := FormatNotificationContent(log, 2)
	if title != "[Ubah Data] Produk — Gula Semut" {
		t.Fatalf("unexpected title: %q", title)
	}
	if body != "Oleh Nadin (nadin@manna.id): Ubah products (Gula Semut): Harga 45000 → 50000 (+2 perubahan lain)" {
		t.Fatalf("unexpected body: %q", body)
	}
	if link != "/reports/data-changes?logId="+id.String() {
		t.Fatalf("unexpected link: %q", link)
	}
}

func TestLoggerExclusionsAndErrorGuard(t *testing.T) {
	if !isExcludedPath("/api/v1/hr-self/notifications/123/read") {
		t.Fatal("notifications endpoint must be excluded to prevent loops")
	}
	if !isExcludedPath("/api/v1/activity-logs/report/summary") {
		t.Fatal("activity-logs endpoint must be excluded")
	}
	if isExcludedPath("/api/v1/products/123") {
		t.Fatal("products endpoint must NOT be excluded")
	}

	app := fiber.New()
	app.Use(Logger(nil, nil))
	var hadCollector bool
	app.Post("/api/v1/products", func(c *fiber.Ctx) error {
		hadCollector = audit.CollectorFrom(c.UserContext()) != nil
		return errors.New("boom")
	})

	req := httptest.NewRequest(fiber.MethodPost, "/api/v1/products", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test failed: %v", err)
	}
	if !hadCollector {
		t.Fatal("expected audit collector on mutating non-excluded request")
	}
	if resp.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf("expected 500 from handler error, got %d", resp.StatusCode)
	}
}
