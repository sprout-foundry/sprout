package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/sprout-foundry/seed/core"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// A turn whose substance lives in reasoning must reach the summarizer: an
// assistant message with empty Content but non-empty ReasoningContent would
// otherwise render as nothing at all, while seed's token estimator still
// charges the summarizer budget for the reasoning it carries.
func TestBuildSummarizerTranscript_IncludesReasoningExcerpt(t *testing.T) {
	reasoning := "I should read main.go before editing it."
	msgs := []core.Message{
		{Role: "user", Content: "fix the bug"},
		{Role: "assistant", Content: "", ReasoningContent: reasoning},
	}

	got := buildSummarizerTranscript(msgs, llmSummarizerMaxInputChars)

	if !strings.Contains(got, reasoning) {
		t.Errorf("transcript is missing the reasoning excerpt:\n%s", got)
	}
	if !strings.Contains(got, summarizerReasoningTag) {
		t.Errorf("transcript is missing the %q tag:\n%s", summarizerReasoningTag, got)
	}
}

// The excerpt is bounded: a long reasoning block contributes at most
// summarizerReasoningExcerptChars characters, so one turn's deliberation
// cannot crowd out the rest of the transcript.
func TestBuildSummarizerTranscript_ReasoningExcerptBounded(t *testing.T) {
	reasoning := strings.Repeat("x", 10000)
	msgs := []core.Message{
		{Role: "assistant", Content: "done", ReasoningContent: reasoning},
	}

	got := buildSummarizerTranscript(msgs, llmSummarizerMaxInputChars)

	idx := strings.Index(got, summarizerReasoningTag)
	if idx < 0 {
		t.Fatalf("reasoning tag missing from transcript:\n%s", got)
	}
	rest := got[idx+len(summarizerReasoningTag):]
	excerpt := rest
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		excerpt = rest[:nl]
	}
	if len(excerpt) > summarizerReasoningExcerptChars {
		t.Errorf("excerpt is %d chars, want at most %d", len(excerpt), summarizerReasoningExcerptChars)
	}
	if len(excerpt) == 0 {
		t.Error("excerpt is empty; the reasoning was dropped rather than bounded")
	}
	if strings.Count(got, "x") > summarizerReasoningExcerptChars {
		t.Errorf("transcript carries %d reasoning chars, want at most %d",
			strings.Count(got, "x"), summarizerReasoningExcerptChars)
	}
	if !strings.Contains(got, "done") {
		t.Errorf("the assistant reply was lost:\n%s", got)
	}
}

// The excerpt is written into the transcript before truncation, so it is
// inside the llmSummarizerMaxInputChars budget: a transcript carrying a huge
// reasoning block still comes back within the cap.
func TestBuildSummarizerTranscript_ReasoningCountsAgainstBudget(t *testing.T) {
	msgs := []core.Message{
		{Role: "user", Content: strings.Repeat("u", 5000)},
		{Role: "assistant", Content: "reply", ReasoningContent: strings.Repeat("r", 5000)},
	}
	// A cap smaller than the reasoning block alone.
	const cap = 2000

	got := buildSummarizerTranscript(msgs, cap)
	if len(got) > cap {
		t.Errorf("transcript is %d chars, want at most the %d-char cap", len(got), cap)
	}
}

// Only assistant messages carry reasoning into the summary: a non-assistant
// message with ReasoningContent set contributes none of it.
func TestBuildSummarizerTranscript_IgnoresNonAssistantReasoning(t *testing.T) {
	secret := "user-side reasoning that must not be summarized"
	msgs := []core.Message{
		{Role: "user", Content: "hello", ReasoningContent: secret},
		{Role: "tool", Content: "result", ReasoningContent: secret},
	}

	got := buildSummarizerTranscript(msgs, llmSummarizerMaxInputChars)
	if strings.Contains(got, secret) {
		t.Errorf("non-assistant reasoning leaked into the transcript:\n%s", got)
	}
	if strings.Contains(got, summarizerReasoningTag) {
		t.Errorf("reasoning tag emitted for a non-assistant message:\n%s", got)
	}
}

