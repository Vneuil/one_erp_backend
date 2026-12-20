package aiassistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestWhatsAppLinkCodeShapeMatchesGenerator(t *testing.T) {
	for i := 0; i < 300; i++ {
		c, _ := newLinkCode()
		if !waLinkCode.MatchString(c) {
			t.Fatalf("generated code %q is not recognised by the inbound matcher", c)
		}
	}
	for _, bad := range []string{"ABCD123", "ABCD12345", "ABCDO234", "abcd2345", "ABCD-234", "stok menipis"} {
		if waLinkCode.MatchString(bad) {
			t.Errorf("%q must not look like a link code", bad)
		}
	}
}

func TestDigitsOnlyAndSeen(t *testing.T) {
	if digitsOnly("+62 812-3456 7890") != "6281234567890" {
		t.Error("digitsOnly")
	}
	if waSeenBefore("m-1") || !waSeenBefore("m-1") {
		t.Error("first delivery passes, retry is flagged")
	}
	if waSeenBefore("") {
		t.Error("empty id is never a duplicate")
	}
}

func TestWhatsAppUnavailableWithoutPlatformConfig(t *testing.T) {
	old, oldH := wa, waDefault
	defer func() { wa, waDefault = old, oldH }()
	wa, waDefault = waPlatform{}, &Handler{}
	if waAvailable() {
		t.Fatal("must be unavailable without a configured number")
	}
	// Even for a number that matches, an unconfigured channel must not consume anything.
	if (&Handler{}).waInbound(context.Background(), "x", "62811", "n", "id", "text", "stok", "") {
		t.Fatal("unconfigured channel must not consume messages")
	}
}

func TestWhatsAppIgnoresOtherNumbers(t *testing.T) {
	old, oldH := wa, waDefault
	defer func() { wa, waDefault = old, oldH }()
	SetWhatsApp("111", "tok", "", "6281")
	waDefault = &Handler{}
	// A tenant's own connected number (different phone_number_id) belongs to the Inbox.
	if waDefault.waInbound(context.Background(), "222", "62811", "n", "id2", "text", "LINK ABCD2345", "") {
		t.Fatal("messages on other numbers must pass through to the Inbox")
	}
}

func TestWhatsAppSendPayloads(t *testing.T) {
	old, oldH, oldG := wa, waDefault, waGraph
	oldT := llmHTTP.Transport
	defer func() { wa, waDefault, waGraph, llmHTTP.Transport = old, oldH, oldG, oldT }()
	SetWhatsApp("111", "tok", "v20.0", "6281")
	ct := &captureTransport{reply: `{"messages":[{"id":"x"}]}`}
	llmHTTP.Transport = ct

	buttons := []chanButton{{"Konfirmasi", "ok:1"}, {"Batal", "no:1"}, {"Tiga", "x"}, {"Empat", "y"}}
	if err := waSendButtons(context.Background(), "62811", strings.Repeat("a", 2000), buttons); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(ct.requests[0].URL.Path, "/v20.0/111/messages") || ct.requests[0].Header.Get("Authorization") != "Bearer tok" {
		t.Errorf("bad request %s %v", ct.requests[0].URL.Path, ct.requests[0].Header)
	}
	var p struct {
		To          string `json:"to"`
		Type        string `json:"type"`
		Interactive struct {
			Body   struct{ Text string } `json:"body"`
			Action struct {
				Buttons []struct {
					Reply struct{ ID, Title string } `json:"reply"`
				} `json:"buttons"`
			} `json:"action"`
		} `json:"interactive"`
	}
	if err := json.Unmarshal([]byte(ct.bodies[0]), &p); err != nil {
		t.Fatal(err)
	}
	if p.To != "62811" || p.Type != "interactive" || len(p.Interactive.Action.Buttons) != 3 || len(p.Interactive.Body.Text) > 1000 {
		t.Errorf("WhatsApp limits not respected: %+v", p)
	}
	if p.Interactive.Action.Buttons[0].Reply.ID != "ok:1" {
		t.Error("button id lost")
	}

	if err := waSendText(context.Background(), "62811", strings.Repeat("x\n", 5000)); err != nil {
		t.Fatal(err)
	}
	if len(ct.bodies) < 3 {
		t.Error("long text should be chunked")
	}
}
