//go:build !js

package cliui

import (
	"fmt"
	"regexp"
	"strings"

	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
	"github.com/sprout-foundry/sprout/pkg/console"
)

const (
	shellFailureTailLines = 3
	shellFailureLineRunes = 100
)

// shellFailure is a shell command that ran and exited non-zero. The tool
// call itself succeeded, so its ToolEnd status is "completed"; without this
// the transcript shows the failure exactly like a success.
type shellFailure struct {
	code int
	tail []string
}

func readShellFailure(name, status string, data map[string]interface{}) (shellFailure, bool) {
	if status != "completed" || (name != "shell_command" && name != "exec") {
		return shellFailure{}, false
	}
	result, _ := data["result"].(string)
	code, output, ok := tools.ShellExitCodeFromResult(result)
	if !ok {
		return shellFailure{}, false
	}
	f := shellFailure{code: code}
	// A truncated event result holds the head of the output, not its end.
	if truncated, _ := data["result_truncated"].(bool); !truncated {
		f.tail = lastOutputLines(output, shellFailureTailLines)
	}
	return f, true
}

// icon renders the failed command as "✗ $ cmd".
func (shellFailure) icon() string {
	return console.GlyphError.Prefix() + console.GlyphShell.Prefix()
}

func (f shellFailure) suffix() string {
	return fmt.Sprintf(" %s· %sexit %d%s",
		console.Esc(console.ColorDim), console.Esc(console.ColorRed), f.code, console.Esc(console.ColorReset))
}

// tailBlock renders the output tail as dim lines indented under the end line.
func (f shellFailure) tailBlock(depth int) string {
	var b strings.Builder
	indent := console.PersonaIndent(depth) + "      "
	for _, line := range f.tail {
		fmt.Fprintf(&b, "\n%s%s%s%s", indent, console.Esc(console.ColorDim), line, console.Esc(console.ColorReset))
	}
	return b.String()
}

var terminalEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b[@-Z\\-_]`)

func lastOutputLines(output string, n int) []string {
	output = terminalEscape.ReplaceAllString(output, "")
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(strings.Map(dropControl, line), " ")
		if line == "" || line == "(no output)" {
			continue
		}
		if r := []rune(line); len(r) > shellFailureLineRunes {
			line = string(r[:shellFailureLineRunes-1]) + "…"
		}
		lines = append(lines, line)
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func dropControl(r rune) rune {
	switch {
	case r == '\t':
		return ' '
	case r < 0x20 || r == 0x7f:
		return -1
	}
	return r
}
