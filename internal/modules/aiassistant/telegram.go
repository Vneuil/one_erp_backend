package aiassistant

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/crypto"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type tgUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type tgMessage struct {
	MessageID int64   `json:"message_id"`
	From      *tgUser `json:"from"`
	Chat      struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	Text string `json:"text"`
}

type tgUpdate struct {
	UpdateID      int64      `json:"update_id"`
	Message       *tgMessage `json:"message"`
	CallbackQuery *struct {
		ID      string     `json:"id"`
		From    tgUser     `json:"from"`
		Message *tgMessage `json:"message"`
		Data    string     `json:"data"`
	} `json:"callback_query"`
}

const tgHelp = "Halo! Saya Asisten AI Manna ERP.\n\nUntuk memakai bot ini, hubungkan akun Anda: buka Asisten AI di aplikasi Manna ERP, pilih \"Hubungkan Telegram\", lalu kirim kode yang tampil ke sini dengan format:\nLINK KODE\n\nSetelah terhubung, tanyakan stok, penjualan, piutang, dan lainnya. Perintah: /new (percakapan baru), /help."

// TelegramWebhook receives updates for ONE company's bot. It is public (no JWT),
// so everything depends on the secret header registered with Telegram.
func (h *Handler) TelegramWebhook(c *fiber.Ctx) error {
	companyID, err := uuid.Parse(c.Params("companyId"))
	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}
	if h.central != nil {
		if active, err := licenseActive(c, h.central, companyID); err == nil && !active {
			return c.SendStatus(fiber.StatusOK) // ignore silently
		}
	}
	db, err := h.manager.GetDB(c.UserContext(), companyID)
	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}
	if err := ensureSchema(db); err != nil {
		return c.SendStatus(fiber.StatusInternalServerError)
	}
	s, err := load(db)
	if err != nil || s == nil || !s.TelegramEnabled || s.TelegramToken == "" || s.TelegramSecret == "" {
		return c.SendStatus(fiber.StatusNotFound)
	}
	secret, err := crypto.Decrypt(s.TelegramSecret)
	if err != nil || secret == "" ||
		subtle.ConstantTimeCompare([]byte(c.Get("X-Telegram-Bot-Api-Secret-Token")), []byte(secret)) != 1 {
		return c.SendStatus(fiber.StatusUnauthorized)
	}
	token, err := crypto.Decrypt(s.TelegramToken)
	if err != nil {
		return c.SendStatus(fiber.StatusInternalServerError)
	}
	var upd tgUpdate
	if err := json.Unmarshal(c.Body(), &upd); err != nil {
		return c.SendStatus(fiber.StatusOK)
	}

	// Answer fast (Telegram retries slow webhooks); work continues detached.
	sess := &tgSession{h: h, db: db, s: s, cl: tgClient{token}, companyID: companyID}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("telegram update panicked", "recover", fmt.Sprint(r))
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		defer cancel()
		sess.handle(ctx, upd)
	}()
	return c.SendStatus(fiber.StatusOK)
}

type tgSession struct {
	h         *Handler
	db        *gorm.DB
	s         *Settings
	cl        tgClient
	companyID uuid.UUID
}

// firstSeen records the update id; a duplicate delivery returns false.
func (t *tgSession) firstSeen(ctx context.Context, key string) bool {
	err := t.db.WithContext(audit.WithSkip(ctx)).Create(&ChannelEvent{ID: uuid.New(), CreatedAt: time.Now().UTC(), EventKey: key}).Error
	return err == nil
}

func (t *tgSession) channelSession(chatID int64, from tgUser) *chanSession {
	return &chanSession{
		h: t.h, db: t.db, s: t.s, companyID: t.companyID, channel: channelTelegram,
		ext: strconv.FormatInt(from.ID, 10), help: tgHelp,
		send: func(ctx context.Context, text string, buttons []chanButton) {
			var rows [][]tgButton
			if len(buttons) > 0 {
				row := make([]tgButton, 0, len(buttons))
				for _, b := range buttons {
					row = append(row, tgButton{Text: b.Text, CallbackData: b.ID})
				}
				rows = [][]tgButton{row}
			}
			if err := t.cl.send(ctx, chatID, plainText(text), rows); err != nil {
				slog.Warn("telegram send failed", "error", err)
			}
		},
		typing: func(ctx context.Context) { t.cl.typing(ctx, chatID) },
	}
}

func (t *tgSession) handle(ctx context.Context, u tgUpdate) {
	if !t.firstSeen(ctx, "tg:"+strconv.FormatInt(u.UpdateID, 10)) {
		return
	}
	switch {
	case u.CallbackQuery != nil:
		cq := u.CallbackQuery
		if cq.From.IsBot || cq.Message == nil || cq.Message.Chat.Type != "private" || cq.Message.Chat.ID != cq.From.ID {
			t.cl.answerCallback(ctx, cq.ID, "Tidak didukung.")
			return
		}
		sess := t.channelSession(cq.Message.Chat.ID, cq.From)
		t.cl.clearButtons(ctx, cq.Message.Chat.ID, cq.Message.MessageID) // a card can be pressed once
		toast, _ := sess.onButton(ctx, cq.Data)
		t.cl.answerCallback(ctx, cq.ID, toast)
	case u.Message != nil && u.Message.From != nil && u.Message.Text != "":
		m := u.Message
		// Private chats only: a group would expose answers to other members.
		if m.From.IsBot || m.Chat.Type != "private" || m.Chat.ID != m.From.ID {
			return
		}
		name := strings.TrimSpace(m.From.FirstName)
		if m.From.Username != "" {
			name = "@" + m.From.Username
		}
		t.channelSession(m.Chat.ID, *m.From).onText(ctx, strings.TrimSpace(m.Text), name)
	}
}
