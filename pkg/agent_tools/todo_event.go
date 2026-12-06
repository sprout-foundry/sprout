// Package tools: todo-update event publication for the todo_write handler.
//
// The legacy CLI path published a todo_update event through
// Agent.PublishTodoUpdate so the WebUI panel and the ACP plan update both
// surface the list. The interface-based handler must publish the same event
// so the seed registry path emits it too — this helper is the single
// choke point for that, and the handler passes its already-parsed items
// directly (no re-read of the manager, so an empty scope list still
// publishes an explicit "cleared" event).
package tools

import (
	"github.com/sprout-foundry/sprout/pkg/events"
)

// publishTodoUpdate publishes a todo_update event for the given list.
// An empty list publishes an empty todos payload (a no-op to the ACP
// mapping, but still a truthful "list cleared" signal for UI consumers).
// A missing PublishEvent func means no agent is wired — publish nothing.
func publishTodoUpdate(env ToolEnv, todos []TodoItem) {
	funcs := env.ResolveToolFuncs()
	if funcs == nil || funcs.PublishEvent == nil {
		return
	}
	converted := make([]map[string]interface{}, 0, len(todos))
	for _, item := range todos {
		entry := map[string]interface{}{
			"id":      item.ID,
			"content": item.Content,
			"status":  item.Status,
		}
		if item.ActiveForm != "" {
			entry["activeForm"] = item.ActiveForm
		}
		if item.Priority != "" {
			entry["priority"] = item.Priority
		}
		if item.Scope != "" {
			entry["scope"] = item.Scope
		}
		converted = append(converted, entry)
	}
	funcs.PublishEvent(events.EventTypeTodoUpdate, events.TodoUpdateEvent(converted))
}
