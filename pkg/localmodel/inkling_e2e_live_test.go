package localmodel

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveInklingToolRoundTrip drives one full tool round-trip through the
// real provider: the model must emit a parseable read_file call, the test
// answers it, and the second turn — which replays the call and its result
// through Inkling's template — must state the fact from the file. Exercises
// the engine's stop-token handling, the invoke_tool_json parser and the
// assistant/tool replay together.
func TestLiveInklingToolRoundTrip(t *testing.T) {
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
	var schema map[string]any
	if err := json.Unmarshal([]byte(`{"type":"object","properties":{"path":{"type":"string","description":"Path <relative> to the repo root"}},"required":["path"]}`), &schema); err != nil {
		t.Fatal(err)
	}
	tools := []api.Tool{{
		Type: "function",
		Function: api.ToolFunction{
			Name:        "read_file",
			Description: "Read a file from the repository and return its contents.",
			Parameters:  schema,
		},
	}}
	msgs := []api.Message{
		{Role: "system", Content: "You are a software engineering agent. Use tools to act on the repo."},
		{Role: "user", Content: "Read the file src/config.go and tell me the default port. Answer with just the number."},
	}
	ctx := context.Background()

	resp, err := p.SendChatRequest(ctx, msgs, tools, "", true)
	if err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	if len(resp.Choices) == 0 {
		t.Fatal("turn 1: no choices")
	}
	m := resp.Choices[0].Message
	if len(m.ToolCalls) != 1 {
		t.Fatalf("turn 1: want 1 tool call, got %d (content=%q reasoning=%q)", len(m.ToolCalls), m.Content, m.ReasoningContent)
	}
	call := m.ToolCalls[0]
	if call.Function.Name != "read_file" {
		t.Fatalf("turn 1: tool = %q, want read_file (args=%s)", call.Function.Name, call.Function.Arguments)
	}
	if !strings.Contains(call.Function.Arguments, `"path"`) || !strings.Contains(call.Function.Arguments, "src/config.go") {
		t.Fatalf("turn 1: args = %s, want path src/config.go", call.Function.Arguments)
	}
	t.Logf("turn 1: call=%s args=%s reasoning=%q", call.Function.Name, call.Function.Arguments, m.ReasoningContent)

	// Turn 2: replay the assistant call with the tool's answer attached.
	msgs = append(msgs,
		api.Message{Role: "assistant", Content: m.Content, ReasoningContent: m.ReasoningContent, ToolCalls: m.ToolCalls, Meta: m.Meta},
		api.Message{Role: "tool", ToolCallID: call.ID, Content: "package main\n\nconst defaultPort = 8080\n"},
	)
	resp, err = p.SendChatRequest(ctx, msgs, tools, "", true)
	if err != nil {
		t.Fatalf("turn 2: %v", err)
	}
	m2 := resp.Choices[0].Message
	if len(m2.ToolCalls) != 0 {
		t.Fatalf("turn 2: model called a tool again instead of answering: %v", m2.ToolCalls)
	}
	if !strings.Contains(m2.Content, "8080") {
		t.Fatalf("turn 2: answer %q does not contain the port", m2.Content)
	}
	t.Logf("turn 2: answer=%q", m2.Content)
}
