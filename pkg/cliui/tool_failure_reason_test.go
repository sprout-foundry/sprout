//go:build !js

package cliui

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/console"
	"github.com/sprout-foundry/sprout/pkg/events"
)

func missingFileError(workDir string) string {
	return `read file "missing/nope.go": resolve file path: failed to resolve path (including symlink evaluation): lstat ` +
		filepath.Join(workDir, "missing") + `: no such file or directory`
}

func TestToolFailureReason_LastClauseWithoutAbsolutePath(t *testing.T) {
	workDir := t.TempDir()
	reason := toolFailureReason(missingFileError(workDir), workDir)
	require.Equal(t, "no such file or directory", reason)

	require.Equal(t, "old_str not found in file", toolFailureReason("Error: edit_file: old_str not found in file", workDir))
	require.Equal(t, "Circuit breaker is open", toolFailureReason("Circuit breaker is open", workDir))
	require.Equal(t, "boom", toolFailureReason("\n\nwrap: boom\nsecond line: detail", workDir))
}

func TestToolFailureReason_SkipsABarePathClause(t *testing.T) {
	workDir := t.TempDir()
	reason := toolFailureReason("open file: "+filepath.Join(workDir, "a", "b.go"), workDir)
	require.Equal(t, "open file", reason)
}

func TestShortenAbsPaths(t *testing.T) {
	workDir := t.TempDir()
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	require.Equal(t, "stat a/b.go failed", shortenAbsPaths("stat "+filepath.Join(workDir, "a", "b.go")+" failed", workDir))
	require.Equal(t, `open "."`, shortenAbsPaths(`open "`+workDir+`"`, workDir))
	require.Equal(t, "lstat …/hosts", shortenAbsPaths("lstat /nonexistent-root/etc/hosts", workDir))
	require.Equal(t, "read ~/notes.txt", shortenAbsPaths("read "+filepath.Join(home, "notes.txt"), workDir))
	require.Equal(t, "read missing/nope.go", shortenAbsPaths("read missing/nope.go", workDir), "relative paths stay")

	resolved, err := filepath.EvalSymlinks(workDir)
	require.NoError(t, err)
	require.Equal(t, "lstat x", shortenAbsPaths("lstat "+filepath.Join(resolved, "x"), workDir),
		"the symlink-resolved form of the project folder is relative too")
}

func TestToolFailureSuffix_FitsTheTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	line := FormatToolEndLine(0, "", console.GlyphError.Prefix(), "read_file", " (missing/nope.go)", 0)
	reason := strings.Repeat("very long reason ", 10)
	got := line + toolFailureSuffix(line, reason, 80)
	require.LessOrEqual(t, len([]rune(got)), 80)
	require.True(t, strings.HasSuffix(got, "…"), got)
}

// A failed tool reads as one end line with its reason; the tool_error notice
// that carries the full error chain is not printed as a second line.
func TestToolErrorRendersAsOneEndLineWithReason(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	ResetToolOutputs()
	t.Cleanup(ResetToolOutputs)
	workDir, err := os.Getwd()
	require.NoError(t, err)
	errText := missingFileError(workDir)

	stdoutR, stdoutW, err := os.Pipe()
	require.NoError(t, err)
	oldStdout := os.Stdout
	os.Stdout = stdoutW
	t.Cleanup(func() {
		os.Stdout = oldStdout
		_ = stdoutR.Close()
		_ = stdoutW.Close()
	})

	ch := make(chan events.UIEvent, 3)
	ch <- events.UIEvent{Type: events.EventTypeToolStart, Data: map[string]interface{}{
		"tool_name": "read_file", "tool_call_id": "c1", "arguments": `{"path":"missing/nope.go"}`,
	}}
	ch <- events.UIEvent{Type: events.EventTypeAgentMessage, Data: events.AgentMessageEvent(
		"tool_error", "Tool 'read_file' failed: "+errText, nil)}
	ch <- events.UIEvent{Type: events.EventTypeToolEnd, Data: map[string]interface{}{
		"tool_name": "read_file", "tool_call_id": "c1", "status": "error", "duration_ms": int64(0), "result": errText,
	}}
	close(ch)

	var indicatorBuf bytes.Buffer
	state := NewTerminalSubscriberState(nil, nil)
	state.runEventLoop(context.Background(), ch, nil, console.NewActivityIndicator(&indicatorBuf), nil)

	require.NoError(t, stdoutW.Close())
	notices, err := io.ReadAll(stdoutR)
	require.NoError(t, err)
	require.NotContains(t, string(notices), "failed", "the tool_error notice is not printed")

	out := strings.TrimRight(indicatorBuf.String(), "\n")
	require.Equal(t, "  ✗ read_file (missing/nope.go) · 0.0s · no such file or directory", out)
	require.NotContains(t, out, workDir)

	outputs := RecentToolOutputs()
	require.Len(t, outputs, 1)
	require.Equal(t, errText, outputs[0].Output, "/expand keeps the full error")
}