// A checkpoint summary carried on a user message (seed's checkpoint
// compaction and manual /compact use that role) must be tagged as a
// checkpoint in the transcript, not shown as a user instruction.
func TestBuildSummarizerTranscript_TagsUserRoleCheckpointSummary(t *testing.T) {
	msgs := []core.Message{
		{Role: "user", Content: "Compacted earlier conversation state:\n- summarized"},
		{Role: "user", Content: "next question"},
	}

	got := buildSummarizerTranscript(msgs, llmSummarizerMaxInputChars)
	if !strings.Contains(got, "[checkpoint summary] Compacted earlier conversation state:") {
		t.Errorf("user-role summary not tagged as checkpoint:\n%s", got)
	}
	if !strings.Contains(got, "[user] next question") {
		t.Errorf("plain user message lost its tag:\n%s", got)
	}
}

// The summarizer call's prompt/cached token counts must reach the callback —
// the summary prompt is the largest in a session, so its cache-hit rate is
// the number worth recording.
func TestNewLLMSummarizer_ReportsUsage(t *testing.T) {
	resp := goodSummaryReply()
	resp.Usage.PromptTokensDetails.CachedTokens = 900
	client := NewScriptedClient(resp)

	var gotPrompt, gotCached int
	calls := 0
	summarizer := newLLMSummarizer(client, "test-provider", func(promptTokens, cachedTokens int) {
		calls++
		gotPrompt, gotCached = promptTokens, cachedTokens
	})
	if summarizer == nil {
		t.Fatal("newLLMSummarizer returned nil for a non-nil client")
	}

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if summary != strings.TrimSpace(goodSummaryReply().Content) {
		t.Errorf("summary = %q, want %q", summary, goodSummaryReply().Content)
	}
	if calls != 1 {
		t.Fatalf("usage callback fired %d times, want 1", calls)
	}
	if gotPrompt != 1200 || gotCached != 900 {
		t.Errorf("usage = (prompt %d, cached %d), want (1200, 900)", gotPrompt, gotCached)
	}
}

// recordingSummarizerClient is a ScriptedClient that records the reasoning
// and disable-thinking arguments of each request, so a test can assert what
// the summarizer asked the provider for.
type recordingSummarizerClient struct {
	*ScriptedClient
	mu       sync.Mutex
	requests []recordedSummarizerRequest
}

type recordedSummarizerRequest struct {
	Reasoning       string
	DisableThinking bool
	MessageCount    int
}

func (r *recordingSummarizerClient) SendChatRequest(ctx context.Context, messages []api.Message, tools []api.Tool, reasoning string, disableThinking bool) (*api.ChatResponse, error) {
	r.mu.Lock()
	r.requests = append(r.requests, recordedSummarizerRequest{
		Reasoning:       reasoning,
		DisableThinking: disableThinking,
		MessageCount:    len(messages),
	})
	r.mu.Unlock()
	return r.ScriptedClient.SendChatRequest(ctx, messages, tools, reasoning, disableThinking)
}

func (r *recordingSummarizerClient) recorded() []recordedSummarizerRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recordedSummarizerRequest(nil), r.requests...)
}

func goodSummaryReply() *ScriptedResponse {
	return NewScriptedResponseBuilder().
		Content(strings.Repeat("The user asked to fix the parser. ", 8)).
		Usage(1200, 40, 1240, 0).
		Build()
}

// The summary call asks the provider to switch thinking off: a reasoning
// model asked to summarize often reasons its way into a tool call instead of
// the summary, and no tools are offered on this request for it to be useful.
func TestNewLLMSummarizer_DisablesThinking(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(goodSummaryReply())}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	if _, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{}); err != nil {
		t.Fatalf("summarizer: %v", err)
	}

	reqs := client.recorded()
	if len(reqs) != 1 {
		t.Fatalf("provider got %d requests, want 1", len(reqs))
	}
	if !reqs[0].DisableThinking {
		t.Error("summary request left thinking enabled, want disableThinking=true")
	}
}

