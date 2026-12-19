package actor_test

import (
	"context"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
)

func TestCanViewPricesFrom(t *testing.T) {
	if !actor.CanViewPricesFrom(context.Background()) {
		t.Fatal("expected CanViewPricesFrom to default to true when unset")
	}
	if actor.CanViewPricesFrom(actor.WithCanViewPrices(context.Background(), false)) {
		t.Fatal("expected CanViewPricesFrom to return false when explicitly disabled")
	}
	if !actor.CanViewPricesFrom(actor.WithCanViewPrices(context.Background(), true)) {
		t.Fatal("expected CanViewPricesFrom to return true when explicitly enabled")
	}
	adminDenied := actor.WithCanViewPrices(actor.WithRoles(context.Background(), []string{"admin"}), false)
	if !actor.CanViewPricesFrom(adminDenied) {
		t.Fatal("expected admin role to bypass price restriction")
	}
	ownerDenied := actor.WithCanViewPrices(actor.WithRoles(context.Background(), []string{"owner"}), false)
	if !actor.CanViewPricesFrom(ownerDenied) {
		t.Fatal("expected owner role to bypass price restriction")
	}
}
