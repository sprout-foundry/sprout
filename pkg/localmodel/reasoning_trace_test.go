//go:build darwin && arm64 && cgo

package localmodel

import (
	"strings"
	"testing"
)

type fakeLoop struct {
	span   string
	copies int
	ok     bool
}

func (f fakeLoop) ThinkingLoop() (string, int, bool) { return f.span, f.copies, f.ok }

func TestReasoningTraceCollapsesLoop(t *testing.T) {
	span := "Actually wait, the tie case is fine.\n\n"
	trace := "Check Mode.\n\n" + strings.Repeat(span, 4)
	if got, want := reasoningTrace(fakeLoop{span, 4, true}, trace), strings.TrimSpace("Check Mode.\n\n"+span); got != want {
		t.Errorf("collapsed trace = %q, want %q", got, want)
	}
	if got := reasoningTrace(fakeLoop{}, trace); got != strings.TrimSpace(trace) {
		t.Errorf("trace without a loop changed: %q", got)
	}
}
