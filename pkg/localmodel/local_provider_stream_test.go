//go:build darwin && arm64 && cgo

package localmodel

import (
	"strings"
	"testing"
)

func TestToolTextStreamer(t *testing.T) {
	for _, tc := range []struct {
		name   string
		tokens []string
		// streamed is what must reach the client before finish.
		streamed string
	}{
		{"plain answer", []string{"\n\n", "All ", "tests ", "pass.", "\n"}, "All tests pass."},
		{"text then call", []string{"Let me ", "run it.\n\n", "<tool", "_call>\n<function=shell>\n<parameter=cmd>\nls\n</parameter>\n</function>\n</tool_call>"}, "Let me run it."},
		{"call only", []string{"<tool_call>\n<function=shell>\n</function>\n</tool_call>"}, ""},
		{"inequality stops streaming", []string{"a ", "< b ", "holds"}, "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			s := &toolTextStreamer{emit: func(c string) { out.WriteString(c) }}
			for _, tok := range tc.tokens {
				s.write(tok)
			}
			if out.String() != tc.streamed {
				t.Fatalf("streamed %q before finish, want %q", out.String(), tc.streamed)
			}
			content, _ := parseQwenToolCalls(strings.Join(tc.tokens, ""))
			s.finish(content)
			content = strings.TrimSpace(content)
			if out.String() != content {
				t.Fatalf("client received %q, want the parsed content %q", out.String(), content)
			}
		})
	}
}
