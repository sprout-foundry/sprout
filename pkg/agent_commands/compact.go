package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/sprout-foundry/seed/core"
	"github.com/sprout-foundry/sprout/pkg/agent"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/console"
)

// compactSummaryHeader is the canonical wrapper that flags a message as
// the substitute for compacted history. Matches the header used by
// seed's structural compaction and by isCheckpointMessage so downstream
// readers (and the next /transcript snapshot) classify it correctly.
const compactSummaryHeader = "Compacted earlier conversation state:"

// compactionSummaryHeaders are the content prefixes a compaction summary can
// open with: the canonical header, the graduated "(brief)/(summary)/(detailed)"
// and "(layered summary)" headers, and the legacy layered marker.
var compactionSummaryHeaders = []string{
	compactSummaryHeader,
	"Compacted earlier conversation state (",
	"[Context compaction — layered summary]",
}

// isSyntheticSummary reports whether m is a compaction artifact — tagged
// in-process, or recognized by its content header after a reload lost the
// unserialized Meta marker.
func isSyntheticSummary(m api.Message) bool {
	if m.Role != "user" && m.Role != "assistant" {
		return false
	}
	if m.Meta != nil && m.Meta[core.MetaKeyCheckpoint] == "true" {
		return true
	}
	trimmed := strings.TrimLeft(m.Content, " \t\r\n")
	for _, header := range compactionSummaryHeaders {
		if strings.HasPrefix(trimmed, header) {
			return true
		}
	}
	return false
}

// Manual /compact tuning constants.
const (
	compactMinMessagesToCompact = 30
	compactMinMiddleMessages    = 6
	compactRecentToKeep         = 12
	compactSummaryMaxWords      = 1500
)

// CompactCommand implements the /compact slash command.
type CompactCommand struct {
	ctx context.Context // cancellation context for LLM calls
}

// SetContext sets the cancellation context for the LLM summarization call.
func (c *CompactCommand) SetContext(ctx context.Context) {
	c.ctx = ctx
}

// getContext returns the context the registry wired via SetContext, falling
// back to the agent's interrupt context and then context.Background() as
// last resorts (direct Execute calls outside the registry).
func (c *CompactCommand) getContext(chatAgent *agent.Agent) context.Context {
	if c.ctx != nil {
		return c.ctx
	}
	if chatAgent != nil {
		return chatAgent.InterruptCtx()
	}
	return context.Background()
}

// Name returns the command name
func (c *CompactCommand) Name() string {
	return "compact"
}

// SafeDuringSteer returns false - /compact mutates conversation state + calls LLM
func (c *CompactCommand) SafeDuringSteer() bool {
	return false
}

// Description returns the command description
func (c *CompactCommand) Description() string {
	return "LLM-summarize the middle of the conversation, preserving the opening task anchor and the recent causal chain"
}

// Usage returns the detailed help text shown by `/help compact`.
func (c *CompactCommand) Usage() string {
	return strings.Join([]string{
		"/compact          LLM-summarize the middle of the conversation, keeping",
		"                  the opening task anchor and the most recent ~12",
		"                  messages verbatim. Minimum 30 total messages.",
		"",
		"Reduces context usage. The original task framing (system prompt +",
		"first user/assistant turn) and the recent causal chain (last ~12",
		"messages, adjusted to keep tool calls paired with their results)",
		"are preserved. Only the middle is summarized. File changes from the",
		"compacted middle are carried forward in the recap.",
	}, "\n")
}

