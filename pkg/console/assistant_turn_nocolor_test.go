package console

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

const noColorReply = "## Summary of changes\n" +
	"\n" +
	"This paragraph is long enough that it has to wrap across several rows of a narrow terminal.\n" +
	"\n" +
	"```go\n" +
	"func add(a, b int) int {\n" +
	"        return a + b // a fairly long trailing comment that should exceed the width\n" +
	"}\n" +
	"```\n" +
	"\n" +
	"| a | b |\n" +
	"|---|---|\n" +
	"| 1 | 2 |\n" +
	"\n" +
	"> quoted\n"

func renderReply(t *testing.T, width int, reply string) string {
	t.Helper()
	r := NewAssistantTurnRenderer(width, NewMarkdownFormatter(true, true))
	return captureRendererStdout(t, func() {
		for _, chunk := range strings.SplitAfter(reply, " ") {
			r.WriteChunk(chunk)
		}
		r.FinalizeAtTurnEnd()
	})
}

// NO_COLOR drops only the styling escapes: the markdown is laid out and
// soft-wrapped exactly as it is with colours on.
func TestAssistantTurnRenderer_NoColorKeepsLayout(t *testing.T) {
	const width = 40
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("NO_COLOR", "1")
	plain := renderReply(t, width, noColorReply)

	require.NotContains(t, plain, "\x1b[")
	require.NotContains(t, plain, "##")
	require.Contains(t, plain, "Summary of changes")
	require.Contains(t, plain, "──── go ────")
	require.Contains(t, plain, "│ func add")
	require.Contains(t, plain, "│ quoted")
	for _, line := range strings.Split(strings.TrimSuffix(plain, "\n"), "\n") {
		require.NotContains(t, line, "```", "raw fence line: %q", line)
		require.LessOrEqual(t, ansi.StringWidth(line), width, "line overflows: %q", line)
		if line != "" {
			require.True(t, strings.HasPrefix(line, "  "), "line lost the indent: %q", line)
		}
	}

	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	colored := renderReply(t, width, noColorReply)
	require.Contains(t, colored, "\x1b[")
	require.Equal(t, ansi.Strip(colored), plain)
}
