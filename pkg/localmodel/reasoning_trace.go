//go:build darwin && arm64 && cgo

package localmodel

import "strings"

// thinkingLoopReporter is the engine surface reasoningTrace needs;
// *llm.Model satisfies it and tests use a fake.
type thinkingLoopReporter interface {
	ThinkingLoop() (span string, copies int, ok bool)
}

// reasoningTrace is the thinking trace to keep on the message. When the
// engine cut a looping block, the repeated span reached the trace several
// times in a row; history replays the trace on later turns, so keep one copy.
func reasoningTrace(model thinkingLoopReporter, trace string) string {
	if span, copies, ok := model.ThinkingLoop(); ok && span != "" {
		trace = strings.Replace(trace, strings.Repeat(span, copies), span, 1)
	}
	return strings.TrimSpace(trace)
}
