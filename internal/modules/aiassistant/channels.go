package aiassistant

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/audit"
	"github.com/divinecoid/one-backend/internal/foundation/crypto"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	"github.com/divinecoid/one-backend/internal/shared/actor"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

var publicAPIURL string

// SetPublicURL sets the externally reachable base of this API (e.g.
// https://api.example.com) used to register channel webhooks.
func SetPublicURL(u string) { publicAPIURL = strings.TrimRight(strings.TrimSpace(u), "/") }

const linkCodeTTL = 10 * time.Minute

// Unambiguous alphabet (no 0/O/1/I/L).
const linkAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func newLinkCode() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 8)
	for i, v := range b {
		out[i] = linkAlphabet[int(v)%len(linkAlphabet)]
	}
	return string(out), nil
}

func normalizeLinkCode(s string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(s)))
}

type telegramView struct {
	Enabled     bool   `json:"enabled"`
	WriteOn     bool   `json:"writeEnabled"`
	HasToken    bool   `json:"hasToken"`
	BotUsername string `json:"botUsername"`
	WebhookURL  string `json:"webhookUrl,omitempty"`
}

func telegramViewOf(s *Settings, companyID uuid.UUID) telegramView {
	v := telegramView{}
	if s == nil {
		return v
	}
	v.Enabled, v.WriteOn, v.HasToken, v.BotUsername = s.TelegramEnabled, s.TelegramWrite, s.TelegramToken != "", s.TelegramBotUsername
	if publicAPIURL != "" {
		v.WebhookURL = fmt.Sprintf("%s/api/v1/ai/telegram/webhook/%s", publicAPIURL, companyID)
	}
	return v
}

func companyIDOf(c *fiber.Ctx) (uuid.UUID, error) {
	claims := middleware.CurrentUser(c)
	if claims == nil || claims.CompanyID == nil {
		return uuid.Nil, apperrors.NewBadRequest("No active company.")
	}
	return *claims.CompanyID, nil
}

func (h *Handler) GetTelegram(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	cid, err := companyIDOf(c)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", telegramViewOf(s, cid))
}

