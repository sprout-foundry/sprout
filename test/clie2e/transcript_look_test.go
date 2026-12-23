//go:build unix

package clie2e

import (
	"strings"
	"testing"
	"time"
)

// A command that exits non-zero ran, so the tool call itself succeeded; the
// transcript must still show it as a failure, with its exit code and the end
// of its output, not as a routine "$ cmd · 0.0s" line.
func TestREPL_FailingShellCommandReadsAsFailure(t *testing.T) {
	s := start(t, 100, 30,
		toolCall("Running it.", "shell_command", `{"command":"echo SHELL-TAIL-LINE; exit 3"}`),
		"AFTER-SHELL done",
	)
	waitForPrompt(s)
	s.typeLine("run the command")
	s.waitForText("AFTER-SHELL done", 30*time.Second)

	screen := s.allText()
	if !strings.Contains(screen, "✗ $ echo SHELL-TAIL-LINE; exit 3") {
		t.Fatalf("the failed command is not marked as failed:\n%s", s.scr.Dump())
	}
	if !strings.Contains(screen, "exit 3") {
		t.Fatalf("the exit code is missing:\n%s", s.scr.Dump())
	}
	if strings.Count(screen, "SHELL-TAIL-LINE") < 2 {
		t.Fatalf("the output tail is not shown under the failed command:\n%s", s.scr.Dump())
	}
}

// A failed tool call reads as its one end line with a short reason; the full
// error chain, with its absolute paths, stays out of the transcript.
func TestREPL_ToolErrorIsOneLineWithAReason(t *testing.T) {
	s := start(t, 100, 30,
		toolCall("Reading it.", "read_file", `{"path":"missing/nope.go"}`),
		"AFTER-READ done",
	)
	waitForPrompt(s)
	s.typeLine("read the file")
	s.waitForText("AFTER-READ done", 30*time.Second)

	screen := s.allText()
	var errorLines []string
	for _, line := range strings.Split(screen, "\n") {
		if strings.Contains(line, "✗") {
			errorLines = append(errorLines, line)
		}
	}
	if len(errorLines) != 1 || !strings.Contains(errorLines[0], "✗ read_file (missing/nope.go) · ") ||
		!strings.Contains(errorLines[0], "no such file") {
		t.Fatalf("want one failed read_file line with its reason:\n%s", s.scr.Dump())
	}
	if strings.Contains(screen, "failed to resolve path") || strings.Contains(screen, "lstat /") {
		t.Fatalf("the full error chain reached the transcript:\n%s", s.scr.Dump())
	}
}

// An ask_user picker on a narrow terminal: the question wraps between words
// under its indent, the picker's own key hint is on the footer, and the
// picked answer stays in the transcript on a row of its own.
func TestREPL_AskUserPickerOnNarrowTerminal(t *testing.T) {
	question := "Which database should the new service use for persistent storage of user sessions?"
	s := start(t, 60, 20,
		toolCall("Checking with you.", "ask_user",
			`{"question":"`+question+`","options":[{"label":"PostgreSQL","description":"Relational, already used by the billing service"},{"label":"Redis","description":"Fast, in-memory"}]}`),
		"AFTER-PICK done",
	)
	waitForPrompt(s)
	s.typeLine("start")
	s.waitForText("Which database", 20*time.Second)
	s.waitFor("the picker's key hint on the footer", 10*time.Second, func(screen string) bool {
		return strings.Contains(screen, "Esc dismiss")
	})
	for _, line := range s.scr.Lines() {
		if strings.Contains(line, "torage of user") && !strings.HasPrefix(line, "  ") {
			t.Fatalf("the question broke at column 0:\n%s", s.scr.Dump())
		}
	}
	if !strings.Contains(s.allText(), "PostgreSQL") {
		t.Fatalf("an option label was truncated:\n%s", s.scr.Dump())
	}

	time.Sleep(700 * time.Millisecond) // past the picker's arm delay
	if _, err := s.ptmx.WriteString("2"); err != nil {
		t.Fatal(err)
	}
	s.waitForText("AFTER-PICK done", 20*time.Second)
	var answered bool
	for _, line := range strings.Split(s.allText(), "\n") {
		if strings.TrimSpace(line) == "> Redis" {
			answered = true
		}
	}
	if !answered {
		t.Fatalf("the picked answer is not on its own row in the transcript:\n%s", s.scr.Dump())
	}
}
