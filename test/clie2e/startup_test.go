//go:build unix

package clie2e

import (
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/testutil/vtscreen"
)

// Launched from a shell near the top of the screen, the session's first lines
// follow the shell's directly. The footer used to park the first write on its
// region's last row, leaving a band of blank rows between the two that stayed
// in scrollback for good.
func TestREPL_StartupFollowsTheShellLines(t *testing.T) {
	s := startAfter(t, 90, 30, vtscreen.ResizeNonReflow, "$ previous-command\r\n$ sprout\r\n")
	waitForPrompt(s)
	s.waitForText("sprout · mock", startupTimeout)

	lines := strings.Split(s.allText(), "\n")
	launch, banner := -1, -1
	for i, l := range lines {
		switch {
		case strings.Contains(l, "$ sprout"):
			launch = i
		case strings.Contains(l, "sprout · mock") && banner < 0:
			banner = i
		}
	}
	if launch < 0 || banner < launch {
		t.Fatalf("the shell's lines or the banner are missing:\n%s", s.scr.Dump())
	}
	for _, l := range lines[launch+1 : banner] {
		if strings.TrimSpace(l) != "" && !strings.Contains(l, "Web UI") {
			t.Fatalf("unexpected row %q between the launch and the banner:\n%s", l, s.scr.Dump())
		}
	}
	if gap := banner - launch - 1; gap > 3 {
		t.Fatalf("%d rows between the launch line and the banner:\n%s", gap, s.scr.Dump())
	}
}
