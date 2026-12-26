package aiassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type actionView struct {
	PendingAction
	Lines []previewLine `json:"lines"`
	// ConfirmHint is true for high-risk actions: the UI must ask the user to retype the code.
	NeedsPhrase bool   `json:"needsPhrase"`
	PhraseHint  string `json:"phraseHint,omitempty"`
}

func toView(a PendingAction) actionView {
	v := actionView{PendingAction: a, NeedsPhrase: a.ConfirmPhrase != ""}
	_ = json.Unmarshal([]byte(a.PreviewJSON), &v.Lines)
	if v.NeedsPhrase {
		v.PhraseHint = a.ConfirmPhrase // shown on the card; typing it is a deliberate act, not a secret
	}
	return v
}

// toViews is the shape the confirmation card reads; a raw PendingAction has no
// preview lines and crashes the web page.
func toViews(items []*PendingAction) []actionView {
	views := make([]actionView, 0, len(items))
	for _, a := range items {
		views = append(views, toView(*a))
	}
	return views
}

func (h *Handler) ownAction(c *fiber.Ctx, db *gorm.DB) (*PendingAction, error) {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return nil, apperrors.NewBadRequest("Invalid id")
	}
	var a PendingAction
	if err := db.Where("id = ? AND user_id = ?", id, actor.UserIDFrom(c.UserContext())).First(&a).Error; err != nil {
		return nil, apperrors.NewNotFound("Aksi tidak ditemukan")
	}
	return &a, nil
}

func (h *Handler) ListActions(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	q := db.Where("user_id = ?", actor.UserIDFrom(c.UserContext()))
	if v := c.Query("conversationId"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			q = q.Where("conversation_id = ?", id)
		}
	}
	var items []PendingAction
	if err := q.Order("created_at desc").Limit(50).Find(&items).Error; err != nil {
		return err
	}
	now := time.Now().UTC()
	views := make([]actionView, 0, len(items))
	for _, a := range items {
		if a.Status == StatusPending && now.After(a.ExpiresAt) {
			a.Status = StatusExpired
		}
		views = append(views, toView(a))
	}
	return response.OK(c, "OK", views)
}

