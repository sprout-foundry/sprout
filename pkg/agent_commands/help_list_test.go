package commands

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
)

func renderHelp(t *testing.T, cols int) string {
	t.Helper()
	var buf bytes.Buffer
	h := &HelpCommand{registry: NewCommandRegistry(), cols: cols}
	h.SetOutput(&buf)
	if err := h.Execute(nil, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return buf.String()
}

func TestHelpList_FitsWidth(t *testing.T) {
	for _, cols := range []int{40, 60, 80, 120} {
		for _, line := range strings.Split(renderHelp(t, cols), "\n") {
			if w := runewidth.StringWidth(line); w > cols {
				t.Errorf("cols=%d: line is %d wide: %q", cols, w, line)
			}
		}
	}
}

func TestHelpList_WrapsDescriptionsUnderTheirColumn(t *testing.T) {
	lines := strings.Split(renderHelp(t, 80), "\n")
	descCol := -1
	for i, line := range lines {
		if !strings.HasPrefix(line, "  /compact") {
			continue
		}
		descCol = strings.Index(line, "LLM-summarize")
		if descCol < 0 || i+1 >= len(lines) {
			t.Fatalf("compact row missing its description: %q", line)
		}
		next := lines[i+1]
		if strings.TrimSpace(next[:descCol]) != "" || next[descCol] == ' ' {
			t.Errorf("continuation %q does not start at column %d", next, descCol)
		}
	}
	if descCol < 0 {
		t.Fatal("no /compact row")
	}
}

func TestHelpList_GroupedWithEveryCommandOnce(t *testing.T) {
	out := renderHelp(t, 100)
	for _, g := range helpGroups {
		if !strings.Contains(out, "\n"+g.title+"\n") {
			t.Errorf("missing group heading %q", g.title)
		}
	}
	if strings.Contains(out, "\n"+helpOtherGroup+"\n") {
		t.Errorf("a registered command has no group; add it to helpGroups:\n%s", out)
	}
	for _, cmd := range NewCommandRegistry().ListCommands() {
		name := cmd.Name()
		n := strings.Count(out, "\n  /"+name+" ") + strings.Count(out, "\n  /"+name+"\n")
		want := 1
		if helpUnlisted[name] {
			want = 0
		}
		if n != want {
			t.Errorf("/%s listed %d times, want %d", name, n, want)
		}
	}
}

func TestHelpList_NoToolListOrShellUsage(t *testing.T) {
	out := renderHelp(t, 100)
	for _, banned := range []string{"AVAILABLE TOOLS", "shell_command", "read_file", "./sprout", "--provider", "USAGE:"} {
		if strings.Contains(out, banned) {
			t.Errorf("/help should not contain %q", banned)
		}
	}
}

func TestHelpList_OneExitLineAndShortcutPointer(t *testing.T) {
	out := renderHelp(t, 100)
	exitLines := 0
	for _, line := range strings.Split(out, "\n") {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "exit") || strings.Contains(lower, "quit") {
			exitLines++
		}
	}
	if exitLines != 1 {
		t.Errorf("want exactly one line about exiting, got %d:\n%s", exitLines, out)
	}
	if !strings.Contains(out, "? for keyboard shortcuts") {
		t.Errorf("missing pointer to ? for shortcuts")
	}
}

func TestHelpList_SearchDescribedOnce(t *testing.T) {
	out := renderHelp(t, 100)
	if n := strings.Count(out, "/search"); n != 1 {
		t.Errorf("/search appears %d times", n)
	}
	if strings.Contains(out, "Semantic code search") {
		t.Errorf("stale /search description")
	}
}

func TestHelpList_NarrowStacksDescriptions(t *testing.T) {
	out := renderHelp(t, 30)
	if !strings.Contains(out, "\n  /review-deep\n") {
		t.Errorf("narrow layout should put descriptions under the label:\n%s", out)
	}
}
