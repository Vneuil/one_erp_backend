package audit

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	pluginName        = "one_erp:data_change_audit"
	beforeInstanceKey = "one_erp_audit:before"
	maxCapturedRows   = 50
)

var auditSavepointSeq atomic.Uint64

type beforeSnapshot struct {
	table      string
	pkCol      string
	byID       map[string]map[string]any
	orderedIDs []string
	orderedRaw []any
}

type gormAuditPlugin struct{}

// NewGORMPlugin returns a GORM plugin that captures CREATE/UPDATE/DELETE
// mutations into the request-scoped audit.Collector attached to ctx.
func NewGORMPlugin() gorm.Plugin {
	return &gormAuditPlugin{}
}

func (p *gormAuditPlugin) Name() string {
	return pluginName
}

func (p *gormAuditPlugin) Initialize(db *gorm.DB) error {
	if err := db.Callback().Create().After("gorm:create").Register("one_erp_audit:after_create", afterCreate); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register("one_erp_audit:before_update", beforeModify); err != nil {
		return err
	}
	if err := db.Callback().Update().After("gorm:update").Register("one_erp_audit:after_update", afterUpdate); err != nil {
		return err
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register("one_erp_audit:before_delete", beforeModify); err != nil {
		return err
	}
	if err := db.Callback().Delete().After("gorm:delete").Register("one_erp_audit:after_delete", afterDelete); err != nil {
		return err
	}
	return nil
}

func shouldCapture(db *gorm.DB) (*Collector, string, bool) {
	if db == nil || db.Statement == nil || db.Statement.Context == nil || db.DryRun || db.Error != nil {
		return nil, "", false
	}
	ctx := db.Statement.Context
	if IsSkipped(ctx) {
		return nil, "", false
	}
	collector := CollectorFrom(ctx)
	if collector == nil {
		return nil, "", false
	}
	table := db.Statement.Table
	if table == "" && db.Statement.Schema != nil {
		table = db.Statement.Schema.Table
	}
	table = strings.TrimSpace(table)
	if table == "" || IsIgnoredTable(table) {
		return nil, "", false
	}
	return collector, table, true
}

func newReadSession(db *gorm.DB) *gorm.DB {
	tx := db.Session(&gorm.Session{
		NewDB:       true,
		SkipHooks:   true,
		Initialized: true,
		Context:     WithSkip(db.Statement.Context),
	})
	tx.Error = nil
	return tx
}

func runAuditRead(db *gorm.DB, fn func(readDB *gorm.DB) error) (err error) {
	inTx := false
	if db.Statement != nil && db.Statement.ConnPool != nil {
		if committer, ok := db.Statement.ConnPool.(gorm.TxCommitter); ok && committer != nil {
			if _, isSP := db.Dialector.(gorm.SavePointerDialectorInterface); isSP {
				inTx = true
			}
		}
	}

	if !inTx {
		return fn(newReadSession(db))
	}

	sp := fmt.Sprintf("audit_sp_%d", auditSavepointSeq.Add(1))
	if spErr := newReadSession(db).SavePoint(sp).Error; spErr != nil {
		return spErr
	}

	panicked := true
	defer func() {
		if panicked || err != nil {
			_ = newReadSession(db).RollbackTo(sp).Error
		}
		_ = newReadSession(db).Exec("RELEASE SAVEPOINT " + sp).Error
	}()

	err = fn(newReadSession(db))
	panicked = false
	return err
}

func primaryKeyInfo(db *gorm.DB) (string, []any) {
	pkCol := "id"
	if db.Statement.Schema != nil && db.Statement.Schema.PrioritizedPrimaryField != nil {
		pkCol = db.Statement.Schema.PrioritizedPrimaryField.DBName
	}

	var pks []any
	if db.Statement.Schema == nil || db.Statement.Schema.PrioritizedPrimaryField == nil {
		return pkCol, nil
	}
	pf := db.Statement.Schema.PrioritizedPrimaryField
	rv := db.Statement.ReflectValue
	if !rv.IsValid() {
		return pkCol, nil
	}
	for rv.Kind() == reflect.Ptr {
		if rv.IsNil() {
			return pkCol, nil
		}
		rv = rv.Elem()
	}

	extractOne := func(item reflect.Value) {
		for item.Kind() == reflect.Ptr {
			if item.IsNil() {
				return
			}
			item = item.Elem()
		}
		if item.Kind() != reflect.Struct {
			return
		}
		if val, isZero := pf.ValueOf(db.Statement.Context, item); !isZero && val != nil {
			pks = append(pks, val)
		}
	}

	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		n := rv.Len()
		if n > maxCapturedRows {
			n = maxCapturedRows
		}
		for i := 0; i < n; i++ {
			extractOne(rv.Index(i))
		}
	case reflect.Struct:
		extractOne(rv)
	}

	return pkCol, pks
}

