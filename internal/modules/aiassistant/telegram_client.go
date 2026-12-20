package aiassistant

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

// telegramAPI is a var so tests can point it at a fake.
var telegramAPI = "https://api.telegram.org"

type tgClient struct{ token string }

type tgEnvelope struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
}

func (t tgClient) call(ctx context.Context, method string, payload any, result any) error {
	var out struct {
		tgEnvelope
		Result any `json:"result"`
	}
	out.Result = result
	if err := postJSON(ctx, fmt.Sprintf("%s/bot%s/%s", telegramAPI, t.token, method), nil, payload, &out); err != nil {
		// Network errors embed the request URL, which contains the bot token.
		return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), t.token, "***"))
	}
	if !out.OK {
		return fmt.Errorf("telegram: %s", out.Description)
	}
	return nil
}

type tgButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

func (t tgClient) send(ctx context.Context, chatID int64, text string, buttons [][]tgButton) error {
	var firstErr error
	chunks := splitMessage(text, 3800)
	for i, chunk := range chunks {
		p := map[string]any{"chat_id": chatID, "text": chunk, "disable_web_page_preview": true}
		if len(buttons) > 0 && i == len(chunks)-1 {
			p["reply_markup"] = map[string]any{"inline_keyboard": buttons}
		}
		if err := t.call(ctx, "sendMessage", p, nil); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (t tgClient) typing(ctx context.Context, chatID int64) {
	_ = t.call(ctx, "sendChatAction", map[string]any{"chat_id": chatID, "action": "typing"}, nil)
}

func (t tgClient) answerCallback(ctx context.Context, id, text string) {
	_ = t.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": truncate(text, 190)}, nil)
}

// clearButtons removes the inline keyboard so a card cannot be pressed twice.
func (t tgClient) clearButtons(ctx context.Context, chatID, messageID int64) {
	_ = t.call(ctx, "editMessageReplyMarkup", map[string]any{
		"chat_id": chatID, "message_id": messageID, "reply_markup": map[string]any{"inline_keyboard": [][]tgButton{}},
	}, nil)
}

func (t tgClient) getMe(ctx context.Context) (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	if err := t.call(ctx, "getMe", map[string]any{}, &me); err != nil {
		return "", err
	}
	return me.Username, nil
}

func (t tgClient) setWebhook(ctx context.Context, url, secret string) error {
	return t.call(ctx, "setWebhook", map[string]any{
		"url": url, "secret_token": secret, "allowed_updates": []string{"message", "callback_query"},
		"drop_pending_updates": true,
	}, nil)
}

func (t tgClient) deleteWebhook(ctx context.Context) error {
	return t.call(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": true}, nil)
}

var mdBold = regexp.MustCompile(`\*\*(.+?)\*\*`)

// plainText turns the model's light markdown into plain chat text.
func plainText(s string) string {
	s = mdBold.ReplaceAllString(s, "$1")
	return strings.ReplaceAll(s, "**", "")
}

// splitMessage cuts text into chunks of at most max runes, preferring line breaks.
func splitMessage(s string, max int) []string {
	r := []rune(s)
	if len(r) <= max {
		return []string{s}
	}
	var out []string
	for len(r) > max {
		cut := max
		for i := max; i > max/2; i-- {
			if r[i-1] == '\n' {
				cut = i
				break
			}
		}
		out = append(out, strings.TrimRight(string(r[:cut]), "\n"))
		r = r[cut:]
	}
	if len(r) > 0 {
		out = append(out, string(r))
	}
	return out
}
