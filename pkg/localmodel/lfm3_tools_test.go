//go:build darwin && arm64 && cgo

package localmodel

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sprout-foundry/sinter/llm"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLFM3ToolDeclarationsMatchTemplate pins the <tools> block byte-for-byte
// against what the HF chat template renders: tojson separators and the
// schema's original key order.
func TestLFM3ToolDeclarationsMatchTemplate(t *testing.T) {
	got := lfm3ToolDeclarations([]api.Tool{toolDef("get_weather", "Get the current weather for a city.", toolWeather)})
	if got != lfm3TestReferenceDecl {
		t.Fatalf("declarations differ from the template\n got: %s\nwant: %s", got, lfm3TestReferenceDecl)
	}
}

// TestLFM3ToolDeclarationsStable checks the block is byte-identical across
// calls: an unstable system prompt defeats the KV prefix cache every turn.
func TestLFM3ToolDeclarationsStable(t *testing.T) {
	tools := []api.Tool{
		toolDef("read_file", "Read a file.", toolReadFile),
		toolDef("web_search", "Search.", toolSearch),
	}
	first := lfm3ToolDeclarations(tools)
	for i := 0; i < 20; i++ {
		if again := lfm3ToolDeclarations(tools); again != first {
			t.Fatalf("declaration %d differs:\n%s\n%s", i, again, first)
		}
	}
}

func TestLFM3ToJSONShapes(t *testing.T) {
	// json.RawMessage keeps the source's key order through Marshal, so it
	// is the faithful probe for ordering. Maps are sorted by encoding/json,
	// which is what makes the output stable across calls.
	cases := map[string]struct {
		in   interface{}
		want string
	}{
		"raw order":     {json.RawMessage(`{"z":{"b":1,"a":[1,2]},"a":"x"}`), `{"z": {"b": 1, "a": [1, 2]}, "a": "x"}`},
		"bool null":     {json.RawMessage(`{"a":true,"b":null}`), `{"a": true, "b": null}`},
		"escaped quote": {json.RawMessage(`{"d":"say \"hi\""}`), `{"d": "say \"hi\""}`},
		"map sorted":    {map[string]interface{}{"z": 1, "a": 2}, `{"a": 2, "z": 1}`},
		"struct order": {struct {
			Z int `json:"z"`
			A int `json:"a"`
		}{1, 2}, `{"z": 1, "a": 2}`},
	}
	for name, c := range cases {
		got, err := lfm3ToJSON(c.in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != c.want {
			t.Errorf("%s: got %s want %s", name, got, c.want)
		}
	}
}

func TestLFM3AppendToolDeclarations(t *testing.T) {
	tools := []api.Tool{toolDef("get_weather", "w", toolWeather)}
	// Existing system turn: appended after a blank line.
	msgs := lfm3AppendToolDeclarations([]llm.ChatMessage{{Role: "system", Content: "Be terse."}}, tools)
	if len(msgs) != 1 || !strings.HasPrefix(msgs[0].Content, "Be terse.\n\n<tools>\n") {
		t.Fatalf("system append = %q", msgs[0].Content)
	}
	// No system turn: one is opened.
	msgs = lfm3AppendToolDeclarations([]llm.ChatMessage{{Role: "user", Content: "hi"}}, tools)
	if len(msgs) != 2 || msgs[0].Role != "system" || !strings.HasPrefix(msgs[0].Content, "<tools>\n") {
		t.Fatalf("synthesized system = %q", msgs[0].Content)
	}
	// No tools: untouched.
	msgs = lfm3AppendToolDeclarations([]llm.ChatMessage{{Role: "user", Content: "hi"}}, nil)
	if len(msgs) != 1 {
		t.Fatalf("no tools should be a no-op, got %d", len(msgs))
	}
}
