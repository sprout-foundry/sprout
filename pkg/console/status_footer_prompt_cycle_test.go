package console

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/testutil/vtscreen"
	"github.com/stretchr/testify/require"
)

// newPromptCycleFooter builds a live footer over an emulated screen with the
// mid-turn steer panel already open, and a transcript long enough to fill the
// scroll region — the state a turn is in when it asks the user something.
func newPromptCycleFooter(t *testing.T, rows int) (*StatusFooter, *vtscreen.Screen) {
	t.Helper()
	scr := vtscreen.New(60, rows)
	f := &StatusFooter{
		w: scr, isTTY: true, active: true, steerCursor: -1,
		sizeOverride: &terminalSizeOverride{cols: 60, rows: rows},
	}
	f.applyScrollRegionLocked()
	f.SetSteerLineWithCursor("", 0)
	for i := 1; i <= rows*2; i++ {
		_, _ = fmt.Fprintf(scr, "t%02d\n", i)
	}
	require.True(t, scr.CursorInRegion())
	return f, scr
}

// A mid-turn prompt pauses the steer reader (the panel closes and the region
// widens), the question and answer print on the freed rows, and resuming
// reopens the panel. The panel must lift the transcript rather than cover it,
// and leave the cursor inside the margins so the prose that follows scrolls.
func TestSteerPanel_PromptCycleKeepsTranscriptScrolling(t *testing.T) {
	f, scr := newPromptCycleFooter(t, 14)

	f.ClearSteerLine() // PauseSteer → SteerInputReader.Stop
	_, _ = fmt.Fprint(scr, "question?\n")
	_, _ = fmt.Fprint(scr, "answer\n")
	f.SetSteerLineWithCursor("", 0) // ResumeSteer → Start → renderLine

	require.True(t, scr.CursorInRegion(),
		"resume must leave the cursor inside the scroll margins; below them every line feed overwrites the last row:\n%s", scr.Dump())

	for i := 1; i <= 3; i++ {
		_, _ = fmt.Fprintf(scr, "p%d\n", i)
	}
	region := scr.RegionLines()
	require.Equal(t, []string{"question?", "answer", "p1", "p2", "p3", ""}, region[len(region)-6:],
		"the prompt, its answer and the prose after it all stay visible, in order:\n%s", scr.Dump())
}

// Repeated prompts in one turn must not compound: each cycle lifts by the
// panel's height and no more.
func TestSteerPanel_RepeatedPromptCyclesStayInRegion(t *testing.T) {
	f, scr := newPromptCycleFooter(t, 14)
	for i := 1; i <= 3; i++ {
		f.ClearSteerLine()
		_, _ = fmt.Fprintf(scr, "q%d\n", i)
		f.SetSteerLineWithCursor("", 0)
		_, _ = fmt.Fprintf(scr, "a%d\n", i)
		require.True(t, scr.CursorInRegion(), "cycle %d:\n%s", i, scr.Dump())
	}
	region := scr.RegionLines()
	require.Equal(t, []string{"q1", "a1", "q2", "a2", "q3", "a3", ""}, region[len(region)-7:])
}

// Growth while the panel is already open and no prose is streaming (typing
// wraps with the spinner on the region's last row) must lift the live line
// above the panel: a cursor left on its old row sits below the new margin,
// and the next prose lines overwrite the footer instead of scrolling.
func TestSteerPanel_GrowWhileOpenKeepsCursorInRegion(t *testing.T) {
	f, scr := newPromptCycleFooter(t, 14)
	f.SetSteerLineWithCursor("one\ntwo", 0)
	require.True(t, scr.CursorInRegion(), "growth stranded the cursor below the margins:\n%s", scr.Dump())

	for i := 1; i <= 4; i++ {
		_, _ = fmt.Fprintf(scr, "p%d\n", i)
	}
	region := scr.RegionLines()
	require.Equal(t, []string{"p1", "p2", "p3", "p4", ""}, region[len(region)-5:],
		"prose must scroll inside the region:\n%s", scr.Dump())
	require.NotContains(t, strings.Join(region, "\n"), "one", "a steer row landed in the transcript:\n%s", scr.Dump())
}

// The same cycle with the streaming flag still set when the panel reopens —
// what a real turn does (found by the CLI end-to-end harness). Deferring the
// margins left the panel's rows inside the scrolling area: prose overwrote
// them, scrolled them into the transcript, and the turn-end clear blanked a
// transcript line it took for the panel's.
func TestSteerPanel_PromptCycleWhileStreaming(t *testing.T) {
	f, scr := newPromptCycleFooter(t, 14)
	f.SetProseStreaming(true)

	f.ClearSteerLine()
	_, _ = fmt.Fprint(scr, "answer\n")
	f.SetSteerLineWithCursor("", 0)
	for i := 1; i <= 8; i++ {
		_, _ = fmt.Fprintf(scr, "p%d\n", i)
	}
	f.ClearSteerLine() // turn end

	region := scr.RegionLines()
	joined := strings.Join(region, "\n")
	for i := 1; i <= 8; i++ {
		require.Contains(t, joined, fmt.Sprintf("p%d", i), "line p%d lost:\n%s", i, scr.Dump())
	}
	require.NotContains(t, joined, "─", "no panel rule scrolled into the transcript:\n%s", scr.Dump())
}

// Typing a steer that wraps while the model streams, then sending it, must
// not move the transcript's cursor: the panel's rows never land in the
// scrolling area, every prose line stays in order, and a line still being
// written when the stream ends is not overwritten from its first column.
func TestSteerPanel_RowChangesWhileStreaming(t *testing.T) {
	f, scr := newPromptCycleFooter(t, 14)
	f.SetSteerLineWrapped("» ", 0, 2)
	f.SetProseStreaming(true)
	write := func(s string) {
		LockOutput()
		_, _ = fmt.Fprint(scr, s)
		UnlockOutput()
	}

	write("p1\n")
	f.SetSteerLineWrapped("» first row of the steer\n» second row", 1, 12)
	write("p2\n")
	write("p3\n")
	require.True(t, scr.CursorInRegion(), "growing mid-stream left the cursor below the margins:\n%s", scr.Dump())
	f.SetSteerLineWrapped("» ", 0, 2) // sent: the panel shrinks back
	write("p4\n")
	write("p5 still writing")
	f.SetProseStreaming(false)
	time.Sleep(50 * time.Millisecond)
	write(", done\n")

	region := scr.RegionLines()
	joined := strings.Join(region, "\n")
	require.Contains(t, joined, "p1\np2\np3\np4\np5 still writing, done", "prose lost or out of order:\n%s", scr.Dump())
	require.NotContains(t, joined, "second row", "a steer row landed in the transcript:\n%s", scr.Dump())
	require.True(t, scr.CursorInRegion(), "the cursor left the scroll margins:\n%s", scr.Dump())
}
