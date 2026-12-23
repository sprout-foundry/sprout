// tool_repeat_guard_test.go — the per-turn, every-tool repeat guard and the
// stall stop: identical-call counting and the model-visible nudge, the
// byte-identical note, threshold-based stall detection (identical and idle
// paths), turn-boundary resets, and the summary bookkeeping the workflow
// continuation loop reads.

package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/sprout-foundry/seed/core"
	"github.com/sprout-foundry/sprout/pkg/agent/changes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeToolArgs(t *testing.T) {
	assert.Equal(t, "make build", normalizeToolArgs("make  \t\n build "))
	assert.Equal(t, "", normalizeToolArgs("   "))
	assert.Equal(t, "git status", normalizeToolArgs("git status"), "single spaces stay single")
}

func TestToolArgKeyStripsChannelSuffix(t *testing.T) {
	assert.Equal(t, toolArgKey("shell_command", "ls"), toolArgKey("shell_command<|channel|>7", "ls"))
	assert.NotEqual(t, toolArgKey("shell_command", "ls"), toolArgKey("read_file", "ls"))
}

func TestRepeatNoteAtThirdCall(t *testing.T) {
	a := &Agent{}
	for i := 1; i <= 3; i++ {
		note, stalled, summary := a.recordToolCall("shell_command", `{"command":"make build"}`, "ok")
		assert.Empty(t, summary)
		assert.False(t, stalled)
		if i < 3 {
			assert.Empty(t, note, "no note before the 3rd identical call")
		} else {
			require.NotEmpty(t, note)
			assert.Contains(t, note, "shell_command")
			assert.Contains(t, note, "3 times")
			assert.Contains(t, note, "will not change the outcome")
		}
	}
}

func TestRepeatNoteCountsUpward(t *testing.T) {
	a := &Agent{}
	var note string
	for i := 1; i <= 5; i++ {
		note, _, _ = a.recordToolCall("shell_command", "ls", "out")
	}
	assert.Contains(t, note, "5 times")
}

func TestRepeatNoteByteIdenticalFlag(t *testing.T) {
	a := &Agent{}
	_, _, _ = a.recordToolCall("shell_command", "ls", "same output")
	_, _, _ = a.recordToolCall("shell_command", "ls", "same output")
	note, _, _ := a.recordToolCall("shell_command", "ls", "same output")
	assert.Contains(t, note, "byte-identical")

	other := &Agent{}
	_, _, _ = other.recordToolCall("shell_command", "ls", "first")
	_, _, _ = other.recordToolCall("shell_command", "ls", "second")
	note, _, _ = other.recordToolCall("shell_command", "ls", "third")
	assert.NotContains(t, note, "byte-identical")
}

func TestVariedCallsNeverNoted(t *testing.T) {
	a := &Agent{}
	for i := 0; i < 10; i++ {
		note, stalled, _ := a.recordToolCall("shell_command", string(rune('a'+i)), "out")
		assert.Empty(t, note)
		assert.False(t, stalled)
	}
}

func TestWhitespaceOnlyArgDifferenceSharesKey(t *testing.T) {
	a := &Agent{}
	a.SetStallThresholds(3, 60)
	n1, _, _ := a.recordToolCall("shell_command", "make   build", "out")
	n2, _, _ := a.recordToolCall("shell_command", "make build", "out")
	_, _, n3 := a.recordToolCall("shell_command", "make\n\tbuild", "out")
	assert.Empty(t, n1)
	assert.Empty(t, n2)
	require.NotNil(t, n3, "whitespace-only variants share one key, so the 3rd call stalls")
	assert.Contains(t, n3.Args, "make build", "the summary carries the normalised args")
}

func TestStallAtIdenticalThreshold(t *testing.T) {
	a := &Agent{}
	a.SetStallThresholds(4, 60)
	var stalled bool
	var summary *StallSummary
	for i := 0; i < 4; i++ {
		_, stalled, summary = a.recordToolCall("shell_command", "probe", "out")
	}
	require.True(t, stalled)
	require.NotNil(t, summary)
	assert.Equal(t, "shell_command", summary.Tool)
	assert.Equal(t, "probe", summary.Args)
	assert.Equal(t, 4, summary.Repeats)
	assert.Equal(t, "identical_calls", summary.Reason)
	assert.Equal(t, "out", summary.Output)

	// The executor wrapper stores the summary when it observes the stall
	// (markTurnStalled); the continuation loop reads it off the agent.
	a.markTurnStalled(summary)
	require.NotNil(t, a.GetStallSummary())
	assert.Equal(t, "shell_command", a.GetStallSummary().Tool)

	// Below the threshold nothing trips.
	b := &Agent{}
	b.SetStallThresholds(8, 60)
	for i := 0; i < 7; i++ {
		_, stalled, _ = b.recordToolCall("shell_command", "probe", "out")
	}
	assert.False(t, stalled)
}