func extractWhereClause(db *gorm.DB) (clause.Where, bool) {
	wc, ok := db.Statement.Clauses["WHERE"]
	if !ok || wc.Expression == nil {
		return clause.Where{}, false
	}
	w, ok := wc.Expression.(clause.Where)
	if !ok || len(w.Exprs) == 0 {
		return clause.Where{}, false
	}
	exprs := make([]clause.Expression, len(w.Exprs))
	copy(exprs, w.Exprs)
	return clause.Where{Exprs: exprs}, true
}

func beforeModify(db *gorm.DB) {
	defer func() {
		if r := recover(); r != nil {
			slog.Debug("audit beforeModify panic recovered", "panic", r)
		}
	}()

	_, table, ok := shouldCapture(db)
	if !ok {
		return
	}

	pkCol, pks := primaryKeyInfo(db)
	var whereClause clause.Where
	var hasWhere bool
	if len(pks) == 0 {
		whereClause, hasWhere = extractWhereClause(db)
		if !hasWhere {
			// Never execute an unbounded SELECT * when neither PKs nor WHERE are present.
			return
		}
	}

	var rows []map[string]any
	err := runAuditRead(db, func(readDB *gorm.DB) error {
		if len(pks) > 0 {
			return readDB.Table(table).Where(pkCol+" IN ?", pks).Limit(maxCapturedRows).Find(&rows).Error
		}
		q := readDB
		if db.Statement.Model != nil {
			q = q.Model(db.Statement.Model)
		}
		if db.Statement.Unscoped {
			q = q.Unscoped()
		}
		return q.Table(table).Clauses(whereClause).Limit(maxCapturedRows).Find(&rows).Error
	})

	if err != nil || len(rows) == 0 {
		return
	}

	snap := &beforeSnapshot{
		table:      table,
		pkCol:      pkCol,
		byID:       make(map[string]map[string]any, len(rows)),
		orderedIDs: make([]string, 0, len(rows)),
		orderedRaw: make([]any, 0, len(rows)),
	}

	for _, row := range rows {
		rawID, exists := row[pkCol]
		if !exists || rawID == nil {
			rawID = row["id"]
		}
		idStr := fmt.Sprintf("%v", NormalizeValue(rawID))
		if idStr == "" || idStr == "<nil>" {
			idStr = fmt.Sprintf("row_%d", len(snap.orderedIDs))
		}
		snap.byID[idStr] = row
		snap.orderedIDs = append(snap.orderedIDs, idStr)
		if rawID != nil {
			snap.orderedRaw = append(snap.orderedRaw, rawID)
		}
	}

	db.InstanceSet(beforeInstanceKey, snap)
}

