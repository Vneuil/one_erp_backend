package audit

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testPOLine struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey"`
	PurchaseOrderID uuid.UUID `gorm:"type:uuid;not null;index"`
	Quantity        float64   `gorm:"type:decimal(15,2)"`
	DeletedAt       gorm.DeletedAt
}

func (testPOLine) TableName() string {
	return "procurement_purchase_order_lines"
}

type recordedQuery struct {
	kind string // "query" | "exec"
	sql  string
	args []any
}

type recordingState struct {
	mu           sync.Mutex
	queries      []recordedQuery
	aborted      bool
	savepoints   map[string]bool
	failSelect   error
	selectRows   [][]driver.Value
	selectCols   []string
	nextErr25P02 error
}

func newRecordingState() *recordingState {
	return &recordingState{
		savepoints:   make(map[string]bool),
		nextErr25P02: errors.New("ERROR: current transaction is aborted, commands ignored until end of transaction block (SQLSTATE 25P02)"),
	}
}

func (s *recordingState) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries = nil
	s.aborted = false
	s.savepoints = make(map[string]bool)
}

func (s *recordingState) snapshot() []recordedQuery {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]recordedQuery, len(s.queries))
	copy(out, s.queries)
	return out
}

type fakeConnector struct {
	state *recordingState
}

func (c *fakeConnector) Connect(context.Context) (driver.Conn, error) {
	return &fakeConn{state: c.state}, nil
}

func (c *fakeConnector) Driver() driver.Driver { return fakeDriver{} }

type fakeDriver struct{}

func (fakeDriver) Open(string) (driver.Conn, error) { return nil, errors.New("unused") }

type fakeConn struct {
	state *recordingState
	inTx  bool
}

func (c *fakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (c *fakeConn) Close() error                        { return nil }

func (c *fakeConn) Begin() (driver.Tx, error) {
	c.inTx = true
	c.state.mu.Lock()
	c.state.aborted = false
	c.state.savepoints = make(map[string]bool)
	c.state.mu.Unlock()
	return &fakeTx{conn: c}, nil
}

func (c *fakeConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}

func argsToAny(args []driver.NamedValue) []any {
	out := make([]any, len(args))
	for i, a := range args {
		out[i] = a.Value
	}
	return out
}

func (c *fakeConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	s := c.state
	s.mu.Lock()
	defer s.mu.Unlock()

	upper := strings.ToUpper(strings.TrimSpace(query))
	s.queries = append(s.queries, recordedQuery{kind: "exec", sql: query, args: argsToAny(args)})

	if strings.HasPrefix(upper, "ROLLBACK TO SAVEPOINT ") {
		sp := strings.TrimSpace(query[len("ROLLBACK TO SAVEPOINT "):])
		if s.savepoints[sp] {
			s.aborted = false
		}
		return driver.RowsAffected(0), nil
	}
	if strings.HasPrefix(upper, "RELEASE SAVEPOINT ") {
		sp := strings.TrimSpace(query[len("RELEASE SAVEPOINT "):])
		if s.aborted {
			return nil, s.nextErr25P02
		}
		delete(s.savepoints, sp)
		return driver.RowsAffected(0), nil
	}
	if strings.HasPrefix(upper, "SAVEPOINT ") {
		if s.aborted {
			return nil, s.nextErr25P02
		}
		sp := strings.TrimSpace(query[len("SAVEPOINT "):])
		s.savepoints[sp] = true
		return driver.RowsAffected(0), nil
	}

	if s.aborted {
		return nil, s.nextErr25P02
	}
	return driver.RowsAffected(1), nil
}

func (c *fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	s := c.state
	s.mu.Lock()
	defer s.mu.Unlock()

	upper := strings.ToUpper(strings.TrimSpace(query))
	s.queries = append(s.queries, recordedQuery{kind: "query", sql: query, args: argsToAny(args)})

	if s.aborted {
		return nil, s.nextErr25P02
	}
	if strings.HasPrefix(upper, "SELECT ") && s.failSelect != nil {
		if c.inTx {
			s.aborted = true
		}
		return nil, s.failSelect
	}
	cols := s.selectCols
	if len(cols) == 0 {
		cols = []string{"id"}
	}
	return &fakeRows{cols: cols, data: s.selectRows}, nil
}

type fakeTx struct {
	conn *fakeConn
}

func (t *fakeTx) Commit() error {
	t.conn.inTx = false
	t.conn.state.mu.Lock()
	aborted := t.conn.state.aborted
	t.conn.state.aborted = false
	t.conn.state.savepoints = make(map[string]bool)
	t.conn.state.mu.Unlock()
	if aborted {
		return errors.New("transaction aborted")
	}
	return nil
}

func (t *fakeTx) Rollback() error {
	t.conn.inTx = false
	t.conn.state.mu.Lock()
	t.conn.state.aborted = false
	t.conn.state.savepoints = make(map[string]bool)
	t.conn.state.mu.Unlock()
	return nil
}

type fakeRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	row := r.data[r.idx]
	r.idx++
	for i := range dest {
		if i < len(row) {
			dest[i] = row[i]
		}
	}
	return nil
}

func newAuditTestDB(t *testing.T) (*gorm.DB, *recordingState) {
	t.Helper()
	state := newRecordingState()
	sqlDB := sql.OpenDB(&fakeConnector{state: state})
	t.Cleanup(func() { _ = sqlDB.Close() })

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: sqlDB,
	}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("gorm.Open failed: %v", err)
	}
	if err := db.Use(NewGORMPlugin()); err != nil {
		t.Fatalf("db.Use(NewGORMPlugin()) failed: %v", err)
	}
	return db, state
}

