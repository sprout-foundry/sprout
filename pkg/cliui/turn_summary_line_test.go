//go:build !js

package cliui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"

	"github.com/sprout-foundry/sprout/pkg/agent"
	"github.com/sprout-foundry/sprout/pkg/console"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

var summaryFinishedAt = time.Date(2026, time.December, 22, 21, 42, 0, 0, time.UTC)

func longTurnFacts(width int) TurnOutcomeFacts {
	return TurnOutcomeFacts{
		ChangedPaths:  []string{"/work/002/main.go"},
		ProjectFolder: "/work/002",
		Duration:      6*time.Minute + 55*time.Second,
		FinishedAt:    summaryFinishedAt,
		Usage:         TurnUsage{PromptTokens: 6_337_700, CompletionTokens: 55_400, TTFT: 2100 * time.Millisecond},
		Width:         width,
	}
}

func plainSummary(t *testing.T, facts TurnOutcomeFacts) string {
	t.Helper()
	t.Setenv("NO_COLOR", "1")
	return stripANSI(FormatTurnOutcomeLine(facts))
}

func TestFormatTurnOutcomeLine_OneLineAtFullWidth(t *testing.T) {
	got := plainSummary(t, longTurnFacts(100))
	want := console.GlyphSuccess.Rune() + " Turn succeeded · changed main.go · 6m55s · 6337.7k in / 55.4k out · ttft 2.1s · " +
		summaryFinishedAt.Local().Format("3:04 PM MST")
	if got != want {
		t.Errorf("summary line\n got: %q\nwant: %q", got, want)
	}
	if strings.Count(got, "6m55s") != 1 {
		t.Errorf("the duration must be said once: %q", got)
	}
}

func TestFormatTurnOutcomeLine_SixtyColumnsDropsWholeSegments(t *testing.T) {
	got := plainSummary(t, longTurnFacts(60))
	if w := runewidth.StringWidth(got); w >= 60 {
		t.Fatalf("line is %d columns, must fit in 60 without wrapping: %q", w, got)
	}
	want := console.GlyphSuccess.Rune() + " Turn succeeded · changed main.go · 6m55s"
	if got != want {
		t.Errorf("60-col summary\n got: %q\nwant: %q", got, want)
	}
}

func TestFormatTurnOutcomeLine_DropOrder(t *testing.T) {
	facts := longTurnFacts(0)
	full := plainSummary(t, facts)
	steps := []string{"ttft 2.1s", summaryFinishedAt.Local().Format("3:04 PM MST"), "6337.7k in / 55.4k out", "changed main.go", "6m55s"}
	line := full
	for i, seg := range steps {
		// Room for everything but this segment: it, and only it, must go.
		facts.Width = runewidth.StringWidth(line)
		line = plainSummary(t, facts)
		if strings.Contains(line, seg) {
			t.Fatalf("step %d: %q should be dropped first, got %q", i, seg, line)
		}
		for _, later := range steps[i+1:] {
			if !strings.Contains(line, later) {
				t.Fatalf("step %d: %q dropped before %q: %q", i, later, seg, line)
			}
		}
	}
}

