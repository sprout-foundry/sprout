package cliui

import (
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/console"
)

func TestFormatToolEndLine_SingleSpaceAfterGlyph(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	shell := FormatToolEndLine(0, "", console.GlyphShell.Prefix(), "shell_command", " (ls -la)", 0.2)
	if !strings.Contains(shell, console.GlyphShell.Rune()+" ls -la") {
		t.Errorf("shell end line = %q, want one space between glyph and command", shell)
	}
	tool := FormatToolEndLine(0, "", console.GlyphAction.Prefix(), "repo_map", "", 0.3)
	if !strings.Contains(tool, console.GlyphAction.Rune()+" repo_map") {
		t.Errorf("tool end line = %q, want one space between glyph and tool", tool)
	}
}

func TestToolRunLine_FirstArgUnwrappedLikeTheRest(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	run := &ToolRunState{Name: "list_directory", Count: 1}
	for _, preview := range []string{" (cmd)", " (pkg)", " (roadmap)"} {
		run.AppendArg(preview)
	}
	line := FormatToolRunLine(0, "", console.GlyphAction.Prefix(), run.Name, 3, run.ArgsTrail, 0.1)
	if !strings.Contains(line, "× 3 (cmd, pkg, roadmap)") {
		t.Errorf("run line = %q, want the args trail as one clean list", line)
	}
}

// The live row and the end line share their lead and label, so completion
// swaps only the spinner for the glyph and updates the duration.
func TestToolStartLine_SharesTheEndLineLayout(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	cases := []struct {
		depth                  int
		persona, name, preview string
		label                  string
		glyph                  console.Glyph
	}{
		{0, "", "shell_command", " (echo building && ls)", "echo building && ls", console.GlyphShell},
		{0, "", "read_file", " (foo.go)", "read_file (foo.go)", console.GlyphAction},
		{1, "coder", "read_file", " (foo.go)", "[coder] read_file (foo.go)", console.GlyphAction},
	}
	for _, c := range cases {
		lead := console.PersonaIndent(c.depth) + "  "
		start := FormatToolStartLine(c.depth, c.persona, c.name, c.preview)
		if want := console.ToolRow(lead, c.label); start != want {
			t.Errorf("start line = %q, want %q", start, want)
		}
		end := FormatToolEndLine(c.depth, c.persona, c.glyph.Prefix(), c.name, c.preview, 2.5)
		if want := lead + c.glyph.Prefix() + c.label + " · 2.5s"; end != want {
			t.Errorf("end line = %q, want %q", end, want)
		}
	}
}

func TestComputeEditDiff_IndentedUnderTheToolLine(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	diff := ComputeEditDiff("before\nhello\nafter", "before\nhello, world\nafter", EditDiffMaxLines, EditDiffIndent)
	want := "      before\n    - hello\n    + hello, world\n      after\n"
	if diff != want {
		t.Errorf("diff = %q, want %q", diff, want)
	}
	long := ComputeEditDiff("a\nb\nc", "x\ny\nz", 2, "  "+EditDiffIndent)
	for _, line := range strings.Split(strings.TrimSuffix(long, "\n"), "\n") {
		if !strings.HasPrefix(line, "      ") {
			t.Errorf("line %q is not indented under the depth-1 tool line", line)
		}
	}
	if !strings.HasSuffix(long, "more lines (use verbose mode for full diff)\n") {
		t.Errorf("truncated diff = %q, want the note on its own terminated row", long)
	}
	if write := ComputeWriteFileDiff("one\ntwo", 0, EditDiffIndent); write != "    + one\n    + two\n" {
		t.Errorf("write diff = %q", write)
	}
}

func TestComputeDiffStat_AddedGreenRemovedRed(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	args := `{"old_str":"hello","new_str":"hello, world"}`
	want := console.ColorGreen + "+1" + console.ColorReset + " " + console.ColorRed + "-1" + console.ColorReset
	if got := ComputeDiffStat("edit_file", args); got != want {
		t.Errorf("diffstat = %q, want %q", got, want)
	}
	t.Setenv("NO_COLOR", "1")
	if got := ComputeDiffStat("edit_file", args); got != "+1 -1" {
		t.Errorf("NO_COLOR diffstat = %q, want plain", got)
	}
}
