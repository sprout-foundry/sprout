//go:build unix

package clie2e

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var clockOnScreen = regexp.MustCompile(`\d:\d\d [AP]M`)

// summaryRow returns the screen row holding the turn's summary line.
func summaryRow(s *session) (int, []string) {
	s.t.Helper()
	lines := s.scr.Lines()
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "Turn succeeded") {
			return i, lines
		}
	}
	s.t.Fatalf("no turn summary on screen:\n%s", s.scr.Dump())
	return -1, nil
}

// A turn that writes a file closes with ONE summary line naming the file
// relative to the project folder, its duration said once.
func TestREPL_TurnSummaryIsOneLine(t *testing.T) {
	s := start(t, 100, 30,
		toolCall("Writing it.", "write_file", `{"path":"main.go","content":"package main\n"}`),
		"WROTE-IT",
	)
	waitForPrompt(s)
	s.typeLine("write main.go")
	s.waitForText("Turn succeeded", 20*time.Second)
	waitForIdleBox(s)

	all := s.allText()
	if strings.Contains(all, "this turn:") || strings.Contains(all, "turn over") {
		t.Fatalf("the old stats/marker line is still printed:\n%s", s.scr.Dump())
	}
	i, lines := summaryRow(s)
	row := strings.TrimSpace(lines[i])
	t.Logf("100-col summary: %q", row)
	if !strings.Contains(row, "Turn succeeded · changed main.go · ") {
		t.Fatalf("summary should name main.go relative to the project folder: %q", row)
	}
	if !strings.Contains(row, " in / ") || !clockOnScreen.MatchString(row) {
		t.Fatalf("summary at 100 cols should carry tokens and the finish time: %q", row)
	}
}

// At 60 columns the summary drops whole segments instead of wrapping.
func TestREPL_TurnSummaryFitsNarrowTerminal(t *testing.T) {
	s := start(t, 60, 30,
		toolCall("Writing it.", "write_file", `{"path":"main.go","content":"package main\n"}`),
		"WROTE-IT",
	)
	waitForPrompt(s)
	s.typeLine("write main.go")
	s.waitForText("Turn succeeded", 20*time.Second)
	waitForIdleBox(s)

	i, lines := summaryRow(s)
	row := strings.TrimRight(lines[i], " ")
	t.Logf("60-col summary: %q", row)
	if len([]rune(row)) >= 60 {
		t.Fatalf("summary fills the row and may wrap: %q", row)
	}
	if next := lines[i+1]; meridiem.MatchString(next) || strings.Contains(next, "ttft") {
		t.Fatalf("summary wrapped onto the next row:\n%s", s.scr.Dump())
	}
}

var meridiem = regexp.MustCompile(`\b[AP]M\b`)

// Slash commands run no LLM turn, so they print no turn summary or marker.
func TestREPL_SlashCommandsPrintNoTurnSummary(t *testing.T) {
	s := start(t, 100, 30)
	waitForPrompt(s)
	for _, cmd := range []string{"/help", "/frobnicate"} {
		s.typeLine(cmd)
		time.Sleep(time.Second)
		waitForIdleBox(s)
	}
	all := s.allText()
	for _, unwanted := range []string{"turn over", "Turn succeeded", "Turn failed", "this turn:"} {
		if strings.Contains(all, unwanted) {
			t.Fatalf("a slash command printed %q:\n%s", unwanted, s.scr.Dump())
		}
	}
}
