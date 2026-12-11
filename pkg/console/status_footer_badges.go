package console

import (
	"fmt"
	"slices"
	"strings"
)

// ---------------------------------------------------------------------------
// color constants
// ---------------------------------------------------------------------------

// footerBaseColor is the ANSI escape used to colorize the rule row and
// the separator characters between badges. Cyan reads as "informational"
// in most terminal themes and stays legible on both dark and light
// backgrounds. The "39" code in footerResetFgKeepBase resets just the
// foreground while preserving the colored context — used between
// segments so the `·` separators stay cyan even after a colored badge.
//
// Per-segment colors (badgeColor*) replace the previous "all cyan"
// rendering: each piece of footer state carries its own semantic color
// so a glance tells you *what* is hot, not just *that* something is.
const (
	footerBaseColor       = "\033[36m"                   // cyan — rule + separators
	footerResetFgKeepBase = "\033[39m" + footerBaseColor // pop fg back to cyan

	// Per-badge palette. Bright variants (9X) read as foreground on
	// most terminal themes; the cyan/yellow/red threshold colors
	// already used for cost are preserved unchanged.
	badgeColorModel    = "\033[1;96m" // bold bright-cyan — brand identity
	badgeColorCtxOK    = "\033[32m"   // green — context <50%
	badgeColorCtxWarn  = "\033[33m"   // yellow — context 50–80%
	badgeColorCtxAlert = "\033[31m"   // red — context >80%
	badgeColorCwd      = "\033[2;36m" // dim cyan — ambient, low priority
	badgeColorSubagent = "\033[95m"   // bright magenta — persona-coded
	badgeColorQueue    = "\033[33m"   // yellow — needs attention soon
	badgeColorTodo     = "\033[1;96m" // bold bright-cyan — progress tracking
	badgeColorCredits  = "\033[1;36m" // bold cyan — remaining platform credits
)

// ---------------------------------------------------------------------------
// badge composition
// ---------------------------------------------------------------------------

// composeLine builds the content row of the footer, padded/truncated to
// cols width. Each badge applies its own semantic color and resets back
// to the footer base (cyan) so the `·` separators stay visually
// consistent. The pattern is:
//
//	<badgeColor> <text> <footerResetFgKeepBase>
//
// Any badge can change without affecting its neighbors. Cost thresholds
// (existing behavior) are preserved.
func (f *StatusFooter) composeLine(cols int) string {
	if f.source == nil {
		return ""
	}
	model := truncTo(f.source.Model(), 30)
	used, limit := f.source.ContextTokens()
	cost := f.source.TotalCost()
	workDir := f.source.WorkingDir()
	cwd := shortPath(workDir)
	branch := cachedGitBranchOf(workDir)

	costText := formatCost(cost)

	// SP-113: When the charged cost is $0, annotate with the provider's
	// billing type instead of showing the misleading "$0.0000". A
	// subscription shows "included"; a self-hosted/free provider shows
	// "free". Only applies when the cost is actually zero — any real
	// spend (pay-per-token, or a mixed/fallback case) keeps the dollar
	// amount so the user can see what they were charged. Sources that
	// don't implement billingTypeSource fall through to the existing
	// "$0.0000" rendering (backward compat).
	if cost == 0 {
		if bts, ok := f.source.(billingTypeSource); ok {
			switch bts.BillingType() {
			case "subscription":
				costText = "included"
			case "free":
				costText = "free"
			case "platform":
				costText = "credits"
			}
		}
	}

	parts := []string{
		styleSegment(badgeColorModel, model),
		styleSegment(styleCtxColor(used, limit), formatCtx(used, limit)),
		f.styleCost(cost, costText),
		styleSegment(badgeColorCwd, cwdSegment(cwd, branch)),
	}
	// SP-051-2d: append " · N sub" when subagents are active. Optional
	// interface — sources that don't implement it (e.g. WebUI) get the
	// baseline footer with no change.
	if asc, ok := f.source.(activeSubagentsSource); ok {
		if n := asc.ActiveSubagents(); n > 0 {
			parts = append(parts, styleSegment(badgeColorSubagent, fmt.Sprintf("%d sub", n)))
		}
	}
	// Platform-managed providers: append the remaining credits so a glance
	// shows how much allowance is left (byte-for-byte like the other
	// badges, including its color).
	if cs, ok := f.source.(creditsSource); ok {
		if remaining, available := cs.Credits(); available {
			parts = append(parts, styleSegment(badgeColorCredits, formatCredits(remaining)))
		}
	}
	// SP-174d: background /task agents never print to the transcript, so
	// the footer is where the user sees that they are still running.
	if ats, ok := f.source.(activeTasksSource); ok {
		if n := ats.ActiveTasks(); n > 0 {
			parts = append(parts, styleSegment(badgeColorSubagent, taskBadge(n)))
		}
	}
	// SP-055 Phase 3b: append "⏸ N queued" when deferred steer messages
	// are waiting for the next user turn. Tells the user at a glance
	// that they'll see queued-from-prior-turn content on their next
	// prompt.
	if qms, ok := f.source.(queuedMessagesSource); ok {
		if n := qms.QueuedMessages(); n > 0 {
			parts = append(parts, styleSegment(badgeColorQueue, fmt.Sprintf("⏸ %d queued", n)))
		}
	}
	// CLI-UX-4: append "N/M done" when the agent has a todo list with
	// progress. Gives the user turn-level progress signal during
	// multi-step agent work. Hidden when no todos exist.
	if tps, ok := f.source.(todoProgressSource); ok {
		if done, total := tps.TodoProgress(); total > 0 {
			parts = append(parts, styleSegment(badgeColorTodo, fmt.Sprintf("%d/%d done", done, total)))
		}
	}
	// The path is the one badge that can shrink without losing meaning, so
	// it gets whatever the others leave — shortened from the left, keeping
	// the directory name and branch — instead of the tail truncation below
	// cutting off the branch and every badge after it.
	const cwdIdx = 3
	others := slices.Delete(slices.Clone(parts), cwdIdx, cwdIdx+1)
	budget := cols - 1 - visibleLen(" "+strings.Join(others, " · ")+" ") - len(" · ")
	parts[cwdIdx] = styleSegment(badgeColorCwd, fitCwdSegment(cwd, branch, budget))

	body := " " + strings.Join(parts, " · ") + " "
	if visibleLen(body) >= cols {
		return truncWithEllipsis(body, cols)
	}
	// Pad with spaces — the top hr already provides visual framing, so
	// the content row stays light. \033[K isn't enough here because the
	// surrounding color codes need to extend through the padding too.
	return body + strings.Repeat(" ", cols-visibleLen(body))
}

