package console

import (
	"strings"
	"testing"
)

func TestFitHintRow_DropsWholeSegments(t *testing.T) {
	hint := KeymapHintRow(ComposerIdle)
	for cols := 1; cols <= displayWidth(hint)+5; cols++ {
		got := fitHintRow(hint, cols)
		if w := displayWidth(got); w > cols {
			t.Fatalf("cols=%d: %q is %d wide", cols, got, w)
		}
		if strings.Contains(got, "…") && strings.Contains(got, hintSeparator) {
			t.Fatalf("cols=%d: %q cut a segment instead of dropping it", cols, got)
		}
		if !strings.Contains(got, "…") && !strings.HasPrefix(hint, got) {
			t.Fatalf("cols=%d: %q is not a prefix of the hint", cols, got)
		}
		if !strings.Contains(got, "…") && got != hint && !strings.HasPrefix(hint[len(got):], hintSeparator) {
			t.Fatalf("cols=%d: %q ends mid-segment", cols, got)
		}
	}
}

func TestFitHintRow_Examples(t *testing.T) {
	hint := "Enter send · Alt+Enter newline · / commands · ? shortcuts"
	cases := map[int]string{
		200: hint,
		45:  "Enter send · Alt+Enter newline · / commands",
		40:  "Enter send · Alt+Enter newline",
		12:  "Enter send",
		6:   "Enter…",
	}
	for cols, want := range cases {
		if got := fitHintRow(hint, cols); got != want {
			t.Errorf("fitHintRow(cols=%d) = %q, want %q", cols, got, want)
		}
	}
}

func TestHintRows_UseStopForCtrlC(t *testing.T) {
	for _, mode := range []ComposerMode{ComposerIdle, ComposerSteer, ComposerQueue} {
		for _, hint := range []string{KeymapHintRow(mode), WorkingHintRow(mode)} {
			if strings.Contains(hint, "interrupt") {
				t.Errorf("hint %q says interrupt; hints use \"stop\"", hint)
			}
		}
	}
}

func TestComposerPlaceholder_LeavesCommandsToHintRow(t *testing.T) {
	if strings.Contains(composerPlaceholder(ComposerIdle), "commands") {
		t.Errorf("placeholder %q repeats the hint row's / commands", composerPlaceholder(ComposerIdle))
	}
	if !strings.Contains(KeymapHintRow(ComposerIdle), "/ commands") {
		t.Errorf("idle hint row lost / commands: %q", KeymapHintRow(ComposerIdle))
	}
}

func TestDropdownHintRow_NamesMenuKeys(t *testing.T) {
	cases := []struct {
		fileMode, enterRuns bool
		want                string
	}{
		{false, true, "↑↓ select · Tab complete · Enter run · Esc close"},
		{false, false, "↑↓ select · Tab complete · Esc close"},
		{true, true, "↑↓ select · Tab/Enter complete · Esc close"},
		{true, false, "↑↓ select · Tab/Enter complete · Esc close"},
	}
	for _, c := range cases {
		if got := DropdownHintRow(c.fileMode, c.enterRuns); got != c.want {
			t.Errorf("DropdownHintRow(%v, %v) = %q, want %q", c.fileMode, c.enterRuns, got, c.want)
		}
	}
}

func TestFooterHint_MenuHintBetweenOverrideAndWorkingLabel(t *testing.T) {
	f := &StatusFooter{}
	if got := f.workingHintLocked(ComposerIdle); got != KeymapHintRow(ComposerIdle) {
		t.Fatalf("default hint = %q", got)
	}
	f.workingLabel = WorkingHintRow(ComposerSteer)
	f.menuHint = DropdownHintRow(false, false)
	if got := f.workingHintLocked(ComposerSteer); got != f.menuHint {
		t.Errorf("open menu should replace the working label, got %q", got)
	}
	f.hintOverride = "picker keys"
	if got := f.workingHintLocked(ComposerSteer); got != "picker keys" {
		t.Errorf("picker override should win, got %q", got)
	}
}

func TestDropdownBlock_PickerGlyphAndAlignedDescriptions(t *testing.T) {
	candidates := []CompletionCandidate{
		{Text: "/c", Description: "commit"},
		{Text: "/changes", Description: "file changes"},
		{Text: "/codegraph", Description: "code graph"},
	}
	full, _, _ := buildDropdownBlock("› ", "/c", 2, 80, candidates, 1)
	rows := strings.Split(full, "\n")[:3]
	if !strings.HasPrefix(rows[1], "❯ /changes") {
		t.Errorf("selected row = %q, want the picker's ❯ marker", rows[1])
	}
	for _, i := range []int{0, 2} {
		if !strings.HasPrefix(rows[i], "  /") {
			t.Errorf("unselected row %d = %q, want two-space indent", i, rows[i])
		}
	}
	col := -1
	for i, row := range rows {
		desc := candidates[i].Description
		at := displayWidth(row[:strings.Index(row, desc)])
		if col == -1 {
			col = at
		} else if at != col {
			t.Errorf("row %d description at column %d, want %d: %q", i, at, col, row)
		}
	}
}

func TestDropdownLabelWidth_CappedAtHalfRow(t *testing.T) {
	candidates := []CompletionCandidate{{Text: "/" + strings.Repeat("x", 60), Description: "d"}, {Text: "/a", Description: "d"}}
	if w := dropdownLabelWidth(candidates, 40); w != 20 {
		t.Errorf("label width = %d, want 20 (half of 40)", w)
	}
	row := formatDropdownRow(candidates[1], false, 40, 20)
	if !strings.Contains(row, "d") || displayWidth(row) > 40 {
		t.Errorf("row %q should keep its description within 40 cols", row)
	}
}
