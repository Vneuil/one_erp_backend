package audit

import (
	"context"
	"sync"
	"time"
)

const (
	ActionCreate = "CREATE"
	ActionUpdate = "UPDATE"
	ActionDelete = "DELETE"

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
	Before      map[string]any `json:"before,omitempty"`
	After       map[string]any `json:"after,omitempty"`
	Changes     []FieldChange  `json:"changes,omitempty"`
	OccurredAt  time.Time      `json:"occurredAt"`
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
