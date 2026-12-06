package acp

import (
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// updateUserMessageChunk is the ACP discriminator for replaying a user message.
const updateUserMessageChunk = "user_message_chunk"

// replayUpdateFor renders one persisted conversation message as a
// session/update notification, or nil when the message carries no
// client-visible content. Tool results are filtered out deliberately: they are
// the agent's internal state, not history the client should render.
// Reasoning and text are emitted as separate chunks, in the order the client
// would have seen them live.
func replayUpdateFor(msg api.Message) []map[string]any {
	switch msg.Role {
	case "user":
		if msg.Content == "" {
			return nil
		}
		return []map[string]any{{
			"sessionUpdate": updateUserMessageChunk,
			"content":       map[string]any{"type": "text", "text": msg.Content},
		}}
	case "assistant":
		updates := make([]map[string]any, 0, 4)
		if msg.ReasoningContent != "" {
			updates = append(updates, map[string]any{
				"sessionUpdate": updateAgentThoughtChunk,
				"content":       map[string]any{"type": "thought", "text": msg.ReasoningContent},
			})
		}
		if msg.Content != "" {
			updates = append(updates, map[string]any{
				"sessionUpdate": updateAgentMessageChunk,
				"content":       map[string]any{"type": "text", "text": msg.Content},
			})
		}
		for _, call := range msg.ToolCalls {
			updates = append(updates, map[string]any{
				"sessionUpdate": updateToolCall,
				"toolCallId":    call.ID,
				"title":         toolCallTitle(call),
				"kind":          toolKind(call.Function.Name),
				"status":        "completed",
				"rawInput":      rawInputField(call.Function.Arguments),
			})
		}
		return updates
	default:
		// Unknown roles, tool results: nothing to replay.
		return nil
	}
}

// replayUpdatesFor maps a persisted transcript to the notifications to emit.
// Tool-call-bearing assistant messages yield the reasoning/text chunk(s) plus
// one tool_call per call; the call is answered with status "completed" since
// the turn already finished.
func replayUpdatesFor(msgs []api.Message) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, msg := range msgs {
		if u := replayUpdateFor(msg); u != nil {
			out = append(out, u...)
		}
	}
	return out
}

// toolCallTitle picks the display title for a replayed tool call: the tool
// name when there is no display name to carry.
func toolCallTitle(call api.ToolCall) string {
	if call.Function.Name == "" {
		return "tool"
	}
	return call.Function.Name
}
