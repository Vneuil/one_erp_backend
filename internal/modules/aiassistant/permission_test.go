package aiassistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/divinecoid/one-backend/internal/shared/actor"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/valyala/fasthttp"
)

func rbacCtx(perms map[string]actor.ModulePermission) context.Context {
	ctx := actor.WithRBACActive(context.Background(), true)
	return actor.WithPermissions(ctx, perms)
}

func canView() actor.ModulePermission { return actor.ModulePermission{CanView: true} }

func names(ts []tool) map[string]bool {
	m := map[string]bool{}
	for _, t := range ts {
		m[t.Name] = true
	}
	return m
}

func TestEveryToolDeclaresNeeds(t *testing.T) {
	for _, tl := range tools {
		if len(toolNeeds[tl.Name]) == 0 {
			t.Errorf("tool %s has no RBAC needs (would be denied for everyone)", tl.Name)
		}
	}
}

func TestAllowedToolsByRole(t *testing.T) {
	cases := []struct {
		name  string
		ctx   context.Context
		want  []string
		wantN []string
	}{
		{"admin or legacy (RBAC inactive) sees all", context.Background(),
			[]string{"executive_summary", "inventory_valuation", "payable_balances"}, nil},
		{"ai-assistant only sees nothing", rbacCtx(map[string]actor.ModulePermission{"ai-assistant": canView()}),
			nil, []string{"inventory_valuation", "sales_summary", "receivable_balances", "executive_summary"}},
		{"inventory+report sees stock only", rbacCtx(map[string]actor.ModulePermission{"report": canView(), "inventory": canView()}),
			[]string{"inventory_valuation"}, []string{"sales_summary", "receivable_balances", "purchase_report", "executive_summary"}},
		{"inventory without report is denied", rbacCtx(map[string]actor.ModulePermission{"inventory": canView()}),
			nil, []string{"inventory_valuation"}},
		{"finance+report sees AR/AP only", rbacCtx(map[string]actor.ModulePermission{"report": canView(), "finance": canView()}),
			[]string{"receivable_balances", "payable_balances"}, []string{"inventory_valuation", "sales_performance"}},
		{"module row without view is denied", rbacCtx(map[string]actor.ModulePermission{"report": canView(), "sales": {CanCreate: true}}),
			nil, []string{"sales_summary", "sales_by_customer"}},
	}
	for _, c := range cases {
		got := names(allowedTools(c.ctx))
		for _, w := range c.want {
			if !got[w] {
				t.Errorf("%s: expected %s to be allowed", c.name, w)
			}
		}
		for _, w := range c.wantN {
			if got[w] {
				t.Errorf("%s: expected %s to be DENIED", c.name, w)
			}
		}
		for _, tl := range tools {
			if canUseTool(c.ctx, tl.Name) != got[tl.Name] {
				t.Errorf("%s: canUseTool/allowedTools disagree on %s", c.name, tl.Name)
			}
		}
	}
}

func TestUnknownToolDenied(t *testing.T) {
	if canUseTool(context.Background(), "drop_database") {
		t.Fatal("unknown tool must be denied")
	}
}

func TestExplainProviderError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&providerError{Status: 401}, "API key ditolak"},
		{&providerError{Status: 404}, "nama model"},
		{&providerError{Status: 429}, "Kuota"},
		{&providerError{Status: 503}, "bermasalah"},
		{context.DeadlineExceeded, "terlalu lama"},
		{errors.New("boom"), "tidak dapat merespons"},
	}
	for _, c := range cases {
		if got := explainProviderError("claude", "m1", c.err); !strings.Contains(got, c.want) {
			t.Errorf("%v: got %q, want to contain %q", c.err, got, c.want)
		}
	}
}

func fiberCtxWith(t *testing.T, ctx context.Context) (*fiber.Ctx, func()) {
	t.Helper()
	app := fiber.New()
	fc := app.AcquireCtx(&fasthttp.RequestCtx{})
	fc.SetUserContext(ctx)
	return fc, func() { app.ReleaseCtx(fc) }
}

func TestAuditLogVisibility(t *testing.T) {
	cases := []struct {
		name string
		ctx  context.Context
		want bool
	}{
		{"admin (RBAC inactive)", actor.WithRoles(context.Background(), []string{"admin"}), true},
		{"legacy manager", actor.WithRoles(context.Background(), []string{"manager"}), false},
		{"RBAC role with only ai-assistant", rbacCtx(map[string]actor.ModulePermission{"ai-assistant": canView()}), false},
		{"RBAC role with system-logs view", rbacCtx(map[string]actor.ModulePermission{"system-logs": canView()}), true},
	}
	for _, c := range cases {
		fc, done := fiberCtxWith(t, c.ctx)
		if got := canViewAuditLog(fc); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
		done()
	}
}

func TestRedactArgsTruncates(t *testing.T) {
	if redactArgs(nil) != "" {
		t.Fatal("nil args should be empty")
	}
	if got := redactArgs(map[string]any{"x": strings.Repeat("a", 5000)}); len(got) != 1000 {
		t.Fatalf("expected 1000 chars, got %d", len(got))
	}
}