func afterCreate(db *gorm.DB) {
	defer func() {
		if r := recover(); r != nil {
			slog.Debug("audit afterCreate panic recovered", "panic", r)
		}
	}()

	collector, table, ok := shouldCapture(db)
	if !ok || db.Error != nil || db.RowsAffected == 0 {
		return
	}

	pkCol, pks := primaryKeyInfo(db)
	var rows []map[string]any

	if len(pks) > 0 {
		_ = runAuditRead(db, func(readDB *gorm.DB) error {
			return readDB.Table(table).Where(pkCol+" IN ?", pks).Limit(maxCapturedRows).Find(&rows).Error
		})
	}

	if len(rows) > 0 {
		for _, row := range rows {
			idStr := ""
			if rawID, ok := row[pkCol]; ok && rawID != nil {
				idStr = fmt.Sprintf("%v", NormalizeValue(rawID))
			} else if rawID, ok := row["id"]; ok && rawID != nil {
				idStr = fmt.Sprintf("%v", NormalizeValue(rawID))
			}
			norm := RedactAndNormalizeMap(row)
			parentTable, parentID := ResolveParent(table, row)
			collector.Add(ChangeEvent{
				Action:      ActionCreate,
				Table:       table,
				RecordID:    idStr,
				RecordLabel: ExtractRecordLabel(norm),
				ParentTable: parentTable,
				ParentID:    parentID,
				After:       norm,
				Changes:     BuildCreateChanges(row),
				OccurredAt:  time.Now().UTC(),
			})
		}
		return
	}

	// Fallback: derive map(s) from db.Statement.Dest when PK query returns nothing.
	fallbackMaps := destToMaps(db.Statement.Dest)
	for _, m := range fallbackMaps {
		idStr := ""
		if rawID, ok := m[pkCol]; ok && rawID != nil {
			idStr = fmt.Sprintf("%v", NormalizeValue(rawID))
		} else if rawID, ok := m["id"]; ok && rawID != nil {
			idStr = fmt.Sprintf("%v", NormalizeValue(rawID))
		}
		norm := RedactAndNormalizeMap(m)
		parentTable, parentID := ResolveParent(table, m)
		collector.Add(ChangeEvent{
			Action:      ActionCreate,
			Table:       table,
			RecordID:    idStr,
			RecordLabel: ExtractRecordLabel(norm),
			ParentTable: parentTable,
			ParentID:    parentID,
			After:       norm,
			Changes:     BuildCreateChanges(m),
			OccurredAt:  time.Now().UTC(),
		})
	}
}

