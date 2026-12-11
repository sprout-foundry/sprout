package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

type todoWriteHandler struct{}

func (h *todoWriteHandler) Name() string { return "todo_write" }

func (h *todoWriteHandler) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        "todo_write",
		Description: "Create and manage a structured task list for the current coding session.",
		Required:    []string{"todos"},
		Parameters: []ParameterDef{
			{
				Name:        "todos",
				Type:        "array",
				Required:    true,
				Description: "Array of todo items: [{content, status, activeForm?, priority?, id?, scope?}]. `content` is the imperative task description; `activeForm` is the present-continuous phrasing shown in the activity indicator while in_progress (e.g. content \"Implement X\" → activeForm \"Implementing X\"). `priority` is high/medium/low (visual hint only). `scope` is the optional plan scope item ID this todo advances (e.g. \"s1\"); it links the todo to a scope entry in .sprout/plan.json so progress maps back to the plan.",
				Items: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"content":    map[string]any{"type": "string", "description": "Imperative task description"},
						"status":     map[string]any{"type": "string", "enum": []any{"pending", "in_progress", "completed", "cancelled"}, "description": "Todo status"},
						"activeForm": map[string]any{"type": "string", "description": "Present-continuous phrasing shown while in_progress"},
						"priority":   map[string]any{"type": "string", "enum": []any{"high", "medium", "low"}, "description": "Priority (visual hint only)"},
						"id":         map[string]any{"type": "string", "description": "Optional stable ID for the todo"},
						"scope":      map[string]any{"type": "string", "description": "Optional plan scope item ID this todo advances (e.g. \"s1\"); links the todo to a scope entry in .sprout/plan.json so progress maps back to the plan"},
					},
					"required": []any{"content", "status"},
				},
			},
		},
	}
}

func (h *todoWriteHandler) Validate(args map[string]any) error {
	todosRaw, ok := args["todos"]
	if !ok {
		return agenterrors.NewValidation("parameter 'todos' is required", nil)
	}
	todosSlice, ok := todosRaw.([]interface{})
	if !ok {
		return agenterrors.NewValidation("parameter 'todos' must be an array", nil)
	}
	for i, todoRaw := range todosSlice {
		todoMap, ok := todoRaw.(map[string]interface{})
		if !ok {
			return agenterrors.NewValidation(fmt.Sprintf("each todo must be an object, got %T at index %d", todoRaw, i), nil)
		}
		if content, ok := todoMap["content"].(string); ok {
			if content == "" {
				return agenterrors.NewValidation(fmt.Sprintf("todo at index %d requires non-empty 'content'", i), nil)
			}
		} else {
			return agenterrors.NewValidation(fmt.Sprintf("todo at index %d requires 'content' string", i), nil)
		}
		if status, ok := todoMap["status"].(string); ok {
			if !IsValidStatus(status) {
				return agenterrors.NewValidation(fmt.Sprintf("todo at index %d: %s", i, FormatTodoStatusError(status)), nil)
			}
		} else {
			return agenterrors.NewValidation(fmt.Sprintf("todo at index %d requires 'status' string", i), nil)
		}
		if priority, ok := todoMap["priority"].(string); ok {
			if !IsValidPriority(priority) {
				return agenterrors.NewValidation(fmt.Sprintf("todo at index %d: %s", i, FormatTodoPriorityError(priority)), nil)
			}
		}
	}
	return nil
}

func (h *todoWriteHandler) Execute(ctx context.Context, env ToolEnv, args map[string]any) (ToolResult, error) {
	// Coerce like the legacy handler: alternate top-level keys, alternative
	// item field names, status/priority normalization, bare-string items and
	// JSON-stringified arrays all decode to the same items.
	todosSlice, err := RawTodosFromArgs(args)
	if err != nil {
		return ToolResult{}, err
	}

	// Partial acceptance is deliberate: healthy items still land, and the
	// skip note is appended to the result so the model can see what was
	// dropped. Only a fully-malformed write fails — clearing the list over
	// unreportable input is never the right answer.
	todos := make([]TodoItem, 0, len(todosSlice))
	var skipped []string
	for i, raw := range todosSlice {
		todo, err := CoerceTodoItem(raw)
		if err != nil {
			skipped = append(skipped, fmt.Sprintf("[%d] %v", i, err))
			continue
		}
		todos = append(todos, todo)
	}
	if len(todos) == 0 && len(skipped) > 0 {
		return ToolResult{}, agenterrors.NewValidation(fmt.Sprintf("no valid todos: %s", skipped[0]), nil)
	}

	mgr := env.TodoManager
	if mgr == nil {
		mgr = ManagerForChat("")
	}
	prev := mgr.Read()
	result := mgr.Write(todos)
	if len(skipped) > 0 {
		shown := skipped
		if len(shown) > 3 {
			shown = shown[:3]
		}
		result += fmt.Sprintf("\n(Skipped %d malformed todo(s): %s)", len(skipped), strings.Join(shown, "; "))
	}

	// Surface the change over the event bus (WebUI panel, ACP plan
	// update, terminal todo list). Best-effort — the write is the
	// product; the event is a UI nicety.
	publishTodoUpdate(env, todos)

	// Plan scope milestones: emit progress_milestone for plan scope items
	// that just started or finished (the same hook the legacy handler
	// fires). Nil in standalone runs.
	if funcs := env.ResolveToolFuncs(); funcs != nil && funcs.ObserveScopeMilestones != nil {
		funcs.ObserveScopeMilestones(prev, todos)
	}

	if env.IsInteractiveCLI && env.OutputWriter != nil {
		RenderTodosForCLI(env.OutputWriter, todos)
	}

	return ToolResult{Output: result}, nil
}

func (h *todoWriteHandler) Aliases() []string      { return []string{"TodoWrite"} }
func (h *todoWriteHandler) Timeout() time.Duration { return 0 }
func (h *todoWriteHandler) MaxResultSize() int     { return 0 }
func (h *todoWriteHandler) SafeForParallel() bool  { return false }
func (h *todoWriteHandler) Interactive() bool      { return false }
