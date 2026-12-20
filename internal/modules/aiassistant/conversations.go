package aiassistant

import (
	"strconv"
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

type dbHandle = *gorm.DB

func (h *Handler) ownConversation(c *fiber.Ctx, db *gorm.DB) (*Conversation, error) {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return nil, apperrors.NewBadRequest("Invalid id")
	}
	var conv Conversation
	if err := db.Where("id = ? AND user_id = ?", id, actor.UserIDFrom(c.UserContext())).First(&conv).Error; err != nil {
		return nil, apperrors.NewNotFound("Percakapan tidak ditemukan")
	}
	return &conv, nil
}

func (h *Handler) ListConversations(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	var items []Conversation
	if err := db.Where("user_id = ?", actor.UserIDFrom(c.UserContext())).
		Order("last_message_at desc").Limit(50).Find(&items).Error; err != nil {
		return err
	}
	return response.OK(c, "OK", items)
}

func (h *Handler) ConversationMessages(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	conv, err := h.ownConversation(c, db)
	if err != nil {
		return err
	}
	var items []Message
	if err := db.Where("conversation_id = ?", conv.ID).Order("created_at asc").Limit(200).Find(&items).Error; err != nil {
		return err
	}
	return response.OK(c, "OK", items)
}

func (h *Handler) DeleteConversation(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	conv, err := h.ownConversation(c, db)
	if err != nil {
		return err
	}
	ctx := audit.WithSkip(c.UserContext())
	if err := db.WithContext(ctx).Where("conversation_id = ?", conv.ID).Delete(&Message{}).Error; err != nil {
		return err
	}
	if err := db.WithContext(ctx).Delete(conv).Error; err != nil {
		return err
	}
	return response.OK(c, "Percakapan dihapus", nil)
}

// canViewAuditLog: only admins and roles granted the system-logs module may read
// the AI audit trail. (ai-assistant:view is held by every chat user, so it must
// not be enough.)
func canViewAuditLog(c *fiber.Ctx) bool {
	ctx := c.UserContext()
	if actor.IsRBACActive(ctx) {
		return actor.CanViewModule(ctx, "system-logs")
	}
	for _, r := range actor.RolesFrom(ctx) {
		if strings.EqualFold(r, "admin") {
			return true
		}
	}
	return false
}

func (h *Handler) ListAuditLogs(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	if !canViewAuditLog(c) {
		return apperrors.NewForbidden("Anda tidak memiliki izin untuk melihat audit AI.")
	}
	q := db.Model(&AuditLog{})
	if v := c.Query("userId"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			q = q.Where("user_id = ?", id)
		}
	}
	for param, col := range map[string]string{"event": "event", "channel": "channel", "tool": "tool", "status": "status"} {
		if v := strings.TrimSpace(c.Query(param)); v != "" {
			q = q.Where(col+" = ?", v)
		}
	}
	if v := c.Query("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			q = q.Where("created_at >= ?", t)
		}
	}
	if v := c.Query("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			q = q.Where("created_at < ?", t.AddDate(0, 0, 1))
		}
	}
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if offset < 0 {
		offset = 0
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return err
	}
	var items []AuditLog
	if err := q.Order("created_at desc").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		return err
	}
	return response.OK(c, "OK", fiber.Map{"items": items, "total": total})
}
