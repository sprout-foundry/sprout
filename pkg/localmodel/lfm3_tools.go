//go:build darwin && arm64 && cgo

package localmodel

// lfm3_tools.go — LFM3 tool declarations. LFM3's chat template appends a
// <tools> block of unwrapped function objects to the system prompt itself;
// sprout renders templates through sinter's FormatChat, which takes no
// tools, so the block is appended to the system message in the template's
// shape. Tool-call parsing and replay use the Qwen paths: LFM3 emits the
// same <tool_call>\n<function=NAME>\n<parameter=K>… grammar.

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/sprout-foundry/sinter/llm"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

const lfm3Arch = "lfm3"

// lfm3ToolDeclarations renders the function lines of the <tools> block the
// template would build: one function object per line. Empty when there is
// nothing to declare.
func lfm3ToolDeclarations(tools []api.Tool) string {
	var lines []string
	for _, tool := range tools {
		j, err := lfm3ToJSON(tool.Function)
		if err != nil {
			continue
		}
		lines = append(lines, j)
	}
	if len(lines) == 0 {
		return ""
	}
	return "<tools>\n" + strings.Join(lines, "\n") + "\n</tools>"
}

// lfm3ToJSON renders v the way the template's `| tojson` does: a space
// after every ":" and ",", and object keys in their original order. The
// model was trained on exactly this layout, and keeping it byte-stable
// across calls is what lets the system-prompt KV prefix be reused.
//
// Source order survives only for structs and json.RawMessage; maps are
// key-sorted by encoding/json. JSON-Schema objects therefore arrive with
// "type" anywhere, so schema objects are reordered to put the conventional
// "type" first — the order the checkpoint's examples were written in.
func lfm3ToJSON(v interface{}) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var sb strings.Builder
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	if err := lfm3WriteValue(dec, &sb, tok); err != nil {
		return "", err
	}
	return sb.String(), nil
}

// lfm3SchemaFirstKeys are the keys an object may list ahead of "type" when
// it is not a schema object (name/description identify a function, not a
// property). Any other object carrying a "type" is treated as a schema node
// and emits "type" first.
func lfm3IsSchemaObject(keys []string) (hasType bool, isSchema bool) {
	for _, k := range keys {
		switch k {
		case "type":
			hasType = true
		case "name", "description":
			return hasType, false
		}
	}
	return hasType, hasType
}

// lfm3WriteObject renders one JSON object from dec (which has consumed the
// opening brace), preserving key order except that a schema object's
// "type" moves to the front.
func lfm3WriteObject(dec *json.Decoder, sb *strings.Builder) error {
	type kv struct {
		key   string
		value string
	}
	var items []kv
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := kt.(string)
		var val strings.Builder
		vt, err := dec.Token()
		if err != nil {
			return err
		}
		if err := lfm3WriteValue(dec, &val, vt); err != nil {
			return err
		}
		items = append(items, kv{key: key, value: val.String()})
	}
	if _, err := dec.Token(); err != nil { // closing }
		return err
	}
	keys := make([]string, len(items))
	for i, it := range items {
		keys[i] = it.key
	}
	_, isSchema := lfm3IsSchemaObject(keys)
	if isSchema {
		for i, it := range items {
			if it.key == "type" && i > 0 {
				copy(items[1:i+1], items[0:i])
				items[0] = it
				break
			}
		}
	}
	sb.WriteByte('{')
	for i, it := range items {
		if i > 0 {
			sb.WriteString(", ")
		}
		kb, _ := json.Marshal(it.key)
		sb.Write(kb)
		sb.WriteString(": ")
		sb.WriteString(it.value)
	}
	sb.WriteByte('}')
	return nil
}

func lfm3WriteValue(dec *json.Decoder, sb *strings.Builder, tok json.Token) error {
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			return lfm3WriteObject(dec, sb)
		case '[':
			sb.WriteByte('[')
			first := true
			for dec.More() {
				if !first {
					sb.WriteString(", ")
				}
				first = false
				vt, err := dec.Token()
				if err != nil {
					return err
				}
				if err := lfm3WriteValue(dec, sb, vt); err != nil {
					return err
				}
			}
			if _, err := dec.Token(); err != nil { // closing ]
				return err
			}
			sb.WriteByte(']')
		}
	case string:
		b, _ := json.Marshal(t)
		sb.Write(b)
	case json.Number:
		sb.WriteString(t.String())
	case bool:
		if t {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	case nil:
		sb.WriteString("null")
	}
	return nil
}

// lfm3AppendToolDeclarations adds the <tools> block to the first system
// message (separated by a blank line, as the template does), or opens a
// system turn when the conversation has none.
func lfm3AppendToolDeclarations(msgs []llm.ChatMessage, tools []api.Tool) []llm.ChatMessage {
	decl := lfm3ToolDeclarations(tools)
	if decl == "" {
		return msgs
	}
	for i := range msgs {
		if msgs[i].Role == "system" {
			msgs[i].Content += "\n\n" + decl
			return msgs
		}
	}
	return append([]llm.ChatMessage{{Role: "system", Content: decl}}, msgs...)
}

// lfm3TestReferenceDecl is the tools block the HF chat template renders for
// the weather tool used in the tests (transformers apply_chat_template).
const lfm3TestReferenceDecl = `<tools>
{"name": "get_weather", "description": "Get the current weather for a city.", "parameters": {"type": "object", "properties": {"city": {"type": "string"}, "unit": {"type": "string", "enum": ["c", "f"]}}, "required": ["city", "unit"]}}
</tools>`
