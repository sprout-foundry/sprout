package providers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/agent_audit"
)

func TestWithChatID(t *testing.T) {
	chatCtx := agent_audit.WithCallContext(context.Background(), agent_audit.CallContext{ChatID: `chat-"1"`})
	body := []byte(`{"model":"m","messages":[]}`)

	cases := []struct {
		name   string
		send   bool
		ctx    context.Context
		body   []byte
		chatID string
	}{
		{"opted in", true, chatCtx, body, `chat-"1"`},
		{"opted in, empty object", true, chatCtx, []byte(`{ }`), `chat-"1"`},
		{"replaces a configured chat_id", true, chatCtx, []byte(`{"chat_id":"configured","model":"m"}`), `chat-"1"`},
		{"not opted in", false, chatCtx, body, ""},
		{"no chat on context", true, context.Background(), body, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &GenericProvider{config: &ProviderConfig{SendChatID: tc.send}}
			out := p.withChatID(tc.ctx, tc.body)
			var got map[string]any
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("invalid JSON %s: %v", out, err)
			}
			id, _ := got["chat_id"].(string)
			if id != tc.chatID {
				t.Fatalf("chat_id = %q, want %q (body %s)", id, tc.chatID, out)
			}
			if n := strings.Count(string(out), `"chat_id"`); tc.chatID != "" && n != 1 {
				t.Fatalf("chat_id appears %d times: %s", n, out)
			}
			if tc.chatID == "" && string(out) != string(tc.body) {
				t.Fatalf("body changed: %s", out)
			}
		})
	}
}