func TestBeforeModifyWhereSQLAndSavepoint(t *testing.T) {
	db, state := newAuditTestDB(t)
	poID := uuid.New()
	lineID := uuid.New()
	state.selectCols = []string{"id", "purchase_order_id", "quantity"}
	state.selectRows = [][]driver.Value{{lineID.String(), poID.String(), float64(5)}}

	collector := NewCollector()
	ctx := WithCollector(context.Background(), collector)

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Where("purchase_order_id = ?", poID).Delete(&testPOLine{}).Error
	})
	if err != nil {
		t.Fatalf("transactional delete failed: %v", err)
	}

	queries := state.snapshot()
	var sawSelect, sawSavepoint, sawRelease, sawDelete bool
	for _, q := range queries {
		upper := strings.ToUpper(q.sql)
		if strings.Contains(upper, "WHERE WHERE") {
			t.Fatalf("generated invalid double WHERE SQL: %s", q.sql)
		}
		if strings.HasPrefix(upper, "SELECT ") && strings.Contains(q.sql, "procurement_purchase_order_lines") {
			sawSelect = true
			if !strings.Contains(upper, "WHERE PURCHASE_ORDER_ID = $1") {
				t.Fatalf("expected WHERE purchase_order_id = $1 in audit SELECT, got: %s", q.sql)
			}
		}
		if strings.HasPrefix(upper, "SAVEPOINT AUDIT_SP_") {
			sawSavepoint = true
		}
		if strings.HasPrefix(upper, "RELEASE SAVEPOINT AUDIT_SP_") {
			sawRelease = true
		}
		if strings.Contains(upper, "UPDATE \"PROCUREMENT_PURCHASE_ORDER_LINES\"") || strings.Contains(upper, "DELETE FROM \"PROCUREMENT_PURCHASE_ORDER_LINES\"") {
			sawDelete = true
		}
	}
	if !sawSelect {
		t.Fatalf("expected audit SELECT query, got queries: %+v", queries)
	}
	if !sawSavepoint || !sawRelease {
		t.Fatalf("expected SAVEPOINT and RELEASE SAVEPOINT around audit read, got queries: %+v", queries)
	}
	if !sawDelete {
		t.Fatalf("expected real DELETE/soft-delete statement, got queries: %+v", queries)
	}
}

func TestBeforeModifyDeleteByIDResolvesPrimaryKey(t *testing.T) {
	db, state := newAuditTestDB(t)
	id := uuid.New()
	state.selectCols = []string{"id", "purchase_order_id", "quantity"}
	state.selectRows = [][]driver.Value{{id.String(), uuid.New().String(), float64(2)}}

	collector := NewCollector()
	ctx := WithCollector(context.Background(), collector)

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Delete(&testPOLine{}, id).Error
	})
	if err != nil {
		t.Fatalf("Delete(&Model{}, id) failed: %v", err)
	}

	queries := state.snapshot()
	var sawSelect bool
	for _, q := range queries {
		upper := strings.ToUpper(q.sql)
		if strings.Contains(q.sql, "~~~py~~~") {
			t.Fatalf("unresolved GORM primary key placeholder in audit SQL: %s", q.sql)
		}
		if strings.Contains(upper, "WHERE WHERE") {
			t.Fatalf("generated invalid double WHERE SQL: %s", q.sql)
		}
		if strings.HasPrefix(upper, "SELECT ") && strings.Contains(q.sql, "procurement_purchase_order_lines") {
			sawSelect = true
			if !strings.Contains(q.sql, `"id"`) {
				t.Fatalf("expected resolved \"id\" column in audit SELECT, got: %s", q.sql)
			}
		}
	}
	if !sawSelect {
		t.Fatalf("expected audit SELECT query for Delete(&Model{}, id), got queries: %+v", queries)
	}
}

func TestAuditReadErrorIsIsolatedBySavepoint(t *testing.T) {
	db, state := newAuditTestDB(t)
	poID := uuid.New()
	state.failSelect = errors.New("simulated audit select failure")

	collector := NewCollector()
	ctx := WithCollector(context.Background(), collector)

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Where("purchase_order_id = ?", poID).Delete(&testPOLine{}).Error
	})
	if err != nil {
		t.Fatalf("expected transaction to survive audit SELECT failure via savepoint, got error: %v", err)
	}

	queries := state.snapshot()
	var sawSavepoint, sawRollbackTo, sawRelease, sawDelete bool
	for _, q := range queries {
		upper := strings.ToUpper(q.sql)
		if strings.HasPrefix(upper, "SAVEPOINT AUDIT_SP_") {
			sawSavepoint = true
		}
		if strings.HasPrefix(upper, "ROLLBACK TO SAVEPOINT AUDIT_SP_") {
			sawRollbackTo = true
		}
		if strings.HasPrefix(upper, "RELEASE SAVEPOINT AUDIT_SP_") {
			sawRelease = true
		}
		if strings.Contains(upper, "UPDATE \"PROCUREMENT_PURCHASE_ORDER_LINES\"") || strings.Contains(upper, "DELETE FROM \"PROCUREMENT_PURCHASE_ORDER_LINES\"") {
			sawDelete = true
		}
	}
	if !sawSavepoint || !sawRollbackTo || !sawRelease {
		t.Fatalf("expected SAVEPOINT, ROLLBACK TO SAVEPOINT, and RELEASE SAVEPOINT, got queries: %+v", queries)
	}
	if !sawDelete {
		t.Fatalf("expected real DELETE/soft-delete to execute after rollback to savepoint, got queries: %+v", queries)
	}
}
