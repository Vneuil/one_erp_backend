package audit

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	ActionCreate = "CREATE"
	ActionRead   = "READ"
	ActionUpdate = "UPDATE"
	ActionDelete = "DELETE"
	ActionAuth   = "AUTH"

	MaxEventsPerRequest = 200
)

// FieldChange represents a single field's before/after delta.
type FieldChange struct {
	Field    string `json:"field"`
	Label    string `json:"label"`
	OldValue any    `json:"oldValue"`
	NewValue any    `json:"newValue"`
}

// ChangeEvent records a single row-level mutation captured by the GORM audit plugin.
type ChangeEvent struct {
	Action      string         `json:"action"`
	Table       string         `json:"table"`
	RecordID    string         `json:"recordId"`
	RecordLabel string         `json:"recordLabel"`
	ParentTable string         `json:"parentTable,omitempty"`
	ParentID    string         `json:"parentId,omitempty"`
	Before      map[string]any `json:"before,omitempty"`
	After       map[string]any `json:"after,omitempty"`
	Changes     []FieldChange  `json:"changes,omitempty"`
	OccurredAt  time.Time      `json:"occurredAt"`
}

// ResolvedAuditTarget allows unauthenticated, auth, public-form, device, and
// webhook handlers to supply resolved company/tenant/actor metadata to the
// audit logging middleware after c.Next() returns.
type ResolvedAuditTarget struct {
	mu          sync.Mutex
	set         bool
	CompanyID   *uuid.UUID
	TenantID    *uuid.UUID
	UserID      uuid.UUID
	UserEmail   string
	UserName    string
	ActorType   string // "user", "ai", "public", "webhook", "device", "system"
	SubAction   string // explicit override e.g. "LOGIN", "LOGIN_FAILED", "PUBLIC_SUBMIT", "DEVICE_SYNC"
	Summary     string // optional explicit summary
	EntityTable string
	EntityID    string
	EntityLabel string
}

// Merge copies non-zero fields from src into t safely.
func (t *ResolvedAuditTarget) Merge(src ResolvedAuditTarget) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.set = true
	if src.CompanyID != nil && *src.CompanyID != uuid.Nil {
		id := *src.CompanyID
		t.CompanyID = &id
	}
	if src.TenantID != nil && *src.TenantID != uuid.Nil {
		id := *src.TenantID
		t.TenantID = &id
	}
	if src.UserID != uuid.Nil {
		t.UserID = src.UserID
	}
	if src.UserEmail != "" {
		t.UserEmail = src.UserEmail
	}
	if src.UserName != "" {
		t.UserName = src.UserName
	}
	if src.ActorType != "" {
		t.ActorType = src.ActorType
	}
	if src.SubAction != "" {
		t.SubAction = src.SubAction
	}
	if src.Summary != "" {
		t.Summary = src.Summary
	}
	if src.EntityTable != "" {
		t.EntityTable = src.EntityTable
	}
	if src.EntityID != "" {
		t.EntityID = src.EntityID
	}
	if src.EntityLabel != "" {
		t.EntityLabel = src.EntityLabel
	}
}

// Snapshot returns a copy of the target data without the mutex if SetTarget was called.
func (t *ResolvedAuditTarget) Snapshot() (ResolvedAuditTarget, bool) {
	if t == nil {
		return ResolvedAuditTarget{}, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.set {
		return ResolvedAuditTarget{}, false
	}
	var cid, tid *uuid.UUID
	if t.CompanyID != nil {
		v := *t.CompanyID
		cid = &v
	}
	if t.TenantID != nil {
		v := *t.TenantID
		tid = &v
	}
	return ResolvedAuditTarget{
		CompanyID:   cid,
		TenantID:    tid,
		UserID:      t.UserID,
		UserEmail:   t.UserEmail,
		UserName:    t.UserName,
		ActorType:   t.ActorType,
		SubAction:   t.SubAction,
		Summary:     t.Summary,
		EntityTable: t.EntityTable,
		EntityID:    t.EntityID,
		EntityLabel: t.EntityLabel,
	}, true
}

// Collector gathers all data-change events emitted during a single HTTP request.
type Collector struct {
	mu     sync.Mutex
	events []ChangeEvent
}

// NewCollector creates an empty thread-safe event collector.
func NewCollector() *Collector {
	return &Collector{}
}

// Add appends an event to the collector up to MaxEventsPerRequest.
func (c *Collector) Add(ev ChangeEvent) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.events) >= MaxEventsPerRequest {
		return
	}
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = time.Now().UTC()
	}
	c.events = append(c.events, ev)
}

// Events returns a copy of all collected events.
func (c *Collector) Events() []ChangeEvent {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.events) == 0 {
		return nil
	}
	out := make([]ChangeEvent, len(c.events))
	copy(out, c.events)
	return out
}

type collectorContextKey struct{}
type skipContextKey struct{}
type targetContextKey struct{}

// WithTargetHolder attaches a mutable ResolvedAuditTarget holder to ctx so
// downstream handlers can populate resolved company/tenant/actor info without
// replacing Fiber's UserContext.
func WithTargetHolder(ctx context.Context, t *ResolvedAuditTarget) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, targetContextKey{}, t)
}

// SetTarget merges src into the request's ResolvedAuditTarget holder if present.
func SetTarget(ctx context.Context, src ResolvedAuditTarget) {
	if ctx == nil {
		return
	}
	holder, _ := ctx.Value(targetContextKey{}).(*ResolvedAuditTarget)
	if holder != nil {
		holder.Merge(src)
	}
}

// TargetFrom returns a snapshot of the ResolvedAuditTarget attached to ctx, if any.
func TargetFrom(ctx context.Context) (ResolvedAuditTarget, bool) {
	if ctx == nil {
		return ResolvedAuditTarget{}, false
	}
	holder, _ := ctx.Value(targetContextKey{}).(*ResolvedAuditTarget)
	if holder == nil {
		return ResolvedAuditTarget{}, false
	}
	return holder.Snapshot()
}

// WithCollector attaches a Collector to ctx.
func WithCollector(ctx context.Context, c *Collector) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, collectorContextKey{}, c)
}

// CollectorFrom retrieves the Collector attached to ctx, or nil if absent.
func CollectorFrom(ctx context.Context) *Collector {
	if ctx == nil {
		return nil
	}
	c, _ := ctx.Value(collectorContextKey{}).(*Collector)
	return c
}

// WithSkip marks ctx so GORM audit callbacks ignore DB operations run with it.
func WithSkip(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, skipContextKey{}, true)
}

// IsSkipped reports whether audit capture is suppressed for ctx.
func IsSkipped(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(skipContextKey{}).(bool)
	return v
}
