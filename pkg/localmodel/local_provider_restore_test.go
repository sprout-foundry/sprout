//go:build darwin && arm64 && cgo

package localmodel

import (
	"encoding/json"
	"testing"
)

// A restored session has no raw generated text, so its tool-call turns are
// rebuilt from the parsed content and calls. The rebuild must reproduce the
// model's own text for the next prompt to extend the cached prefix.
func TestRestoredToolCallContentMatchesGeneratedText(t *testing.T) {
	reply := "The lower index should be `mid - 1`.\n\n<tool_call>\n<function=edit_file>\n" +
		"<parameter=new_str>\n\tif len(s)%2 == 0 {\n\t\treturn s[mid-1]\n\t}\n</parameter>\n" +
		"<parameter=path>\nstats/stats.go\n</parameter>\n" +
		"<parameter=old_str>\n\treturn s[mid]\n</parameter>\n</function>\n</tool_call>"
	content, calls := parseQwenToolCalls(reply)
	if len(calls) != 1 {
		t.Fatalf("parsed %d calls, want 1", len(calls))
	}
	var args map[string]string
	if err := json.Unmarshal([]byte(calls[0].Function.Arguments), &args); err != nil {
		t.Fatal(err)
	}
	if want := "\tif len(s)%2 == 0 {\n\t\treturn s[mid-1]\n\t}"; args["new_str"] != want {
		t.Errorf("new_str = %q, want %q", args["new_str"], want)
	}
	if got := restoredToolCallContent("qwen3_5", content, calls); got != reply+"\n" {
		t.Errorf("restored turn differs from the generated text\n got: %q\nwant: %q", got, reply+"\n")
	}
}

func TestToolCallParamValueTrimsFramingWhitespace(t *testing.T) {
	_, calls := parseQwenToolCalls("<tool_call>\n<function=read_file>\n<parameter=path>\r\nmain.go \n\n</parameter>\n</function>\n</tool_call>")
	if len(calls) != 1 || calls[0].Function.Arguments != `{"path":"main.go"}` {
		t.Fatalf("got %+v", calls)
	}
}
