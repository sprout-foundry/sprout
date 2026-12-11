package agent

import (
	"context"
	"fmt"
	"os"
	"strings"

	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
)

// Tool handler implementations for todo and build validation operations

// The coercion surface (alternative top-level keys, alternative item field
// names, status/priority normalization, bare-string items, JSON-stringified
// arrays) lives in pkg/agent_tools/todo_coerce.go and is shared with the
// interface-based todo_write handler. The thin wrappers below keep the
// legacy handleTodoWrite path — and its tests — compiling against the same
// helpers.
func coerceTodoItem(raw interface{}) (tools.TodoItem, error) {
	return tools.CoerceTodoItem(raw)
}

func coerceTodosFromArgs(args map[string]interface{}) ([]tools.TodoItem, error) {
	return tools.CoerceTodosFromArgs(args)
}

// handleTodoWrite creates and manages a structured task list.
// Accepts malformed inputs from models that don't follow the schema exactly,
// including alternative parameter names, alternative field names, status/priority
// normalization, and bare-string items. See coerceTodosFromArgs and
// coerceTodoItem for the full coercion surface.
func handleTodoWrite(ctx context.Context, a *Agent, args map[string]interface{}) (string, error) {
	// Coerce the todos array from args (handles alternative keys, JSON strings, etc.)
	todos, err := coerceTodosFromArgs(args)
	if err != nil {
		return "", err
	}

	a.Logger().Debug("TodoWrite: processing %d todos\n", len(todos))
	prev := a.GetTodoManager().Read()
	result := a.GetTodoManager().Write(todos)
	// Emit progress_milestone for plan scope
	// items that just started or finished with this write.
	a.observeScopeMilestones(prev, todos)
	a.Logger().Debug("TodoWrite result: %s\n", result)

	// CLI rendering: when there's no active browser and stdin is a TTY,
	// surface a bar-wrapped progress block on stdout. The webui path
	// renders the same data via the todo_update event.
	if !a.HasActiveWebUIClients() && !isNonInteractive() {
		tools.RenderTodosForCLI(os.Stdout, todos)
	}

	return result, nil
}

func handleTodoRead(ctx context.Context, a *Agent, args map[string]interface{}) (string, error) {
	a.Logger().Debug("TodoRead: returning current todo list\n")
	todos := a.GetTodoManager().Read()
	if len(todos) == 0 {
		return "No todos", nil
	}

	var result strings.Builder
	for _, todo := range todos {
		status := todo.Status
		if status == "in_progress" {
			status = "active"
		}
		if status == "" {
			status = "?"
		} else {
			status = status[:1]
		}
		fmt.Fprintf(&result, "- [%s] %s\n", status, todo.Content)
	}
	return result.String(), nil
}
