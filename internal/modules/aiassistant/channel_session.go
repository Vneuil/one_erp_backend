package aiassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/modules/rbac"
	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/divinecoid/one-backend/internal/shared/utils"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	channelTelegram = "telegram"
	channelWhatsApp = "whatsapp"

	conversationIdle = 12 * time.Hour
	linkedHelp       = "Tanyakan data ERP Anda dengan bahasa biasa, mis. \"stok menipis apa saja?\".\nPerintah: /new (percakapan baru), /help."
)

var linkCmd = regexp.MustCompile(`(?i)^/?(?:start|link)\s+([A-Za-z0-9\- ]{6,20})$`)
var phraseCmd = regexp.MustCompile(`(?i)^(?:ya|konfirmasi)\s+(.+)$`)

// --- tiny in-memory rate limiters (per process; fine for a single backend) ---

type limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *limiter) allow(key string, max int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil {
		l.hits = map[string][]time.Time{}
	}
	cut := time.Now().Add(-window)
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= max {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, time.Now())
	return true
}

var (
	msgLimiter  limiter // chat messages per linked user
	linkLimiter limiter // link-code guesses per external account
)

type chanButton struct{ Text, ID string }

// chanSession is one inbound exchange on a chat channel, independent of the
// provider. Everything channel-specific (how to send, typing indicator) is injected.
type chanSession struct {
	h         *Handler
	db        *gorm.DB
	s         *Settings
	companyID uuid.UUID
	channel   string // telegram | whatsapp
	ext       string // telegram user id / whatsapp number (digits)
	help      string // shown to unlinked accounts
	send      func(ctx context.Context, text string, buttons []chanButton)
	typing    func(ctx context.Context)
}

func (c *chanSession) prefix() string {
	if c.channel == channelWhatsApp {
		return "wa:"
	}
	return "tg:"
}

func (c *chanSession) writeOn() bool {
	if !c.s.WriteEnabled {
		return false
	}
	if c.channel == channelWhatsApp {
		return c.s.WhatsAppWrite
	}
	return c.s.TelegramWrite
}

func (c *chanSession) channelEnabled() bool {
	if c.channel == channelWhatsApp {
		return c.s.WhatsAppEnabled
	}
	return c.s.TelegramEnabled
}

func (c *chanSession) identity(ctx context.Context) *ChannelIdentity {
	var ident ChannelIdentity
	err := c.db.WithContext(audit.WithSkip(ctx)).
		Where("channel = ? AND external_id = ? AND revoked_at IS NULL", c.channel, c.ext).First(&ident).Error
	if err != nil {
		return nil
	}
	return &ident
}

// asUser builds the caller and permission context for a linked user, evaluated now.
func (c *chanSession) asUser(ctx context.Context, ident *ChannelIdentity) (Caller, context.Context, error) {
	var u userDomain.User
	if err := c.h.central.WithContext(ctx).Where("id = ?", ident.UserID).First(&u).Error; err != nil {
		return Caller{}, nil, rbac.ErrUserUnavailable
	}
	if !u.IsActive || (u.CompanyID != nil && *u.CompanyID != c.companyID) {
		return Caller{}, nil, rbac.ErrUserUnavailable
	}
	userCtx, err := rbac.ResolveActor(ctx, c.h.central, u.ID)
	if err != nil {
		return Caller{}, nil, err
	}
	userCtx = actor.WithName(userCtx, u.Name)
	cid := c.companyID
	cl := Caller{
		UserID: u.ID, Email: u.Email, Name: u.Name, Channel: c.channel, Source: c.prefix() + c.ext, CompanyID: &cid,
		Claims: &utils.JWTClaims{UserID: u.ID, CompanyID: &cid, Email: u.Email, Role: string(u.Role)},
	}
	return cl, userCtx, nil
}