// A call whose result changes each time (a test run between edits, a file
// read after each change) is making progress and never hits the identical
// threshold; one returning the same result again counts from where the
// result last changed.
func TestStallIdenticalCountsOnlyUnchangedResults(t *testing.T) {
	a := &Agent{}
	a.SetStallThresholds(4, 60)
	for i := 1; i <= 10; i++ {
		_, stalled, _ := a.recordToolCall("shell_command", "npm test", fmt.Sprintf("1 failing: case %d", i))
		assert.False(t, stalled, "call %d returned something new", i)
	}
	var stalled bool
	var summary *StallSummary
	for i := 1; i <= 3; i++ {
		_, stalled, summary = a.recordToolCall("shell_command", "npm test", "1 failing: case 10")
	}
	require.True(t, stalled, "the same result four times in a row stalls")
	assert.Equal(t, 4, summary.Repeats)

	// Jittering arguments still add up on their near key, whatever they return.
	b := &Agent{}
	b.SetStallThresholds(4, 60)
	for i := 1; i <= 8; i++ {
		_, stalled, summary = b.recordToolCall("shell_command", fmt.Sprintf("tail -n %d build.log", i*10), fmt.Sprintf("line %d", i))
	}
	require.True(t, stalled, "eight jittered tails stall")
	assert.Equal(t, "near_duplicates", summary.Reason)
}

func TestStallIdleCallsNeedsNoFileChange(t *testing.T) {
	// idleCalls counts repeats of already-seen keys (totalCalls -
	// distinctCalls); the idle path also demands the turn changed no files.
	// Six identical calls = 5 redundant calls at the 6th, which crosses an
	// idle threshold of 5 (the identical threshold of 8 stays untripped).
	a := &Agent{}
	a.SetStallThresholds(8, 5)
	var stalled bool
	for i := 1; i <= 5; i++ {
		_, stalled, _ = a.recordToolCall("shell_command", "same probe", "out")
		assert.False(t, stalled, "call %d: %d redundant, under the idle threshold", i, i-1)
	}
	_, stalled, summary := a.recordToolCall("shell_command", "same probe", "out")
	require.True(t, stalled, "6th call: 5 redundant calls crosses the idle threshold of 5")
	require.NotNil(t, summary)
	assert.Equal(t, "idle_calls", summary.Reason)

	// A new distinct call keeps a healthy turn under the threshold: its
	// redundant count still grows, but the identical path stays far away.
	b := &Agent{}
	b.SetStallThresholds(8, 60)
	for i := 0; i < 20; i++ {
		_, stalled, _ = b.recordToolCall("shell_command", fmt.Sprintf("probe %d", i), "out")
		assert.False(t, stalled, "varied distinct calls never accumulate redundancy")
	}
}

func TestStallIdlePathSkipsTurnsWithFileChanges(t *testing.T) {
	// A turn whose change tracker has recorded edits is making progress and
	// never trips the idle path.
	a := &Agent{}
	a.SetStallThresholds(8, 2)
	tracker := changes.NewTrackerForTesting("rev-stall")
	tracker.MarkTurnStart()
	require.NoError(t, tracker.TrackFileEdit("/ws/app.go", "old", "new"))
	a.changeTracker = tracker
	require.Len(t, a.TurnChangedPaths(), 1, "the test tracker reports the edit")

	for i := 0; i < 6; i++ {
		_, stalled, _ := a.recordToolCall("shell_command", "same probe", "out")
		assert.False(t, stalled, "a turn with file changes is not idle")
	}
}

func TestResetAtTurnBoundary(t *testing.T) {
	a := &Agent{}
	_, _, _ = a.recordToolCall("shell_command", "ls", "out")
	_, _, _ = a.recordToolCall("shell_command", "ls", "out")
	a.ResetToolRepeatGuardForNewTurn()
	note, stalled, _ := a.recordToolCall("shell_command", "ls", "out")
	assert.Empty(t, note, "a repeat in a NEW turn is a first call")
	assert.False(t, stalled)
	assert.Equal(t, 0, a.toolRepeatTrackerForTurn().idleCalls())
}

