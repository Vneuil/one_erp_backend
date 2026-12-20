package aiassistant

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/license"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The AI uses the ONE shared platform WhatsApp number (the same Cloud API number
// the Omnichannel Inbox receives on). Because that number serves every company,
// the sender, not the destination number, decides the company: an index in the
// control-plane DB maps a linked phone to its company, and a link code to the
// company that issued it. Pesan dari nomor lain (pelanggan) tetap ke Inbox.

// WhatsAppPhoneIndex routes a linked phone (digits only, E.164 without +) to the
// company and user it belongs to. Control-plane table, like whatsappregistry.
type WhatsAppPhoneIndex struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	CreatedAt time.Time
	Phone     string    `gorm:"type:varchar(30);uniqueIndex;not null"`
	CompanyID uuid.UUID `gorm:"type:uuid;not null;index"`
	UserID    uuid.UUID `gorm:"type:uuid;not null"`
}

func (WhatsAppPhoneIndex) TableName() string { return "ai_whatsapp_phone_index" }

// WhatsAppLinkIndex lets an inbound "LINK <kode>" (which carries no company) find
// the company whose tenant DB holds the code. Only the hash is stored.
type WhatsAppLinkIndex struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	CreatedAt time.Time
	CodeHash  string    `gorm:"type:varchar(64);uniqueIndex;not null"`
	CompanyID uuid.UUID `gorm:"type:uuid;not null"`
	ExpiresAt time.Time `gorm:"not null;index"`
}

func (WhatsAppLinkIndex) TableName() string { return "ai_whatsapp_link_index" }

func upsertPhoneIndex(ctx context.Context, central *gorm.DB, phone string, companyID, userID uuid.UUID) error {
	row := WhatsAppPhoneIndex{ID: uuid.New(), CreatedAt: time.Now().UTC(), Phone: phone, CompanyID: companyID, UserID: userID}
	return central.WithContext(audit.WithSkip(ctx)).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "phone"}}, DoUpdates: clause.AssignmentColumns([]string{"company_id", "user_id"}),
	}).Create(&row).Error
}

// --- platform configuration (env), set once from main ---

type waPlatform struct {
	PhoneNumberID string
	AccessToken   string
	APIVersion    string
	Number        string // display number (digits) for wa.me links
}

var (
	wa        waPlatform
	waGraph   = "https://graph.facebook.com"
	waDefault *Handler
)

// SetWhatsApp enables the WhatsApp channel. Call only when the Cloud API is
// configured AND webhook signature verification is on (WHATSAPP_APP_SECRET),
// otherwise anyone could forge inbound messages.
func SetWhatsApp(phoneNumberID, accessToken, apiVersion, displayNumber string) {
	if apiVersion == "" {
		apiVersion = "v20.0"
	}
	wa = waPlatform{PhoneNumberID: phoneNumberID, AccessToken: accessToken, APIVersion: apiVersion, Number: digitsOnly(displayNumber)}
}

func waAvailable() bool { return wa.PhoneNumberID != "" && wa.AccessToken != "" && waDefault != nil }

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// WhatsAppInboundHook returns the function the omnichannel webhook calls for every
// inbound message. It reports true when the AI consumed the message, so the
// Inbox never stores staff/AI chats.
func WhatsAppInboundHook() func(ctx context.Context, phoneNumberID, from, name, msgID, msgType, text, buttonID string) bool {
	return func(ctx context.Context, phoneNumberID, from, name, msgID, msgType, text, buttonID string) bool {
		if waDefault == nil {
			return false
		}
		return waDefault.waInbound(ctx, phoneNumberID, from, name, msgID, msgType, text, buttonID)
	}
}

// --- Graph API client ---

func waPost(ctx context.Context, payload map[string]any) error {
	payload["messaging_product"] = "whatsapp"
	url := fmt.Sprintf("%s/%s/%s/messages", waGraph, wa.APIVersion, wa.PhoneNumberID)
	var out map[string]any
	return postJSON(ctx, url, map[string]string{"Authorization": "Bearer " + wa.AccessToken}, payload, &out)
}

