//go:build !js

package cliui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func shellEndData(result string, truncated bool) map[string]interface{} {
	return map[string]interface{}{"result": result, "result_truncated": truncated}
}

func TestReadShellFailure(t *testing.T) {
	f, ok := readShellFailure("shell_command", "completed",
		shellEndData("[exit code 2]\nline1\n\x1b[31mline2\x1b[0m\nline3\nline4\n", false))
	require.True(t, ok)
	require.Equal(t, 2, f.code)
	require.Equal(t, []string{"line2", "line3", "line4"}, f.tail, "last lines, escapes stripped")

	_, ok = readShellFailure("shell_command", "completed", shellEndData("all good\n", false))
	require.False(t, ok, "a zero exit is not a failure")
	_, ok = readShellFailure("read_file", "completed", shellEndData("[exit code 2]\nx", false))
	require.False(t, ok, "only shell tools carry an exit code")
	_, ok = readShellFailure("shell_command", "failed", shellEndData("[exit code 2]\nx", false))
	require.False(t, ok, "a failed tool call already renders as an error")
}

// A truncated event result holds the head of the output; its last lines are
// not the command's last lines, so none are shown.
func TestReadShellFailure_TruncatedResultShowsNoTail(t *testing.T) {
	f, ok := readShellFailure("shell_command", "completed", shellEndData("[exit code 1]\nhead\n", true))
	require.True(t, ok)
	require.Empty(t, f.tail)
}

func TestShellFailure_Rendering(t *testing.T) {
	f := shellFailure{code: 1, tail: []string{"error: boom"}}
	line := FormatToolEndLine(0, "", f.icon(), "shell_command", " (false)", 0) + f.suffix() + f.tailBlock(0)
	plain := stripSGR(line)
	require.True(t, strings.HasPrefix(plain, "  ✗ $ false · 0.0s · exit 1\n"), plain)
	require.Contains(t, plain, "\n      error: boom")
}

func stripSGR(s string) string { return terminalEscape.ReplaceAllString(s, "") }
