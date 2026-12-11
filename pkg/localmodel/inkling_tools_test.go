//go:build darwin && arm64 && cgo

package localmodel

import (
	"strings"
	"testing"
)

// The engine routes the thinking segment to the reasoning trace and drops
// <|end_message|> (EOS) before the text reaches the parser, so a turn of
// back-to-back calls arrives with no end marker between them.

func TestParseInklingToolCalls_SingleNoEndMarker(t *testing.T) {
	text := `<|message_model|>read_file<|content_invoke_tool_json|>{"name":"read_file","args":{"path":"README.md"}}`
	content, calls := parseInklingToolCalls(text)
	if len(calls) != 1 || calls[0].Function.Name != "read_file" {
		t.Fatalf("calls = %+v", calls)
	}
	if content != "" {
		t.Errorf("content = %q, want empty", content)
	}
}

func TestParseInklingToolCalls_BackToBackNoEndMarker(t *testing.T) {
	// Two calls, no <|end_message|> between them: the second segment must
	// start at the next <|message_model|>, not be swallowed by the first.
	text := `<|message_model|>read_file<|content_invoke_tool_json|>{"name":"read_file","args":{"path":"README.md"}}` +
		`<|message_model|>repo_map<|content_invoke_tool_json|>{"name":"repo_map","args":{"depth":2}}`
	content, calls := parseInklingToolCalls(text)
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2 (%+v)", len(calls), calls)
	}
	if calls[0].Function.Name != "read_file" || calls[1].Function.Name != "repo_map" {
		t.Errorf("names = %q, %q", calls[0].Function.Name, calls[1].Function.Name)
	}
	if calls[1].Function.Arguments != `{"depth":2}` {
		t.Errorf("args = %q", calls[1].Function.Arguments)
	}
	if content != "" {
		t.Errorf("content = %q, want empty", content)
	}
}

func TestParseInklingToolCalls_TruncatedTailDropped(t *testing.T) {
	// Output budget cut the third call mid-JSON: the two complete calls
	// parse, and the partial must not leak its special tokens as prose.
	text := `<|message_model|>read_file<|content_invoke_tool_json|>{"name":"read_file","args":{"path":"README.md"}}<|end_message|>` +
		`<|message_model|>repo_map<|content_invoke_tool_json|>{"name":"repo_map","args":{"depth":2}}<|end_message|>` +
		`<|message_model|>repo_map<|content_invoke_tool_json|>{"name":"repo_map","args":{"de`
	content, calls := parseInklingToolCalls(text)
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2 (%+v)", len(calls), calls)
	}
	if strings.Contains(content, "<|") {
		t.Errorf("special tokens leaked into prose: %q", content)
	}
	if content != "" {
		t.Errorf("content = %q, want empty", content)
	}
}

func TestParseInklingToolCalls_OnlyPartialSurfacesRaw(t *testing.T) {
	// Nothing usable: the raw turn is surfaced rather than an empty reply.
	text := `<|message_model|>read_file<|content_invoke_tool_json|>{"name":"read_f`
	content, calls := parseInklingToolCalls(text)
	if len(calls) != 0 {
		t.Fatalf("calls = %d, want 0", len(calls))
	}
	if content != text {
		t.Errorf("content = %q, want raw text", content)
	}
}

func TestParseInklingToolCalls_ProseAndCalls(t *testing.T) {
	for name, closer := range map[string]string{"end_marker": "<|end_message|>", "no_end_marker": ""} {
		text := `<|message_model|><|content_text|>Let me look.` + closer +
			`<|message_model|>read_file<|content_invoke_tool_json|>{"name":"read_file","args":{"path":"README.md"}}<|end_message|>`
		content, calls := parseInklingToolCalls(text)
		if len(calls) != 1 || calls[0].Function.Name != "read_file" {
			t.Fatalf("%s: calls = %+v", name, calls)
		}
		if content != "Let me look." {
			t.Errorf("%s: content = %q", name, content)
		}
	}
}