// Execute runs the compact command
func (c *CompactCommand) Execute(args []string, chatAgent *agent.Agent) error {
	if chatAgent == nil {
		return errors.New("agent not available")
	}

	messages := chatAgent.GetMessages()
	if len(messages) < compactMinMessagesToCompact {
		console.GlyphInfo.Fprintf(os.Stdout, "Need at least %d messages to compact (have %d).",
			compactMinMessagesToCompact, len(messages))
		return nil
	}

	// Mirror seed's CompactWithLLMSummary boundary logic.
	anchorEnd := compactAnchorEnd(messages)
	recentStart := len(messages) - compactRecentToKeep
	if recentStart <= anchorEnd {
		console.GlyphInfo.Fprintln(os.Stdout, "Not enough distinct history beyond anchor + recent window to compact.")
		return nil
	}
	recentStart = adjustRecentBoundary(messages, recentStart, anchorEnd)
	if recentStart-anchorEnd < compactMinMiddleMessages {
		console.GlyphInfo.Fprintln(os.Stdout, "Middle segment too small to be worth summarizing.")
		return nil
	}

	anchor := messages[:anchorEnd]
	middle := messages[anchorEnd:recentStart]
	tail := messages[recentStart:]

	// Pre-compact snapshot for diagnostics (best-effort).
	if path, err := chatAgent.CaptureTranscriptSnapshot("pre-compact-manual", true); err == nil {
		console.GlyphDim.Fprintf(os.Stdout, "pre-compact snapshot: %s", path)
	}

	chatAgent.PublishCompactStarted("manual", len(messages), 0)

	console.GlyphAction.Fprintf(os.Stdout, "Summarizing %d middle messages…", len(middle))

	ctx := c.getContext(chatAgent)
	hint := core.SummarizerHint{
		DetailLevel: "detailed",
		MaxWords:    compactSummaryMaxWords,
	}
	body, err := chatAgent.SummarizeViaLLM(ctx, middle, hint)
	if err != nil {
		chatAgent.PublishCompactCompleted("manual", len(messages), len(messages), 0, err)
		return fmt.Errorf("LLM summarization failed: %w", err)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		emptyErr := errors.New("LLM returned an empty summary")
		chatAgent.PublishCompactCompleted("manual", len(messages), len(messages), 0, emptyErr)
		return emptyErr
	}

	// Preserve the head's file-change manifest by appending it to the summary body.
	manifest := agent.ExtractFileChangesFromMessages(middle)
	summaryContent := compactSummaryHeader + "\n" + body
	if block := agent.FormatFileChangesForSummary(manifest); block != "" {
		summaryContent += "\n\n" + block
	}

	summaryMsg := api.Message{
		Role:    compactSummaryRole(anchor, tail),
		Content: summaryContent,
	}
	// Tag the summary the way seed's own structural summaries are tagged, so
	// the next automatic compaction carries it verbatim instead of treating it
	// as raw history: re-summarizing it would re-narrate an already-narrated
	// span and append a second file-change record on top of the one above.
	summaryMsg.SetMeta(core.MetaKeyCheckpoint, "true")
	// Anchor and recent preserved verbatim; middle replaced by summary.
	newMessages := assembleCompactedMessages(anchor, summaryMsg, tail)
	chatAgent.SetMessages(newMessages)

	// Drop turn checkpoints — their stored indices are no longer meaningful.
	chatAgent.ReplaceTurnCheckpoints(nil)

	if path, err := chatAgent.CaptureTranscriptSnapshot("post-compact-manual", false); err == nil {
		console.GlyphDim.Fprintf(os.Stdout, "post-compact snapshot: %s", path)
	}
	chatAgent.PublishCompactCompleted("manual", len(messages), len(newMessages), len(body), nil)

	console.GlyphSuccess.Fprintln(os.Stdout, "Compaction complete")
	fmt.Printf("  Anchor preserved: %d messages (original task framing)\n", len(anchor))
	fmt.Printf("  Middle summarized: %d messages\n", len(middle))
	fmt.Printf("  Recent preserved: %d messages (causal chain)\n", len(tail))
	fmt.Printf("  New total: %d messages\n", len(newMessages))
	fmt.Printf("  Summary length: %d chars\n", len(body))
	if len(manifest) > 0 {
		fmt.Printf("  File changes carried forward: %d entries\n", len(manifest))
	}

	return nil
}

// compactSummaryRole picks the role for the summary spliced between the
// anchor and the recent tail.
//
// A "user" summary avoids two problems. If the anchor ends with an assistant
// message, an assistant summary would sit next to it (two consecutive
// assistants, which strict chat templates reject). If the anchor ends with a
// user message, an assistant summary sits immediately after the first user
// message, and seed's compactionAnchorEnd treats that as the anchor assistant
// and demotes it to an "[Acknowledged...]" stub on the next pass — losing the
// summary. Seed's checkpoint compaction uses user-role summaries for the same
// reason.
func compactSummaryRole(anchor, tail []api.Message) string {
	if len(anchor) > 0 {
		switch anchor[len(anchor)-1].Role {
		case "assistant", "user":
			return "user"
		}
	}
	if len(tail) > 0 && tail[0].Role == "assistant" {
		return "user"
	}
	return "assistant"
}

// assembleCompactedMessages builds anchor + summary + tail.
func assembleCompactedMessages(anchor []api.Message, summaryMsg api.Message, tail []api.Message) []api.Message {
	out := make([]api.Message, 0, len(anchor)+1+len(tail))
	out = append(out, anchor...)
	out = append(out, summaryMsg)
	out = append(out, tail...)
	return out
}

// compactAnchorEnd returns the index past the opening task anchor —
// the system message (if any) plus the first user message and any
// immediately-following non-tool-calling assistant response.
func compactAnchorEnd(messages []api.Message) int {
	if len(messages) == 0 {
		return 0
	}

	anchorEnd := 0
	if messages[0].Role == "system" {
		anchorEnd = 1
	}

	for i := anchorEnd; i < len(messages); i++ {
		if messages[i].Role != "user" || isSyntheticSummary(messages[i]) {
			continue
		}
		anchorEnd = i + 1
		if i+1 < len(messages) &&
			messages[i+1].Role == "assistant" &&
			len(messages[i+1].ToolCalls) == 0 &&
			!isSyntheticSummary(messages[i+1]) {
			anchorEnd = i + 2
		}
		break
	}

	if anchorEnd == 0 {
		anchorEnd = 1
	}
	return anchorEnd
}

// adjustRecentBoundary walks recentStart backward past dangling tool
// results and assistant-with-tool-calls messages so the compaction cut
// never splits a tool call from its result.
func adjustRecentBoundary(messages []api.Message, recentStart, anchorEnd int) int {
	for recentStart > anchorEnd {
		if recentStart < len(messages) && messages[recentStart].Role == "tool" {
			recentStart--
			continue
		}
		if recentStart-1 >= anchorEnd && messages[recentStart-1].Role == "assistant" && len(messages[recentStart-1].ToolCalls) > 0 {
			recentStart--
			continue
		}
		break
	}
	return recentStart
}
