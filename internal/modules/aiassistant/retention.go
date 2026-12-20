package aiassistant

import (
	"log/slog"
	"sync"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"gorm.io/gorm"
)

// Retention. Chat content is kept 90 days; operational leftovers are short-lived.
// The audit trail (ai_audit_logs) is NOT purged here: it is the evidence of who
// asked the AI to do what, and its retention is a policy decision for the company.
const (
	conversationRetention = 90 * 24 * time.Hour
	actionRetention       = 90 * 24 * time.Hour
	eventRetention        = 7 * 24 * time.Hour
	linkCodeRetention     = 24 * time.Hour
	purgeEvery            = time.Hour
)

var lastPurge sync.Map // *gorm.DB -> time.Time

// purgeOldData runs at most once per hour per tenant database, lazily from chat
// traffic, so no scheduler is needed. Failures are logged and never block a chat.
func purgeOldData(db *gorm.DB) {
	if t, ok := lastPurge.Load(db); ok && time.Since(t.(time.Time)) < purgeEvery {
		return
	}
	lastPurge.Store(db, time.Now())
	go func() {
		ctx := audit.WithSkip(db.Statement.Context)
		if ctx == nil {
			return
		}
		now := time.Now().UTC()
		d := db.Session(&gorm.Session{NewDB: true}).WithContext(ctx)
		steps := []struct {
			name string
			err  error
		}{
			{"messages", d.Unscoped().Where("created_at < ?", now.Add(-conversationRetention)).Delete(&Message{}).Error},
			{"conversations", d.Unscoped().Where("last_message_at < ?", now.Add(-conversationRetention)).Delete(&Conversation{}).Error},
			{"actions", d.Unscoped().Where("status <> ? AND created_at < ?", StatusPending, now.Add(-actionRetention)).Delete(&PendingAction{}).Error},
			{"events", d.Where("created_at < ?", now.Add(-eventRetention)).Delete(&ChannelEvent{}).Error},
			{"linkcodes", d.Unscoped().Where("expires_at < ?", now.Add(-linkCodeRetention)).Delete(&LinkCode{}).Error},
		}
		for _, s := range steps {
			if s.err != nil {
				slog.Warn("AI retention purge failed", "step", s.name, "error", s.err)
			}
		}
	}()
}
