package application

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
)

func TestRequireDensityAccess(t *testing.T) {
	if err := requireDensityAccess(context.Background()); err != nil {
		t.Fatalf("system context (no roles) must be allowed: %v", err)
	}
	if err := requireDensityAccess(actor.WithRoles(context.Background(), []string{"admin"})); err != nil {
		t.Fatalf("admin must be allowed: %v", err)
	}
	if err := requireDensityAccess(actor.WithRoles(context.Background(), []string{"manager"})); err == nil {
		t.Fatal("manager must not change density")
	}
	if err := requireDensityAccess(actor.WithRoles(context.Background(), []string{"staff"})); err == nil {
		t.Fatal("staff must not change density")
	}
}
