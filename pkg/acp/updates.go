package acp

import (
	"encoding/json"

	"github.com/sprout-foundry/sprout/pkg/events"
)

// ACP sessionUpdate discriminators produced by this agent. `diff`, `plan`
// and `status` are extensions of the ACP v1 stable set (no top-level variant
// carries them in v1 stable); clients that do not know them must ignore the
// notification. They are emitted because the roadmap (SP-176) asks for diffs
// and plan/status lifecycle updates; see docs/ACP.md.
const (
	updateAgentMessageChunk = "agent_message_chunk"
	updateAgentThoughtChunk = "agent_thought_chunk"
	updateToolCall          = "tool_call"
	updateToolCallUpdate    = "tool_call_update"
	updateDiff              = "diff"
	updatePlan              = "plan"
	updateStatus            = "status"
)

// acpToolKinds maps sprout tool names onto the ACP ToolKind enum. The enum is
// coarse, so unmapped tools report "other" rather than leak internal names.
var acpToolKinds = map[string]string{
	// read
	"read_file": "read", "file_read": "read", "file_read_tool": "read",
	// search
	"search": "search", "search_files": "search", "grep": "search",
	"glob": "search", "find_files": "search", "list_files": "search",
	"view_history": "search", "todo_read": "search",
	// edit
	"write_file": "edit", "edit_file": "edit", "create_file": "edit",
	"file_write": "edit", "file_edit": "edit",
	"write_structured_file": "edit", "patch_structured_file": "edit",
	// delete
	"delete_file": "delete", "file_delete": "delete", "rollback_changes": "delete",
	// move
	"move_file": "move", "rename_file": "move", "file_move": "move",
	// execute
	"shell_command": "execute", "git": "execute",
	// think
	"think": "think", "reasoning": "think",
	// fetch
	"fetch_url": "fetch", "web_search": "fetch", "web_fetch": "fetch",
	"browse_url": "fetch",
}

// toolKind maps a sprout tool name onto the ACP ToolKind enum ("other" for
// anything unmapped).
func toolKind(toolName string) string {
	if kind, ok := acpToolKinds[toolName]; ok {
		return kind
	}
	return "other"
}

// rawInputField parses a tool's arguments string into the rawInput field. The
// ACP object is `any`; a JSON object is the most faithful rendering, but a
// non-JSON or truncated payload is kept verbatim rather than dropped.
func rawInputField(arguments string) any {
	if arguments == "" {
		return nil
	}
	var parsed any
	if err := json.Unmarshal([]byte(arguments), &parsed); err != nil {
		return arguments
	}
	if _, isMap := parsed.(map[string]any); !isMap {
		// Valid JSON but not an object; keep the object-or-string choice for
		// the client rather than wrapping a scalar in an arbitrary shape.
		return arguments
	}
	return parsed
}

