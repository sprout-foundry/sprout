//go:build unix

package clie2e

import (
	"strings"
	"testing"
	"time"
)

// A steer typed while a tool runs is acknowledged on rows of its own: the ↪
// glyph (→ marks tool lines), wrapped between words under its indent rather
// than hard-wrapped to column 0.
func TestREPL_SteerAckWrapsUnderItsIndent(t *testing.T) {
	s := start(t, 70, 30,
		toolCall("Running it.", "shell_command", `{"command":"sleep 2; echo slept"}`),
		"AFTER-STEER done")
	waitForPrompt(s)
	s.typeLine("go")
	s.waitForText("sleep 2", 20*time.Second)
	s.typeLine("please also check the configuration files under the config directory and report anything unusual")
	s.waitForText("AFTER-STEER done", 30*time.Second)

	lines := strings.Split(s.allText(), "\n")
	at := -1
	for i, l := range lines {
		if strings.Contains(l, "steer queued") {
			at = i
		}
	}
	if at < 0 || at+1 >= len(lines) {
		t.Fatalf("no steer acknowledgement:\n%s", s.scr.Dump())
	}
	if !strings.HasPrefix(lines[at], "  ↪ steer queued: ") {
		t.Fatalf("ack row %q: want the indented ↪ glyph", lines[at])
	}
	if next := lines[at+1]; !strings.HasPrefix(next, "    ") || strings.TrimSpace(next) == "" {
		t.Fatalf("continuation row %q is not indented under the text:\n%s", next, s.scr.Dump())
	}
}

// The footer's status line before any turn: the context gauge in its
// used/limit form and no "$0.0000" for an unpriced model.
func TestREPL_FooterStatusLine(t *testing.T) {
	s := start(t, 100, 30)
	waitForPrompt(s)
	s.waitForText("0/128k", startupTimeout)
	if status := s.scr.Line(30); strings.Contains(status, "$0.0000") {
		t.Fatalf("zero cost shown in the footer: %q", status)
	}
}
