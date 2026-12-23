package agent

import (
	"encoding/json"
	"testing"

	"github.com/sprout-foundry/seed/core"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

func isTaggedAsCheckpoint(msg api.Message) bool {
	return msg.Meta != nil && msg.Meta[core.MetaKeyCheckpoint] == "true"
}

func TestRetagCompactionSummariesSingleHeader(t *testing.T) {
	msgs := []api.Message{
		{Role: "user", Content: "hello"},
		{Role: "assistant", Content: "Compacted earlier conversation state:\n- summarized 4 messages"},
		{Role: "assistant", Content: "Compacted earlier conversation state (brief):\n- brief"},
		{Role: "assistant", Content: "Compacted earlier conversation state (summary):\n- mid"},
		{Role: "assistant", Content: "Compacted earlier conversation state (detailed):\n- deep"},
	}

	got := retagCompactionSummaries(msgs)
	for i := 1; i < len(got); i++ {
		if !isTaggedAsCheckpoint(got[i]) {
			t.Fatalf("message %d (%q) not tagged as checkpoint", i, got[i].Content)
		}
	}
	if isTaggedAsCheckpoint(got[0]) {
		t.Fatalf("user message should not be tagged")
	}
}

func TestRetagCompactionSummariesLayeredHeader(t *testing.T) {
	msgs := []api.Message{
		{Role: "assistant", Content: "[Context compaction — layered summary]\n\n### Earlier activities (brief)\n- x"},
	}
	got := retagCompactionSummaries(msgs)
	if !isTaggedAsCheckpoint(got[0]) {
		t.Fatalf("layered summary not tagged")
	}
}

func TestRetagCompactionSummariesLeadingWhitespace(t *testing.T) {
	msgs := []api.Message{
		{Role: "assistant", Content: "\n  \tCompacted earlier conversation state:\n- x"},
	}
	got := retagCompactionSummaries(msgs)
	if !isTaggedAsCheckpoint(got[0]) {
		t.Fatalf("summary with leading whitespace not tagged")
	}
}

func TestRetagCompactionSummariesNonSummaryUntouched(t *testing.T) {
	msgs := []api.Message{
		{Role: "assistant", Content: "Here is the plan."},
		{Role: "assistant", Content: "I compacted the earlier conversation state."},
		{Role: "assistant", Content: "Compacted earlier conversation state is what happened."},
		{Role: "tool", Content: "Compacted earlier conversation state:\n- x", ToolCallID: "call_1"},
	}
	got := retagCompactionSummaries(msgs)
	for i, msg := range got {
		if msg.Meta != nil {
			t.Fatalf("message %d unexpectedly has Meta: %v", i, msg.Meta)
		}
	}
}

func TestRetagCompactionSummariesDoesNotMutateInput(t *testing.T) {
	msgs := []api.Message{
		{Role: "user", Content: "Compacted earlier conversation state:\n- x", Meta: map[string]string{"other": "value"}},
	}
	got := retagCompactionSummaries(msgs)
	if msgs[0].Meta[core.MetaKeyCheckpoint] != "" {
		t.Fatalf("caller's Meta map was mutated: %v", msgs[0].Meta)
	}
	if got[0].Meta["other"] != "value" || !isTaggedAsCheckpoint(got[0]) {
		t.Fatalf("returned Meta = %v, want existing key plus checkpoint", got[0].Meta)
	}
}

func TestRetagCompactionSummariesPreservesExistingMeta(t *testing.T) {
	msgs := []api.Message{
		{Role: "assistant", Content: "Compacted earlier conversation state:\n- x", Meta: map[string]string{"other": "value"}},
	}
	got := retagCompactionSummaries(msgs)
	if got[0].Meta["other"] != "value" {
		t.Fatalf("existing Meta entry lost: %v", got[0].Meta)
	}
	if !isTaggedAsCheckpoint(got[0]) {
		t.Fatalf("summary not tagged")
	}
}

func TestRetagCompactionSummariesUserRoleSummaryTagged(t *testing.T) {
	msgs := []api.Message{
		{Role: "user", Content: "Compacted earlier conversation state:\n- x"},
		{Role: "user", Content: "[Context compaction — layered summary]\n\n- x"},
		{Role: "user", Content: "plain question"},
	}
	got := retagCompactionSummaries(msgs)
	for i := 0; i < 2; i++ {
		if !isTaggedAsCheckpoint(got[i]) {
			t.Fatalf("user-role summary %d not tagged", i)
		}
	}
	if isTaggedAsCheckpoint(got[2]) {
		t.Fatalf("plain user message unexpectedly tagged")
	}
}

func TestRetagCompactionSummariesIdempotent(t *testing.T) {
	msgs := []api.Message{
		{Role: "assistant", Content: "Compacted earlier conversation state:\n- x"},
	}
	once := retagCompactionSummaries(msgs)
	twice := retagCompactionSummaries(once)
	if len(twice[0].Meta) != 1 || twice[0].Meta[core.MetaKeyCheckpoint] != "true" {
		t.Fatalf("Meta after second pass = %v, want exactly the checkpoint key", twice[0].Meta)
	}
}

func TestImportStateTagsCompactionSummary(t *testing.T) {
	payload, err := json.Marshal(AgentState{
		Messages: []api.Message{
			{Role: "user", Content: "question"},
			{Role: "assistant", Content: "Compacted earlier conversation state:\n- summarized"},
			{Role: "assistant", Content: "[Context compaction — layered summary]\n\n- layered"},
			{Role: "assistant", Content: "plain answer"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	a := newTestAgent(t)
	if err := a.ImportState(payload); err != nil {
		t.Fatal(err)
	}

	msgs := a.state.GetMessages()
	if len(msgs) != 4 {
		t.Fatalf("got %d messages, want 4", len(msgs))
	}
	if !isTaggedAsCheckpoint(msgs[1]) {
		t.Fatalf("single-header summary not tagged after ImportState")
	}
	if !isTaggedAsCheckpoint(msgs[2]) {
		t.Fatalf("layered summary not tagged after ImportState")
	}
	if msgs[3].Meta != nil {
		t.Fatalf("plain assistant message unexpectedly tagged: %v", msgs[3].Meta)
	}
}
