package agent

import (
	"strings"

	"github.com/sprout-foundry/seed/core"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// compactionSummaryHeaders are the content prefixes seed and sprout write on
// compaction summaries. The second entry covers the "(brief)" / "(summary)" /
// "(detailed)" / "(layered summary)" headers; the third is the legacy layered
// marker written by older seed versions.
var compactionSummaryHeaders = []string{
	"Compacted earlier conversation state:",
	"Compacted earlier conversation state (",
	"[Context compaction — layered summary]",
}

// isCompactionSummaryContent reports whether content is a compaction summary
// written by seed or sprout.
func isCompactionSummaryContent(content string) bool {
	trimmed := strings.TrimLeft(content, " \t\r\n")
	for _, header := range compactionSummaryHeaders {
		if strings.HasPrefix(trimmed, header) {
			return true
		}
	}
	return false
}

// retagCompactionSummaries restores MetaKeyCheckpoint on user/assistant
// messages whose content carries a compaction-summary header. core.Message.Meta
// is not serialized, so a summary loaded from disk or a turn journal arrives
// untagged and seed's structural compaction would treat it as raw history.
// It returns a copy so callers' slices and Meta maps are never mutated.
func retagCompactionSummaries(messages []api.Message) []api.Message {
	out := make([]api.Message, len(messages))
	copy(out, messages)
	for i := range out {
		msg := &out[i]
		if msg.Role != "assistant" && msg.Role != "user" {
			continue
		}
		if !isCompactionSummaryContent(msg.Content) {
			continue
		}
		if msg.Meta != nil && msg.Meta[core.MetaKeyCheckpoint] == "true" {
			continue
		}
		meta := make(map[string]string, len(msg.Meta)+1)
		for k, v := range msg.Meta {
			meta[k] = v
		}
		meta[core.MetaKeyCheckpoint] = "true"
		msg.Meta = meta
	}
	return out
}

// retagConversationStateCompactionSummaries applies retagCompactionSummaries
// to a loaded conversation state in place.
func retagConversationStateCompactionSummaries(state *ConversationState) {
	if state == nil {
		return
	}
	state.Messages = retagCompactionSummaries(state.Messages)
}
