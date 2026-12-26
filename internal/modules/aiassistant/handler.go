package aiassistant

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/divinecoid/one-backend/internal/foundation/crypto"
	"github.com/divinecoid/one-backend/internal/foundation/middleware"
	"github.com/divinecoid/one-backend/internal/foundation/response"
	tenantMgr "github.com/divinecoid/one-backend/internal/foundation/tenant"
	apperrors "github.com/divinecoid/one-backend/internal/shared/errors"
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type Handler struct {
	manager *tenantMgr.Manager
	central *gorm.DB
}

type settingsView struct {
	Provider         string         `json:"provider"`
	Model            string         `json:"model"`
	HasAPIKey        bool           `json:"hasApiKey"`
	KeyHint          string         `json:"keyHint"`
	WriteEnabled     bool           `json:"writeEnabled"`
	DailyTokenBudget int            `json:"dailyTokenBudget"`
	MemoryMessages   int            `json:"memoryMessages"`
	Providers        []ProviderInfo `json:"providers"`
}

// migrated remembers tenant DBs whose tables were verified, since existing
// companies are only backfilled when an admin runs the schema backfill.
var migrated sync.Map

func ensureSchema(db *gorm.DB) error {
	if _, ok := migrated.Load(db); ok {
		return nil
	}
	if err := db.AutoMigrate(models...); err != nil {
		return err
	}
	migrated.Store(db, true)
	return nil
}

func (h *Handler) db(c *fiber.Ctx) (*gorm.DB, error) {
	db := middleware.TenantDB(c)
	if db == nil {
		return nil, apperrors.NewBadRequest("No active company. Please select or provision a company first.")
	}
	if err := ensureSchema(db); err != nil {
		return nil, apperrors.NewInternal(err)
	}
	return db, nil
}

func load(db *gorm.DB) (*Settings, error) {
	var s Settings
	err := db.First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &s, err
}

func view(s *Settings) settingsView {
	v := settingsView{Providers: Providers, MemoryMessages: minHistory}
	if s == nil {
		return v
	}
	v.Provider, v.Model, v.WriteEnabled, v.DailyTokenBudget, v.MemoryMessages = s.Provider, s.Model, s.WriteEnabled, s.DailyTokenBudget, clampMemory(s.MemoryMessages)
	if key, err := crypto.Decrypt(s.APIKey); err == nil && key != "" {
		v.HasAPIKey = true
		if len(key) > 4 {
			v.KeyHint = "••••" + key[len(key)-4:]
		} else {
			v.KeyHint = "••••"
		}
	}
	return v
}

func (h *Handler) Get(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	return response.OK(c, "AI settings retrieved successfully", view(s))
}

func (h *Handler) Save(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	var in struct {
		Provider         string `json:"provider"`
		Model            string `json:"model"`
		APIKey           string `json:"apiKey"`
		WriteEnabled     *bool  `json:"writeEnabled"`
		DailyTokenBudget *int   `json:"dailyTokenBudget"`
		MemoryMessages   *int   `json:"memoryMessages"`
	}
	if err := c.BodyParser(&in); err != nil {
		return apperrors.NewBadRequest("Invalid request body")
	}
	p, ok := providerByID(in.Provider)
	if !ok {
		return apperrors.NewBadRequest("Penyedia AI tidak valid")
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = p.DefaultModel
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	if s == nil {
		s = &Settings{}
	}
	s.Provider, s.Model = p.ID, model
	if key := strings.TrimSpace(in.APIKey); key != "" {
		enc, err := crypto.Encrypt(key)
		if err != nil {
			return apperrors.NewInternal(err)
		}
		s.APIKey = enc
	}
	if in.WriteEnabled != nil {
		s.WriteEnabled = *in.WriteEnabled
	}
	if in.MemoryMessages != nil {
		if *in.MemoryMessages < minHistory || *in.MemoryMessages > historyLimit {
			return apperrors.NewBadRequest(fmt.Sprintf("Memori percakapan harus antara %d dan %d pesan", minHistory, historyLimit))
		}
		s.MemoryMessages = *in.MemoryMessages
	}
	if in.DailyTokenBudget != nil {
		if *in.DailyTokenBudget < 0 || *in.DailyTokenBudget > 1_000_000_000 {
			return apperrors.NewBadRequest("Batas token harian tidak valid")
		}
		s.DailyTokenBudget = *in.DailyTokenBudget
	}
	if err := db.Save(s).Error; err != nil {
		return err
	}
	return response.OK(c, "AI settings saved successfully", view(s))
}

// explainProviderError turns a provider failure into a message the user (and
// the admin who has to fix it) can act on. Secrets and raw bodies stay in logs.
func explainProviderError(provider, model string, err error) string {
	name := provider
	if p, ok := providerByID(provider); ok {
		name = p.Name
	}
	var pe *providerError
	if errors.As(err, &pe) {
		switch {
		case pe.Status == 401 || pe.Status == 403:
			return fmt.Sprintf("API key ditolak oleh %s. Admin perlu memeriksa API key di Pengaturan > Setting AI.", name)
		case pe.Status == 404 || pe.Status == 400:
			return fmt.Sprintf("%s menolak permintaan; kemungkinan nama model \"%s\" tidak valid. Admin perlu memeriksa model di Pengaturan > Setting AI (gunakan tombol Tes Koneksi).", name, model)
		case pe.Status == 429:
			return fmt.Sprintf("Kuota atau batas penggunaan %s terlampaui. Coba lagi beberapa saat atau periksa saldo/kuota API key.", name)
		case pe.Status >= 500:
			return fmt.Sprintf("Layanan %s sedang bermasalah (status %d). Coba lagi beberapa saat.", name, pe.Status)
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("%s terlalu lama merespons. Coba lagi dengan pertanyaan yang lebih singkat.", name)
	}
	return "Asisten AI sedang tidak dapat merespons. Coba lagi beberapa saat atau hubungi admin."
}

// TestConnection sends one trivial request with the saved provider/model/key so
// an admin can verify the settings and see the real failure reason.
func (h *Handler) TestConnection(c *fiber.Ctx) error {
	db, err := h.db(c)
	if err != nil {
		return err
	}
	s, err := load(db)
	if err != nil {
		return err
	}
	if s == nil || s.APIKey == "" {
		return apperrors.NewBadRequest("API key belum disimpan.")
	}
	key, err := crypto.Decrypt(s.APIKey)
	if err != nil {
		return apperrors.NewInternal(err)
	}
	reply, err := Complete(c.UserContext(), s.Provider, s.Model, key, "Balas hanya dengan kata OK.",
		[]ChatMessage{{Role: "user", Content: "ping"}}, nil, func(context.Context, string, map[string]any) (string, error) {
			return "", fmt.Errorf("tidak ada tool")
		})
	if err != nil {
		slog.Warn("AI connection test failed", "provider", s.Provider, "model", s.Model, "error", err)
		return apperrors.NewBadRequest(explainProviderError(s.Provider, s.Model, err))
	}
	return response.OK(c, "Koneksi berhasil", fiber.Map{"reply": truncate(reply, 100)})
}
