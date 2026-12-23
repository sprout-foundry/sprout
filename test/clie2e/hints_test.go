//go:build unix

package clie2e

import (
	"strings"
	"testing"
	"time"
)

// The slash menu marks its selection with the pickers' ❯ and, while open,
// the hint row names the menu's keys instead of the composer's.
func TestREPL_SlashMenuGlyphAndHints(t *testing.T) {
	s := start(t, 100, 30)
	waitForIdleBox(s)
	if _, err := s.ptmx.WriteString("/re"); err != nil {
		t.Fatalf("type: %v", err)
	}
	s.waitFor("the slash menu", 10*time.Second, func(screen string) bool {
		return strings.Contains(screen, "❯ /re") && strings.Contains(screen, "Esc close")
	})
	if screen := s.scr.Text(); strings.Contains(screen, "Enter send") || strings.Contains(screen, "▶") {
		t.Fatalf("open menu should replace the composer hints and use ❯:\n%s", s.scr.Dump())
	}
	if _, err := s.ptmx.WriteString("\x1b"); err != nil {
		t.Fatalf("escape: %v", err)
	}
	s.waitFor("the composer hints", 10*time.Second, func(screen string) bool {
		return strings.Contains(screen, "Enter send") && !strings.Contains(screen, "Esc close")
	})
}

// On a narrow terminal the hint row drops whole segments rather than
// cutting one short.
func TestREPL_NarrowHintRowDropsSegments(t *testing.T) {
	s := start(t, 28, 24)
	waitForIdleBox(s)
	s.waitForText("Enter send", startupTimeout)
	for _, line := range strings.Split(s.scr.Text(), "\n") {
		if strings.Contains(line, "Enter send") && strings.Contains(line, "…") {
			t.Fatalf("hint row cut mid-segment: %q\n%s", line, s.scr.Dump())
		}
	}
}

// /help lists the commands grouped, with no tool catalogue or shell usage.
func TestREPL_HelpIsGroupedCommandList(t *testing.T) {
	s := start(t, 100, 60)
	waitForIdleBox(s)
	s.typeLine("/help")
	s.waitForText("Exit with /exit", 20*time.Second)
	all := s.allText()
	for _, want := range []string{"Slash commands", "Conversation", "/search (/s)"} {
		if !strings.Contains(all, want) {
			t.Errorf("/help missing %q:\n%s", want, all)
		}
	}
	for _, banned := range []string{"AVAILABLE TOOLS", "./sprout"} {
		if strings.Contains(all, banned) {
			t.Errorf("/help should not contain %q", banned)
		}
	}
}
