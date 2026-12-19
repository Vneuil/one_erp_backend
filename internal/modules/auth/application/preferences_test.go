package application

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	userDomain "github.com/divinecoid/one-backend/internal/modules/user/domain"
	"github.com/divinecoid/one-backend/internal/shared/types"
	"github.com/google/uuid"
)

func TestUpdateThemePreferencesAndGetMe(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	users := &stubUserRepo{
		users: map[uuid.UUID]*userDomain.User{
			userID: {
				BaseEntity: types.BaseEntity{ID: userID},
				Name:       "Budi",
				Email:      "budi@manna.id",
				Role:       userDomain.RoleStaff,
				IsActive:   true,
			},
		},
	}

	uc := NewAuthUseCase(users, nil, nil, nil, nil, nil, "http://localhost:3001", "secret", time.Hour)

	showHub := false
	saved, err := uc.UpdateThemePreferences(ctx, userID, UpdateThemePreferencesDTO{
		ColorPreset:      "ocean",
		Appearance:       "dark",
		SidebarStyle:     "tinted",
		NavViewMode:      "tiles",
		LauncherViewMode: "icons",
		Density:          "compact",
		Radius:           "rounded",
		ShowDashboardHub: &showHub,
	})
	if err != nil {
		t.Fatalf("UpdateThemePreferences failed: %v", err)
	}
	if saved.ColorPreset != "ocean" || saved.Appearance != "dark" || saved.NavViewMode != "tiles" || saved.LauncherViewMode != "icons" || saved.ShowDashboardHub == nil || *saved.ShowDashboardHub {
		t.Fatalf("unexpected saved preferences: %+v", saved)
	}

	me, err := uc.GetMe(ctx, userID)
	if err != nil {
		t.Fatalf("GetMe failed: %v", err)
	}
	var got UpdateThemePreferencesDTO
	if err := json.Unmarshal(me.User.ThemePreferences, &got); err != nil {
		t.Fatalf("failed to decode me.User.ThemePreferences: %v (raw=%s)", err, string(me.User.ThemePreferences))
	}
	if got.ColorPreset != "ocean" || got.SidebarStyle != "tinted" || got.Density != "compact" || got.Radius != "rounded" {
		t.Fatalf("unexpected GetMe theme preferences: %+v", got)
	}

	// Invalid values fall back to safe defaults.
	normalized, err := uc.UpdateThemePreferences(ctx, userID, UpdateThemePreferencesDTO{
		ColorPreset:      "neon-invalid",
		Appearance:       "rainbow",
		SidebarStyle:     "glass",
		NavViewMode:      "chaos",
		LauncherViewMode: "weird",
		Density:          "huge",
		Radius:           "circle",
	})
	if err != nil {
		t.Fatalf("UpdateThemePreferences invalid normalize failed: %v", err)
	}
	if normalized.ColorPreset != "manna" ||
		normalized.Appearance != "light" ||
		normalized.SidebarStyle != "light" ||
		normalized.NavViewMode != "list" ||
		normalized.LauncherViewMode != "tiles" ||
		normalized.Density != "comfortable" ||
		normalized.Radius != "default" ||
		normalized.ShowDashboardHub == nil || !*normalized.ShowDashboardHub {
		t.Fatalf("expected normalized defaults, got %+v", normalized)
	}
}
