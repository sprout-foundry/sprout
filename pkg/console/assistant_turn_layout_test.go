package console

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

const layoutWidth = 60

// renderBothModes renders reply with colours on and with NO_COLOR, checks the
// two agree once SGR is stripped, and returns the plain rows.
func renderBothModes(t *testing.T, reply string) (colored string, rows []string) {
	t.Helper()
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
	colored = renderReply(t, layoutWidth, reply)
	require.Contains(t, colored, "\x1b[")

	t.Setenv("FORCE_COLOR", "")
	t.Setenv("NO_COLOR", "1")
	plain := renderReply(t, layoutWidth, reply)
	require.NotContains(t, plain, "\x1b[")
	require.Equal(t, plain, ansi.Strip(colored))

	rows = strings.Split(strings.TrimSuffix(plain, "\n"), "\n")
	for _, row := range rows {
		require.LessOrEqual(t, ansi.StringWidth(row), layoutWidth, "row overflows: %q", row)
	}
	return colored, rows
}

// requireNoStyleAcrossRows fails when an SGR attribute is still active at a
// row break, which would paint the next row's indent.
func requireNoStyleAcrossRows(t *testing.T, colored string) {
	t.Helper()
	for i, row := range strings.Split(colored, "\n") {
		require.Empty(t, activeSGR(row, ""), "row %d leaves a style open: %q", i, row)
	}
}

func TestRenderer_ListItemsGetInlineFormatting(t *testing.T) {
	reply := "- The entry point is `main.go`\n" +
		"* a **bold** claim and *emphasis*\n" +
		"  - nested `pkg/console` item\n" +
		"1. first `step`\n" +
		"   2. nested [docs](https://example.com) step\n" +
		"- a long item mentioning `writeWrappedLine` that has to wrap across rows at this width\n"
	colored, rows := renderBothModes(t, reply)
	requireNoStyleAcrossRows(t, colored)

	for _, row := range rows {
		require.NotContains(t, row, "`", "raw backticks: %q", row)
		require.NotContains(t, row, "**", "raw bold markers: %q", row)
		require.NotContains(t, row, "](", "raw link syntax: %q", row)
	}
	require.Equal(t, "  - The entry point is main.go", rows[0])
	require.Equal(t, "  * a bold claim and emphasis", rows[1])
	require.Equal(t, "    - nested pkg/console item", rows[2])
	require.Equal(t, "  1. first step", rows[3])
	require.Contains(t, rows[4], "2. nested docs(https://example.com) step")
	require.Contains(t, colored, BgGray+"main.go"+ColorReset)
}

func TestRenderer_WrappedCodeRowsKeepGutter(t *testing.T) {
	reply := "```go\n" +
		"func handler(w http.ResponseWriter, r *http.Request) { serveTheRequest(w, r) }\n" +
		"        return computeSomethingElaborate(alpha, beta, gamma, delta, epsilon)\n" +
		"x := " + strings.Repeat("y", 90) + "\n" +
		"```\n"
	colored, rows := renderBothModes(t, reply)
	requireNoStyleAcrossRows(t, colored)

	require.Equal(t, "  ──── go ────", rows[0])
	code := rows[1:]
	require.Greater(t, len(code), 3, "expected the long code lines to wrap: %q", rows)
	for _, row := range code {
		require.True(t, strings.HasPrefix(row, "  │ "), "code row lost its gutter: %q", row)
	}
	returnRow := -1
	for i, row := range code {
		if strings.Contains(row, "return") {
			returnRow = i
		}
	}
	require.GreaterOrEqual(t, returnRow, 0)
	require.True(t, strings.HasPrefix(code[returnRow+1], "  │         "),
		"continuation should keep the code's indentation: %q", code[returnRow+1])
}

func TestRenderer_IndentedFenceInsideListItem(t *testing.T) {
	reply := "- run this:\n" +
		"  ```bash\n" +
		"  go test ./pkg/console/ ./pkg/cliui/ ./cmd/ -run 'TestRenderer|TestMarkdown' -count=1\n" +
		"  ```\n" +
		"- done\n"
	_, rows := renderBothModes(t, reply)
	for _, row := range rows {
		require.NotContains(t, row, "```", "fence leaked: %q", row)
	}
	require.Contains(t, rows, "  ──── bash ────")
	gutter := 0
	for _, row := range rows {
		if strings.HasPrefix(row, "  │ ") {
			gutter++
		}
	}
	require.Greater(t, gutter, 1, "wrapped code rows should all carry the gutter: %q", rows)
}

func TestRenderer_WrappedBlockquoteKeepsBar(t *testing.T) {
	reply := "> A quoted paragraph long enough to need several rows of a sixty column terminal, with `code` inside.\n"
	colored, rows := renderBothModes(t, reply)
	requireNoStyleAcrossRows(t, colored)
	require.Greater(t, len(rows), 1)
	for _, row := range rows {
		require.True(t, strings.HasPrefix(row, "  │ "), "quote row lost its bar: %q", row)
		require.NotContains(t, row, "`")
	}
}

func TestRenderer_WrappedHeadingDoesNotStyleIndent(t *testing.T) {
	reply := "# A heading about `contentWidth` that is long enough to wrap onto a second row\n"
	colored, rows := renderBothModes(t, reply)
	requireNoStyleAcrossRows(t, colored)
	require.Greater(t, len(rows), 1)
	for _, row := range rows {
		require.True(t, strings.HasPrefix(row, "  ") && row[2] != ' ', "heading row misaligned: %q", row)
		require.NotContains(t, row, "`")
	}
}

func TestRenderer_CodeKeepsStringQuotes(t *testing.T) {
	reply := "```\necho 'hi' \"there\"\n```\n```go\nfmt.Println(\"hello\")\n```\n```js\nconst s = 'single'\n```\n"
	_, rows := renderBothModes(t, reply)
	require.Contains(t, rows, `  │ echo 'hi' "there"`)
	require.Contains(t, rows, `  │ fmt.Println("hello")`)
	require.Contains(t, rows, `  │ const s = 'single'`)
}

func TestRenderer_BareQuoteLineKeepsBar(t *testing.T) {
	_, rows := renderBothModes(t, "> first\n>\n> second\n")
	require.Equal(t, []string{"  │ first", "  │", "  │ second"}, rows)
}

func TestRenderer_StackedTableValuesHangUnderValue(t *testing.T) {
	reply := "| name | role | description |\n|---|---|---|\n" +
		"| renderer | " + strings.Repeat("streams ", 4) + "| " + strings.Repeat("formats markdown per line ", 4) + "|\n\n"
	_, rows := renderBothModes(t, reply)
	var descRows []string
	for i, row := range rows {
		if strings.Contains(row, "description") {
			descRows = rows[i:]
			break
		}
	}
	require.Greater(t, len(descRows), 1, "expected the stacked value to wrap: %q", rows)
	valueCol := strings.Index(descRows[0], "formats")
	require.Greater(t, valueCol, 0)
	cont := descRows[1]
	require.Equal(t, strings.Repeat(" ", valueCol), cont[:valueCol], "continuation not under the value: %q", cont)
	require.NotEqual(t, byte(' '), cont[valueCol])
}