// A reply that is a tool call is not a summary. The summarizer retries
// without tools and returns the retry's text.
func TestNewLLMSummarizer_RetriesAfterToolCallReply(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content("").ToolCall(api.ToolCall{
			ID:   "call_1",
			Type: "function",
			Function: api.ToolCallFunction{
				Name:      "bash",
				Arguments: `{"command":"cat main.go"}`,
			},
		}).Build(),
		goodSummaryReply(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if !strings.HasPrefix(summary, "The user asked to fix the parser.") {
		t.Errorf("summary = %q, want the retry's text", summary)
	}

	reqs := client.recorded()
	if len(reqs) != 2 {
		t.Fatalf("provider got %d requests, want 2 (first attempt + retry)", len(reqs))
	}
	if reqs[1].MessageCount != reqs[0].MessageCount+1 {
		t.Errorf("retry sent %d messages, want %d: the retry instruction was not appended",
			reqs[1].MessageCount, reqs[0].MessageCount+1)
	}
}

// A reply too short to be a summary is retried the same way as a tool call.
func TestNewLLMSummarizer_RetriesAfterShortReply(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content("Sure, here is the summary:").Build(),
		goodSummaryReply(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if !strings.HasPrefix(summary, "The user asked to fix the parser.") {
		t.Errorf("summary = %q, want the retry's text", summary)
	}
	if got := len(client.recorded()); got != 2 {
		t.Errorf("provider got %d requests, want 2", got)
	}
}

// Every attempt failing returns an empty summary rather than an error: seed
// reads an empty summary as "skip the LLM summary, use rule-based
// compaction", and an error would be logged as a failed call.
func TestNewLLMSummarizer_GivesUpAfterRepeatedToolCalls(t *testing.T) {
	toolCall := func() *ScriptedResponse {
		return NewScriptedResponseBuilder().Content("").ToolCall(api.ToolCall{
			ID:   "call_1",
			Type: "function",
			Function: api.ToolCallFunction{
				Name:      "bash",
				Arguments: `{"command":"ls"}`,
			},
		}).Build()
	}
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		toolCall(), toolCall(), toolCall(), goodSummaryReply(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if summary != "" {
		t.Errorf("summary = %q, want empty after %d failed attempts", summary, summarizerMaxAttempts)
	}
	if got := len(client.recorded()); got != summarizerMaxAttempts {
		t.Errorf("provider got %d requests, want %d", got, summarizerMaxAttempts)
	}
}

// A provider that returns no choices at all is treated the same as a
// malformed reply: retried, then given up on with an empty summary.
func TestNewLLMSummarizer_RetriesEmptyResponse(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content("").Build(),
		goodSummaryReply(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if !strings.HasPrefix(summary, "The user asked to fix the parser.") {
		t.Errorf("summary = %q, want the retry's text", summary)
	}
	if got := len(client.recorded()); got != 2 {
		t.Errorf("provider got %d requests, want 2", got)
	}
}

// A provider error is not a malformed summary and is not retried: the error
// path is the provider's own retry layer, and a second identical request
// would only repeat the failure.
func TestNewLLMSummarizer_DoesNotRetryProviderError(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Error(errors.New("provider down")).Build(),
		goodSummaryReply(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	_, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{})
	if err == nil {
		t.Fatal("summarizer returned no error for a failed provider call")
	}
	if got := len(client.recorded()); got != 1 {
		t.Errorf("provider got %d requests, want 1 (no retry on error)", got)
	}
}

// Usage is reported once, for the attempt whose summary was accepted.
func TestNewLLMSummarizer_ReportsUsageForTheAcceptedAttempt(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content("too short").Usage(9999, 10, 10009, 0).Build(),
		NewScriptedResponseBuilder().Content(strings.Repeat("The user asked to fix the parser. ", 8)).Usage(1200, 40, 1240, 0).Build(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", func(promptTokens, cachedTokens int) {
		if promptTokens != 1200 {
			t.Errorf("usage callback got prompt %d, want the accepted attempt's 1200", promptTokens)
		}
	})

	if _, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{}); err != nil {
		t.Fatalf("summarizer: %v", err)
	}
}

// The summary asks where the work stands, not only what happened: open items,
// what is claimed but not yet verified, and what the agent was about to do.
// A recap that omits these leaves the agent to repeat finished work or skip
// the check it was midway through.
func TestBuildSummarizerSystemPrompt_AsksForOpenUnverifiedAndNext(t *testing.T) {
	got := buildSummarizerSystemPrompt(core.SummarizerHint{})

	for _, section := range []string{"Open:", "Unverified:", "Next:"} {
		if !strings.Contains(got, section) {
			t.Errorf("system prompt is missing the %q section:\n%s", section, got)
		}
	}
	if strings.Contains(got, "Do NOT add planning") {
		t.Errorf("system prompt still forbids reporting the plan:\n%s", got)
	}
	if !strings.Contains(got, "not a better one") {
		t.Errorf("system prompt should ask for the agent's own plan rather than a new one:\n%s", got)
	}
	if !strings.Contains(got, "past tense") {
		t.Errorf("system prompt lost the guard against re-executing compacted user requests:\n%s", got)
	}
}

// The brief level is the one seed's checkpoint archive asks for, with a
// reply the caller parses as tagged lines: it must come back as a plain digest
// with no status sections, and say to follow the requested format.
func TestBuildSummarizerSystemPrompt_BriefLevelOmitsStatusSections(t *testing.T) {
	got := buildSummarizerSystemPrompt(core.SummarizerHint{DetailLevel: "brief", MaxWords: 20})

	for _, section := range []string{"Open:", "Unverified:", "Next:"} {
		if strings.Contains(got, section) {
			t.Errorf("brief system prompt carries the %q section, which breaks the archive's line format:\n%s", section, got)
		}
	}
	if !strings.Contains(got, "Follow the format the request asks for exactly") {
		t.Errorf("brief system prompt should tell the model to follow the requested format:\n%s", got)
	}
}

// The Next section is a record of the plan in flight. Stated without that
// framing, a list of next steps reads as a directive and the agent resumes
// work it had already finished or was told to stop.
func TestBuildSummarizerSystemPrompt_NextIsNotADirective(t *testing.T) {
	got := buildSummarizerSystemPrompt(core.SummarizerHint{})

	if !strings.Contains(got, "not an instruction to act") {
		t.Errorf("system prompt does not say the Next section is a record rather than a directive:\n%s", got)
	}
	if !strings.Contains(got, "pick up where it left off") {
		t.Errorf("system prompt does not tie the Next section to resuming the work:\n%s", got)
	}
}

// A short reply is legitimate when the caller asked for one. The archive asks
// for one line under 80 chars per turn, so even a single terse line must be
// accepted on the first attempt instead of being retried as a fragment.
func TestNewLLMSummarizer_AcceptsShortReplyUnderSmallWordBudget(t *testing.T) {
	const archiveReply = "T0: fix the path join"
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content(archiveReply).Build(),
		goodSummaryReply(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "T0: an older turn summary"},
	}, core.SummarizerHint{DetailLevel: "brief", MaxWords: 20})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if summary != archiveReply {
		t.Errorf("summary = %q, want the archive line unchanged", summary)
	}
	if got := len(client.recorded()); got != 1 {
		t.Errorf("provider got %d requests, want 1: a short reply was retried under a small word budget", got)
	}
}