func (h *Handler) CancelAction(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	a, err := h.ownAction(c, db)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	res := db.WithContext(audit.WithSkip(c.UserContext())).Model(&PendingAction{}).
		Where("id = ? AND status = ?", a.ID, StatusPending).
		Updates(map[string]any{"status": StatusCancelled, "resolved_at": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperrors.NewBadRequest("Aksi ini sudah tidak menunggu konfirmasi")
	}
	cl := callerFromFiber(c, "web")
	cl.record(c.UserContext(), db, a.ConversationID, AuditLog{Event: EventActionCancelled, Tool: a.Tool, Status: "ok",
		ActionID: a.ID.String(), Module: a.Module, Action: a.Action, EntityTable: a.EntityTable, EntityID: a.EntityID, EntityLabel: a.EntityLabel})
	return response.OK(c, "Aksi dibatalkan", nil)
}

// ConfirmAction (web) is plain code: the LLM cannot reach it.
func (h *Handler) ConfirmAction(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	a, err := h.ownAction(c, db)
	if err != nil {
		return err
	}
	if a.Channel != "web" {
		return apperrors.NewBadRequest("Aksi ini harus dikonfirmasi di kanal tempat aksi dibuat (" + a.Channel + ").")
	}
	var in struct {
		Phrase string `json:"phrase"`
	}
	_ = c.BodyParser(&in)
	s, err := load(db)
	if err != nil {
		return err
	}
	msg, err := executeAction(c.UserContext(), c.UserContext(), db, callerFromFiber(c, "web"), a, in.Phrase, s != nil && s.WriteEnabled)
	if err != nil {
		return err
	}
	return response.OK(c, msg, fiber.Map{"status": StatusExecuted, "message": msg})
}

// executeAction is the ONLY path that turns a proposal into a change, shared by
// every channel. Checks, in order: write switch, state, expiry, integrity hash,
// retyped phrase (high risk), live RBAC, audit-first, atomic claim, execute once.
// userCtx must carry the caller's live permissions.
func executeAction(ctx, userCtx context.Context, db *gorm.DB, cl Caller, a *PendingAction, phrase string, writeOn bool) (string, error) {
	bg := audit.WithSkip(ctx)
	auditBase := AuditLog{Tool: a.Tool, ActionID: a.ID.String(), Module: a.Module, Action: a.Action,
		EntityTable: a.EntityTable, EntityID: a.EntityID, EntityLabel: a.EntityLabel}
	ev := func(event, status, errMsg string) AuditLog {
		e := auditBase
		e.Event, e.Status, e.Error = event, status, errMsg
		return e
	}

	if !writeOn || loopbackApp == nil {
		return "", apperrors.NewForbidden("Aksi tulis lewat AI tidak diaktifkan untuk kanal ini.")
	}
	if a.UserID != cl.UserID {
		return "", apperrors.NewNotFound("Aksi tidak ditemukan")
	}
	if a.Status != StatusPending {
		return "", apperrors.NewBadRequest("Aksi ini sudah tidak menunggu konfirmasi (status: " + a.Status + ")")
	}
	if time.Now().UTC().After(a.ExpiresAt) {
		db.WithContext(bg).Model(&PendingAction{}).Where("id = ? AND status = ?", a.ID, StatusPending).
			Updates(map[string]any{"status": StatusExpired, "resolved_at": time.Now().UTC()})
		cl.record(ctx, db, a.ConversationID, ev(EventActionExpired, "expired", ""))
		return "", apperrors.NewBadRequest("Aksi sudah kedaluwarsa. Minta asisten membuat usulan baru.")
	}
	if argsHash(a.UserID, a.Method, a.Path, a.BodyJSON) != a.ArgsHash {
		cl.record(ctx, db, a.ConversationID, ev(EventActionFailed, "error", "integrity hash mismatch"))
		return "", apperrors.NewBadRequest("Data aksi tidak valid. Minta asisten membuat usulan baru.")
	}
	if a.ConfirmPhrase != "" && !strings.EqualFold(strings.TrimSpace(phrase), strings.TrimSpace(a.ConfirmPhrase)) {
		return "", apperrors.NewBadRequest("Kode konfirmasi tidak cocok. Ketik ulang kode persis seperti pada kartu.")
	}
	if !canUseTool(userCtx, a.Tool) {
		cl.record(ctx, db, a.ConversationID, ev(EventPermissionDenied, "denied", "permission revoked before confirm"))
		return "", apperrors.NewForbidden("Peran Anda tidak lagi memiliki izin untuk aksi ini.")
	}

	// Claim the action atomically so a double click or a retry runs it once.
	claim := db.WithContext(bg).Model(&PendingAction{}).
		Where("id = ? AND status = ?", a.ID, StatusPending).Update("status", StatusExecuting)
	if claim.Error != nil {
		return "", claim.Error
	}
	if claim.RowsAffected == 0 {
		return "", apperrors.NewBadRequest("Aksi ini sedang atau sudah diproses")
	}
	// Fail closed: no audit row, no change.
	if err := cl.recordErr(ctx, db, a.ConversationID, ev(EventActionConfirmed, "ok", "")); err != nil {
		db.WithContext(bg).Model(&PendingAction{}).Where("id = ?", a.ID).Update("status", StatusPending)
		return "", apperrors.NewInternal(fmt.Errorf("audit write failed: %w", err), "Audit AI gagal dicatat; aksi tidak dijalankan.")
	}

	res, err := callAPI(ctx, cl, a.ID.String(), a.Method, a.Path, []byte(a.BodyJSON))
	now := time.Now().UTC()
	upd := map[string]any{"resolved_at": now}
	var outMsg string
	switch {
	case err != nil:
		upd["status"], upd["result_message"] = StatusFailed, truncate(err.Error(), 500)
		cl.record(ctx, db, a.ConversationID, ev(EventActionFailed, "error", err.Error()))
		outMsg = "Aksi gagal dijalankan: " + err.Error()
	case !res.ok():
		upd["status"], upd["result_status"], upd["result_message"] = StatusFailed, res.Status, truncate(res.Message, 500)
		cl.record(ctx, db, a.ConversationID, ev(EventActionFailed, "error", fmt.Sprintf("%d: %s", res.Status, res.Message)))
		outMsg = fmt.Sprintf("Aksi ditolak oleh sistem (%d): %s", res.Status, res.Message)
	default:
		entityID := a.EntityID
		if entityID == "" {
			var d struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(res.Data, &d) == nil {
				entityID = d.ID
			}
		}
		upd["status"], upd["result_status"], upd["result_message"], upd["entity_id"] = StatusExecuted, res.Status, truncate(res.Message, 500), entityID
		e := ev(EventActionExecuted, "ok", "")
		e.EntityID = entityID
		cl.record(ctx, db, a.ConversationID, e)
		outMsg = "Berhasil: " + a.Summary + "."
		var doc struct {
			InvoiceNumber string `json:"invoiceNumber"`
		}
		if json.Unmarshal(res.Data, &doc) == nil && doc.InvoiceNumber != "" {
			outMsg += " Nomor invoice: " + doc.InvoiceNumber + "."
		}
		var so struct {
			OrderNumber string `json:"orderNumber"`
		}
		if a.Tool == "propose_create_sales_order" && json.Unmarshal(res.Data, &so) == nil && so.OrderNumber != "" {
			outMsg += " Nomor Sales Order: " + so.OrderNumber + "."
		}
	}
	db.WithContext(bg).Model(&PendingAction{}).Where("id = ?", a.ID).Updates(upd)

	// Keep the thread consistent: the model sees the real outcome on the next turn.
	if a.ConversationID != nil {
		db.WithContext(bg).Create(&Message{ConversationID: *a.ConversationID, Role: "assistant", Content: outMsg})
		db.WithContext(bg).Model(&Conversation{}).Where("id = ?", *a.ConversationID).Update("last_message_at", now)
	}
	if upd["status"] != StatusExecuted {
		return "", apperrors.NewBadRequest(outMsg)
	}
	return outMsg, nil
}
