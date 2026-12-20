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

func TestIsOwner(t *testing.T) {
	if actor.IsOwner(context.Background()) {
		t.Fatal("expected empty context not to be owner")
	}
	if !actor.IsOwner(actor.WithRoles(context.Background(), []string{"owner"})) {
		t.Fatal("expected owner role to return true")
	}
	if !actor.IsOwner(actor.WithRoles(context.Background(), []string{"staff", "Owner"})) {
		t.Fatal("expected mixed roles containing Owner to return true")
	}
	for _, role := range []string{"admin", "superadmin", "super_admin", "manager", "staff"} {
		if actor.IsOwner(actor.WithRoles(context.Background(), []string{role})) {
			t.Fatalf("expected role %q not to be owner", role)
		}
	}
}
