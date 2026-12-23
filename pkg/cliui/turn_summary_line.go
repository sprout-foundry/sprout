//go:build !js

package cliui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mattn/go-runewidth"
	"golang.org/x/term"

	"github.com/sprout-foundry/sprout/pkg/agent"
	"github.com/sprout-foundry/sprout/pkg/console"
)

// turnOutcomeMaxChangedFiles caps how many file paths the summary line
// lists before it collapses to a count.
const turnOutcomeMaxChangedFiles = 3

// turnFinishedTimeLayout renders the finish time with its zone, e.g.
// "4:32 PM CST".
const turnFinishedTimeLayout = "3:04 PM MST"

const turnSummarySeparator = " · "

// TurnUsage is what one turn consumed: token and cost deltas plus the time
// to the model's first output.
type TurnUsage struct {
	PromptTokens     int
	CompletionTokens int
	Cost             float64
	TTFT             time.Duration
}

// MeasureTurnUsage computes the turn's usage from the counters snapshotted
// at turn start and the first-output timestamp NoteFirstModelOutput recorded.
func MeasureTurnUsage(chatAgent *agent.Agent, start time.Time, promptBefore, completionBefore int, costBefore float64) TurnUsage {
	u := TurnUsage{
		PromptTokens:     chatAgent.GetPromptTokens() - promptBefore,
		CompletionTokens: chatAgent.GetCompletionTokens() - completionBefore,
		Cost:             chatAgent.GetTotalCost() - costBefore,
	}
	if firstAt := atomic.LoadInt64(&TurnFirstTokenAt); firstAt > 0 {
		u.TTFT = max(time.Duration(firstAt-start.UnixNano()), 0)
	}
	return u
}

// turnSummarySegment is one " · "-separated fact on the summary line.
// When the line is too wide, segments are dropped whole in ascending rank;
// a segment with a short form switches to it at shortRank first.
type turnSummarySegment struct {
	text      string
	styled    string
	short     string
	rank      int
	shortRank int
}

// Drop order when the line does not fit: ttft goes first, then the clock,
// then the file list collapses to a count, then tokens, cost, the file
// count, and finally the duration.
const (
	rankTTFT = iota
	rankClock
	rankChangedShort
	rankTokens
	rankCost
	rankChanged
	rankDuration
	rankCount
)

func turnSummarySegments(facts TurnOutcomeFacts) []turnSummarySegment {
	var segs []turnSummarySegment
	if text, short := changedFilesSegment(facts.ChangedPaths, facts.ProjectFolder); text != "" {
		segs = append(segs, turnSummarySegment{text: text, short: short, rank: rankChanged, shortRank: rankChangedShort})
	}
	if facts.Duration > 0 {
		segs = append(segs, turnSummarySegment{text: CompactDuration(facts.Duration), rank: rankDuration})
	}
	u := facts.Usage
	if u.PromptTokens > 0 || u.CompletionTokens > 0 {
		text := CompactTokens(u.PromptTokens) + " in / " + CompactTokens(u.CompletionTokens) + " out"
		segs = append(segs, turnSummarySegment{text: text, rank: rankTokens})
	}
	if u.Cost > 0 {
		segs = append(segs, turnSummarySegment{text: CompactCost(u.Cost), rank: rankCost})
	}
	if u.TTFT > 0 {
		segs = append(segs, ttftSegment(u.TTFT))
	}
	if !facts.FinishedAt.IsZero() {
		segs = append(segs, turnSummarySegment{text: facts.FinishedAt.Local().Format(turnFinishedTimeLayout), rank: rankClock})
	}
	return segs
}

// ttftSegment flags a slow provider connection: yellow over 2s, red over
// 5s, the rest of the line staying dim around it.
func ttftSegment(ttft time.Duration) turnSummarySegment {
	value := CompactDuration(ttft)
	seg := turnSummarySegment{text: "ttft " + value, rank: rankTTFT}
	color := ""
	switch {
	case ttft > 5*time.Second:
		color = console.ColorRed
	case ttft > 2*time.Second:
		color = console.ColorYellow
	}
	if color != "" && console.ColorEnabled(os.Stderr) {
		seg.styled = "ttft " + console.ColorReset + color + value + console.ColorReset + console.ColorDim
	}
	return seg
}

