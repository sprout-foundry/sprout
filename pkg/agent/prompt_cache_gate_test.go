package agent

import (
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
)

// cacheCapableClient wraps a scripted client so it also exposes the
// prompt-cache capability the wiring checks before spending a whole-session
// continuation summary.
type cacheCapableClient struct{ *ScriptedClient }

func (c *cacheCapableClient) SupportsPromptCaching() bool { return true }

// compactionSummaryText is a summarizer reply long enough to pass the
// summarizer's minimum-length check (a shorter reply is rejected and retried).
const compactionSummaryText = "Summary of earlier work: read pkg/auth/jwt.go and pkg/auth/session.go, " +
	"edited pkg/auth/jwt.go to validate the token audience, ran make test-auth and the auth tests pass. " +
	"Open: none. Unverified: none. Next: report the diff to the user."

// scriptedCompactionSummaries returns n summarizer replies followed by tail.
// A first compaction over a long middle is layered (brief / summary /
// detailed), so it makes three summarizer calls.
func scriptedCompactionSummaries(n int, tail ...*ScriptedResponse) []*ScriptedResponse {
	out := make([]*ScriptedResponse, 0, n+len(tail))
	for i := 0; i < n; i++ {
		out = append(out, NewScriptedTextResponse(compactionSummaryText))
	}
	return append(out, tail...)
}

// TestSupportsPromptCaching verifies the gate reads the provider's surface.
func TestSupportsPromptCaching(t *testing.T) {
	if supportsPromptCaching(nil) {
		t.Errorf("nil client must not report cache support")
	}
	if supportsPromptCaching(NewScriptedClient(NewScriptedTextResponse("done"))) {
		t.Errorf("scripted client (no capability) must not report cache support")
	}
	if !supportsPromptCaching(&cacheCapableClient{NewScriptedClient(NewScriptedTextResponse("done"))}) {
		t.Errorf("wrapped scripted client must report cache support")
	}
}

// TestNonCacheProviderSkipsContinuationSummary drives a full compaction turn
// against a client that cannot serve the prefix from cache and asserts the
// summary request is NOT the whole-session continuation shape — the cascade
// falls back to the middle-only LLM summary, so no request re-sends the
// session.
func TestNonCacheProviderSkipsContinuationSummary(t *testing.T) {
	mgr, cleanup := configuration.NewTestManager(t)
	defer cleanup()

	client := NewScriptedClient(scriptedCompactionSummaries(3, NewScriptedTextResponse("done"))...)
	a, err := NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	defer a.Shutdown()

	// A modest history comfortably past the forced trigger.
	a.contextProfile = configuration.ContextProfile{CompactionTriggerFraction: 0.15}
	a.initSubManagers()

	filler := strings.Repeat("x", 2000)
	history := make([]api.Message, 0, 103)
	history = append(history, api.Message{Role: "user", Content: "Refactor the stack. " + longBriefFiller(40)})
	for i := 0; i < 50; i++ {
		history = append(history,
			api.Message{Role: "assistant", Content: filler},
			api.Message{Role: "user", Content: filler},
		)
	}
	a.SetMessages(history)

	if _, err := a.processQueryWithSeed(QuerySourceUnknown, "go"); err != nil {
		t.Fatalf("processQueryWithSeed: %v", err)
	}

	requests := client.GetSentRequests()
	if len(requests) == 0 {
		t.Fatal("expected the turn to send at least one request; nothing was sent")
	}
	// The capture must be a real compaction, not a no-op run: every message of
	// the oversized history must not reach the loop verbatim.
	for i, req := range requests {
		if len(req) >= len(history) {
			t.Errorf("request %d carried the full %d-message history; expected the compaction cascade to shrink it", i, len(history))
		}
	}

	foundSummary := false
	for i, req := range requests {
		for _, m := range req {
			if strings.Contains(m.Content, "The conversation so far is about to be compacted") {
				t.Errorf("request %d carries the whole-session continuation instruction: %q", i, truncateForTest(m.Content, 80))
			}
			if strings.Contains(m.Content, "Compacted earlier conversation state") ||
				strings.Contains(m.Content, "Context compaction — layered summary") {
				foundSummary = true
			}
		}
	}
	if !foundSummary {
		t.Error("expected the middle-only LLM summary to be produced for a non-cache provider")
	}
}

// TestCacheProviderKeepsContinuationSummary drives the same history against a
// cache-capable client and asserts the continuation path fires (the
// whole-session summary request carries the continuation instruction), so the
// cache-friendly path is actually wired where it belongs.
func TestCacheProviderKeepsContinuationSummary(t *testing.T) {
	mgr, cleanup := configuration.NewTestManager(t)
	defer cleanup()

	client := &cacheCapableClient{NewScriptedClient(
		NewScriptedTextResponse("SCRATCH SUMMARY"),
		NewScriptedTextResponse("done"),
	)}
	a, err := NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	defer a.Shutdown()

	a.contextProfile = configuration.ContextProfile{CompactionTriggerFraction: 0.15}
	a.initSubManagers()

	filler := strings.Repeat("x", 2000)
	history := make([]api.Message, 0, 103)
	history = append(history, api.Message{Role: "user", Content: "Refactor the stack. " + longBriefFiller(40)})
	for i := 0; i < 50; i++ {
		history = append(history,
			api.Message{Role: "assistant", Content: filler},
			api.Message{Role: "user", Content: filler},
		)
	}
	a.SetMessages(history)

	if _, err := a.processQueryWithSeed(QuerySourceUnknown, "go"); err != nil {
		t.Fatalf("processQueryWithSeed: %v", err)
	}

	found := false
	for _, req := range client.GetSentRequests() {
		for _, m := range req {
			if strings.Contains(m.Content, "The conversation so far is about to be compacted") {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("expected the whole-session continuation summary to fire for a cache-capable provider")
	}
}

// longBriefFiller repeats the exact brief pattern from the preservation test.
func longBriefFiller(n int) string {
	return strings.Repeat(" Detail: preserve the exact original brief verbatim.", n)
}

func truncateForTest(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
