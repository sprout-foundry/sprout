package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"

	core "github.com/sprout-foundry/seed/core"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// imageLimitClient answers 413 whenever a request's image bytes exceed
// limit, like an endpoint behind a proxy with a small body cap.
type imageLimitClient struct {
	*MockClient
	limit int
	calls int
}

func (c *imageLimitClient) SupportsVision() bool { return true }

func (c *imageLimitClient) SendChatRequest(ctx context.Context, messages []api.Message, tools []api.Tool, reasoning string, disableThinking bool) (*api.ChatResponse, error) {
	c.calls++
	if api.MessagesBodyImageBytes(messages) > c.limit {
		return nil, fmt.Errorf("HTTP 413: body too large")
	}
	return c.MockClient.SendChatRequest(ctx, messages, tools, reasoning, disableThinking)
}

func dataURLImageTurn(images int) []core.Message {
	msgs := []core.Message{{Role: "system", Content: "sys"}, {Role: "user", Content: "rebuild the deck"}}
	for i := 0; i < images; i++ {
		id := fmt.Sprintf("c%d", i)
		msgs = append(msgs,
			core.Message{Role: "assistant", ToolCalls: []core.ToolCall{{ID: id}}},
			core.Message{Role: "tool", ToolCallID: id, Content: "[image]",
				Images: []core.ImageData{{URL: "data:image/png;base64," + strings.Repeat("A", 1000), Type: "image/png"}}},
		)
	}
	return msgs
}

func TestChat413LearnsImageBudgetForLaterRequests(t *testing.T) {
	client := &imageLimitClient{MockClient: &MockClient{model: "m"}, limit: 1500}
	provider, err := NewSproutProvider(newBudgetTestAgent(t), client)
	if err != nil {
		t.Fatalf("NewSproutProvider: %v", err)
	}
	sp := provider.(*sproutProvider)

	first := &core.ChatRequest{Messages: dataURLImageTurn(4)}
	if _, err := sp.doChatWithRetry(context.Background(), first); err != nil {
		t.Fatalf("first request should recover by shedding images: %v", err)
	}
	if first.Messages[1].Content != "rebuild the deck" {
		t.Errorf("the 413 cascade dropped the user's request: %q", first.Messages[1].Content)
	}
	if client.calls < 2 {
		t.Fatalf("expected the first request to hit a 413, calls=%d", client.calls)
	}

	client.calls = 0
	if _, err := sp.doChatWithRetry(context.Background(), &core.ChatRequest{Messages: dataURLImageTurn(5)}); err != nil {
		t.Fatalf("second request: %v", err)
	}
	if client.calls != 1 {
		t.Errorf("second request took %d calls; the learned budget should fit it first try", client.calls)
	}

	// A different client starts from the default budget again.
	sp.client = &imageLimitClient{MockClient: &MockClient{model: "other"}, limit: 1 << 30}
	if got := sp.imageBodyBudget(); got != bodyBudgetImageBytes {
		t.Errorf("budget after client switch = %d, want default %d", got, bodyBudgetImageBytes)
	}
}
