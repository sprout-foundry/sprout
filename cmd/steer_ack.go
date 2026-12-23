package cmd

import (
	"os"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/console"
)

// steerAckGlyph marks a steer echo. It is the steer composer's own
// continuation glyph; → already means "a tool ran".
const steerAckGlyph = "↪"

// steerAckIndent is where an acknowledgement starts: in line with the tool
// lines of the turn it interrupts.
const steerAckIndent = "  "

// printSteerAck prints a steer-panel acknowledgement (submit, queue, reject,
// exec) as a transcript block: glyph, then body word-wrapped so every row
// after the first stays indented under the text. It goes through
// PrintExternal, which hands it to the active reader's transcript writer:
// parked inside the scroll region and in order with the turn's other
// output, with the pinned panel repainted after.
func printSteerAck(glyph, body string) {
	console.PrintExternal(steerAckBlock(glyph, body, steerAckWidth()))
}

// steerGlyph is steerAckGlyph styled as a glyph prefix, dim like the other
// chrome a turn prints.
func steerGlyph() string {
	return console.SGR(os.Stderr, console.ColorDim) + steerAckGlyph +
		console.SGR(os.Stderr, console.ColorReset) + " "
}

func steerAckWidth() int {
	if f := console.GetGlobalStatusFooter(); f != nil {
		if cols, _ := f.TerminalSize(); cols > 0 {
			return cols
		}
	}
	return 80
}

// steerAckBlock lays out one acknowledgement for a terminal cols wide. glyph
// is a prefix like console.GlyphPaused.Prefix(): one glyph and a space.
func steerAckBlock(glyph, body string, cols int) string {
	hang := steerAckIndent + "  "
	rows := console.WrapWords(body, max(cols-len(hang), 20))
	var b strings.Builder
	for i, row := range rows {
		if i == 0 {
			b.WriteString(steerAckIndent + glyph)
		} else {
			b.WriteString(hang)
		}
		b.WriteString(row)
		b.WriteString("\n")
	}
	return b.String()
}
