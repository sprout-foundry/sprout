package changes

import (
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

func TestClassifyMessageSource_CompactionSummaryHeaders(t *testing.T) {
	for _, content := range []string{
		"Compacted earlier conversation state:\n- x",
		"  Compacted earlier conversation state (layered summary):\n- x",
		"Compacted earlier conversation state (brief):\n- x",
		"[Context compaction — layered summary]\n\n- x",
	} {
		if got := classifyMessageSource(api.Message{Role: "assistant", Content: content}); got != MessageSourceLLMCheckpoint {
			t.Errorf("content %q classified as %q, want %q", content, got, MessageSourceLLMCheckpoint)
		}
	}
	if got := classifyMessageSource(api.Message{Role: "assistant", Content: "Compacted earlier conversation state is what happened."}); got != MessageSourceOriginal {
		t.Errorf("prose classified as %q, want %q", got, MessageSourceOriginal)
	}
}
