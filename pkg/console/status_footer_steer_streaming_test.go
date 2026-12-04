package console

import (
	"bytes"
	"strings"
	"testing"
)

// TestDrawLocked_RendersSteerRowsDuringProseStreaming pins the regression
// fix for the "steer echo disappears while the model streams" symptom.
//
// While proseStreaming is true, drawLocked must still render the pinned
// steer rows (the user's in-progress input) — it only suppresses the
// rule/content/hint chrome. The pre-fix code returned before drawing
// anything, so keystrokes accumulated invisibly and "caught up" only at
// segment boundaries.
func TestDrawLocked_RendersSteerRowsDuringProseStreaming(t *testing.T) {
	var buf bytes.Buffer
	f := &StatusFooter{
		w:            &buf,
		isTTY:        true,
		active:       true,
		steerCursor:  -1,
		fd:           -1,
		sizeOverride: &terminalSizeOverride{cols: 80, rows: 24},
	}

	f.mu.Lock()
	f.steerActive = true
	f.steerLine = "» fix the bug"
	f.mu.Unlock()

	f.SetProseStreaming(true)

	LockOutput()
	f.drawLocked()
	UnlockOutput()

	out := buf.String()
	if !strings.Contains(out, "fix the bug") {
		t.Fatalf("drawLocked under proseStreaming did not render the steer line; output=%q", out)
	}
	// Chrome suppression: the footer's own rule (row 23) and content line
	// (row 24) stay untouched mid-stream. The input box's rule is part of
	// the box, below the scroll region, and is drawn with it.
	if strings.Contains(out, "\x1b[23;1H") || strings.Contains(out, "\x1b[24;1H") {
		t.Fatalf("drawLocked under proseStreaming redrew footer chrome (must stay suppressed); output=%q", out)
	}
}

// A steer row-count change applies the margins at once, streaming or not:
// the margins always match the panel being drawn.
func TestSetSteerLineWrapped_AppliesRegionChangeAtOnce(t *testing.T) {
	for _, streaming := range []bool{true, false} {
		f := NewStatusFooter(&nonTTYWriter{}, &stubSource{model: "test"})
		f.isTTY = true
		f.active = true
		f.sizeOverride = &terminalSizeOverride{cols: 80, rows: 24}
		f.SetProseStreaming(streaming)
		for _, text := range []string{"» one row", "» one row\n» two rows", "» one row"} {
			f.SetSteerLineWrapped(text, 0, 2)
			f.mu.Lock()
			applied, want := f.appliedReserved, f.reservedRowsLocked()
			f.mu.Unlock()
			if applied != want {
				t.Fatalf("streaming=%v, %q: margins reserve %d rows, the panel needs %d", streaming, text, applied, want)
			}
		}
	}
}