// SaveTelegram (admin: needs ai-assistant edit via Enforce) stores the bot token,
// verifies it with getMe and registers the webhook with a fresh secret.
func (h *Handler) SaveTelegram(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	cid, err := companyIDOf(c)
	if err != nil {
		return err
	}
	var in struct {
		BotToken     string `json:"botToken"`
		Enabled      *bool  `json:"enabled"`
		WriteEnabled *bool  `json:"writeEnabled"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	if s == nil {
		return apperrors.NewBadRequest("Simpan penyedia AI dan API key terlebih dahulu.")
	}
	ctx := c.UserContext()

	if tok := strings.TrimSpace(in.BotToken); tok != "" {
		username, err := tgClient{tok}.getMe(ctx)
		if err != nil {
			return apperrors.NewBadRequest("Token bot ditolak Telegram: " + userSafeTelegramErr(err, tok))
		}
		enc, err := crypto.Encrypt(tok)
		if err != nil {
			return apperrors.NewInternal(err)
		}
		s.TelegramToken, s.TelegramBotUsername = enc, username
	}
	if in.WriteEnabled != nil {
		s.TelegramWrite = *in.WriteEnabled
	}
	if in.Enabled != nil {
		s.TelegramEnabled = *in.Enabled
	}
	if s.TelegramEnabled && s.TelegramToken == "" {
		return apperrors.NewBadRequest("Isi token bot Telegram terlebih dahulu.")
	}

	if s.TelegramToken != "" {
		token, err := crypto.Decrypt(s.TelegramToken)
		if err != nil {
			return apperrors.NewInternal(err)
		}
		if s.TelegramEnabled {
			if publicAPIURL == "" {
				return apperrors.NewBadRequest("PUBLIC_API_BASE_URL belum diatur di server; webhook Telegram tidak dapat didaftarkan.")
			}
			secret := ""
			if s.TelegramSecret != "" {
				secret, _ = crypto.Decrypt(s.TelegramSecret)
			}
			if secret == "" {
				b := make([]byte, 24)
				if _, err := rand.Read(b); err != nil {
					return apperrors.NewInternal(err)
				}
				secret = hex.EncodeToString(b)
				if s.TelegramSecret, err = crypto.Encrypt(secret); err != nil {
					return apperrors.NewInternal(err)
				}
			}
			if err := (tgClient{token}).setWebhook(ctx, fmt.Sprintf("%s/api/v1/ai/telegram/webhook/%s", publicAPIURL, cid), secret); err != nil {
				return apperrors.NewBadRequest("Gagal mendaftarkan webhook Telegram: " + userSafeTelegramErr(err, token))
			}
		} else {
			_ = (tgClient{token}).deleteWebhook(ctx)
		}
	}
	if err := db.WithContext(audit.WithSkip(ctx)).Save(s).Error; err != nil {
		return err
	}
	return response.OK(c, "Pengaturan Telegram tersimpan", telegramViewOf(s, cid))
}

func userSafeTelegramErr(err error, token string) string {
	return truncate(strings.ReplaceAll(err.Error(), token, "***"), 200)
}

// --- linking (any chat user) ---

type whatsappView struct {
	Available bool   `json:"available"` // platform number configured on the server
	Enabled   bool   `json:"enabled"`
	WriteOn   bool   `json:"writeEnabled"`
	Number    string `json:"number,omitempty"`
}

func whatsappViewOf(s *Settings) whatsappView {
	v := whatsappView{Available: waAvailable(), Number: wa.Number}
	if s != nil {
		v.Enabled, v.WriteOn = s.WhatsAppEnabled, s.WhatsAppWrite
	}
	return v
}

type channelsView struct {
	Telegram   telegramView      `json:"telegram"`
	WhatsApp   whatsappView      `json:"whatsapp"`
	Identities []ChannelIdentity `json:"identities"`
}

func (h *Handler) GetWhatsApp(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	return response.OK(c, "OK", whatsappViewOf(s))
}

// SaveWhatsApp (admin) switches the shared WhatsApp number on for this company's staff.
func (h *Handler) SaveWhatsApp(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	var in struct {
		Enabled      *bool `json:"enabled"`
		WriteEnabled *bool `json:"writeEnabled"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	if s == nil {
		return apperrors.NewBadRequest("Simpan penyedia AI dan API key terlebih dahulu.")
	}
	if in.Enabled != nil {
		if *in.Enabled && !waAvailable() {
			return apperrors.NewBadRequest("Nomor WhatsApp platform belum dikonfigurasi di server.")
		}
		s.WhatsAppEnabled = *in.Enabled
	}
	if in.WriteEnabled != nil {
		s.WhatsAppWrite = *in.WriteEnabled
	}
	if err := db.WithContext(audit.WithSkip(c.UserContext())).Save(s).Error; err != nil {
		return err
	}
	return response.OK(c, "Pengaturan WhatsApp tersimpan", whatsappViewOf(s))
}

// CreateWhatsAppLinkCode: the code is stored in the tenant DB (for consumption) and
// its hash in the control plane (so an inbound message can find the company).
func (h *Handler) CreateWhatsAppLinkCode(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	cid, err := companyIDOf(c)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	if s == nil || !s.WhatsAppEnabled || !waAvailable() {
		return apperrors.NewBadRequest("WhatsApp belum diaktifkan oleh admin.")
	}
	code, err := newLinkCode()
	if err != nil {
		return apperrors.NewInternal(err)
	}
	exp := time.Now().UTC().Add(linkCodeTTL)
	bg := audit.WithSkip(c.UserContext())
	row := LinkCode{UserID: actor.UserIDFrom(c.UserContext()), Channel: channelWhatsApp, CodeHash: hashToken(code), ExpiresAt: exp}
	if err := db.WithContext(bg).Create(&row).Error; err != nil {
		return err
	}
	idx := WhatsAppLinkIndex{ID: uuid.New(), CreatedAt: time.Now().UTC(), CodeHash: row.CodeHash, CompanyID: cid, ExpiresAt: exp}
	if err := h.central.WithContext(bg).Create(&idx).Error; err != nil {
		return err
	}
	resp := fiber.Map{"code": code, "expiresAt": exp, "number": wa.Number, "message": "LINK " + code}
	if wa.Number != "" {
		resp["deepLink"] = fmt.Sprintf("https://wa.me/%s?text=%s", wa.Number, "LINK%20"+code)
	}
	return response.Created(c, "Kode dibuat", resp)
}

func (h *Handler) ListChannels(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	cid, err := companyIDOf(c)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	var ids []ChannelIdentity
	q := db.Where("revoked_at IS NULL")
	if c.Query("all") == "1" && canViewAuditLog(c) {
		// admin overview
	} else {
		q = q.Where("user_id = ?", actor.UserIDFrom(c.UserContext()))
	}
	if err := q.Order("created_at desc").Find(&ids).Error; err != nil {
		return err
	}
	return response.OK(c, "OK", channelsView{Telegram: telegramViewOf(s, cid), WhatsApp: whatsappViewOf(s), Identities: ids})
}

func (h *Handler) CreateTelegramLinkCode(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	if s == nil || !s.TelegramEnabled || s.TelegramBotUsername == "" {
		return apperrors.NewBadRequest("Telegram belum diaktifkan oleh admin.")
	}
	uid := actor.UserIDFrom(c.UserContext())
	code, err := newLinkCode()
	if err != nil {
		return apperrors.NewInternal(err)
	}
	row := LinkCode{UserID: uid, Channel: "telegram", CodeHash: hashToken(code), ExpiresAt: time.Now().UTC().Add(linkCodeTTL)}
	if err := db.WithContext(audit.WithSkip(c.UserContext())).Create(&row).Error; err != nil {
		return err
	}
	return response.Created(c, "Kode dibuat", fiber.Map{
		"code": code, "expiresAt": row.ExpiresAt, "botUsername": s.TelegramBotUsername,
		"deepLink": fmt.Sprintf("https://t.me/%s?start=%s", s.TelegramBotUsername, code),
	})
}

// RevokeChannel lets a user unlink their own chat account; an admin can unlink anyone's.
func (h *Handler) RevokeChannel(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return apperrors.NewBadRequest("Invalid id")
	}
	var ident ChannelIdentity
	if err := db.Where("id = ? AND revoked_at IS NULL", id).First(&ident).Error; err != nil {
		return apperrors.NewNotFound("Tautan tidak ditemukan")
	}
	if ident.UserID != actor.UserIDFrom(c.UserContext()) && !canViewAuditLog(c) {
		return apperrors.NewNotFound("Tautan tidak ditemukan")
	}
	now := time.Now().UTC()
	if err := db.WithContext(audit.WithSkip(c.UserContext())).Model(&ChannelIdentity{}).Where("id = ?", ident.ID).
		Updates(map[string]any{"revoked_at": now, "conversation_id": nil}).Error; err != nil {
		return err
	}
	if ident.Channel == channelWhatsApp {
		if cid, cerr := companyIDOf(c); cerr == nil {
			h.central.WithContext(audit.WithSkip(c.UserContext())).Where("phone = ? AND company_id = ?", ident.ExternalID, cid).Delete(&WhatsAppPhoneIndex{})
		}
	}
	cl := callerFromFiber(c, "web")
	cl.record(c.UserContext(), db, nil, AuditLog{Event: EventChannelUnlinked, Status: "ok", Source: ident.Channel + ":" + ident.ExternalID,
		Preview: fmt.Sprintf(`{"userId":"%s"}`, ident.UserID)})
	return response.OK(c, "Tautan dicabut", nil)
}