func afterUpdate(db *gorm.DB) {
	defer func() {
		if r := recover(); r != nil {
			slog.Debug("audit afterUpdate panic recovered", "panic", r)
		}
	}()

	collector, table, ok := shouldCapture(db)
	if !ok || db.Error != nil || db.RowsAffected == 0 {
		return
	}

	snapAny, hasSnap := db.InstanceGet(beforeInstanceKey)
	snap, snapOK := snapAny.(*beforeSnapshot)

	if hasSnap && snapOK && snap != nil && len(snap.orderedRaw) > 0 {
		var afterRows []map[string]any
		err := runAuditRead(db, func(readDB *gorm.DB) error {
			return readDB.Table(snap.table).Where(snap.pkCol+" IN ?", snap.orderedRaw).Limit(maxCapturedRows).Find(&afterRows).Error
		})
		if err == nil && len(afterRows) > 0 {
			afterByID := make(map[string]map[string]any, len(afterRows))
			for _, row := range afterRows {
				rawID := row[snap.pkCol]
				if rawID == nil {
					rawID = row["id"]
				}
				idStr := fmt.Sprintf("%v", NormalizeValue(rawID))
				afterByID[idStr] = row
			}

			for _, idStr := range snap.orderedIDs {
				beforeRow := snap.byID[idStr]
				afterRow, exists := afterByID[idStr]
				if !exists {
					continue
				}
				changes := ComputeDiff(beforeRow, afterRow)
				if len(changes) == 0 {
					continue
				}
				beforeNorm := RedactAndNormalizeMap(beforeRow)
				afterNorm := RedactAndNormalizeMap(afterRow)
				label := ExtractRecordLabel(afterNorm)
				if label == "" {
					label = ExtractRecordLabel(beforeNorm)
				}
				parentTable, parentID := ResolveParent(snap.table, afterRow)
				if parentID == "" {
					parentTable, parentID = ResolveParent(snap.table, beforeRow)
				}
				collector.Add(ChangeEvent{
					Action:      ActionUpdate,
					Table:       snap.table,
					RecordID:    idStr,
					RecordLabel: label,
					ParentTable: parentTable,
					ParentID:    parentID,
					Before:      beforeNorm,
					After:       afterNorm,
					Changes:     changes,
					OccurredAt:  time.Now().UTC(),
				})
			}
			return
		}
	}

	// Fallback when beforeSnapshot was unavailable (e.g. non-standard bulk update).
	fallbackMaps := destToMaps(db.Statement.Dest)
	for _, m := range fallbackMaps {
		idStr := ""
		if rawID, ok := m["id"]; ok && rawID != nil {
			idStr = fmt.Sprintf("%v", NormalizeValue(rawID))
		}
		norm := RedactAndNormalizeMap(m)
		var changes []FieldChange
		for k, v := range m {
			if IgnoredDiffFields[strings.ToLower(k)] || strings.ToLower(k) == "id" {
				continue
			}
			val := NormalizeValue(v)
			if IsSensitiveField(k) {
				val = RedactedChanged
			}
			changes = append(changes, FieldChange{
				Field:    k,
				Label:    HumanizeFieldLabel(k),
				OldValue: nil,
				NewValue: val,
			})
		}
		if len(changes) == 0 {
			continue
		}
		parentTable, parentID := ResolveParent(table, m)
		collector.Add(ChangeEvent{
			Action:      ActionUpdate,
			Table:       table,
			RecordID:    idStr,
			RecordLabel: ExtractRecordLabel(norm),
			ParentTable: parentTable,
			ParentID:    parentID,
			After:       norm,
			Changes:     changes,
			OccurredAt:  time.Now().UTC(),
		})
	}
}

func afterDelete(db *gorm.DB) {
	defer func() {
		if r := recover(); r != nil {
			slog.Debug("audit afterDelete panic recovered", "panic", r)
		}
	}()

	collector, _, ok := shouldCapture(db)
	if !ok || db.Error != nil || db.RowsAffected == 0 {
		return
	}

	snapAny, hasSnap := db.InstanceGet(beforeInstanceKey)
	snap, snapOK := snapAny.(*beforeSnapshot)
	if !hasSnap || !snapOK || snap == nil {
		return
	}

	for _, idStr := range snap.orderedIDs {
		beforeRow := snap.byID[idStr]
		beforeNorm := RedactAndNormalizeMap(beforeRow)
		parentTable, parentID := ResolveParent(snap.table, beforeRow)
		collector.Add(ChangeEvent{
			Action:      ActionDelete,
			Table:       snap.table,
			RecordID:    idStr,
			RecordLabel: ExtractRecordLabel(beforeNorm),
			ParentTable: parentTable,
			ParentID:    parentID,
			Before:      beforeNorm,
			Changes:     BuildDeleteChanges(beforeRow),
			OccurredAt:  time.Now().UTC(),
		})
	}
}

func destToMaps(dest any) []map[string]any {
	if dest == nil {
		return nil
	}
	if m, ok := dest.(map[string]any); ok {
		return []map[string]any{m}
	}
	b, err := json.Marshal(dest)
	if err != nil {
		return nil
	}
	if len(b) == 0 {
		return nil
	}
	if b[0] == '[' {
		var list []map[string]any
		if err := json.Unmarshal(b, &list); err == nil {
			if len(list) > maxCapturedRows {
				list = list[:maxCapturedRows]
			}
			return list
		}
		return nil
	}
	var single map[string]any
	if err := json.Unmarshal(b, &single); err == nil {
		return []map[string]any{single}
	}
	return nil
}