// layoutTurnSummary joins the head and segments into one line no wider than
// width-1 columns (the last column is left free so no terminal auto-wraps).
// Segments are dropped whole; only a head that cannot fit on its own is cut.
func layoutTurnSummary(glyph console.Glyph, head string, segs []turnSummarySegment, width int) string {
	glyphCols := runewidth.StringWidth(glyph.Rune()) + 1
	budget := width - 1 - glyphCols
	if width > 0 {
		for step := 0; step < rankCount && plainWidth(head, segs) > budget; step++ {
			kept := segs[:0]
			for _, s := range segs {
				if s.short != "" && s.shortRank == step {
					s.text, s.styled, s.short = s.short, "", ""
				}
				if s.rank != step {
					kept = append(kept, s)
				}
			}
			segs = kept
		}
		if runewidth.StringWidth(head) > budget {
			head = runewidth.Truncate(head, max(budget, 1), "…")
		}
	}

	var b strings.Builder
	b.WriteString(head)
	for _, s := range segs {
		b.WriteString(turnSummarySeparator)
		if s.styled != "" {
			b.WriteString(s.styled)
		} else {
			b.WriteString(s.text)
		}
	}
	return glyph.Prefix() + console.SGR(os.Stderr, console.ColorDim) + b.String() + console.SGR(os.Stderr, console.ColorReset)
}

func plainWidth(head string, segs []turnSummarySegment) int {
	w := runewidth.StringWidth(head)
	for _, s := range segs {
		w += runewidth.StringWidth(turnSummarySeparator) + runewidth.StringWidth(s.text)
	}
	return w
}

// turnSummaryTerminalWidth is stderr's width (the line's destination),
// falling back to stdout's; 0 when neither is a terminal.
func turnSummaryTerminalWidth() int {
	for _, f := range []*os.File{os.Stderr, os.Stdout} {
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 0 {
			return w
		}
	}
	return 0
}

// changedFilesSegment names up to three changed files, else counts them.
// short is the count form used when several names do not fit.
func changedFilesSegment(paths []string, projectFolder string) (text, short string) {
	if len(paths) == 0 {
		return "", ""
	}
	count := fmt.Sprintf("changed %d files", len(paths))
	if len(paths) > turnOutcomeMaxChangedFiles {
		return count, ""
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, shortPathName(projectRelativePath(p, projectFolder)))
	}
	text = "changed " + strings.Join(names, ", ")
	if len(paths) > 1 && len(count) < len(text) {
		short = count
	}
	return text, short
}

// projectRelativePath makes an absolute path inside the project folder
// relative to it, so the folder's own name never reads as part of the file
// name. Symlinked folders (e.g. /tmp on macOS) are compared resolved too.
func projectRelativePath(p, projectFolder string) string {
	if projectFolder == "" || !filepath.IsAbs(p) {
		return p
	}
	if rel, ok := relativeInside(p, projectFolder); ok {
		return rel
	}
	resolvedFolder, err := filepath.EvalSymlinks(projectFolder)
	if err != nil {
		return p
	}
	resolvedPath := p
	if dir, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		resolvedPath = filepath.Join(dir, filepath.Base(p))
	}
	if rel, ok := relativeInside(resolvedPath, resolvedFolder); ok {
		return rel
	}
	return p
}

func relativeInside(p, folder string) (string, bool) {
	rel, err := filepath.Rel(folder, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// shortPathName keeps a path's last two components — the file and its
// directory — so the line stays short.
func shortPathName(p string) string {
	p = strings.TrimPrefix(filepath.ToSlash(p), "./")
	i := strings.LastIndex(p, "/")
	if i < 0 || i == len(p)-1 {
		return p
	}
	if j := strings.LastIndex(p[:i], "/"); j >= 0 {
		return p[j+1:]
	}
	return p
}