// The brief level has no length floor, but a tool call is still never the
// reply: the archive's line parser would read nothing from it.
func TestNewLLMSummarizer_BriefLevelStillRejectsToolCall(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content("").ToolCall(api.ToolCall{
			ID:       "call_1",
			Type:     "function",
			Function: api.ToolCallFunction{Name: "bash", Arguments: `{"command":"ls"}`},
		}).Build(),
		NewScriptedResponseBuilder().Content("T0: fix the path join").Build(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "T0: an older turn summary"},
	}, core.SummarizerHint{DetailLevel: "brief", MaxWords: 20})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if summary != "T0: fix the path join" {
		t.Errorf("summary = %q, want the retry's archive line", summary)
	}
	if got := len(client.recorded()); got != 2 {
		t.Errorf("provider got %d requests, want 2", got)
	}
}

// The brief level has no length floor, but an empty reply is still not a
// summary: there is nothing for the archive's line parser to read.
func TestNewLLMSummarizer_BriefLevelStillRetriesEmptyReply(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content("").Build(),
		NewScriptedResponseBuilder().Content("T0: fix the path join").Build(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "T0: an older turn summary"},
	}, core.SummarizerHint{DetailLevel: "brief", MaxWords: 20})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if summary != "T0: fix the path join" {
		t.Errorf("summary = %q, want the retry's archive line", summary)
	}
	if got := len(client.recorded()); got != 2 {
		t.Errorf("provider got %d requests, want 2", got)
	}
}

