package agent

import (
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
)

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

// compactionHistory builds a history comfortably past the forced trigger.
func compactionHistory() []api.Message {
	filler := strings.Repeat("x", 2000)
	history := make([]api.Message, 0, 103)
	history = append(history, api.Message{Role: "user", Content: "Refactor the stack. " + longBriefFiller(40)})
	for i := 0; i < 50; i++ {
		history = append(history,
			api.Message{Role: "assistant", Content: filler},
			api.Message{Role: "user", Content: filler},
		)
	}
	return history
}

// TestDefaultCompactionUsesContinuationSummary pins the cache-aware
// whole-session summary as the default compaction path — no provider
// capability gate and no direct pruner in the cascade.
func TestDefaultCompactionUsesContinuationSummary(t *testing.T) {
	mgr, cleanup := configuration.NewTestManager(t)
	defer cleanup()

	client := NewScriptedClient(
		NewScriptedTextResponse(compactionSummaryText),
		NewScriptedTextResponse("done"),
	)
	a, err := NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	defer a.Shutdown()

	a.contextProfile = configuration.ContextProfile{CompactionTriggerFraction: 0.15}
	a.initSubManagers()
	a.SetMessages(compactionHistory())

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
		t.Fatal("expected the cache-aware continuation summary to be the default compaction path")
	}
}

// TestPrunerStrategyDoesNotBypassSummary asserts the direct pruner is never
// wired into seed's cascade, even when a drop-only strategy is set: when the
// continuation call fails, compaction falls through to the LLM summarizer.
func TestPrunerStrategyDoesNotBypassSummary(t *testing.T) {
	mgr, cleanup := configuration.NewTestManager(t)
	defer cleanup()

	responses := append(
		[]*ScriptedResponse{NewToolCallResponse("read_file", `{"path":"x"}`)},
		scriptedCompactionSummaries(3, NewScriptedTextResponse("done"))...,
	)
	client := NewScriptedClient(responses...)
	a, err := NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	defer a.Shutdown()

	a.SetPruningStrategy(PruneStrategyImportance)
	a.contextProfile = configuration.ContextProfile{CompactionTriggerFraction: 0.15}
	a.initSubManagers()
	a.SetMessages(compactionHistory())

	if _, err := a.processQueryWithSeed(QuerySourceUnknown, "go"); err != nil {
		t.Fatalf("processQueryWithSeed: %v", err)
	}

	sawContinuation, sawSummarizer := false, false
	for _, req := range client.GetSentRequests() {
		for _, m := range req {
			if strings.Contains(m.Content, "The conversation so far is about to be compacted") {
				sawContinuation = true
			}
			if m.Role == "system" && strings.Contains(m.Content, "You are a conversation context summarizer") {
				sawSummarizer = true
			}
		}
	}
	if !sawContinuation {
		t.Error("expected continuation compaction to run first")
	}
	if !sawSummarizer {
		t.Fatal("expected the LLM summarizer after the continuation call failed; the direct pruner must not be wired")
	}
}

// longBriefFiller repeats the exact brief pattern from the preservation test.
func longBriefFiller(n int) string {
	return strings.Repeat(" Detail: preserve the exact original brief verbatim.", n)
}
