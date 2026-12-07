package agent

import "strings"

// After the conversation is summarised, the model has lost the output of
// every earlier call but the summary kept what it learned; the first repeat
// of such a call is told so.

// MarkConversationSummarised tells the repeat guard that the conversation was
// just summarised, so a call made before it and repeated afterwards is
// answered with a note that the summary holds its findings. Nil-safe.
func (a *Agent) MarkConversationSummarised() {
	a.toolRepeatTrackerForTurn().markSummarised()
}

// markSummarised records that the conversation was just summarised: every
// call made so far is now known only through the summary.
func (t *toolRepeatTracker) markSummarised() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.summarised == nil {
		t.summarised = make(map[string]bool, len(t.keys))
	}
	for key := range t.keys {
		t.summarised[key] = true
	}
}

// takeSummarised reports whether key was called before the last summary, and
// forgets it, so only its first repeat afterwards is noted.
func (t *toolRepeatTracker) takeSummarised(key string) bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.summarised[key] {
		return false
	}
	delete(t.summarised, key)
	return true
}

// toolRereadAfterSummaryNote is prepended to the first repeat, after the
// conversation was summarised, of a call made before it. The model lost that
// call's output to the summary, but the summary kept what it learned from
// it; re-reading everything it had read spends the run without progress.
func toolRereadAfterSummaryNote(tool, args string) string {
	snippet := args
	if len(snippet) > 80 {
		snippet = snippet[:77] + "..."
	}
	if strings.TrimSpace(snippet) == "" {
		snippet = tool
	} else {
		snippet = tool + " with " + snippet
	}
	return "[already read] " + snippet + " ran before the conversation was summarised; the summary holds what you found. " +
		"Re-read only what you are about to change, then make the change."
}