func (c *chanSession) onText(ctx context.Context, text, displayName string) {
	if m := linkCmd.FindStringSubmatch(text); m != nil {
		if !c.channelEnabled() {
			c.send(ctx, "Kanal ini belum diaktifkan oleh admin perusahaan.", nil)
			return
		}
		c.link(ctx, m[1], displayName)
		return
	}
	ident := c.identity(ctx)
	if strings.EqualFold(text, "/start") || strings.EqualFold(text, "/help") || strings.EqualFold(text, "help") {
		if ident == nil {
			c.send(ctx, c.help, nil)
		} else {
			c.send(ctx, linkedHelp, nil)
		}
		return
	}
	if ident == nil {
		c.send(ctx, c.help, nil) // no data at all for unlinked accounts
		return
	}
	if !c.channelEnabled() {
		c.send(ctx, "Kanal ini sedang dinonaktifkan oleh admin perusahaan.", nil)
		return
	}
	cl, userCtx, err := c.asUser(ctx, ident)
	if err != nil {
		c.send(ctx, "Akun ERP Anda tidak aktif atau tidak ditemukan. Hubungi admin.", nil)
		return
	}
	bg := audit.WithSkip(ctx)
	if strings.EqualFold(text, "/new") {
		c.db.WithContext(bg).Model(&ChannelIdentity{}).Where("id = ?", ident.ID).Update("conversation_id", nil)
		c.send(ctx, "Percakapan baru dimulai.", nil)
		return
	}

	// High-risk confirmation by retyping the code shown on the card ("YA <kode>").
	if m := phraseCmd.FindStringSubmatch(text); m != nil {
		var a PendingAction
		err := c.db.WithContext(bg).Where("user_id = ? AND channel = ? AND status = ? AND expires_at > ? AND LOWER(confirm_phrase) = ?",
			cl.UserID, c.channel, StatusPending, time.Now().UTC(), strings.ToLower(strings.TrimSpace(m[1]))).
			Order("created_at desc").First(&a).Error
		if err == nil {
			c.confirm(ctx, cl, userCtx, &a, m[1])
			return
		}
	}

	c.typing(ctx)
	convID := ""
	if ident.ConversationID != nil {
		var conv Conversation
		if c.db.WithContext(bg).Where("id = ? AND user_id = ?", *ident.ConversationID, cl.UserID).First(&conv).Error == nil &&
			time.Since(conv.LastMessageAt) < conversationIdle {
			convID = conv.ID.String()
		}
	}
	res, err := c.h.runTurn(ctx, userCtx, c.db, cl, c.s, turnRequest{
		ConversationID: convID, Text: text, Channel: c.channel, WriteAllowed: c.writeOn(),
	})
	if err != nil {
		c.send(ctx, userMessage(err), nil)
		return
	}
	if convID != res.Conv.ID.String() {
		c.db.WithContext(bg).Model(&ChannelIdentity{}).Where("id = ?", ident.ID).Update("conversation_id", res.Conv.ID)
	}
	c.send(ctx, res.Reply, nil)
	for _, a := range res.Actions {
		c.sendCard(ctx, a)
	}
}

func (c *chanSession) sendCard(ctx context.Context, a *PendingAction) {
	var lines []previewLine
	_ = json.Unmarshal([]byte(a.PreviewJSON), &lines)
	var b strings.Builder
	fmt.Fprintf(&b, "Usulan aksi (belum dijalankan)\n%s\n\n%s", a.Summary, linesToText(lines))
	var buttons []chanButton
	if a.Risk == "high" {
		fmt.Fprintf(&b, "\nAksi berisiko tinggi. Untuk melanjutkan balas:\nYA %s", a.ConfirmPhrase)
		buttons = []chanButton{{Text: "Batal", ID: "no:" + a.ID.String()}}
	} else {
		buttons = []chanButton{{Text: "Konfirmasi", ID: "ok:" + a.ID.String()}, {Text: "Batal", ID: "no:" + a.ID.String()}}
	}
	fmt.Fprintf(&b, "\nBerlaku %d menit.", int(actionTTL.Minutes()))
	c.send(ctx, b.String(), buttons)
}

func (c *chanSession) confirm(ctx context.Context, cl Caller, userCtx context.Context, a *PendingAction, phrase string) {
	msg, err := executeAction(ctx, userCtx, c.db, cl, a, phrase, c.writeOn())
	if err != nil {
		c.send(ctx, userMessage(err), nil)
		return
	}
	c.send(ctx, msg, nil)
}

