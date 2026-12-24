//go:build darwin && arm64 && cgo

package localmodel

import (
	"strings"
	"unicode"
)

// toolTextStreamer streams the visible text of a tool-enabled generation as
// it decodes, up to the first '<' — where a Qwen-format tool call could
// begin — and holds the rest until the full output can be parsed. Leading
// and trailing whitespace are held back, so what has been streamed is always
// a prefix of the trimmed parsed content.
type toolTextStreamer struct {
	emit     func(string)
	raw      strings.Builder
	streamed int // bytes of the left-trimmed text already emitted
	stopped  bool
}

func (s *toolTextStreamer) write(tok string) {
	s.raw.WriteString(tok)
	if s.stopped {
		return
	}
	text := strings.TrimLeftFunc(s.raw.String(), unicode.IsSpace)
	if i := strings.IndexByte(text, '<'); i >= 0 {
		text = text[:i]
		s.stopped = true
	}
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	if len(text) > s.streamed {
		s.emit(text[s.streamed:])
		s.streamed = len(text)
	}
}

// finish emits whatever of the parsed content, trimmed, was not streamed yet.
func (s *toolTextStreamer) finish(content string) {
	content = strings.TrimSpace(content)
	streamed := strings.TrimLeftFunc(s.raw.String(), unicode.IsSpace)[:s.streamed]
	if rest, ok := strings.CutPrefix(content, streamed); ok {
		if rest != "" {
			s.emit(rest)
		}
		return
	}
	if s.streamed == 0 && content != "" {
		s.emit(content)
	}
}
