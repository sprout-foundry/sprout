//go:build !js

package cliui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sprout-foundry/sprout/pkg/agent"
	"github.com/sprout-foundry/sprout/pkg/console"
	"github.com/sprout-foundry/sprout/pkg/envutil"
	"github.com/sprout-foundry/sprout/pkg/notify"
	"golang.org/x/term"
)

// NotifyTurnCompletion emits a terminal bell and/or OS notification when a turn
// completes after exceeding the configured minimum duration. Suppressed in
// non-interactive sessions, when --skip-prompt is set, or for fast turns.
// SP-070-2.
func NotifyTurnCompletion(chatAgent *agent.Agent, turnStart time.Time, skipPrompt bool) {
	// Skip if non-interactive
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return
	}
	// Skip if --skip-prompt
	if skipPrompt {
		return
	}
	// Get config
	mgr := chatAgent.GetConfigManager()
	if mgr == nil {
		return
	}
	cfg := mgr.GetConfig()
	if cfg == nil || cfg.Notifications == nil {
		return
	}
	notif := cfg.Notifications.Resolve()
	// Check minimum duration
	if time.Since(turnStart).Seconds() < notif.MinSeconds {
		return
	}
	// Emit bell to stderr. The bell is not transcript text: it must not be
	// routed through WriteTranscript, which would park the cursor and emit
	// CRLF handling around a zero-width control byte.
	fmt.Fprint(os.Stderr, "\a") //nolint:transcript-guard -- bell, not text
	// OS notification if configured
	if notif.OSNotify {
		_ = notify.New().Notify("Sprout", "Task complete")
	}
}

// PrintAssistantHeader writes the dim "▌ assistant · <model>" header that
// marks the start of an assistant turn. Honors NO_COLOR via the existing
// color preference resolver. The brand cyan `▌` aligns visually with the
// glyph vocabulary in pkg/console; the model name sits in dim grey so the
// eye is drawn to the bar, not the metadata.
//
// The separating blank line is emitted here via console.SectionBreak rather
// than by the caller, so the pairing cannot drift and a turn that already
// ended on a fresh row doesn't get a second empty one.
func PrintAssistantHeader(model string) {
	model = ShortModelName(model)
	colorOn := envutil.ResolveColorPreference(true)
	console.SectionBreak()
	console.WriteTranscript(messageHeader("assistant · "+model, true, colorOn) + "\n")
}

// messageHeader renders the "▌ <label>" row that opens a message in the
// transcript: a bright cyan bar for the assistant, green for the user, the
// label dim. Live turns and a resumed session's tail share it so a restored
// conversation reads like the one the user left.
func messageHeader(label string, assistant, colorOn bool) string {
	if !colorOn {
		return "▌ " + label
	}
	bar := "\033[1;92m▌\033[0m"
	if assistant {
		bar = "\033[1;96m▌\033[0m"
	}
	return fmt.Sprintf("%s \033[2m%s\033[0m", bar, label)
}

// PrintUserMessage echoes a submitted message into the conversation under a
// "▌ you" header that mirrors the assistant's, its text indented beneath.
// queued marks a message typed mid-turn that is running now.
func PrintUserMessage(text string, queued bool) {
	label := "you"
	if queued {
		label = "you · queued"
	}
	cols := 80
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		cols = w
	}
	console.SectionBreak()
	console.WriteTranscript(messageHeader(label, false, envutil.ResolveColorPreference(true)) + "\n")
	console.WriteTranscript(console.WrapIndented(text, "  ", cols))
}

// PrintCommandEcho echoes a submitted slash or shell command as one dim
// line, lighter than a message since it never reaches the model.
func PrintCommandEcho(text string) {
	if envutil.ResolveColorPreference(true) {
		console.WriteTranscript(fmt.Sprintf("\033[2m› %s\033[0m\n", text))
		return
	}
	console.WriteTranscript(fmt.Sprintf("› %s\n", text))
}