func waSendText(ctx context.Context, to, text string) error {
	var first error
	for _, chunk := range splitMessage(text, 3800) {
		if err := waPost(ctx, map[string]any{"to": to, "type": "text", "text": map[string]any{"body": chunk, "preview_url": false}}); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// waSendButtons sends reply buttons (max 3, titles max 20 chars).
func waSendButtons(ctx context.Context, to, body string, buttons []chanButton) error {
	rows := make([]map[string]any, 0, len(buttons))
	for _, b := range buttons {
		if len(rows) == 3 {
			break
		}
		rows = append(rows, map[string]any{"type": "reply", "reply": map[string]any{"id": b.ID, "title": truncate(b.Text, 20)}})
	}
	return waPost(ctx, map[string]any{"to": to, "type": "interactive", "interactive": map[string]any{
		"type": "button", "body": map[string]any{"text": truncate(body, 1000)}, "action": map[string]any{"buttons": rows},
	}})
}

// --- inbound ---

var (
	waSeen     sync.Map // message id -> time first seen (fast path against Meta retries)
	waLinkCode = regexp.MustCompile(`^[A-HJKMNP-Z2-9]{8}$`)
)

func waSeenBefore(id string) bool {
	if id == "" {
		return false
	}
	now := time.Now()
	waSeen.Range(func(k, v any) bool {
		if now.Sub(v.(time.Time)) > time.Hour {
			waSeen.Delete(k)
		}
		return true
	})
	_, loaded := waSeen.LoadOrStore(id, now)
	return loaded
}

const waHelp = "Halo! Saya Asisten AI Manna ERP.\n\nUntuk memakai layanan ini, hubungkan akun Anda: buka Asisten AI di aplikasi Manna ERP, pilih \"Hubungkan WhatsApp\", lalu kirim pesan yang tampil ke nomor ini dengan format:\nLINK KODE\n\nSetelah terhubung, tanyakan stok, penjualan, piutang, dan lainnya. Perintah: /new (percakapan baru), /help."

func (h *Handler) waInbound(ctx context.Context, phoneNumberID, from, name, msgID, msgType, text, buttonID string) bool {
	if !waAvailable() || phoneNumberID != wa.PhoneNumberID {
		return false // a tenant's own connected number: not ours
	}
	phone := digitsOnly(from)
	if phone == "" {
		return false
	}
	body := strings.TrimSpace(text)
	if msgType == "interactive" {
		body = strings.TrimSpace(buttonID)
	}

	// Who is this? A linked phone, or someone presenting a link code.
	var companyID uuid.UUID
	isLink := false
	if m := linkCmd.FindStringSubmatch(body); m != nil && waLinkCode.MatchString(normalizeLinkCode(m[1])) {
		isLink = true
		var li WhatsAppLinkIndex
		if err := h.central.WithContext(ctx).Where("code_hash = ? AND expires_at > ?", hashToken(normalizeLinkCode(m[1])), time.Now().UTC()).First(&li).Error; err == nil {
			companyID = li.CompanyID
		}
	}
	if companyID == uuid.Nil {
		var idx WhatsAppPhoneIndex
		if err := h.central.WithContext(ctx).Where("phone = ?", phone).First(&idx).Error; err == nil {
			companyID = idx.CompanyID
		}
	}
	if companyID == uuid.Nil && !isLink {
		return false // unknown sender: an ordinary customer message for the Inbox
	}
	if waSeenBefore(msgID) {
		return true
	}

	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("whatsapp update panicked", "recover", fmt.Sprint(r))
			}
		}()
		bg, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		defer cancel()
		h.waProcess(bg, companyID, phone, name, msgID, msgType, body, buttonID)
	}()
	return true
}

func (h *Handler) waProcess(ctx context.Context, companyID uuid.UUID, phone, name, msgID, msgType, body, buttonID string) {
	say := func(text string) {
		if err := waSendText(ctx, phone, plainText(text)); err != nil {
			slog.Warn("whatsapp send failed", "error", err)
		}
	}
	if companyID == uuid.Nil { // link attempt with an unknown/expired code
		say("Kode tidak valid atau sudah kedaluwarsa. Buat kode baru di aplikasi Manna ERP.")
		return
	}
	if active, err := license.IsActive(ctx, h.central, companyID); err == nil && !active {
		return
	}
	db, err := h.manager.GetDB(ctx, companyID)
	if err != nil {
		return
	}
	if err := ensureSchema(db); err != nil {
		return
	}
	if err := db.WithContext(audit.WithSkip(ctx)).Create(&ChannelEvent{ID: uuid.New(), CreatedAt: time.Now().UTC(), EventKey: "wa:" + msgID}).Error; err != nil && msgID != "" {
		return // already processed
	}
	s, err := load(db)
	if err != nil || s == nil {
		return
	}
	sess := &chanSession{
		h: h, db: db, s: s, companyID: companyID, channel: channelWhatsApp, ext: phone, help: waHelp,
		send: func(ctx context.Context, text string, buttons []chanButton) {
			if len(buttons) == 0 {
				say(text)
				return
			}
			// Reply buttons have a short body limit: details go as text, the question as the button body.
			say(text)
			if err := waSendButtons(ctx, phone, "Pilih tindakan untuk usulan di atas:", buttons); err != nil {
				slog.Warn("whatsapp buttons failed", "error", err)
			}
		},
		typing: func(context.Context) {},
	}
	switch {
	case msgType == "interactive":
		toast, _ := sess.onButton(ctx, buttonID)
		if toast != "" && toast != "Diproses." {
			say(toast)
		}
	case msgType == "text":
		sess.onText(ctx, body, name)
	default:
		if sess.identity(ctx) != nil {
			say("Saat ini saya hanya memahami pesan teks.")
		}
	}
}
