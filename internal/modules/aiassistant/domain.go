package aiassistant

import "github.com/divinecoid/one-backend/internal/shared/types"

// Settings is the company's chosen LLM provider. One row per company DB.
// APIKey is stored encrypted via foundation/crypto and never returned to clients.
type Settings struct {
	types.BaseEntity
	Provider string `gorm:"type:varchar(20);not null" json:"provider"` // openai | gemini | deepseek | claude
	Model    string `gorm:"type:varchar(100);not null" json:"model"`
	APIKey   string `gorm:"type:text" json:"-"`
	// WriteEnabled lets the assistant PROPOSE create/update/delete actions
	// (each still needs the user's explicit confirmation). Off by default.
	WriteEnabled bool `gorm:"not null;default:false" json:"writeEnabled"`
	// DailyTokenBudget caps the company's total LLM tokens per day (WIB). 0 = no cap.
	DailyTokenBudget int `gorm:"not null;default:0" json:"dailyTokenBudget"`
	// MemoryMessages is how many of the latest messages (user + assistant) of the
	// conversation are sent back to the model as context. At least minHistory.
	MemoryMessages int `gorm:"not null;default:8" json:"memoryMessages"`

	// Telegram channel: one bot per company (its token is the company's own).
	TelegramEnabled     bool   `gorm:"not null;default:false" json:"telegramEnabled"`
	TelegramWrite       bool   `gorm:"not null;default:false" json:"telegramWrite"` // needs WriteEnabled too
	TelegramToken       string `gorm:"type:text" json:"-"`                          // encrypted
	TelegramSecret      string `gorm:"type:text" json:"-"`                          // encrypted webhook secret
	TelegramBotUsername string `gorm:"type:varchar(100)" json:"telegramBotUsername"`

	// WhatsApp channel: the platform's single shared number; the company only decides
	// whether its staff may use it (and whether it may propose changes).
	WhatsAppEnabled bool `gorm:"not null;default:false" json:"whatsappEnabled"`
	WhatsAppWrite   bool `gorm:"not null;default:false" json:"whatsappWrite"` // needs WriteEnabled too
}

func (Settings) TableName() string { return "ai_settings" }

type ProviderInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DefaultModel string `json:"defaultModel"`
}

var Providers = []ProviderInfo{
	{ID: "openai", Name: "OpenAI (ChatGPT)", DefaultModel: "gpt-6-luna"},
	{ID: "gemini", Name: "Google Gemini", DefaultModel: "gemini-3.8-flash"},
	{ID: "deepseek", Name: "DeepSeek", DefaultModel: "deepseek-flash"},
	{ID: "claude", Name: "Anthropic Claude", DefaultModel: "claude-sonnet-5-5"},
}

func providerByID(id string) (ProviderInfo, bool) {
	for _, p := range Providers {
		if p.ID == id {
			return p, true
		}
	}
	return ProviderInfo{}, false
}
