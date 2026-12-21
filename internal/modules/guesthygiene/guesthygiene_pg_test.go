package guesthygiene

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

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

func TestValidateSignature(t *testing.T) {
	png := signaturePrefix + base64.StdEncoding.EncodeToString(append(append([]byte{}, pngMagic...), 1, 2, 3))
	if err := validateSignature(png); err != nil {
		t.Fatalf("valid png rejected: %v", err)
	}
	for name, sig := range map[string]string{
		"empty":      "",
		"wrong mime": "data:image/svg+xml;base64,PHN2Zz4=",
		"not png":    signaturePrefix + base64.StdEncoding.EncodeToString([]byte("<html>")),
		"bad b64":    signaturePrefix + "!!!",
	} {
		if validateSignature(sig) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// End to end against real Postgres. Set GUESTHYGIENE_CONTROL_DB and GUESTHYGIENE_TENANT_DB to two scratch databases.
func TestPublicHygieneEndToEnd(t *testing.T) {
	controlName, tenantName := os.Getenv("GUESTHYGIENE_CONTROL_DB"), os.Getenv("GUESTHYGIENE_TENANT_DB")
	if controlName == "" || tenantName == "" {
		t.Skip("GUESTHYGIENE_CONTROL_DB / GUESTHYGIENE_TENANT_DB not set")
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
	if err := tenant.AutoMigrate(&Form{}, &Entry{}); err != nil {
		t.Fatal(err)
	}
	if err := control.AutoMigrate(&FormIndex{}); err != nil {
		t.Fatal(err)
	}
	manager := tenantMgr.NewManager(dbCfg, fakeTenantRepo{dbName: tenantName})
	defer manager.Close()
	h := &handler{reg: &registry{db: control}, manager: manager}
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	pub := app.Group("/public/guesthygiene")
	pub.Get("/:key", h.info)
	pub.Post("/:key/submit", h.submit)

	svc := h.svc(tenant)
	form, err := svc.createForm(context.Background(), uuid.New(), nil, FormInput{Name: "Gerbang Pabrik"})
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
	sig := signaturePrefix + base64.StdEncoding.EncodeToString(append(append([]byte{}, pngMagic...), 9, 9))
	answers := func(yes ...string) map[string]bool {
		m := map[string]bool{}
		for _, q := range Questions {
			m[q.Key] = false
		}
		for _, k := range yes {
			m[k] = true
		}
		return m
	}
	base := "/public/guesthygiene/" + form.Key
	if got := call("GET", base, nil); got != 200 {
		t.Fatalf("info = %d", got)
	}
	if got := call("GET", "/public/guesthygiene/nope", nil); got != 404 {
		t.Fatalf("unknown key = %d", got)
	}
	ok := map[string]any{"name": "Anik", "answers": answers(), "declared": true, "signature": sig}
	if got := call("POST", base+"/submit", ok); got != 200 {
		t.Fatalf("valid submit = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "Budi", "answers": answers("q2"), "declared": true, "signature": sig}); got != 200 {
		t.Fatalf("risk submit = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "X", "answers": answers(), "declared": true}); got != 400 {
		t.Fatalf("missing signature = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "X", "answers": map[string]bool{"q1": false}, "declared": true, "signature": sig}); got != 400 {
		t.Fatalf("missing answers = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "X", "answers": answers(), "declared": false, "signature": sig}); got != 400 {
		t.Fatalf("not declared = %d", got)
	}
	if got := call("POST", base+"/submit", map[string]any{"name": "Bot", "website": "spam"}); got != 200 {
		t.Fatalf("honeypot = %d", got)
	}
	rows, total, err := svc.repo.listEntries(context.Background(), entryFilter{Limit: 10})
	if err != nil || total != 2 {
		t.Fatalf("entries total=%d err=%v", total, err)
	}
	risk, _, _ := svc.repo.listEntries(context.Background(), entryFilter{Limit: 10, RiskOnly: true})
	if len(risk) != 1 || risk[0].Name != "Budi" || !risk[0].Answers["q2"] || risk[0].Signature == "" {
		t.Fatalf("risk rows = %+v", risk)
	}
	if err := svc.verify(context.Background(), rows[0].ID, true, "QA Manager"); err != nil {
		t.Fatal(err)
	}
	if e, _ := svc.repo.getEntry(context.Background(), rows[0].ID); e.VerifiedBy != "QA Manager" || e.VerifiedAt == nil {
		t.Fatalf("verify = %+v", e)
	}
	if _, err := svc.updateForm(context.Background(), form.ID, FormInput{IsActive: new(bool)}); err != nil {
		t.Fatal(err)
	}
	if got := call("POST", base+"/submit", ok); got != 404 {
		t.Fatalf("inactive submit = %d", got)
	}
}
