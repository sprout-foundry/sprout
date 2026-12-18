package commands

import (
	"testing"

	"github.com/sprout-foundry/seed/core"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func checkpointTagged(msg api.Message) bool {
	return msg.Meta != nil && msg.Meta[core.MetaKeyCheckpoint] == "true"
}

// assertNoConsecutiveAssistants fails when two plain assistant messages are
// adjacent, the shape strict providers and chat templates reject.
func assertNoConsecutiveAssistants(t *testing.T, msgs []api.Message) {
	t.Helper()
	for i := 1; i < len(msgs); i++ {
		if msgs[i-1].Role == "assistant" && msgs[i].Role == "assistant" {
			t.Fatalf("consecutive assistant messages at %d/%d", i-1, i)
		}
	}
}

// assertSummaryBoundaries checks the summary at summaryIdx is not adjacent to
// another assistant on either side.
func assertSummaryBoundaries(t *testing.T, msgs []api.Message, summaryIdx int) {
	t.Helper()
	summary := msgs[summaryIdx]
	if summaryIdx > 0 && summary.Role == "assistant" && msgs[summaryIdx-1].Role == "assistant" {
		t.Fatalf("anchor/summary boundary: consecutive assistant messages at %d/%d", summaryIdx-1, summaryIdx)
	}
	if summaryIdx+1 < len(msgs) && summary.Role == "assistant" && msgs[summaryIdx+1].Role == "assistant" {
		t.Fatalf("summary/tail boundary: consecutive assistant messages at %d/%d", summaryIdx, summaryIdx+1)
	}
}

func buildCompacted(anchor, tail []api.Message) []api.Message {
	summary := api.Message{
		Role:    compactSummaryRole(anchor, tail),
		Content: compactSummaryHeader + "\nsummary body",
	}
	summary.SetMeta(core.MetaKeyCheckpoint, "true")
	return assembleCompactedMessages(anchor, summary, tail)
}

func TestCompactSummaryRole_AnchorEndsWithPlainAssistant(t *testing.T) {
	anchor := []api.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "task"},
		{Role: "assistant", Content: "ack"},
	}
	tail := []api.Message{
		{Role: "tool", Content: "result", ToolCallID: "c1"},
		{Role: "assistant", Content: "reply"},
	}

	msgs := buildCompacted(anchor, tail)
	require.Len(t, msgs, len(anchor)+1+len(tail))
	assert.Equal(t, "user", msgs[len(anchor)].Role)
	assert.True(t, checkpointTagged(msgs[len(anchor)]))
	assertNoConsecutiveAssistants(t, msgs)
	assertSummaryBoundaries(t, msgs, len(anchor))
}

func TestCompactSummaryRole_AnchorEndsWithUser(t *testing.T) {
	// The first assistant had tool calls, so it is not part of the anchor.
	anchor := []api.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "task"},
	}
	tail := []api.Message{
		{Role: "user", Content: "next"},
		{Role: "assistant", Content: "reply"},
	}

	msgs := buildCompacted(anchor, tail)
	require.Len(t, msgs, len(anchor)+1+len(tail))
	summary := msgs[len(anchor)]
	assert.Equal(t, "user", summary.Role)
	assert.True(t, checkpointTagged(summary))
	assert.Contains(t, summary.Content, compactSummaryHeader)
	assertSummaryBoundaries(t, msgs, len(anchor))
}

func TestCompactSummaryRole_AnchorAssistantTailAssistant(t *testing.T) {
	anchor := []api.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "task"},
		{Role: "assistant", Content: "ack"},
	}
	tail := []api.Message{
		{Role: "assistant", Content: "reply"},
		{Role: "user", Content: "next"},
	}

	msgs := buildCompacted(anchor, tail)
	require.Len(t, msgs, len(anchor)+1+len(tail))
	summary := msgs[len(anchor)]
	assert.Equal(t, "user", summary.Role)
	assert.True(t, checkpointTagged(summary))
	assertSummaryBoundaries(t, msgs, len(anchor))
}

func TestCompactSummaryRole_EmptyAnchorAndTail(t *testing.T) {
	assert.Equal(t, "assistant", compactSummaryRole(nil, nil))
	assert.Equal(t, "assistant", compactSummaryRole([]api.Message{{Role: "system"}}, nil))
}

func TestAssembleCompactedMessages_PreservesOrder(t *testing.T) {
	anchor := []api.Message{{Role: "user", Content: "a"}}
	tail := []api.Message{{Role: "user", Content: "t"}}
	summary := api.Message{Role: "assistant", Content: "s"}

	msgs := assembleCompactedMessages(anchor, summary, tail)
	require.Len(t, msgs, 3)
	assert.Equal(t, "a", msgs[0].Content)
	assert.Equal(t, "s", msgs[1].Content)
	assert.Equal(t, "t", msgs[2].Content)
}

func TestCompactAnchorEnd_SkipsSyntheticSummaryUser(t *testing.T) {
	msgs := []api.Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "Compacted earlier conversation state:\n- old summary"},
		{Role: "user", Content: "task"},
		{Role: "assistant", Content: "ack"},
	}
	if got := compactAnchorEnd(msgs); got != 4 {
		t.Fatalf("compactAnchorEnd = %d, want 4 (skip summary, anchor task + reply)", got)
	}
}
