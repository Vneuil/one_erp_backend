package aiassistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/google/uuid"
)

const (
	actionTTL         = 10 * time.Minute
	maxPendingPerUser = 5
)

type previewLine struct {
	Label  string `json:"label"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// plan is what a propose_* tool produces: a fully resolved, validated request
// plus a human-readable preview. Nothing has been changed yet.
type plan struct {
	Module, Action, Risk, Summary string
	Lines                         []previewLine
	Method, Path                  string
	Body                          any
	EntityTable, EntityID         string
	EntityLabel, ConfirmPhrase    string
}

func argsHash(userID uuid.UUID, method, path, body string) string {
	sum := sha256.Sum256([]byte(userID.String() + "|" + method + "|" + path + "|" + body))
	return hex.EncodeToString(sum[:])
}

// createPending stores the plan, audits the proposal, and reports the action to
// the caller so the UI can show a confirmation card.
func createPending(ctx context.Context, env *toolEnv, tool string, p plan) (*PendingAction, error) {
	bg := audit.WithSkip(ctx)
	var open int64
	env.db.WithContext(bg).Model(&PendingAction{}).
		Where("user_id = ? AND status = ? AND expires_at > ?", env.cl.UserID, StatusPending, time.Now().UTC()).Count(&open)
	if open >= maxPendingPerUser {
		return nil, fmt.Errorf("terlalu banyak aksi menunggu konfirmasi (maks %d); minta pengguna mengonfirmasi atau membatalkan yang ada dulu", maxPendingPerUser)
	}
	body := ""
	if p.Body != nil {
		b, err := json.Marshal(p.Body)
		if err != nil {
			return nil, err
		}
		body = string(b)
	}
	preview, _ := json.Marshal(p.Lines)
	a := &PendingAction{
		UserID: env.cl.UserID, ConversationID: env.conv, Channel: env.cl.Channel,
		Tool: tool, Module: p.Module, Action: p.Action, Risk: p.Risk, Summary: p.Summary,
		PreviewJSON: string(preview), Method: p.Method, Path: p.Path, BodyJSON: body,
		ArgsHash: argsHash(env.cl.UserID, p.Method, p.Path, body), ConfirmPhrase: p.ConfirmPhrase,
		Status: StatusPending, ExpiresAt: time.Now().UTC().Add(actionTTL),
		EntityTable: p.EntityTable, EntityID: p.EntityID, EntityLabel: p.EntityLabel,
	}
	if err := env.db.WithContext(bg).Create(a).Error; err != nil {
		return nil, err
	}
	// Fail closed: an action that cannot be audited is not offered.
	if err := env.cl.recordErr(ctx, env.db, env.conv, AuditLog{
		Event: EventActionProposed, Tool: tool, Status: "ok", ActionID: a.ID.String(),
		Module: p.Module, Action: p.Action, EntityTable: p.EntityTable, EntityID: p.EntityID,
		EntityLabel: p.EntityLabel, Preview: truncate(string(preview), 3000),
	}); err != nil {
		env.db.WithContext(bg).Delete(a)
		return nil, fmt.Errorf("audit gagal ditulis, aksi dibatalkan")
	}
	env.created = append(env.created, a)
	return a, nil
}

// proposalReply is the text the model receives. It must not suggest the change happened.
func proposalReply(a *PendingAction) map[string]any {
	msg := "Usulan aksi sudah dibuat dan MENUNGGU konfirmasi pengguna lewat kartu konfirmasi. BELUM ada data yang berubah. " +
		"Jangan menyatakan aksi sudah dilakukan; minta pengguna memeriksa kartu lalu menekan Konfirmasi atau Batal."
	if a.Risk == "high" {
		msg += " Aksi ini berisiko tinggi: pengguna harus mengetik ulang kode konfirmasi pada kartu."
	}
	return map[string]any{"status": "menunggu_konfirmasi", "actionId": a.ID, "ringkasan": a.Summary, "catatan": msg}
}

func linesToText(lines []previewLine) string {
	var b strings.Builder
	for _, l := range lines {
		if l.Before != "" {
			fmt.Fprintf(&b, "%s: %s → %s\n", l.Label, l.Before, l.After)
		} else {
			fmt.Fprintf(&b, "%s: %s\n", l.Label, l.After)
		}
	}
	return b.String()
}
