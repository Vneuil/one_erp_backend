package aiassistant

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/divinecoid/one-backend/internal/foundation/response"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// usageAcc sums the tokens every provider call of one turn consumed.
type usageAcc struct{ In, Out int }

type usageKey struct{}

func withUsage(ctx context.Context) (context.Context, *usageAcc) {
	a := &usageAcc{}
	return context.WithValue(ctx, usageKey{}, a), a
}

// recordUsage reads the token counters out of any provider's response body
// (OpenAI Responses, DeepSeek/OpenAI chat, Anthropic, Gemini) into the turn's accumulator.
func recordUsage(ctx context.Context, raw []byte) {
	a, ok := ctx.Value(usageKey{}).(*usageAcc)
	if !ok {
		return
	}
	var p struct {
		Usage struct {
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
		UsageMetadata struct {
			Prompt     int `json:"promptTokenCount"`
			Candidates int `json:"candidatesTokenCount"`
			Thoughts   int `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	a.In += p.Usage.InputTokens + p.Usage.PromptTokens + p.UsageMetadata.Prompt
	a.Out += p.Usage.OutputTokens + p.Usage.CompletionTokens + p.UsageMetadata.Candidates + p.UsageMetadata.Thoughts
}

func startOfTodayWIB() time.Time {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	n := time.Now().In(loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, loc).UTC()
}

type usageToday struct {
	TokensIn  int64 `json:"tokensIn"`
	TokensOut int64 `json:"tokensOut"`
	Turns     int64 `json:"turns"`
}

func tokensToday(ctx context.Context, db *gorm.DB) (usageToday, error) {
	var u usageToday
	err := db.WithContext(ctx).Model(&AuditLog{}).
		Select("COALESCE(SUM(tokens_in),0) AS tokens_in, COALESCE(SUM(tokens_out),0) AS tokens_out, COUNT(*) AS turns").
		Where("event IN ? AND created_at >= ?", []string{EventChat, EventChatError}, startOfTodayWIB()).Scan(&u).Error
	return u, err
}

const (
	userTurnsPerMinute = 20  // per process, smooths bursts
	userTurnsPer10Min  = 100 // counted in the DB, so it holds across instances
)

// checkTurnAllowed enforces, in order: per-user burst limit, per-user ceiling
// (DB-backed, shared by every backend instance) and the company's daily token budget.
func checkTurnAllowed(ctx context.Context, db *gorm.DB, userID uuid.UUID, budget int) error {
	if !msgLimiter.allow(userID.String(), userTurnsPerMinute, time.Minute) {
		return apperrors.New(fiber.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak pesan. Tunggu sebentar lalu coba lagi.", nil, nil)
	}
	var recent int64
	if err := db.WithContext(ctx).Model(&AuditLog{}).
		Where("user_id = ? AND event IN ? AND created_at >= ?", userID, []string{EventChat, EventChatError}, time.Now().UTC().Add(-10*time.Minute)).
		Count(&recent).Error; err == nil && recent >= userTurnsPer10Min {
		return apperrors.New(fiber.StatusTooManyRequests, "RATE_LIMITED", "Batas pemakaian AI tercapai untuk sementara. Coba lagi dalam beberapa menit.", nil, nil)
	}
	if budget > 0 {
		u, err := tokensToday(ctx, db)
		if err == nil && u.TokensIn+u.TokensOut >= int64(budget) {
			return apperrors.New(fiber.StatusTooManyRequests, "BUDGET_EXCEEDED",
				fmt.Sprintf("Batas pemakaian AI harian perusahaan (%d token) sudah tercapai. Coba lagi besok atau minta admin menaikkan batas.", budget), nil, nil)
		}
	}
	return nil
}

// GetUsage (admin) shows today's AI consumption for the company.
func (h *Handler) GetUsage(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	if !canViewAuditLog(c) {
		return apperrors.NewForbidden("Anda tidak memiliki izin untuk melihat pemakaian AI.")
	}
	u, err := tokensToday(c.UserContext(), db)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	budget := 0
	if s != nil {
		budget = s.DailyTokenBudget
	}
	return response.OK(c, "OK", fiber.Map{"today": u, "dailyTokenBudget": budget})
}