// A word budget is an upper bound and must not become a lower one. /compact
// asks for at most 1500 words and can be summarizing a six-message middle,
// which a correct summary covers in a few hundred characters: scaling the
// floor from the budget rejected that reply three times and failed the
// command outright.
func TestNewLLMSummarizer_LargeWordBudgetDoesNotRaiseTheFloor(t *testing.T) {
	// ~250 words: a legitimate /compact summary of a short middle, far under
	// the 4500 chars a budget-scaled floor would have demanded.
	shortSummary := strings.Repeat("The parser was updated and its tests pass. ", 10)
	if len(shortSummary) >= 3*1500 {
		t.Fatalf("fixture is %d chars; it must stay under the old scaled floor to be a regression test", len(shortSummary))
	}
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content(shortSummary).Build(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	summary, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "compact this"},
	}, core.SummarizerHint{DetailLevel: "detailed", MaxWords: 1500})
	if err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if summary != strings.TrimSpace(shortSummary) {
		t.Errorf("summary = %q, want the reply accepted unchanged", summary)
	}
	if got := len(client.recorded()); got != 1 {
		t.Errorf("provider got %d requests, want 1: a valid summary under a large word budget was retried", got)
	}
}

// The floor still catches fragments at every level outside brief, whatever
// the word budget.
func TestNewLLMSummarizer_FragmentRetriedAtEveryWordBudget(t *testing.T) {
	for _, hint := range []core.SummarizerHint{
		{},
		{DetailLevel: "summary", MaxWords: 250},
		{DetailLevel: "detailed", MaxWords: 1500},
	} {
		client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
			NewScriptedResponseBuilder().Content("Sure.").Build(),
			goodSummaryReply(),
		)}
		summarizer := newLLMSummarizer(client, "test-provider", nil)

		if _, err := summarizer(context.Background(), []core.Message{
			{Role: "user", Content: "what happened?"},
		}, hint); err != nil {
			t.Fatalf("summarizer (hint %+v): %v", hint, err)
		}
		if got := len(client.recorded()); got != 2 {
			t.Errorf("hint %+v: provider got %d requests, want 2: the fragment should be retried", hint, got)
		}
	}
}

// The retry tells the model what to do without referring to a reply it
// cannot see: the failed reply is never sent back, so an instruction that
// mentions "your previous reply" describes something absent from the request.
func TestSummarizerRetryInstruction_IsSelfContained(t *testing.T) {
	for _, absent := range []string{"previous reply", "your reply", "you said"} {
		if strings.Contains(strings.ToLower(summarizerRetryInstruction), absent) {
			t.Errorf("retry instruction %q refers to %q, but the failed reply is not in the request", summarizerRetryInstruction, absent)
		}
	}
	if !strings.Contains(summarizerRetryInstruction, "Do not call any tools") {
		t.Errorf("retry instruction should forbid tool calls outright: %q", summarizerRetryInstruction)
	}
}

// With no word budget the default floor still applies, so a fragment is
// retried even though it would pass a per-word floor.
func TestNewLLMSummarizer_DefaultFloorAppliesWithoutWordBudget(t *testing.T) {
	client := &recordingSummarizerClient{ScriptedClient: NewScriptedClient(
		NewScriptedResponseBuilder().Content("OK.").Build(),
		goodSummaryReply(),
	)}
	summarizer := newLLMSummarizer(client, "test-provider", nil)

	if _, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{}); err != nil {
		t.Fatalf("summarizer: %v", err)
	}
	if got := len(client.recorded()); got != 2 {
		t.Errorf("provider got %d requests, want 2: the fragment should be retried", got)
	}
}

