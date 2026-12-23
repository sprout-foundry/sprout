package console

import (
	"bytes"
	"strings"
	"testing"
)

// The footer is chrome: its rule, hint row and the status line's ambient
// parts are dim, and only the badges that carry a signal keep a color.
func TestFooterChromeIsDim(t *testing.T) {
	var buf bytes.Buffer
	f := &StatusFooter{
		w:              &buf,
		isTTY:          true,
		fd:             -1,
		steerCursor:    -1,
		showKeymapHint: true,
		source:         &stubSource{model: "stub", used: 1000, limit: 200000, workdir: "/work"},
	}
	SetGeometryForTest(f, 80, 24)
	f.SetActiveForTest()
	LockOutput()
	f.drawLocked()
	UnlockOutput()
	out := buf.String()

	rule := strings.Repeat("─", 80)
	if !strings.Contains(out, ColorDim+rule) {
		t.Errorf("the rule is not dim: %q", out)
	}
	if strings.Contains(out, "\033[36m") {
		t.Errorf("the footer still paints chrome cyan: %q", out)
	}
	if !strings.Contains(out, badgeColorModel+"stub") {
		t.Errorf("the model badge lost its accent: %q", out)
	}
	if !strings.Contains(out, "\033[22;1H\033[K"+ColorDim) {
		t.Errorf("the hint row is not dim: %q", out)
	}
}