func TestFormatTurnOutcomeLine_NeverCutsASegment(t *testing.T) {
	facts := longTurnFacts(0)
	facts.ChangedPaths = []string{"/work/002/cmd/main.go", "/work/002/pkg/a/auth.go"}
	facts.Usage.Cost = 0.125
	full := strings.Split(plainSummary(t, facts), " · ")
	for width := 20; width <= 120; width++ {
		facts.Width = width
		got := plainSummary(t, facts)
		if w := runewidth.StringWidth(got); w >= width {
			t.Fatalf("width %d: line is %d columns: %q", width, w, got)
		}
		parts := strings.Split(got, " · ")
		if parts[0] != full[0] {
			t.Fatalf("width %d: head changed: %q", width, parts[0])
		}
		for _, p := range parts[1:] {
			if !containsString(full[1:], p) && p != "changed 2 files" {
				t.Fatalf("width %d: segment %q is not a whole segment of %q", width, p, full)
			}
		}
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestFormatTurnOutcomeLine_LongHeadIsCutToFit(t *testing.T) {
	got := plainSummary(t, TurnOutcomeFacts{
		Err:      agenterrors.NewNetwork("dial failed", nil),
		Duration: 3 * time.Second,
		Width:    30,
	})
	if w := runewidth.StringWidth(got); w >= 30 || !strings.HasSuffix(got, "…") {
		t.Errorf("an over-long outcome should be cut with an ellipsis inside 30 columns: %q", got)
	}
	if !strings.Contains(got, "Turn failed") {
		t.Errorf("the outcome must survive the cut: %q", got)
	}
}

func TestFormatTurnOutcomeLine_OutcomesStayDistinct(t *testing.T) {
	cases := map[string]TurnOutcomeFacts{
		console.GlyphSuccess.Rune() + " Turn succeeded · 5.0s": {Duration: 5 * time.Second},
		console.GlyphStopped.Rune() + " Turn stopped — interrupted · 5.0s": {
			TerminationReason: agent.RunTerminationInterrupted, Duration: 5 * time.Second,
		},
		console.GlyphStopped.Rune() + " Turn stopped — reached the iteration limit (25) · 5.0s": {
			TerminationReason: agent.RunTerminationMaxIterations, MaxIterations: 25, Duration: 5 * time.Second,
		},
		console.GlyphError.Rune() + " Turn failed — network difficulty with the model — gave up · 5.0s": {
			Err: agenterrors.NewNetwork("dial failed", nil), Duration: 5 * time.Second,
		},
	}
	for want, facts := range cases {
		facts.Width = 100
		if got := plainSummary(t, facts); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestFormatTurnOutcomeLine_CostOnlyWhenPriced(t *testing.T) {
	priced := plainSummary(t, TurnOutcomeFacts{Usage: TurnUsage{PromptTokens: 100, CompletionTokens: 200, Cost: 0.05}})
	if !strings.Contains(priced, "100 in / 200 out · $0.050") {
		t.Errorf("priced turn should show its cost after the tokens: %q", priced)
	}
	unpriced := plainSummary(t, TurnOutcomeFacts{Usage: TurnUsage{PromptTokens: 100, CompletionTokens: 200}})
	if strings.Contains(unpriced, "$") {
		t.Errorf("an unpriced turn must not show a cost: %q", unpriced)
	}
	if strings.Contains(plainSummary(t, TurnOutcomeFacts{}), " in / ") {
		t.Error("a turn with no tokens must not show a token segment")
	}
}

func TestFormatTurnOutcomeLine_SlowTTFTColored(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	for ttft, color := range map[time.Duration]string{3 * time.Second: console.ColorYellow, 6 * time.Second: console.ColorRed} {
		line := FormatTurnOutcomeLine(TurnOutcomeFacts{Usage: TurnUsage{PromptTokens: 1, TTFT: ttft}})
		if !strings.Contains(line, color+CompactDuration(ttft)) {
			t.Errorf("ttft %v should render in %q: %q", ttft, color, line)
		}
	}
	line := FormatTurnOutcomeLine(TurnOutcomeFacts{Usage: TurnUsage{PromptTokens: 1, TTFT: 800 * time.Millisecond}})
	if strings.Contains(line, console.ColorYellow) || strings.Contains(line, console.ColorRed) {
		t.Errorf("a fast ttft stays dim: %q", line)
	}
}

func TestChangedFilesSegment_RelativeToProjectFolder(t *testing.T) {
	cases := []struct {
		path, folder, want string
	}{
		{"/work/002/main.go", "/work/002", "changed main.go"},
		{"/work/002/pkg/a/auth.go", "/work/002", "changed a/auth.go"},
		{"/work/002/pkg/a/auth.go", "/work/002/", "changed a/auth.go"},
		{"/elsewhere/x/y.go", "/work/002", "changed x/y.go"},
		{"pkg/a/auth.go", "/work/002", "changed a/auth.go"},
		{"/work/002/main.go", "", "changed 002/main.go"},
	}
	for _, tc := range cases {
		if got, _ := changedFilesSegment([]string{tc.path}, tc.folder); got != tc.want {
			t.Errorf("changedFilesSegment(%q, %q) = %q, want %q", tc.path, tc.folder, got, tc.want)
		}
	}
}

func TestChangedFilesSegment_SymlinkedProjectFolder(t *testing.T) {
	real := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if got, _ := changedFilesSegment([]string{filepath.Join(real, "main.go")}, link); got != "changed main.go" {
		t.Errorf("path under the resolved folder should read relative: %q", got)
	}
}