// styleSegment wraps a badge body with its color prefix and a reset
// back to the footer base color so the next separator stays cyan.
// Centralized here so adding new badges is a one-liner at the callsite.
func styleSegment(color, text string) string {
	return color + text + footerResetFgKeepBase
}

// styleCtxColor picks a threshold color for the context badge based on
// how full the context window is. Thresholds: <50% green, 50–80%
// yellow, >80% red. Unknown limits (limit ≤ 0) render in the base
// footer color so we don't lie about pressure.
func styleCtxColor(used, limit int) string {
	if limit <= 0 {
		return footerBaseColor
	}
	pct := float64(used) / float64(limit)
	switch {
	case pct >= 0.80:
		return badgeColorCtxAlert
	case pct >= 0.50:
		return badgeColorCtxWarn
	default:
		return badgeColorCtxOK
	}
}

// styleCost colorizes a cost string against the threshold fields. The
// closing escape pops the foreground back to footerBaseColor (cyan)
// rather than to the terminal default, so the rest of the footer line
// stays cyan after the highlighted span. SP-048-3d.
func (f *StatusFooter) styleCost(cost float64, text string) string {
	switch {
	case cost >= f.AlertCost:
		return "\033[31m" + text + footerResetFgKeepBase // red, then back to cyan
	case cost >= f.WarnCost:
		return "\033[33m" + text + footerResetFgKeepBase // yellow, then back to cyan
	default:
		return text
	}
}

// formatCredits renders the platform's remaining credits for the footer.
// A whole-ish number (e.g. 2500) prints as-is; fractional amounts keep one
// decimal so the badge never rounds a scarce balance to "0". The compact
// "cr" unit keeps the badge short, like the other footer badges, so it
// never squeezes the working-directory segment on narrow terminals.
func formatCredits(n float64) string {
	if n <= 0 {
		return "0 cr"
	}
	if n == float64(int(n)) && n >= 10 {
		return fmt.Sprintf("%d cr", int(n))
	}
	return fmt.Sprintf("%.1f cr", n)
}

// activeTasksSource is an optional addition to ContentSource for sources
// that can report how many /task background agents are running. SP-174d.
type activeTasksSource interface {
	ActiveTasks() int
}

func taskBadge(n int) string {
	if n == 1 {
		return "1 task"
	}
	return fmt.Sprintf("%d tasks", n)
}

// IdleBetweenTurns reports whether this is a live REPL footer with no turn
// running: the composer owns the prompt row, so nothing may start the
// activity spinner over it. False for a nil, non-TTY or stopped footer.
func (f *StatusFooter) IdleBetweenTurns() bool {
	if f == nil || !f.isTTY {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active && f.composerMode == ComposerIdle
}