func TestStallSummarySurvivesGuardReset(t *testing.T) {
	// The continuation loop reads the summary AFTER the turn ends; the next
	// turn's guard reset must not clear it (ClearStallSummary does, at the
	// turn open, before the run).
	a := &Agent{}
	a.SetStallThresholds(2, 60)
	_, _, _ = a.recordToolCall("shell_command", "p", "out")
	_, stalled, summary := a.recordToolCall("shell_command", "p", "out")
	require.True(t, stalled)
	require.NotNil(t, summary)
	a.markTurnStalled(summary)
	a.ResetToolRepeatGuardForNewTurn()
	assert.NotNil(t, a.GetStallSummary(), "guard reset keeps the summary")
	a.ClearStallSummary()
	assert.Nil(t, a.GetStallSummary())
}

func TestSetStallThresholdsDefaults(t *testing.T) {
	a := &Agent{}
	assert.Equal(t, defaultStallIdenticalCalls, a.stallIdenticalThreshold())
	assert.Equal(t, defaultStallIdleCalls, a.stallIdleThreshold())
	a.SetStallThresholds(3, 10)
	assert.Equal(t, 3, a.stallIdenticalThreshold())
	assert.Equal(t, 10, a.stallIdleThreshold())
	a.SetStallThresholds(0, 0)
	assert.Equal(t, defaultStallIdenticalCalls, a.stallIdenticalThreshold(), "non-positive falls back to defaults")
	assert.Equal(t, defaultStallIdleCalls, a.stallIdleThreshold())
}

func TestNilAgentSafety(t *testing.T) {
	var a *Agent
	note, stalled, summary := a.recordToolCall("shell_command", "ls", "out")
	assert.Empty(t, note)
	assert.False(t, stalled)
	assert.Nil(t, summary)
	assert.Nil(t, a.GetStallSummary())
	assert.NotPanics(t, func() {
		a.SetStallThresholds(1, 1)
		a.ResetToolRepeatGuardForNewTurn()
		a.ClearStallSummary()
	})
}

func TestErrTurnStalledIsTyped(t *testing.T) {
	wrapped := wrapStallErrForTest()
	require.True(t, errors.Is(wrapped, ErrTurnStalled))
	assert.True(t, strings.HasPrefix(ErrTurnStalled.Error(), "turn stalled"))
}

func TestTrackerConcurrentObserve(t *testing.T) {
	tr := newToolRepeatTracker()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = tr.observe("k", "k", "result")
			_ = tr.idleCalls()
			_ = tr.keyCount("k")
		}()
	}
	wg.Wait()
	assert.Equal(t, 16, tr.keyCount("k"))
}

// wrapStallErrForTest mirrors the handleQueryResult wrap site so the typed
// error chain is pinned here too.
func wrapStallErrForTest() error {
	inner := errors.New("context canceled")
	return errors.Join(ErrTurnStalled, inner)
}

// The call right before the identical-call stall threshold fires gets a
// single, distinctly-worded "last chance" note instead of another copy of
// the note already shown at every count since the 3rd — the one a model
// that kept calling anyway has already seen and not acted on (D170).
func TestRepeatFinalWarningBeforeTheStallThreshold(t *testing.T) {
	a := &Agent{}
	a.SetStallThresholds(5, 60)
	var notes []string
	var stalled bool
	for i := 0; i < 5; i++ {
		var note string
		note, stalled, _ = a.recordToolCall("shell_command", "probe", "out")
		notes = append(notes, note)
	}
	// Calls 1-2: no note. Call 3-4: the ordinary note. Call 4 (count 4,
	// thr-1) is the one-time final warning — distinct wording, not another
	// copy of call 3's note. Call 5 (count 5, thr) stalls the turn.
	require.Len(t, notes, 5)
	assert.Empty(t, notes[0])
	assert.Empty(t, notes[1])
	assert.Contains(t, notes[2], "will not change the outcome", "the ordinary note at count 3")
	assert.Contains(t, notes[3], "last chance", "the one-time final warning at count 4 (thr-1)")
	assert.Contains(t, notes[3], "One more identical call")
	assert.NotEqual(t, notes[2], notes[3], "the final warning must not repeat the note already ignored")
	require.True(t, stalled, "count 5 reaches the threshold")
}

