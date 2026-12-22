package application

import (
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/approval/domain"
)

func TestSelectWorkflowsBySalesOrder(t *testing.T) {
	items := []domain.ApprovalWorkflow{
		{Name: "above-threshold"},
		{Name: "so", Condition: domain.ConditionSalesOrder},
		{Name: "stock", Condition: domain.ConditionNonSalesOrder},
	}
	first := func(linked bool) string { return domain.SelectWorkflows(items, linked)[0].Name }
	if got := first(true); got != "so" {
		t.Fatalf("Sales Order document: got %s", got)
	}
	if got := first(false); got != "stock" {
		t.Fatalf("internal stock document: got %s", got)
	}
}