func TestWriteToolsNeedAIAssistantCreateAndModuleRight(t *testing.T) {
	full := map[string]actor.ModulePermission{
		"ai-assistant": {CanView: true, CanCreate: true},
		"customers":    {CanView: true, CanCreate: true, CanEdit: true, CanDelete: true},
	}
	noAICreate := map[string]actor.ModulePermission{
		"ai-assistant": {CanView: true},
		"customers":    {CanView: true, CanCreate: true, CanEdit: true, CanDelete: true},
	}
	noDelete := map[string]actor.ModulePermission{
		"ai-assistant": {CanView: true, CanCreate: true},
		"customers":    {CanView: true, CanCreate: true, CanEdit: true},
	}
	cases := []struct {
		name  string
		perms map[string]actor.ModulePermission
		tool  string
		want  bool
	}{
		{"full create", full, "propose_create_customer", true},
		{"full delete", full, "propose_delete_customer", true},
		{"no ai create blocks create", noAICreate, "propose_create_customer", false},
		{"no ai create blocks delete", noAICreate, "propose_delete_customer", false},
		{"no module delete", noDelete, "propose_delete_customer", false},
		{"edit allowed", noDelete, "propose_update_customer", true},
	}
	for _, c := range cases {
		if got := canUseTool(rbacCtx(c.perms), c.tool); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestChatToolListHonoursWriteSwitch(t *testing.T) {
	ctx := rbacCtx(map[string]actor.ModulePermission{
		"ai-assistant": {CanView: true, CanCreate: true},
		"customers":    {CanView: true, CanCreate: true, CanEdit: true, CanDelete: true},
	})
	old := loopbackApp
	defer func() { loopbackApp = old }()
	loopbackApp = fiber.New()

	has := func(ts []tool, n string) bool { return names(ts)[n] }
	if has(allowedChatTools(ctx, false), "propose_create_customer") {
		t.Error("write tool offered while the company switch is off")
	}
	if !has(allowedChatTools(ctx, false), "find_customers") {
		t.Error("read lookup should be offered")
	}
	if !has(allowedChatTools(ctx, true), "propose_create_customer") {
		t.Error("write tool missing while enabled")
	}
	loopbackApp = nil
	if has(allowedChatTools(ctx, true), "propose_create_customer") {
		t.Error("write tool offered without a loopback app")
	}
}

func TestEveryChatToolIsGoverned(t *testing.T) {
	for _, tl := range chatOnlyTools {
		_, read := toolNeeds[tl.Name]
		_, write := writeNeeds[tl.Name]
		if !read && !write {
			t.Errorf("%s has no RBAC declaration", tl.Name)
		}
		if tl.write != write {
			t.Errorf("%s: write flag and writeNeeds disagree", tl.Name)
		}
		if tl.exec == nil {
			t.Errorf("%s has no executor", tl.Name)
		}
	}
}

// A declared permission without a registered tool means the tool silently vanished.
func TestEveryDeclaredChatToolIsRegistered(t *testing.T) {
	registered := map[string]bool{}
	for _, tl := range append(append([]tool{}, tools...), chatOnlyTools...) {
		registered[tl.Name] = true
	}
	for name := range toolNeeds {
		if !registered[name] {
			t.Errorf("%s is declared in toolNeeds but not registered", name)
		}
	}
	for name := range writeNeeds {
		if !registered[name] {
			t.Errorf("%s is declared in writeNeeds but not registered", name)
		}
	}
}

// The card maps over "lines" as soon as the chat replies, so it must be present.
func TestChatActionsCarryTheCardFields(t *testing.T) {
	b, err := json.Marshal(toViews([]*PendingAction{{PreviewJSON: `[{"label":"Total","after":"IDR 1"}]`, ConfirmPhrase: "B2B-0001"}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"lines":[{"label":"Total","after":"IDR 1"}]`, `"needsPhrase":true`, `"phraseHint":"B2B-0001"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %s in %s", want, b)
		}
	}
}

func TestArgsHashBindsUserAndRequest(t *testing.T) {
	u1, u2 := uuid.New(), uuid.New()
	base := argsHash(u1, "DELETE", "/customers/1", "")
	if base != argsHash(u1, "DELETE", "/customers/1", "") {
		t.Fatal("hash must be stable")
	}
	for _, other := range []string{argsHash(u2, "DELETE", "/customers/1", ""), argsHash(u1, "PUT", "/customers/1", ""),
		argsHash(u1, "DELETE", "/customers/2", ""), argsHash(u1, "DELETE", "/customers/1", "{}")} {
		if other == base {
			t.Fatal("hash must change when user, method, path or body change")
		}
	}
}

func TestProposalReplyNeverClaimsExecution(t *testing.T) {
	r := proposalReply(&PendingAction{Risk: "high", Summary: "x"})
	if r["status"] != "menunggu_konfirmasi" || !strings.Contains(r["catatan"].(string), "BELUM") {
		t.Fatalf("reply must state nothing changed yet: %v", r)
	}
}
