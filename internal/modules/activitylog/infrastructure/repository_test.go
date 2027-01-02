package infrastructure

import (
	"context"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/foundation/tenantctx"
	"github.com/divinecoid/one-backend/internal/modules/activitylog/domain"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Logins and company-wide requests carry no branch. A branch-scoped viewer must
// still see them, and still not see another branch's rows.
func TestBranchViewKeepsRowsWithoutBranch(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=127.0.0.1 user=x dbname=x"), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	branch := uuid.New()
	ctx := tenantctx.WithTenantID(context.Background(), &branch)
	var rows []domain.ActivityLog
	stmt := logScope(ctx, db.Model(&domain.ActivityLog{})).Where("action = ?", "AUTH").Find(&rows).Statement
	sql := stmt.SQL.String()
	for _, want := range []string{`((activity_logs.tenant_id = $1 OR activity_logs.tenant_id IS NULL)) AND`, `action = $2`} {
		if !strings.Contains(strings.ReplaceAll(sql, `"`, ""), want) {
			t.Errorf("missing %q in %s", want, sql)
		}
	}

	sql = logScope(context.Background(), db.Model(&domain.ActivityLog{})).Find(&rows).Statement.SQL.String()
	if strings.Contains(sql, "tenant_id") {
		t.Errorf("no branch means no filter: %s", sql)
	}
}
