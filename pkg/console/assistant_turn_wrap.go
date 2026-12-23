package console

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
)

// minWrapColumns is the narrowest text column worth word-wrapping into;
// below it the terminal's own hard wrap reads no worse.
const minWrapColumns = 20

var leadingSGR = regexp.MustCompile("^\x1b\\[[0-9;:]*m")

var hangingIndentPattern = regexp.MustCompile(`^(\s*(?:│ )?)(\s*(?:[-*+•]\s+|\d+[.)]\s+)?)`)

// writeWrappedLine prints one formatted line under the renderer's indent,
// word-wrapped to the terminal width. Left to the terminal, a long line
// breaks mid-word and its continuation rows start at column 0, outside the
// indent; here continuation rows keep the indent plus the line's own
// hanging indent (list marker, code/quote gutter), and styling open at a
// row break is closed and reopened so it never paints the indent. Returns
// the physical rows written. Caller must hold outputMu.
func (r *AssistantTurnRenderer) writeWrappedLine(line string) int {
	body, newline := strings.CutSuffix(line, "\n")
	indentWidth := displayWidth(r.indent)
	if r.terminalWidth <= 0 || ansi.StringWidth(body) <= r.terminalWidth-indentWidth {
		fmt.Print(r.indent, line)
		appendTranscriptLines(r.indent + line)
		return 1
	}
	hang, gutter := hangingIndent(body)
	limit := r.terminalWidth - indentWidth - displayWidth(hang)
	if limit < minWrapColumns {
		hang = gutter
		limit = r.terminalWidth - indentWidth - displayWidth(hang)
	}
	if limit < minWrapColumns {
		fmt.Print(r.indent, line)
		appendTranscriptLines(r.indent + line)
		return physicalRows(indentWidth+ansi.StringWidth(body), r.terminalWidth)
	}
	if r.formatter != nil && r.formatter.enableColors {
		hang = strings.Replace(hang, "│", ColorDim+"│"+ColorReset, 1)
	}
	rows := hangRows(wrapAfterPrefix(body, displayWidth(hang), limit), hang)
	mirrored := make([]string, 0, len(rows))
	for i, row := range rows {
		if i > 0 {
			fmt.Print("\n")
		}
		fmt.Print(r.indent, row)
		mirrored = append(mirrored, r.indent+row)
	}
	if newline {
		fmt.Print("\n")
		mirrored = append(mirrored, "")
	}
	appendTranscriptLines(strings.Join(mirrored, "\n"))
	return len(rows)
}

// hangingIndent returns the prefix that lines up a wrapped line's
// continuation rows with its text: blanks under a list marker, the `│`
// gutter of a code row or quote repeated, plus the code's own indentation.
// gutter is the shorter fallback without the list/code indentation.
func hangingIndent(line string) (hang, gutter string) {
	m := hangingIndentPattern.FindStringSubmatch(stripANSIEscapeCodes(line))
	gutter = blankExceptGutter(m[1])
	return gutter + strings.Repeat(" ", displayWidth(m[2])), gutter
}

func blankExceptGutter(prefix string) string {
	lead, bar := strings.CutSuffix(prefix, "│ ")
	out := strings.Repeat(" ", displayWidth(lead))
	if bar {
		out += "│ "
	}
	return out
}

// WrapIndented word-wraps each line of text to cols columns, prefixing
// every resulting row with indent.
func WrapIndented(text, indent string, cols int) string {
	limit := cols - displayWidth(indent)
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		rows := []string{line}
		if limit >= minWrapColumns {
			rows = strings.Split(ansi.Wrap(line, limit, ""), "\n")
		}
		for _, row := range rows {
			b.WriteString(indent + row + "\n")
		}
	}
	return b.String()
}

// WrapHanging word-wraps text to cols columns behind prefix, indenting the
// continuation rows to line up under the text rather than the prefix. Rows
// are joined with "\n" and carry no trailing newline.
func WrapHanging(prefix, text string, cols int) string {
	width := displayWidth(stripANSIEscapeCodes(prefix))
	limit := cols - width
	if limit < minWrapColumns {
		return prefix + text
	}
	rows := strings.Split(ansi.Wrap(text, limit, ""), "\n")
	return prefix + strings.Join(rows, "\n"+strings.Repeat(" ", width))
}

// wrapAfterPrefix wraps the text after body's first prefixWidth columns so
// the first row's text gets the same limit as the continuation rows.
func wrapAfterPrefix(body string, prefixWidth, limit int) []string {
	cut := prefixEnd(body, prefixWidth)
	rows := strings.Split(ansi.Wrap(body[cut:], limit, ""), "\n")
	rows[0] = body[:cut] + rows[0]
	return rows
}

// prefixEnd is the byte offset just past body's first width columns,
// stepping over SGR escapes.
func prefixEnd(body string, width int) int {
	i := 0
	for i < len(body) && width > 0 {
		if n := len(leadingSGR.FindString(body[i:])); n > 0 {
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(body[i:])
		width -= runewidth.RuneWidth(r)
		i += size
	}
	return i
}

// hangRows prefixes every row after the first with hang, closing styling
// still open at each row break and reopening it after the prefix so it
// never paints the prefix.
func hangRows(rows []string, hang string) []string {
	style := ""
	for i, row := range rows {
		next := activeSGR(row, style)
		if i > 0 {
			row = hang + style + row
		}
		if next != "" && i < len(rows)-1 {
			row += ColorReset
		}
		rows[i], style = row, next
	}
	return rows
}

// activeSGR returns the styling still in effect after s is printed on top of
// state: the SGR escapes since the last reset.
func activeSGR(s, state string) string {
	for _, seq := range sgrPattern.FindAllString(s, -1) {
		if seq == ColorReset || seq == "\x1b[m" {
			state = ""
			continue
		}
		state += seq
	}
	return state
}

// StdoutColumns is the terminal width for laying out output (80 when
// stdout is not a terminal).
func StdoutColumns() int {
	if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
		return w
	}
	return 80
}
