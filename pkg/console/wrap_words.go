package console

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// WrapWords word-wraps plain text to width terminal columns. Existing line
// breaks are kept, runs of spaces between words collapse to one, and a word
// wider than width is split across rows.
func WrapWords(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		var line strings.Builder
		lineW := 0
		flush := func() {
			out = append(out, line.String())
			line.Reset()
			lineW = 0
		}
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		for _, word := range words {
			ww := runewidth.StringWidth(word)
			if lineW > 0 && lineW+1+ww > width {
				flush()
			}
			if lineW > 0 {
				line.WriteByte(' ')
				lineW++
			}
			for ww > width-lineW {
				head := runewidth.Truncate(word, width-lineW, "")
				if head == "" {
					break
				}
				line.WriteString(head)
				flush()
				word = strings.TrimPrefix(word, head)
				ww = runewidth.StringWidth(word)
			}
			line.WriteString(word)
			lineW += ww
		}
		flush()
	}
	return out
}
