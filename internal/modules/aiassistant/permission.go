package aiassistant

import (
	"context"

	"github.com/divinecoid/one-backend/internal/shared/actor"
)

// toolNeeds lists, per tool, the RBAC modules the caller must be able to VIEW.
// All of them are required: "report" mirrors the REST /reports/* gate, and the
// domain module(s) make sure a role without access to, say, Inventory cannot
// read stock through the AI either.
var toolNeeds = map[string][]string{
	"executive_summary":   {"report", "sales", "inventory", "finance", "procurement"},
	"inventory_valuation": {"report", "inventory"},
	"sales_performance":   {"report", "sales"},
	"sales_summary":       {"report", "sales"},
	"sales_by_customer":   {"report", "sales"},
	"purchase_report":     {"report", "procurement"},
	"receivable_balances": {"report", "finance"},
	"payable_balances":    {"report", "finance"},
	"find_customers":      {"customers"},
	"find_sales_orders":   {"sales"},
	"find_products":       {"sales"},
}

// canUseTool reports whether the caller in ctx may run the tool. It follows the
// same rule as rbac.Enforce: when dynamic RBAC is not active for the caller
// (admin account, or a legacy account without roles) role permissions do not
// restrict the call; otherwise every needed module must grant view.
// A tool with no declared needs is denied (fail closed).
func canUseTool(ctx context.Context, name string) bool {
	if w, ok := writeNeeds[name]; ok {
		if !actor.IsRBACActive(ctx) {
			return true // admin / legacy: the real check is the API itself (Enforce)
		}
		return actor.CanCreateModule(ctx, "ai-assistant") && roleCan(ctx, w.module, w.action)
	}
	needs, ok := toolNeeds[name]
	if !ok || len(needs) == 0 {
		return false
	}
	if !actor.IsRBACActive(ctx) {
		return true
	}
	for _, m := range needs {
		if !actor.CanViewModule(ctx, m) {
			return false
		}
	}
	return true
}

// allowedTools returns only the tools the caller may use, so the model is never
// even offered a tool the user has no access to.
func allowedTools(ctx context.Context) []tool {
	out := make([]tool, 0, len(tools))
	for _, t := range tools {
		if canUseTool(ctx, t.Name) {
			out = append(out, t)
		}
	}
	return out
}

type writeNeed struct{ module, action string }

// writeNeeds: a write tool requires ai-assistant:create AND the module's own
// create/edit/delete right. The confirmed action is then executed through the
// real REST API, so Enforce checks it a third time.
var writeNeeds = map[string]writeNeed{
	"propose_create_customer":    {"customers", "create"},
	"propose_update_customer":    {"customers", "edit"},
	"propose_delete_customer":    {"customers", "delete"},
	"propose_create_invoice":     {"sales", "create"},
	"propose_create_sales_order": {"sales", "create"},
	"propose_invoice_term":       {"sales", "create"},
}

func roleCan(ctx context.Context, module, action string) bool {
	switch action {
	case "create":
		return actor.CanCreateModule(ctx, module)
	case "edit":
		return actor.CanEditModule(ctx, module)
	case "delete":
		return actor.CanDeleteModule(ctx, module)
	}
	return false
}

// allowedChatTools is the web chat's tool list: the report tools, the API-backed
// lookups, and (only when the company enabled it) the propose_* write tools.
func allowedChatTools(ctx context.Context, writeEnabled bool) []tool {
	out := allowedTools(ctx)
	for _, t := range chatOnlyTools {
		if t.write && (!writeEnabled || loopbackApp == nil) {
			continue
		}
		if canUseTool(ctx, t.Name) {
			out = append(out, t)
		}
	}
	return out
}
