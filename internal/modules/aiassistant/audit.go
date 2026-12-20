package aiassistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/modules/report/application"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Caller identifies who is using the AI and through which door.
type Caller struct {
	UserID    uuid.UUID
	Email     string
	Name      string
	IP        string
	Channel   string // web | mcp
	Source    string // e.g. MCP token name
	CompanyID *uuid.UUID
	Claims    *utils.JWTClaims // web only: identity used to run confirmed actions
}

func callerFromFiber(c *fiber.Ctx, channel string) Caller {
	ctx := c.UserContext()
	cl := Caller{
		UserID:  actor.UserIDFrom(ctx),
		Email:   actor.EmailFrom(ctx),
		Name:    actor.NameFrom(ctx),
		IP:      c.IP(),
		Channel: channel,
	}
	if claims := middleware.CurrentUser(c); claims != nil {
		cl.Claims = claims
		cl.CompanyID = claims.CompanyID
		if cl.UserID == uuid.Nil {
			cl.UserID = claims.UserID
		}
		if cl.Email == "" {
			cl.Email = claims.Email
		}
	}
	return cl
}

// record appends one audit row. A failure to write is logged loudly but does
// not fail a read-only request (writes will fail closed in a later phase).
func (cl Caller) record(ctx context.Context, db *gorm.DB, conv *uuid.UUID, e AuditLog) {
	if err := cl.recordErr(ctx, db, conv, e); err != nil {
		slog.Error("AI audit log write failed", "event", e.Event, "tool", e.Tool, "userId", cl.UserID, "error", err)
	}
}

// recordErr is record for steps that must FAIL CLOSED: callers about to change
// data refuse to proceed when the audit row cannot be written.
func (cl Caller) recordErr(ctx context.Context, db *gorm.DB, conv *uuid.UUID, e AuditLog) error {
	e.ID = uuid.New()
	e.CreatedAt = time.Now().UTC()
	e.CompanyID, e.UserID, e.UserEmail, e.UserName = cl.CompanyID, cl.UserID, cl.Email, cl.Name
	e.Channel, e.Source, e.IP, e.ConversationID = cl.Channel, cl.Source, cl.IP, conv
	e.Error = truncate(e.Error, 500)
	// AI bookkeeping must not itself show up as business data changes.
	return db.WithContext(audit.WithSkip(ctx)).Create(&e).Error
}

func redactArgs(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	b, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	return truncate(string(b), 1000)
}

var errToolDenied = errors.New("akses ditolak: peran Anda tidak memiliki izin untuk data ini")

// toolEnv is what API-backed tools need: the caller, their permissions, and a
// place to report pending actions created during this turn.
type toolEnv struct {
	db      *gorm.DB
	cl      Caller
	conv    *uuid.UUID
	userCtx context.Context
	created []*PendingAction
}

// runToolAudited is the single place a tool is executed for any channel: RBAC
// check, execution, audit. env.userCtx must carry the caller's permissions.
func runToolAudited(ctx context.Context, env *toolEnv, name string, args map[string]any) (any, error) {
	db, cl, conv, userCtx := env.db, env.cl, env.conv, env.userCtx
	if !canUseTool(userCtx, name) {
		slog.Warn("AI tool denied by RBAC", "tool", name, "userId", cl.UserID, "channel", cl.Channel)
		cl.record(ctx, db, conv, AuditLog{Event: EventPermissionDenied, Tool: name, Args: redactArgs(args), Status: "denied"})
		return nil, errToolDenied
	}
	t := findTool(name)
	if t == nil {
		return nil, fmt.Errorf("tool tidak dikenal: %s", name)
	}
	start := time.Now()
	var out any
	var err error
	switch {
	case t.exec != nil:
		before := len(env.created)
		out, err = t.exec(ctx, env, args)
		if t.write {
			// Proposals are audited by createPending (with the action id and preview).
			if err != nil {
				cl.record(ctx, db, conv, AuditLog{Event: EventActionProposed, Tool: name, Args: redactArgs(args), Status: "error", Error: err.Error()})
			}
			_ = before
			return out, err
		}
	default:
		out, err = t.run(ctx, application.NewReportQuery(db), args)
	}
	e := AuditLog{Event: EventToolRead, Tool: name, Args: redactArgs(args), Status: "ok", DurationMs: time.Since(start).Milliseconds()}
	if err != nil {
		e.Status, e.Error = "error", err.Error()
	} else if b, mErr := json.Marshal(out); mErr == nil {
		e.ResultBytes = len(b)
	}
	cl.record(ctx, db, conv, e)
	return out, err
}

func findTool(name string) *tool {
	for i := range tools {
		if tools[i].Name == name {
			return &tools[i]
		}
	}
	for i := range chatOnlyTools {
		if chatOnlyTools[i].Name == name {
			return &chatOnlyTools[i]
		}
	}
	return nil
}
