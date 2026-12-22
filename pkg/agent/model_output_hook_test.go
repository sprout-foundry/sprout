package agent

import (
	"context"
	"sync/atomic"
	"testing"

	core "github.com/sprout-foundry/seed/core"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// reasoningStreamClient streams one reasoning chunk before its response.
type reasoningStreamClient struct {
	*MockClient
}

func (c *reasoningStreamClient) SendChatRequestStream(ctx context.Context, m []api.Message, tools []api.Tool, r string, d bool, cb api.StreamCallback) (*api.ChatResponse, error) {
	cb("planning the change", "reasoning")
	return c.MockClient.SendChatRequestStream(ctx, m, tools, r, d, cb)
}

func countModelOutput(t *testing.T, client api.ClientInterface, stream bool) int64 {
	t.Helper()
	agent := newBudgetTestAgent(t)
	var calls atomic.Int64
	agent.SetModelOutputHook(func() { calls.Add(1) })
	provider, err := NewSproutProvider(agent, client)
	if err != nil {
		t.Fatalf("NewSproutProvider: %v", err)
	}
	req := &core.ChatRequest{Messages: []core.Message{{Role: "user", Content: "go"}}}
	if stream {
		if err := provider.ChatStream(context.Background(), req, &timestampStreamHandler{}); err != nil {
			t.Fatalf("ChatStream: %v", err)
		}
	} else if _, err := provider.Chat(context.Background(), req); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	return calls.Load()
}

// The old time-to-first-token only counted the first prose chunk, which in
// a tool-heavy turn arrives with the final answer. Reasoning counts, and so
// does a reply that streams nothing (tool calls only).
func TestModelOutputHookFiresOnFirstModelOutput(t *testing.T) {
	if n := countModelOutput(t, &reasoningStreamClient{&MockClient{model: "m"}}, true); n < 2 {
		t.Errorf("reasoning chunk + response: hook ran %d times, want at least 2", n)
	}
	if n := countModelOutput(t, &MockClient{model: "m"}, true); n != 1 {
		t.Errorf("stream with no chunks: hook ran %d times, want 1 (on the response)", n)
	}
	if n := countModelOutput(t, &MockClient{model: "m"}, false); n != 1 {
		t.Errorf("non-streaming reply: hook ran %d times, want 1", n)
	}
}

func TestModelOutputHookClearedWithNil(t *testing.T) {
	agent := newBudgetTestAgent(t)
	agent.SetModelOutputHook(func() { t.Error("cleared hook ran") })
	agent.SetModelOutputHook(nil)
	agent.noteModelOutput()
}
