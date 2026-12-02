//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveInklingThinkingBudget exercises the runaway-thinking bound on a
// prompt that can send Inkling into a repetition loop inside its reasoning
// block (40 near-identical long-named functions). The loop is a knife-edge —
// it depends on prefill numerics, so the same prompt sometimes answers in a
// few hundred thinking tokens — so the test pins the invariant either way:
// a "length" finish only comes with a large trace (the bound tripping), and
// a normal answer is "stop". Without the bound the looping turn decoded the
// whole output budget in silence (~11 minutes) and reported "stop".
func TestLiveInklingThinkingBudget(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_E2E") != "1" {
		t.Skip("SPROUT_LIVE_E2E not set")
	}
	model := os.Getenv("SPROUT_LIVE_E2E_MODEL")
	if model == "" {
		model = "inkling-2-mini"
	}
	p := GetLocalProvider()
	if err := p.SetModel(model); err != nil {
		t.Fatalf("SetModel(%q): %v", model, err)
	}
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		sb.WriteString("func helper")
		sb.WriteString(strings.Repeat("x", 60))
		sb.WriteString("() error { if err := doThing(); err != nil { return err }; return nil }\n\n")
	}
	msgs := []api.Message{
		{Role: "system", Content: readLitePrompt(t)},
		{Role: "user", Content: "Here is a file:\n```go\n" + sb.String() + "```\nSummarize what it does in one sentence."},
	}
	start := time.Now()
	resp, err := p.SendChatRequest(context.Background(), msgs, sproutLikeTools(), "", true)
	if err != nil {
		t.Fatalf("SendChatRequest: %v", err)
	}
	c := resp.Choices[0]
	t.Logf("finish=%s completion=%d reasoning_bytes=%d elapsed=%s content=%q",
		c.FinishReason, resp.Usage.CompletionTokens, len(c.Message.ReasoningContent), time.Since(start).Round(time.Second), c.Message.Content)
	if c.FinishReason != "length" && c.FinishReason != "stop" {
		t.Fatalf("finish_reason=%q, want length or stop", c.FinishReason)
	}
	// The bound only applies when the model actually loops; a run that
	// answers normally ends with "stop" and must not be flagged.
	if c.FinishReason == "length" && len(c.Message.ReasoningContent) < 8000 {
		t.Errorf("length with a %d-byte trace: the budget cannot have been the cause", len(c.Message.ReasoningContent))
	}
}