// A threshold low enough that thr-1 falls below the note-start count never
// shows the final warning — there is no earlier note for it to read
// differently from, and the existing behavior (no note at all before such a
// low bar) is unchanged.
func TestRepeatFinalWarningNotShownBelowNoteFloor(t *testing.T) {
	a := &Agent{}
	a.SetStallThresholds(3, 60)
	note1, stalled1, _ := a.recordToolCall("shell_command", "probe", "out")
	note2, stalled2, _ := a.recordToolCall("shell_command", "probe", "out")
	_, stalled3, summary3 := a.recordToolCall("shell_command", "probe", "out")
	assert.Empty(t, note1)
	assert.Empty(t, note2)
	assert.False(t, stalled1)
	assert.False(t, stalled2)
	require.True(t, stalled3)
	require.NotNil(t, summary3)
}

// After the conversation is summarised, the first repeat of a call made
// before it says the summary holds what it found; later repeats, and calls
// first made after the summary, do not.
func TestRereadAfterSummaryNote(t *testing.T) {
	a := &Agent{}
	read := `{"command":"sed -n '1,120p' task.go"}`
	note, _, _ := a.recordToolCall("shell_command", read, "file text")
	assert.Empty(t, note)

	a.MarkConversationSummarised()

	note, _, _ = a.recordToolCall("shell_command", read, "file text")
	assert.True(t, strings.HasPrefix(note, "[already read]"), "the first repeat after the summary is told so: %q", note)
	assert.Contains(t, note, "the summary holds what you found")

	note, _, _ = a.recordToolCall("shell_command", `{"command":"cat new.go"}`, "other")
	assert.Empty(t, note, "a call first made after the summary is not a re-read")

	note, _, _ = a.recordToolCall("shell_command", read, "file text")
	assert.NotContains(t, note, "[already read]", "only the first repeat after a summary carries the note")
}

// A re-read that is also a third identical call carries both notes, the
// summary note first.
func TestRereadAfterSummaryNoteJoinsTheRepeatNote(t *testing.T) {
	a := &Agent{}
	_, _, _ = a.recordToolCall("shell_command", "ls", "out")
	_, _, _ = a.recordToolCall("shell_command", "ls", "out")
	a.MarkConversationSummarised()
	note, _, _ := a.recordToolCall("shell_command", "ls", "out")
	assert.True(t, strings.HasPrefix(note, "[already read]"))
	assert.Contains(t, note, "[repeat guard]")
}

// A new turn forgets what was summarised in the last one.
func TestRereadAfterSummaryResetsWithTheTurn(t *testing.T) {
	a := &Agent{}
	_, _, _ = a.recordToolCall("read_file", "a.go", "x")
	a.MarkConversationSummarised()
	a.ResetToolRepeatGuardForNewTurn()
	_, _, _ = a.recordToolCall("read_file", "a.go", "x")
	note, _, _ := a.recordToolCall("read_file", "a.go", "x")
	assert.NotContains(t, note, "[already read]")
}

// A nil agent marks nothing and does not panic.
func TestMarkConversationSummarisedNilSafe(t *testing.T) {
	var a *Agent
	assert.NotPanics(t, a.MarkConversationSummarised)
}

// Seed's auto-compaction, through the agent's summariser wrapper, marks the
// conversation summarised when it returns a summary, and not when it fails.
func TestSummariserWrapperMarksTheConversationSummarised(t *testing.T) {
	a := newTestAgent(t)
	_, _, _ = a.recordToolCall("read_file", "a.go", "x")

	failing := wrapLLMSummarizerWithEvents(func(context.Context, []core.Message, core.SummarizerHint) (string, error) {
		return "", errors.New("model down")
	}, a)
	_, _ = failing(context.Background(), nil, core.SummarizerHint{})
	note, _, _ := a.recordToolCall("read_file", "a.go", "x")
	assert.NotContains(t, note, "[already read]", "a failed summary leaves the conversation as it was")

	summarise := wrapLLMSummarizerWithEvents(func(context.Context, []core.Message, core.SummarizerHint) (string, error) {
		return "# Summary of context\nread a.go", nil
	}, a)
	_, err := summarise(context.Background(), nil, core.SummarizerHint{})
	require.NoError(t, err)
	note, _, _ = a.recordToolCall("read_file", "a.go", "x")
	assert.Contains(t, note, "[already read]")
}
