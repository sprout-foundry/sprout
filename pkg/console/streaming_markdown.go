package console

import (
	"fmt"
	"regexp"
	"strings"
)

// sgrPattern matches SGR (colour/attribute) escapes, the only styling the
// formatter emits; with colours off they are removed and the layout kept.
var sgrPattern = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// StreamingMarkdownFormatter applies markdown formatting line-by-line as
// text arrives, maintaining cross-line state (code blocks, tables) so that
// multi-line constructs render correctly without any cursor manipulation.
//
// This replaces the old clear-and-reprint approach in FinalizeAtTurnEnd,
// which was disabled because the formatter's output row count never matched
// the streamed row count, causing cursor-clobbering. By formatting each
// line before it reaches the terminal, clobbering is structurally impossible.
//
// Usage: feed complete lines (without trailing \n) via ProcessLine. Each
// call returns the formatted output for that line (may be empty for
// consumed-only lines like code-fence boundaries, or multiple lines for
// a table flush). Call Flush at segment/turn end to emit any pending
// buffered table rows.
type StreamingMarkdownFormatter struct {
	formatter *MarkdownFormatter

	inCodeBlock     bool
	codeBlockLang   string
	codeBlockIndent int

	tableBuffer []string
}

// NewStreamingMarkdownFormatter wraps an existing MarkdownFormatter with
// streaming state.
func NewStreamingMarkdownFormatter(f *MarkdownFormatter) *StreamingMarkdownFormatter {
	return &StreamingMarkdownFormatter{formatter: f}
}

// ProcessLine formats one complete line (without trailing newline).
// Returns formatted output ending with \n. May return:
//   - "" — line was consumed without output (code fence open/close, table row buffered)
//   - single line + \n — regular markdown line or code-block content
//   - multiple lines — table flush triggered by a non-table line after buffered rows
func (s *StreamingMarkdownFormatter) ProcessLine(line string) string {
	return s.styled(s.processLine(line))
}

func (s *StreamingMarkdownFormatter) styled(out string) string {
	if s.formatter.enableColors {
		return out
	}
	return sgrPattern.ReplaceAllString(out, "")
}

func (s *StreamingMarkdownFormatter) processLine(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(trimmed, "```") {
		indent := len(line) - len(trimmed)
		if !s.inCodeBlock {
			s.inCodeBlock = true
			s.codeBlockIndent = indent
			s.codeBlockLang = strings.TrimSpace(trimmed[3:])
			if s.codeBlockLang != "" {
				return fmt.Sprintf("%s──── %s ────%s\n", ColorDim, s.codeBlockLang, ColorReset)
			}
			return ""
		}
		// CommonMark: a closing fence may be indented up to three spaces.
		if indent <= 3 || indent <= s.codeBlockIndent {
			s.inCodeBlock = false
			s.codeBlockLang = ""
			s.codeBlockIndent = 0
			return ""
		}
	}

	if s.inCodeBlock {
		code := s.formatter.formatCodeLine(dedentLine(line, s.codeBlockIndent), s.codeBlockLang)
		return fmt.Sprintf("%s│ %s%s%s\n", ColorDim, ColorReset, code, ColorReset)
	}

	// Table detection: buffer pipe-delimited lines until the table ends.
	if strings.HasPrefix(line, "|") {
		s.tableBuffer = append(s.tableBuffer, line)
		return ""
	}

	// A non-table line after buffered table rows — flush the table first.
	var result string
	if len(s.tableBuffer) > 0 {
		result = s.formatter.flushTable(s.tableBuffer)
		s.tableBuffer = nil
	}

	result += s.formatter.formatMarkdownLine(line) + "\n"
	return result
}

// Flush emits any pending buffered state (incomplete table rows). Call
// at segment/turn end so buffered table content is not lost.
func (s *StreamingMarkdownFormatter) Flush() string {
	if len(s.tableBuffer) > 0 {
		out := s.formatter.flushTable(s.tableBuffer)
		s.tableBuffer = nil
		return s.styled(out)
	}
	return ""
}

// Reset clears all streaming state for a new segment.
func (s *StreamingMarkdownFormatter) Reset() {
	s.inCodeBlock = false
	s.codeBlockLang = ""
	s.codeBlockIndent = 0
	s.tableBuffer = nil
}

// InTable reports whether table rows are currently buffered (used by
// callers to decide whether to emit a partial line raw vs. through the
// formatter on segment boundaries).
func (s *StreamingMarkdownFormatter) InTable() bool {
	return len(s.tableBuffer) > 0
}
