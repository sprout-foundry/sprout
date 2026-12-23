//go:build !js

package cliui

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/agent"
)

// captureTurnEnd redirects the TTY-gated turn-end output into a buffer
// for the duration of one test.
func captureTurnEnd(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	restore := SetTurnEndSinkForTest(&buf)
	t.Cleanup(restore)
	return &buf
}

// stripANSI removes ANSI escape sequences so assertions read plain text.
func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for _, r := range s {
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		if r == '\033' {
			inEsc = true
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestMeasureTurnUsage_Deltas(t *testing.T) {
	a := newTurnStatsTestAgent(t)
	a.TrackMetricsFromResponse(1200, 300, 1500, 0, 0, 0, 0, 0)
	ResetTurnFirstToken()
	t.Cleanup(ResetTurnFirstToken)
	start := time.Now().Add(-2 * time.Second)
	NoteFirstModelOutput()

	u := MeasureTurnUsage(a, start, 200, 100, 0)
	if u.PromptTokens != 1000 || u.CompletionTokens != 200 {
		t.Errorf("token deltas = %d in / %d out, want 1000 / 200", u.PromptTokens, u.CompletionTokens)
	}
	if u.TTFT < 2*time.Second {
		t.Errorf("ttft = %v, want >= 2s", u.TTFT)
	}
}

// TestPrintTurnOutcome_SinkBypassesTTYGate proves the sink capture works
// even though the test process has no TTY — the sink short-circuits the
// TTY gate rather than the gate being removed.
func TestPrintTurnOutcome_SinkBypassesTTYGate(t *testing.T) {
	if ShouldShowTurnStats() {
		t.Skip("stderr is a TTY in this environment; the gate cannot be observed")
	}
	buf := captureTurnEnd(t)

	PrintTurnOutcome(TurnOutcomeFacts{Duration: time.Second})

	if buf.Len() == 0 {
		t.Fatal("sink capture should bypass the TTY gate")
	}
}

// newTurnStatsTestAgent builds an isolated agent whose token counters
// start at zero; the test client is auto-selected under go test.
func newTurnStatsTestAgent(t *testing.T) *agent.Agent {
	t.Helper()
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	a, err := agent.NewAgentWithModel("test:test")
	if err != nil {
		t.Fatalf("newTurnStatsTestAgent: %v", err)
	}
	return a
}
