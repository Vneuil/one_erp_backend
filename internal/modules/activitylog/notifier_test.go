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
	if shouldNotifyAction(&rule, audit.ActionRead) {
		t.Fatal("expected READ notifications suppressed")
	}
	if shouldNotifyAction(&rule, audit.ActionAuth) {
		t.Fatal("expected AUTH notifications suppressed")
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
	if link != "/settings/system-logs?logId="+id.String() {
		t.Fatalf("unexpected link: %q", link)
	}
}

func TestLoggerExclusionsAndErrorGuard(t *testing.T) {
	if !isExcludedRequest(fiber.MethodGet, "/api/v1/hr-self/notifications/123/read") {
		t.Fatal("notifications GET endpoint must be excluded to prevent polling loops")
	}
	if !isExcludedRequest(fiber.MethodGet, "/api/v1/system-logs/activities") {
		t.Fatal("system-logs GET endpoint must be excluded to prevent self-logging loops")
	}
	if !isExcludedRequest(fiber.MethodGet, "/api/v1/activity-logs/report/summary") {
		t.Fatal("activity-logs GET endpoint must be excluded to prevent self-logging loops")
	}
	if !isExcludedRequest(fiber.MethodGet, "/api/v1/todos") {
		t.Fatal("todos endpoint must be excluded to preserve privacy")
	}
	if isExcludedRequest(fiber.MethodGet, "/api/v1/products") {
		t.Fatal("products GET list must NOT be excluded (full CRUD logging)")
	}
	if isExcludedRequest(fiber.MethodGet, "/api/v1/sales/orders/123e4567-e89b-12d3-a456-426614174000") {
		t.Fatal("sales orders GET detail must NOT be excluded")
	}
	if isExcludedRequest(fiber.MethodPost, "/api/v1/auth/login") {
		t.Fatal("auth login MUST be logged")
	}

	// Verify classifyRequest
	if a, sa := classifyRequest(fiber.MethodGet, "/api/v1/products", nil, false); a != audit.ActionRead || sa != "READ_LIST" {
		t.Fatalf("GET /products got (%s,%s), want (READ,READ_LIST)", a, sa)
	}
	if a, sa := classifyRequest(fiber.MethodGet, "/api/v1/sales/orders/123e4567-e89b-12d3-a456-426614174000", nil, false); a != audit.ActionRead || sa != "READ_DETAIL" {
		t.Fatalf("GET /sales/orders/:id got (%s,%s), want (READ,READ_DETAIL)", a, sa)
	}
	if a, sa := classifyRequest(fiber.MethodPost, "/api/v1/sales/orders/123/approve", nil, false); a != audit.ActionUpdate || sa != "APPROVE" {
		t.Fatalf("POST /approve got (%s,%s), want (UPDATE,APPROVE)", a, sa)
	}
	if a, sa := classifyRequest(fiber.MethodPost, "/api/v1/auth/login", nil, true); a != audit.ActionAuth || sa != "LOGIN_FAILED" {
		t.Fatalf("failed login got (%s,%s), want (AUTH,LOGIN_FAILED)", a, sa)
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
