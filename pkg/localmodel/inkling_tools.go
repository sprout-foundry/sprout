package localmodel

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/sprout-foundry/sinter/llm"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// Inkling 2 emits a turn as <|message_model|>-led segments, each closed by
// <|end_message|>:
//
//	<|message_model|>NAME<|content_invoke_tool_json|>{"name":NAME,"args":{…}}<|end_message|>
//	<|message_model|><|content_text|>prose<|end_message|>
//
// The engine routes the <|content_thinking|> segment to the reasoning trace
// before this runs, so text holds only calls and prose. Calls come first,
// then the final text.
const (
	inklingMessageModel   = "<|message_model|>"
	inklingEndMessage     = "<|end_message|>"
	inklingContentText    = "<|content_text|>"
	inklingInvokeToolJSON = "<|content_invoke_tool_json|>"
)

// inklingToolSpecs converts sprout's tool list to the engine's ToolSpec,
// which the Inkling template serializes into its tool_declare segment.
func inklingToolSpecs(tools []api.Tool) []llm.ToolSpec {
	out := make([]llm.ToolSpec, 0, len(tools))
	for _, t := range tools {
		spec := llm.ToolSpec{
			Type:        t.Type,
			Name:        t.Function.Name,
			Description: t.Function.Description,
		}
		if spec.Type == "" {
			spec.Type = "function"
		}
		if t.Function.Parameters != nil {
			if raw, err := json.Marshal(t.Function.Parameters); err == nil {
				spec.Parameters = raw
			}
		}
		out = append(out, spec)
	}
	return out
}

// parseInklingToolCalls splits a generated Inkling turn into its prose and
// tool calls. A call whose JSON body does not parse is left in the prose so
// the caller sees what the model actually wrote instead of a silently
// dropped call.
func parseInklingToolCalls(text string) (string, []api.ToolCall) {
	var (
		calls   []api.ToolCall
		prose   strings.Builder
		partial []string
	)
	rest := text
	for {
		i := strings.Index(rest, inklingMessageModel)
		if i < 0 {
			break
		}
		rest = rest[i+len(inklingMessageModel):]
		// A segment ends at <|end_message|>, or at the next segment's
		// <|message_model|> header when the model omits the closer (the
		// engine emits EOS once per turn, so back-to-back calls arrive
		// with no end marker between them).
		end := strings.Index(rest, inklingEndMessage)
		if next := strings.Index(rest, inklingMessageModel); next >= 0 && (end < 0 || next < end) {
			end = next
		}
		seg := rest
		if end >= 0 {
			seg = rest[:end]
			if strings.HasPrefix(rest[end:], inklingEndMessage) {
				rest = rest[end+len(inklingEndMessage):]
			} else {
				rest = rest[end:]
			}
		} else {
			rest = ""
		}
		if j := strings.Index(seg, inklingInvokeToolJSON); j >= 0 {
			body := seg[j+len(inklingInvokeToolJSON):]
			if call, ok := parseInklingInvoke(body, len(calls)); ok {
				calls = append(calls, call)
				continue
			}
			partial = append(partial, seg)
			continue
		}
		if k := strings.Index(seg, inklingContentText); k >= 0 {
			seg = seg[k+len(inklingContentText):]
		}
		prose.WriteString(seg)
	}
	if len(calls) == 0 && len(partial) > 0 {
		// Nothing usable: surface the raw turn rather than an empty reply.
		return text, nil
	}
	// When some calls parsed, a partial is a call the output budget cut off
	// mid-JSON. Its special tokens must not reach the user as prose; the
	// agent re-requests whatever the model still needed on the next turn.
	return strings.TrimSpace(prose.String()), calls
}

// parseInklingInvoke decodes an invoke_tool_json body. The template writes
// {"name":…,"args":{…}}; args passes through verbatim when it is a JSON
// object, since that is exactly what api.ToolCall.Function.Arguments carries.
func parseInklingInvoke(body string, idx int) (api.ToolCall, bool) {
	body = strings.TrimSpace(body)
	var v struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil || v.Name == "" {
		return api.ToolCall{}, false
	}
	args := strings.TrimSpace(string(v.Args))
	if args == "" || args == "null" {
		args = "{}"
	}
	return api.ToolCall{
		ID:   fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), idx),
		Type: "function",
		Function: api.ToolCallFunction{
			Name:      v.Name,
			Arguments: args,
		},
	}, true
}
