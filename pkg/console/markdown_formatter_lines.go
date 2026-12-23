// Package console: per-line markdown formatting, table detection/flush, and separator-row helpers (split from markdown_formatter.go)
package console

import (
	"fmt"
	"regexp"
	"strings"
)

// formatMarkdownLine formats a single markdown line
func (f *MarkdownFormatter) formatMarkdownLine(line string) string {
	// Headers: weight and color carry the level. Glyph prefixes ("███",
	// "▪ ▪") read as stray symbols, and "•" collided with list bullets.
	for _, h := range headingStyles {
		if text, ok := strings.CutPrefix(line, h.marker); ok {
			return h.style + f.inline(text, h.style) + ColorReset
		}
	}

	if m := bulletPattern.FindStringSubmatch(line); m != nil {
		// CommonMark allows 2-4 spaces per nesting level; normalize to 2.
		indent := strings.Repeat("  ", len(m[1])/2)
		return fmt.Sprintf("%s%s%s%s%s", indent, ColorGreen+m[2], ColorReset+m[3], f.inline(m[4], ""), ColorReset)
	}

	// Horizontal rule
	if strings.TrimSpace(line) == "---" || strings.TrimSpace(line) == "***" {
		return fmt.Sprintf("%s%s%s", ColorDim, strings.Repeat("─", f.hrWidth()), ColorReset)
	}

	if line == ">" || strings.HasPrefix(line, "> ") {
		quoted := strings.ReplaceAll(f.formatMarkdownLine(strings.TrimPrefix(line[1:], " ")), ColorReset, ColorReset+ColorDim)
		return strings.TrimRight(fmt.Sprintf("%s│ %s", ColorDim, quoted), " ") + ColorReset
	}

	return f.inline(line, "")
}

var (
	bulletPattern = regexp.MustCompile(`^(\s*)([-*+])(\s+)(.*)$`)

	headingStyles = []struct{ marker, style string }{
		{"# ", ColorBold + ColorUnderline + ColorBrightBlue},
		{"## ", ColorBold + ColorCyan},
		{"### ", ColorBold + ColorBlue},
		{"#### ", ColorBold},
	}
)

// inline applies inline formatting to text that sits inside style,
// re-opening style after each inline element's reset.
func (f *MarkdownFormatter) inline(text, style string) string {
	if !f.enableInline {
		return text
	}
	out := f.formatInlineElements(text)
	if style != "" {
		out = strings.ReplaceAll(out, ColorReset, ColorReset+style)
	}
	return out
}

// flushTable processes the buffered table lines and returns rendered output.
// If the buffer doesn't form a valid table (needs ≥2 rows with a separator),
// fall back to rendering each line as plain markdown.
func (f *MarkdownFormatter) flushTable(buffer []string) string {
	if len(buffer) < 2 {
		// Not enough rows for a valid table — render as plain text.
		var sb strings.Builder
		for i, line := range buffer {
			if i > 0 {
				sb.WriteString("\n")
			}
			sb.WriteString(f.formatMarkdownLine(line))
		}
		return sb.String() + "\n"
	}

	// Check if there's a separator row (second row should be |---|---| pattern).
	sepRow := -1
	for i, line := range buffer {
		if isSeparatorRow(line) {
			sepRow = i
			break
		}
	}

	if sepRow < 0 || sepRow == 0 {
		// No separator or separator is first row — not a valid table.
		var sb strings.Builder
		for i, line := range buffer {
			if i > 0 {
				sb.WriteString("\n")
			}
			sb.WriteString(f.formatMarkdownLine(line))
		}
		return sb.String() + "\n"
	}

	// Valid table: parse and render.
	return f.renderTable(buffer, sepRow)
}

// isSeparatorRow returns true if the line matches the GFM separator pattern
// like |---|---| or |:--|--:|:--:|
func isSeparatorRow(line string) bool {
	// Strip leading/trailing whitespace and pipes, then check each cell.
	cells := parseTableRow(line)
	if len(cells) < 2 {
		return false
	}
	for _, cell := range cells {
		trimmed := strings.TrimSpace(cell)
		// Each cell should be a sequence of hyphens, optionally with colons.
		if trimmed == "" {
			return false
		}
		for _, r := range trimmed {
			if r != '-' && r != ':' {
				return false
			}
		}
	}
	return true
}

// parseTableRow splits a pipe-delimited row into cells, trimming whitespace.
func parseTableRow(line string) []string {
	// Strip leading/trailing pipe if present.
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "|") {
		line = line[1:]
	}
	if strings.HasSuffix(line, "|") {
		line = strings.TrimSuffix(line, "|")
	}

	// Split on pipes.
	parts := strings.Split(line, "|")
	cells := make([]string, 0, len(parts))
	for _, p := range parts {
		cells = append(cells, strings.TrimSpace(p))
	}
	return cells
}