// A nil callback must not panic: the summarizer is constructed on paths that
// have no run logger to report to.
func TestNewLLMSummarizer_NilUsageCallbackIsSafe(t *testing.T) {
	client := NewScriptedClient(goodSummaryReply())

	summarizer := newLLMSummarizer(client, "test-provider", nil)
	if summarizer == nil {
		t.Fatal("newLLMSummarizer returned nil for a non-nil client")
	}
	if _, err := summarizer(context.Background(), []core.Message{
		{Role: "user", Content: "what happened?"},
	}, core.SummarizerHint{}); err != nil {
		t.Fatalf("summarizer with nil callback: %v", err)
	}
}

// logCompactionSummaryUsage emits the prompt/cached split with a
// cached/prompt ratio, and reports a zero ratio for a zero prompt rather than
// dividing by zero.
//
// The run logger is a process-wide singleton whose log path is fixed at first
// use, so this test must not change the working directory: doing so would
// point it at a different file than the one the logger is actually writing
// (and break the other runlog test in this package). Instead it reads back
// every runlog file under the working directory and looks for the event.
func TestLogCompactionSummaryUsage_EmitsRatioEvent(t *testing.T) {
	logCompactionSummaryUsage(1000, 250)

	events := readRunlogEvents(t)
	var found map[string]any
	for _, ev := range events {
		if ev["type"] == "compaction_summary_usage" {
			found = ev
		}
	}
	if found == nil {
		t.Fatalf("no compaction_summary_usage event in %d runlog event(s)", len(events))
	}
	if got := found["prompt_tokens"]; got != float64(1000) {
		t.Errorf("prompt_tokens = %v, want 1000", got)
	}
	if got := found["cached_tokens"]; got != float64(250) {
		t.Errorf("cached_tokens = %v, want 250", got)
	}
	if got := found["cache_hit_ratio"]; got != 0.25 {
		t.Errorf("cache_hit_ratio = %v, want 0.25", got)
	}

	// A zero prompt must not divide by zero.
	logCompactionSummaryUsage(0, 0)
	events = readRunlogEvents(t)
	last := events[len(events)-1]
	if last["type"] != "compaction_summary_usage" || last["cache_hit_ratio"] != float64(0) {
		t.Errorf("zero-prompt event = %v, want ratio 0", last)
	}
}

// readRunlogEvents returns every event across the runlog files under the
// working directory, oldest file first so the last element is the most
// recently written event. It fails the test rather than skipping: the run
// logger is initialized by this test's own call when no earlier test in the
// package has done so.
func readRunlogEvents(t *testing.T) []map[string]any {
	t.Helper()
	dir := filepath.Join(".sprout", "runlogs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read runlog dir: %v", err)
	}
	type fileInfo struct {
		path string
		mod  time.Time
	}
	var files []fileInfo
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileInfo{path: filepath.Join(dir, e.Name()), mod: info.ModTime()})
	}
	if len(files) == 0 {
		t.Fatal("no .jsonl runlog file found")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })

	var events []map[string]any
	for _, f := range files {
		raw, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatalf("read runlog %s: %v", f.path, err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			var ev map[string]any
			if err := json.Unmarshal([]byte(line), &ev); err != nil {
				t.Fatalf("runlog line is not JSON (%q): %v", line, err)
			}
			events = append(events, ev)
		}
	}
	return events
}

func TestIsCheckpointMessage_RecognizesLayeredHeaders(t *testing.T) {
	for _, content := range []string{
		"Compacted earlier conversation state (layered summary):\n### Earlier activities (brief)\n- x",
		"  \nCompacted earlier conversation state (brief):\n- x",
		"[Context compaction — layered summary]\n\n### Earlier activities (brief)\n- x",
	} {
		if !isCheckpointMessage(core.Message{Role: "assistant", Content: content}) {
			t.Errorf("expected checkpoint classification for %q", content)
		}
	}
	if isCheckpointMessage(core.Message{Role: "assistant", Content: "Compacted earlier conversation state is what happened."}) {
		t.Error("prose mentioning the header must not be classified as a summary")
	}
}
