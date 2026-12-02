//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"os"
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveInklingWarmPrefix checks that two unrelated conversations sharing
// a system prompt and tool set reuse the warm system prefix: the first
// prefills it, the second delta-prefills. Sinter logs "prefix cache:
// shared=N" per turn under SINTER_LOCAL_DEBUG=1; warm turns must show
// shared>0.
func TestLiveInklingWarmPrefix(t *testing.T) {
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
	m, err := p.ensureLoaded()
	if err != nil {
		t.Fatalf("ensureLoaded: %v", err)
	}
	msgs := func(question string) []api.Message {
		return []api.Message{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: strings.Repeat("Context line.\n", 40) + "\n" + question},
		}
	}
	// The warm prefix must be an exact prefix of the prompt buildPrompt
	// builds for any conversation sharing this system prompt + tools.
	// Compare at the token level after dropping the generation cue that
	// closes the system-only rendering (sinter's snapshotHoldback).
	const cue = "<|message_model|><|content_thinking|>"
	for _, tc := range []struct {
		name  string
		tools []api.Tool
	}{
		{"with tools", tools},
		{"no tools", nil},
	} {
		prefix := staticPromptPrefix(m, p.modelDir, []api.Message{{Role: "system", Content: sysPrompt}}, tc.tools)
		if !strings.HasSuffix(prefix, cue) {
			t.Fatalf("%s: warm prefix does not end with the generation cue", tc.name)
		}
		prompt := buildPrompt(m, p.modelDir, msgs("What is 2+2?"), tc.tools, true)
		want := m.TokenizerEncode(strings.TrimSuffix(prefix, cue))
		got := m.TokenizerEncode(prompt)
		if len(want) == 0 || len(got) < len(want) {
			t.Fatalf("%s: prompt (%d tokens) shorter than warm prefix (%d tokens)", tc.name, len(got), len(want))
		}
		for i, id := range want {
			if got[i] != id {
				t.Fatalf("%s: token %d/%d diverges: prompt has %d, warm prefix has %d", tc.name, i, len(want), got[i], id)
			}
		}
		t.Logf("%s: warm prefix is a token prefix of the prompt (%d tokens)", tc.name, len(want))
	}
	for _, q := range []struct{ label, question string }{
		{"cold-1", "What is 2+2? Answer with just the number."},
		{"warm-2", "Name a primary color. One word."},
		{"warm-3", "Name a planet. One word."},
	} {
		resp, err := p.SendChatRequest(context.Background(), msgs(q.question), tools, "", true)
		if err != nil {
			t.Fatalf("%s: %v", q.label, err)
		}
		t.Logf("%s prompt=%d completion=%d answer=%q", q.label, resp.Usage.PromptTokens, resp.Usage.CompletionTokens, firstLine(resp.Choices[0].Message.Content))
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}