// ShouldShowTurnStats returns true when stderr is connected to a TTY.
// The turn-summary line is written to os.Stderr, so we must check stderr
// (not stdout) to determine whether it will render cleanly. This matters
// in piping scenarios like `sprout agent "query" > output.txt` where
// stdout is piped but stderr is still the terminal. SP-048-5a.
func ShouldShowTurnStats() bool {
	return term.IsTerminal(int(os.Stderr.Fd()))
}

// TurnFirstTokenAt is set (atomically) to the Unix nano time of the
// model's first output in the current turn. Read by MeasureTurnUsage to
// compute time-to-first-token, then reset to 0 at the start of each turn.
var TurnFirstTokenAt int64

// NoteFirstModelOutput is the agent's model-output hook
// (Agent.SetModelOutputHook). CompareAndSwap keeps only the turn's first
// call — later output is a no-op.
func NoteFirstModelOutput() {
	atomic.CompareAndSwapInt64(&TurnFirstTokenAt, 0, time.Now().UnixNano())
}

// ResetTurnFirstToken clears the ttft tracker. Called by the REPL just
// before submitting a turn so each turn's measurement is independent.
func ResetTurnFirstToken() {
	atomic.StoreInt64(&TurnFirstTokenAt, 0)
}

// turnEndSink lets tests capture the turn summary line that production
// TTY-gates behind ShouldShowTurnStats.
// Nil in production; every write checks it first. The pointer indirection
// keeps concurrent readers safe without locking a plain interface field.
var turnEndSink atomic.Pointer[io.Writer]

// SetTurnEndSinkForTest redirects turn-end output to w. Tests must restore
// with the returned reset function.
func SetTurnEndSinkForTest(w io.Writer) (restore func()) {
	prev := turnEndSink.Swap(&w)
	return func() { turnEndSink.Store(prev) }
}

// writeTurnEnd appends one turn-end line to the configured sink, or to
// stderr when the TTY gate passes. The newline belongs to the writer, not
// the caller. Production writes go through console.WriteTranscriptTo so the
// line lands inside the footer's scroll region instead of on a pinned row.
func writeTurnEnd(line string) {
	if sink := turnEndSink.Load(); sink != nil && *sink != nil {
		_, _ = fmt.Fprintln(*sink, line)
		return
	}
	if !ShouldShowTurnStats() {
		return
	}
	console.WriteTranscriptTo(os.Stderr, line+"\n")
}

// CompactTokens formats token counts compactly.
func CompactTokens(n int) string {
	if n < 0 {
		n = 0
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%d", n)
}

// CompactCost formats a cost value compactly.
func CompactCost(c float64) string {
	switch {
	case c < 0:
		return "$0.00"
	case c < 0.01:
		return fmt.Sprintf("$%.4f", c)
	case c < 1.0:
		return fmt.Sprintf("$%.3f", c)
	default:
		return fmt.Sprintf("$%.2f", c)
	}
}

// CompactDuration formats a time.Duration compactly.
func CompactDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	mins := int(d / time.Minute)
	secs := int((d % time.Minute) / time.Second)
	return fmt.Sprintf("%dm%ds", mins, secs)
}

// ShortModelName strips the lab/org prefix from a model ID for display.
// "deepseek-ai/DeepSeek-V4-Flash" → "DeepSeek-V4-Flash"
// "meta-llama/Llama-3.3-70B-Instruct" → "Llama-3.3-70B-Instruct"
// "glm-4.6" → "glm-4.6" (no slash, returned as-is)
func ShortModelName(model string) string {
	if i := strings.LastIndex(model, "/"); i >= 0 {
		return model[i+1:]
	}
	return model
}

// BuildPromptPrefix returns the interactive REPL prompt for the given
// model. SP-048-5d. Format: "<model> ▸ " when a model name is available,
// "sprout> " as the legacy fallback when it isn't.
func BuildPromptPrefix(model string) string {
	return console.ComposerPrefix(console.ComposerIdle)
}
