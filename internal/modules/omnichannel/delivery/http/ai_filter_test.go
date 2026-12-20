package http

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/omnichannel/application"
)

const sampleBody = `{"entry":[{"changes":[{"field":"messages","value":{
 "metadata":{"phone_number_id":"111"},
 "contacts":[{"profile":{"name":"Budi"},"wa_id":"6281"},{"profile":{"name":"Cust"},"wa_id":"6299"}],
 "messages":[
  {"from":"6281","id":"m1","type":"text","text":{"body":"stok?"}},
  {"from":"6299","id":"m2","type":"text","text":{"body":"harga berapa?"}},
  {"from":"6281","id":"m3","type":"interactive","interactive":{"button_reply":{"id":"ok:abc","title":"Konfirmasi"}}}
 ]}}]}]}`

func TestFilterAIMessagesKeepsCustomerMessagesForInbox(t *testing.T) {
	old := AIInbound
	defer func() { AIInbound = old }()
	var seen []string
	AIInbound = func(_ context.Context, pn, from, name, id, typ, text, btn string) bool {
		seen = append(seen, id+":"+name+":"+btn)
		return from == "6281" // staff number consumed by the AI
	}

	out := filterAIMessages(context.Background(), []byte(sampleBody))
	var p application.WhatsAppWebhookPayload
	if err := json.Unmarshal(out, &p); err != nil {
		t.Fatal(err)
	}
	msgs := p.Entry[0].Changes[0].Value.Messages
	if len(msgs) != 1 || msgs[0].ID != "m2" {
		t.Fatalf("only the customer message should reach the Inbox, got %+v", msgs)
	}
	if p.Entry[0].Changes[0].Value.Metadata.PhoneNumberID != "111" {
		t.Error("phone_number_id must survive re-marshalling (used for tenant routing)")
	}
	if len(seen) != 3 || seen[0] != "m1:Budi:" || seen[2] != "m3:Budi:ok:abc" {
		t.Errorf("hook got wrong arguments: %v", seen)
	}
}

func TestFilterAIMessagesUntouchedWhenNothingConsumed(t *testing.T) {
	old := AIInbound
	defer func() { AIInbound = old }()
	AIInbound = func(context.Context, string, string, string, string, string, string, string) bool { return false }
	if got := string(filterAIMessages(context.Background(), []byte(sampleBody))); got != sampleBody {
		t.Error("body must be returned byte-for-byte when the AI took nothing")
	}
	if got := string(filterAIMessages(context.Background(), []byte("not json"))); got != "not json" {
		t.Error("garbage must pass through unchanged")
	}
}
