package aiassistant

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestLinkCommandParsing(t *testing.T) {
	good := map[string]string{
		"/start ABCD2345":  "ABCD2345",
		"LINK abcd2345":    "abcd2345",
		"/link ABCD-2345":  "ABCD-2345",
		"start  ABCD 2345": "ABCD 2345",
	}
	for in, want := range good {
		m := linkCmd.FindStringSubmatch(in)
		if m == nil || m[1] != want {
			t.Errorf("%q: got %v want %q", in, m, want)
		}
	}
	for _, in := range []string{"/start", "link", "halo link ABCD2345", "stok menipis", "/link ab"} {
		if linkCmd.MatchString(in) {
			t.Errorf("%q must not be treated as a link command", in)
		}
	}
	if normalizeLinkCode(" abcd-2345 ") != "ABCD2345" {
		t.Error("code normalisation")
	}
}

func TestLinkCodeAlphabetAndHash(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		c, err := newLinkCode()
		if err != nil || len(c) != 8 {
			t.Fatalf("bad code %q %v", c, err)
		}
		for _, r := range c {
			if !strings.ContainsRune(linkAlphabet, r) {
				t.Fatalf("char %q outside alphabet", r)
			}
		}
		seen[c] = true
	}
	if len(seen) < 190 {
		t.Error("codes are not random enough")
	}
	if hashToken("ABCD2345") == "ABCD2345" || hashToken("A") == hashToken("B") {
		t.Error("hash must differ from the code")
	}
}

func TestPhraseCommand(t *testing.T) {
	if m := phraseCmd.FindStringSubmatch("YA B2B-0001"); m == nil || m[1] != "B2B-0001" {
		t.Errorf("got %v", m)
	}
	if phraseCmd.MatchString("ya") || phraseCmd.MatchString("tolong ya B2B-0001") {
		t.Error("only a message starting with YA/KONFIRMASI plus a code counts")
	}
}

func TestPlainTextAndSplit(t *testing.T) {
	if got := plainText("Total **Rp 5 juta** hari ini"); got != "Total Rp 5 juta hari ini" {
		t.Errorf("got %q", got)
	}
	long := strings.Repeat("baris data\n", 1000)
	parts := splitMessage(long, 3800)
	if len(parts) < 3 {
		t.Fatalf("expected several chunks, got %d", len(parts))
	}
	var rebuilt int
	for _, p := range parts {
		if len([]rune(p)) > 3800 {
			t.Error("chunk exceeds Telegram limit")
		}
		rebuilt += len(strings.TrimSpace(p))
	}
	if rebuilt < len(strings.TrimSpace(long))-len(parts)*2 {
		t.Error("text lost while splitting")
	}
	if one := splitMessage("pendek", 3800); len(one) != 1 || one[0] != "pendek" {
		t.Error("short text must stay whole")
	}
}

func TestRateLimiter(t *testing.T) {
	var l limiter
	for i := 0; i < 3; i++ {
		if !l.allow("u", 3, time.Minute) {
			t.Fatal("under the limit must pass")
		}
	}
	if l.allow("u", 3, time.Minute) {
		t.Fatal("over the limit must be blocked")
	}
	if !l.allow("other", 3, time.Minute) {
		t.Fatal("limits are per key")
	}
}

type captureTransport struct {
	requests []*http.Request
	bodies   []string
	reply    string
}

func (c *captureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	c.requests, c.bodies = append(c.requests, r), append(c.bodies, string(b))
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(c.reply)), Header: http.Header{}}, nil
}

func TestTelegramClientCallsAndRedactsToken(t *testing.T) {
	ct := &captureTransport{reply: `{"ok":true,"result":{"username":"manna_bot"}}`}
	old := llmHTTP.Transport
	llmHTTP.Transport = ct
	defer func() { llmHTTP.Transport = old }()

	name, err := tgClient{"123:SECRET"}.getMe(context.Background())
	if err != nil || name != "manna_bot" {
		t.Fatalf("getMe: %q %v", name, err)
	}
	if !strings.Contains(ct.requests[0].URL.Path, "/bot123:SECRET/getMe") {
		t.Errorf("unexpected path %s", ct.requests[0].URL.Path)
	}

	ct.reply = `{"ok":false,"description":"Unauthorized"}`
	_, err = tgClient{"123:SECRET"}.getMe(context.Background())
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error must be returned without the token: %v", err)
	}

	// network failure: the wrapped url.Error contains the token and must be scrubbed
	llmHTTP.Transport = failingTransport{}
	_, err = tgClient{"123:SECRET"}.getMe(context.Background())
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("network error leaked the token: %v", err)
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("boom")
}

func TestSendAddsKeyboardToLastChunkOnly(t *testing.T) {
	ct := &captureTransport{reply: `{"ok":true,"result":{}}`}
	old := llmHTTP.Transport
	llmHTTP.Transport = ct
	defer func() { llmHTTP.Transport = old }()

	text := strings.Repeat("x\n", 5000)
	btn := [][]tgButton{{{Text: "Konfirmasi", CallbackData: "ok:1"}}}
	if err := (tgClient{"t"}).send(context.Background(), 42, text, btn); err != nil {
		t.Fatal(err)
	}
	if len(ct.bodies) < 2 {
		t.Fatal("long text should be split")
	}
	for i, b := range ct.bodies {
		var p map[string]any
		_ = json.Unmarshal([]byte(b), &p)
		_, has := p["reply_markup"]
		if has != (i == len(ct.bodies)-1) {
			t.Errorf("chunk %d: keyboard presence %v", i, has)
		}
	}
}
