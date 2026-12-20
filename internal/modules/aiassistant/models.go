package aiassistant

import (
	"time"

	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

// models lists every table this module owns (used by both tenant migration paths).
var models = []any{&Settings{}, &MCPToken{}, &Conversation{}, &Message{}, &AuditLog{}, &PendingAction{}, &ChannelIdentity{}, &LinkCode{}, &ChannelEvent{}}

// Conversation is one chat thread. It belongs to exactly one user and is only
// ever readable by that user.
type Conversation struct {
	types.BaseEntity
	UserID        uuid.UUID `gorm:"type:uuid;not null;index" json:"userId"`
	Channel       string    `gorm:"type:varchar(20);not null;default:'web'" json:"channel"`
	Title         string    `gorm:"type:varchar(120)" json:"title"`
	LastMessageAt time.Time `gorm:"index" json:"lastMessageAt"`
}

func (Conversation) TableName() string { return "ai_conversations" }

type Message struct {
	types.BaseEntity
	ConversationID uuid.UUID `gorm:"type:uuid;not null;index" json:"conversationId"`
	Role           string    `gorm:"type:varchar(12);not null" json:"role"` // user | assistant
	Content        string    `gorm:"type:text;not null" json:"content"`
}

func (Message) TableName() string { return "ai_messages" }

// Audit events.
const (
	EventChat             = "chat"
	EventChatError        = "chat_error"
	EventToolRead         = "tool_read"
	EventPermissionDenied = "permission_denied"
	EventActionProposed   = "action_proposed"
	EventActionConfirmed  = "action_confirmed"
	EventActionCancelled  = "action_cancelled"
	EventActionExpired    = "action_expired"
	EventActionExecuted   = "action_executed"
	EventActionFailed     = "action_failed"
	EventChannelLinked    = "channel_linked"
	EventChannelUnlinked  = "channel_unlinked"
)

// Pending action statuses.
const (
	StatusPending   = "pending"
	StatusExecuting = "executing"
	StatusExecuted  = "executed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
	StatusExpired   = "expired"
)

// PendingAction is a change the AI has PROPOSED but not made. Only a
// confirmation by the same user (outside the LLM) can execute it, exactly once,
// using the stored request (never anything the model says later).
type PendingAction struct {
	types.BaseEntity
	UserID         uuid.UUID  `gorm:"type:uuid;not null;index" json:"userId"`
	ConversationID *uuid.UUID `gorm:"type:uuid;index" json:"conversationId,omitempty"`
	Channel        string     `gorm:"type:varchar(20);not null" json:"channel"`
	Tool           string     `gorm:"type:varchar(80);not null" json:"tool"`
	Module         string     `gorm:"type:varchar(60)" json:"module"`
	Action         string     `gorm:"type:varchar(10)" json:"action"` // create | edit | delete
	Risk           string     `gorm:"type:varchar(10)" json:"risk"`   // normal | high
	Summary        string     `gorm:"type:text" json:"summary"`
	PreviewJSON    string     `gorm:"type:text" json:"preview"`
	Method         string     `gorm:"type:varchar(10);not null" json:"-"`
	Path           string     `gorm:"type:varchar(255);not null" json:"-"`
	BodyJSON       string     `gorm:"type:text" json:"-"`
	ArgsHash       string     `gorm:"type:varchar(64);not null" json:"-"`
	ConfirmPhrase  string     `gorm:"type:varchar(100)" json:"-"` // high risk: user must retype this
	Status         string     `gorm:"type:varchar(12);not null;index" json:"status"`
	ExpiresAt      time.Time  `gorm:"not null" json:"expiresAt"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
	ResultStatus   int        `json:"resultStatus,omitempty"`
	ResultMessage  string     `gorm:"type:text" json:"resultMessage,omitempty"`
	EntityTable    string     `gorm:"type:varchar(60)" json:"entityTable,omitempty"`
	EntityID       string     `gorm:"type:varchar(60)" json:"entityId,omitempty"`
	EntityLabel    string     `gorm:"type:varchar(255)" json:"entityLabel,omitempty"`
}

func (PendingAction) TableName() string { return "ai_pending_actions" }

// AuditLog is the append-only record of what each user asked the AI to do.
// It deliberately has no soft-delete column and the module exposes no update or
// delete path. Tool results are NOT stored, only metadata, so the log never
// becomes a second copy of sensitive data.
type AuditLog struct {
	ID             uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	CreatedAt      time.Time  `gorm:"not null;index" json:"createdAt"`
	CompanyID      *uuid.UUID `gorm:"type:uuid;index" json:"companyId,omitempty"`
	UserID         uuid.UUID  `gorm:"type:uuid;index" json:"userId"`
	UserEmail      string     `gorm:"type:varchar(255)" json:"userEmail"`
	UserName       string     `gorm:"type:varchar(255)" json:"userName"`
	Channel        string     `gorm:"type:varchar(20);index" json:"channel"` // web | mcp (later whatsapp, telegram)
	Source         string     `gorm:"type:varchar(100)" json:"source,omitempty"`
	IP             string     `gorm:"type:varchar(64)" json:"ip,omitempty"`
	ConversationID *uuid.UUID `gorm:"type:uuid;index" json:"conversationId,omitempty"`
	Event          string     `gorm:"type:varchar(30);not null;index" json:"event"`
	Tool           string     `gorm:"type:varchar(80);index" json:"tool,omitempty"`
	Args           string     `gorm:"type:text" json:"args,omitempty"`
	Status         string     `gorm:"type:varchar(20)" json:"status"` // ok | denied | error
	Error          string     `gorm:"type:text" json:"error,omitempty"`
	ResultBytes    int        `json:"resultBytes,omitempty"`
	DurationMs     int64      `json:"durationMs,omitempty"`
	Provider       string     `gorm:"type:varchar(20)" json:"provider,omitempty"`
	Model          string     `gorm:"type:varchar(100)" json:"model,omitempty"`
	ActionID       string     `gorm:"type:varchar(40);index" json:"actionId,omitempty"`
	Module         string     `gorm:"type:varchar(60)" json:"module,omitempty"`
	Action         string     `gorm:"type:varchar(10)" json:"action,omitempty"`
	EntityTable    string     `gorm:"type:varchar(60)" json:"entityTable,omitempty"`
	EntityID       string     `gorm:"type:varchar(60)" json:"entityId,omitempty"`
	EntityLabel    string     `gorm:"type:varchar(255)" json:"entityLabel,omitempty"`
	Preview        string     `gorm:"type:text" json:"preview,omitempty"`
	TokensIn       int        `json:"tokensIn,omitempty"`
	TokensOut      int        `json:"tokensOut,omitempty"`
}

func (AuditLog) TableName() string { return "ai_audit_logs" }

// ChannelIdentity ties an external chat account (e.g. a Telegram user id) to one
// ERP user. Without a verified identity a channel gets no data at all.
type ChannelIdentity struct {
	types.BaseEntity
	UserID         uuid.UUID  `gorm:"type:uuid;not null;index" json:"userId"`
	Channel        string     `gorm:"type:varchar(20);not null;uniqueIndex:idx_ai_channel_ext" json:"channel"`
	ExternalID     string     `gorm:"type:varchar(100);not null;uniqueIndex:idx_ai_channel_ext" json:"externalId"`
	ExternalName   string     `gorm:"type:varchar(150)" json:"externalName"`
	VerifiedAt     time.Time  `json:"verifiedAt"`
	RevokedAt      *time.Time `gorm:"index" json:"revokedAt,omitempty"`
	ConversationID *uuid.UUID `gorm:"type:uuid" json:"-"` // current thread for this chat
}

func (ChannelIdentity) TableName() string { return "ai_channel_identities" }

// LinkCode is a one-time code a logged-in user creates in the web app and sends
// to the bot to prove the chat account is theirs. Only the hash is stored.
type LinkCode struct {
	types.BaseEntity
	UserID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"userId"`
	Channel   string     `gorm:"type:varchar(20);not null" json:"channel"`
	CodeHash  string     `gorm:"type:varchar(64);not null;uniqueIndex" json:"-"`
	ExpiresAt time.Time  `gorm:"not null" json:"expiresAt"`
	UsedAt    *time.Time `json:"usedAt,omitempty"`
}

func (LinkCode) TableName() string { return "ai_link_codes" }

// ChannelEvent de-duplicates webhook deliveries (providers retry).
type ChannelEvent struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	CreatedAt time.Time `gorm:"index"`
	EventKey  string    `gorm:"type:varchar(120);not null;uniqueIndex"`
}

func (ChannelEvent) TableName() string { return "ai_channel_events" }
