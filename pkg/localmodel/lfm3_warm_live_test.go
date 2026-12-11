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

// TestLiveLFM3WarmPrefix checks the LFM3 branch of staticPromptPrefix: the
// warmed system prompt + tool declarations must be a token prefix of what
// buildPrompt renders, so unrelated conversations delta-prefill instead of
// paying the full prefill. Sinter logs "prefix cache: shared=N" under
// SINTER_LOCAL_DEBUG=1.
func TestLiveLFM3WarmPrefix(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_E2E") != "1" {
		t.Skip("SPROUT_LIVE_E2E not set")
	}
	sysPrompt := readLitePrompt(t)
	p := GetLocalProvider()
	if err := p.SetModel("lfm3-vl-2b"); err != nil {
		t.Fatalf("SetModel: %v", err)
	}
	t.Cleanup(func() { _ = p.SetModel("") })
	m, err := p.ensureLoaded()
	if err != nil {
		t.Fatalf("ensureLoaded: %v", err)
	}
	tools := sproutLikeTools()

	for _, tc := range []struct {
		name  string
		tools []api.Tool
	}{
		{"with tools", tools},
		{"no tools", nil},
	} {
		prefix := staticPromptPrefix(m, p.modelDir, []api.Message{{Role: "system", Content: sysPrompt}}, tc.tools)
		prompt := buildPrompt(m, p.modelDir, []api.Message{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: "What is 2+2?"},
		}, tc.tools, true)
		want := m.TokenizerEncode(prefix)
		got := m.TokenizerEncode(prompt)
		if len(want) == 0 || len(got) < len(want) {
			t.Fatalf("%s: prompt (%d tokens) shorter than warm prefix (%d)", tc.name, len(got), len(want))
		}
		for i, id := range want {
			if got[i] != id {
				t.Fatalf("%s: token %d/%d diverges: prompt %d, prefix %d", tc.name, i, len(want), got[i], id)
			}
		}
		t.Logf("%s: warm prefix is a token prefix of the prompt (%d tokens)", tc.name, len(want))
	}
	ask := func(label, question string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		msgs := []api.Message{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: strings.Repeat("Context line.\n", 40) + "\n" + question},
		}
		resp, err := p.SendChatRequest(ctx, msgs, tools, "", true)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		t.Logf("%s prompt=%d completion=%d answer=%q", label, resp.Usage.PromptTokens, resp.Usage.CompletionTokens, firstLine(resp.Choices[0].Message.Content))
	}
	ask("cold-1", "What is 2+2? Answer with just the number.")
	ask("warm-2", "Name a primary color. One word.")
}