// onButton handles a pressed confirm/cancel button. toast is a short answer for
// channels that can show one; consumed says the card should lose its buttons.
func (c *chanSession) onButton(ctx context.Context, data string) (toast string, consumed bool) {
	ident := c.identity(ctx)
	if ident == nil {
		return "Akun belum terhubung.", false
	}
	kind, idStr, ok := strings.Cut(data, ":")
	id, err := uuid.Parse(idStr)
	if !ok || err != nil || (kind != "ok" && kind != "no") {
		return "Tombol tidak valid.", false
	}
	if !c.channelEnabled() {
		return "Kanal dinonaktifkan oleh admin.", false
	}
	cl, userCtx, err := c.asUser(ctx, ident)
	if err != nil {
		return "Akun tidak aktif.", false
	}
	var a PendingAction
	if err := c.db.WithContext(audit.WithSkip(ctx)).Where("id = ? AND user_id = ? AND channel = ?", id, cl.UserID, c.channel).First(&a).Error; err != nil {
		return "Aksi tidak ditemukan.", false
	}
	if kind == "no" {
		res := c.db.WithContext(audit.WithSkip(ctx)).Model(&PendingAction{}).Where("id = ? AND status = ?", a.ID, StatusPending).
			Updates(map[string]any{"status": StatusCancelled, "resolved_at": time.Now().UTC()})
		if res.RowsAffected > 0 {
			cl.record(ctx, c.db, a.ConversationID, AuditLog{Event: EventActionCancelled, Tool: a.Tool, Status: "ok", ActionID: a.ID.String(),
				Module: a.Module, Action: a.Action, EntityTable: a.EntityTable, EntityID: a.EntityID, EntityLabel: a.EntityLabel})
		}
		return "Dibatalkan.", true
	}
	if a.ConfirmPhrase != "" {
		return "Aksi berisiko tinggi: balas dengan kode.", false
	}
	c.confirm(ctx, cl, userCtx, &a, "")
	return "Diproses.", true
}

// link consumes a one-time code created by a logged-in user in the web app.
func (c *chanSession) link(ctx context.Context, raw, displayName string) {
	if !linkLimiter.allow(c.channel+":"+c.ext, 5, 10*time.Minute) {
		c.send(ctx, "Terlalu banyak percobaan kode. Coba lagi 10 menit lagi.", nil)
		return
	}
	bg := audit.WithSkip(ctx)
	code := normalizeLinkCode(raw)
	now := time.Now().UTC()
	var lc LinkCode
	if err := c.db.WithContext(bg).Where("code_hash = ? AND channel = ? AND used_at IS NULL AND expires_at > ?", hashToken(code), c.channel, now).First(&lc).Error; err != nil {
		c.send(ctx, "Kode tidak valid atau sudah kedaluwarsa. Buat kode baru di aplikasi Manna ERP.", nil)
		return
	}
	var existing ChannelIdentity
	found := c.db.WithContext(bg).Where("channel = ? AND external_id = ?", c.channel, c.ext).First(&existing).Error == nil
	if found && existing.RevokedAt == nil && existing.UserID != lc.UserID {
		c.send(ctx, "Akun ini sudah terhubung ke pengguna lain. Minta admin mencabut tautan lama terlebih dahulu.", nil)
		return
	}
	if c.channel == channelWhatsApp {
		// One shared number: a phone can belong to exactly one company.
		var idx WhatsAppPhoneIndex
		if err := c.h.central.WithContext(bg).Where("phone = ?", c.ext).First(&idx).Error; err == nil && idx.CompanyID != c.companyID {
			c.send(ctx, "Nomor ini sudah terhubung ke perusahaan lain. Minta admin perusahaan tersebut mencabutnya.", nil)
			return
		}
	}
	used := c.db.WithContext(bg).Model(&LinkCode{}).Where("id = ? AND used_at IS NULL", lc.ID).Update("used_at", now)
	if used.Error != nil || used.RowsAffected == 0 {
		c.send(ctx, "Kode sudah dipakai.", nil)
		return
	}
	var err error
	if found {
		err = c.db.WithContext(bg).Model(&ChannelIdentity{}).Where("id = ?", existing.ID).Updates(map[string]any{
			"user_id": lc.UserID, "external_name": displayName, "verified_at": now, "revoked_at": nil, "conversation_id": nil}).Error
	} else {
		err = c.db.WithContext(bg).Create(&ChannelIdentity{UserID: lc.UserID, Channel: c.channel, ExternalID: c.ext, ExternalName: displayName, VerifiedAt: now}).Error
	}
	if err == nil && c.channel == channelWhatsApp {
		err = upsertPhoneIndex(ctx, c.h.central, c.ext, c.companyID, lc.UserID)
	}
	if err != nil {
		slog.Error("channel link failed", "channel", c.channel, "error", err)
		c.send(ctx, "Gagal menghubungkan akun. Coba lagi.", nil)
		return
	}
	var u userDomain.User
	c.h.central.WithContext(ctx).Where("id = ?", lc.UserID).First(&u)
	cid := c.companyID
	Caller{UserID: lc.UserID, Email: u.Email, Name: u.Name, Channel: c.channel, Source: c.prefix() + c.ext, CompanyID: &cid}.
		record(ctx, c.db, nil, AuditLog{Event: EventChannelLinked, Status: "ok"})
	suffix := ""
	if strings.TrimSpace(u.Name) != "" {
		suffix = " sebagai " + u.Name
	}
	c.send(ctx, "Akun terhubung"+suffix+". Silakan tanyakan data ERP Anda.\n\n"+linkedHelp, nil)
}
