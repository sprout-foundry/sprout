//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"os"
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveInklingMemory drives a realistic agentic turn (lite system prompt,
// the sprout tool set, a ~3K-token user turn) through the provider with the
// engine's memory logging on, so the peak can be read from the log.
func TestLiveInklingMemory(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_E2E") != "1" {
		t.Skip("SPROUT_LIVE_E2E not set")
	}
	model := os.Getenv("SPROUT_LIVE_E2E_MODEL")
	if model == "" {
		model = "inkling-2-mini"
	}
	sysPrompt := readLitePrompt(t)
	p := GetLocalProvider()
	if err := p.SetModel(model); err != nil {
		t.Fatalf("SetModel(%q): %v", model, err)
	}
	tools := sproutLikeTools()
	for _, n := range []int{0, 5, 20, 40} {
		var sb strings.Builder
		for i := 0; i < n; i++ {
			sb.WriteString("func helper")
			sb.WriteString(strings.Repeat("x", 60))
			sb.WriteString("() error { if err := doThing(); err != nil { return err }; return nil }\n\n")
		}
		msgs := []api.Message{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: "Here is a file:\n```go\n" + sb.String() + "```\nSummarize what it does in one sentence."},
		}
		t.Logf("=== n=%d: sending", n)
		resp, err := p.SendChatRequest(context.Background(), msgs, tools, "", true)
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		c := resp.Choices[0]
		t.Logf("n=%d prompt=%d completion=%d finish=%s tool_calls=%d answer=%q", n, resp.Usage.PromptTokens, resp.Usage.CompletionTokens, c.FinishReason, len(c.Message.ToolCalls), c.Message.Content)
	}
}
