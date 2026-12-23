package cmd

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"
	"github.com/sprout-foundry/sprout/pkg/console"
)

// A long steer wraps between words, every row after the first indented
// under the text, none of them wider than the terminal.
func TestSteerAckBlockWrapsUnderIndent(t *testing.T) {
	body := "steer queued: please also check the configuration files under the config directory and report anything unusual"
	block := steerAckBlock(steerAckGlyph+" ", body, 50)
	rows := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	if len(rows) < 2 {
		t.Fatalf("expected the ack to wrap at 50 columns, got %q", block)
	}
	if !strings.HasPrefix(rows[0], "  ↪ steer queued: ") {
		t.Errorf("first row = %q, want the indented ↪ glyph and label", rows[0])
	}
	for _, row := range rows[1:] {
		if !strings.HasPrefix(row, "    ") || strings.HasPrefix(row, "     ") {
			t.Errorf("continuation row %q is not indented under the text", row)
		}
	}
	for _, row := range rows {
		if w := runewidth.StringWidth(row); w > 50 {
			t.Errorf("row %q is %d columns, wider than the terminal", row, w)
		}
	}
	if strings.Contains(block, "configur\n") || strings.Contains(block, "co\n") {
		t.Errorf("a word was split across rows: %q", block)
	}
}

// The ack is not a tool line: it must not use the tool glyph.
func TestSteerGlyphIsNotTheToolArrow(t *testing.T) {
	if strings.Contains(steerGlyph(), console.Sym().Arrow) {
		t.Errorf("steer glyph %q reuses the tool-ran arrow", steerGlyph())
	}
}