// MapEvent translates one agent event into an ACP update object. ok is false
// for events ACP has no representation for; those are not forwarded.
//
// sessionID is part of the signature because a mapping may one day depend on
// the session; the notification envelope, not the update body, carries it.
func MapEvent(sessionID string, ev events.UIEvent) (map[string]any, bool) {
	_ = sessionID
	data, _ := ev.Data.(map[string]interface{})

	switch ev.Type {
	case events.EventTypeStreamChunk:
		chunk, ok := data["chunk"].(string)
		if !ok {
			return nil, false
		}
		if contentType, _ := data["content_type"].(string); contentType == "reasoning" {
			return map[string]any{
				"sessionUpdate": updateAgentThoughtChunk,
				"content":       map[string]any{"type": "thought", "text": chunk},
			}, true
		}
		return map[string]any{
			"sessionUpdate": updateAgentMessageChunk,
			"content":       map[string]any{"type": "text", "text": chunk},
		}, true

	case events.EventTypeToolStart:
		toolCallID, _ := data["tool_call_id"].(string)
		if toolCallID == "" {
			// Without an id the matching tool_call_update cannot be correlated.
			return nil, false
		}
		toolName, _ := data["tool_name"].(string)
		title, _ := data["display_name"].(string)
		if title == "" {
			title = toolName
		}
		arguments, _ := data["arguments"].(string)
		return map[string]any{
			"sessionUpdate": updateToolCall,
			"toolCallId":    toolCallID,
			"title":         title,
			"kind":          toolKind(toolName),
			"status":        "in_progress",
			"rawInput":      rawInputField(arguments),
		}, true

	case events.EventTypeFileChanged:
		// file_changed carries only the path, action and byte length — the
		// content is deliberately stripped from the event, so the update
		// reports the change as a path-level diff, not a patch.
		filePath, _ := data["file_path"].(string)
		if filePath == "" {
			return nil, false
		}
		action, _ := data["action"].(string)
		update := map[string]any{
			"sessionUpdate": updateDiff,
			"path":          filePath,
		}
		if action != "" {
			update["action"] = action
		}
		if size, ok := data["size"].(int); ok {
			update["size"] = size
		}
		if ts, _ := data["ts"].(string); ts != "" {
			update["ts"] = ts
		}
		return update, true

	case events.EventTypeTodoUpdate:
		// todo_update is the plan: each item maps to one plan entry. The
		// ACP plan update replaces the whole list each time (same semantics
		// as the event), so no per-item id is carried.
		raw, _ := data["todos"].([]map[string]interface{})
		entries := make([]map[string]any, 0, len(raw))
		for _, todo := range raw {
			content, _ := todo["content"].(string)
			if content == "" {
				continue
			}
			entry := map[string]any{"content": content}
			status, _ := todo["status"].(string)
			if status == "" {
				status = "pending"
			}
			entry["status"] = status
			priority, _ := todo["priority"].(string)
			if priority == "" {
				priority = "medium"
			}
			entry["priority"] = priority
			entries = append(entries, entry)
		}
		return map[string]any{
			"sessionUpdate": updatePlan,
			"entries":       entries,
		}, true

	case events.EventTypeQueryStarted:
		// Lifecycle: the turn is running. display is the user-facing line;
		// query is the raw one. Prefer display when present.
		display, _ := data["display"].(string)
		if display == "" {
			display, _ = data["query"].(string)
		}
		update := map[string]any{
			"sessionUpdate": updateStatus,
			"state":         "running",
		}
		if display != "" {
			update["display"] = display
		}
		if provider, _ := data["provider"].(string); provider != "" {
			update["provider"] = provider
		}
		if model, _ := data["model"].(string); model != "" {
			update["model"] = model
		}
		return update, true

	case events.EventTypeQueryCompleted:
		// Lifecycle: the turn is over. The event carries the termination
		// reason under "status" (set by finalizeConversationPostHooks when
		// the turn terminated for a non-success reason).
		update := map[string]any{
			"sessionUpdate": updateStatus,
			"state":         "completed",
		}
		if reason, _ := data["status"].(string); reason != "" {
			update["status"] = reason
		}
		if tokens, ok := data["tokens_used"].(int); ok {
			update["tokensUsed"] = tokens
		}
		if cost, ok := data["cost"].(float64); ok && cost > 0 {
			update["cost"] = cost
		}
		var durationMs int
		switch v := data["duration_ms"].(type) {
		case int64:
			durationMs = int(v)
		case int:
			durationMs = v
		}
		if durationMs > 0 {
			update["durationMs"] = durationMs
		}
		return update, true

	case events.EventTypeToolEnd:
		toolCallID, _ := data["tool_call_id"].(string)
		if toolCallID == "" {
			return nil, false
		}
		status, _ := data["status"].(string)
		if status == "" {
			status = "completed"
		}
		update := map[string]any{
			"sessionUpdate": updateToolCallUpdate,
			"toolCallId":    toolCallID,
			"status":        status,
		}
		// title is deliberately omitted: it is display metadata for the
		// original tool_call, and overwriting it with the bare tool name on
		// the update regresses clients that render it.
		// ToolEndEvent omits result when the tool produced none and carries the
		// failure text under "error".
		if out, _ := data["result"].(string); out != "" {
			update["rawOutput"] = out
		} else if out, _ := data["error"].(string); out != "" {
			update["rawOutput"] = out
		}
		return update, true
	}

	return nil, false
}

// subscriberHandle owns the goroutine that forwards one turn's agent events.
type subscriberHandle struct {
	bus  *events.EventBus
	done chan struct{}
}

// stop unsubscribes the turn's bus subscriber and waits for the forwarder to
// drain and exit. Safe to call once per handle.
func (h *subscriberHandle) stop() {
	if h == nil {
		return
	}
	// Unsubscribe lets the bus worker drain its inbox and close the receive
	// channel; the forwarder then exits on its own.
	h.bus.Unsubscribe("acp")
	<-h.done
}

// startSubscriber subscribes to the turn's bus and forwards every event ACP
// can represent as a session/update notification. Publishing never blocks the
// turn: the publisher drops updates when its buffer is full, which is logged
// and otherwise ignored.
func (s *Server) startSubscriber(sessionID string, bus *events.EventBus) *subscriberHandle {
	ch := bus.Subscribe("acp")
	h := &subscriberHandle{bus: bus, done: make(chan struct{})}
	go func() {
		defer close(h.done)
		for ev := range ch {
			update, ok := MapEvent(sessionID, ev)
			if !ok {
				continue
			}
			if err := s.publishUpdate(sessionID, update); err != nil {
				s.logf("session/update %v for %s: %v", update["sessionUpdate"], sessionID, err)
			}
		}
	}()
	return h
}

// publishUpdate is the sink the turn layer writes through.
func (s *Server) publishUpdate(sessionID string, update map[string]any) error {
	return s.publisher.PublishUpdate(sessionID, update)
}
