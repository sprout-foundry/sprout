package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

type todoReadHandler struct{}

func (h *todoReadHandler) Name() string { return "todo_read" }

func (h *todoReadHandler) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        "todo_read",
		Description: "Read the current to-do list for the session.",
		Required:    []string{},
		Parameters:  []ParameterDef{},
	}
}

func (h *todoReadHandler) Validate(args map[string]any) error {
	if args == nil || len(args) == 0 {
		return agenterrors.NewValidation("arguments must not be nil or empty", nil)
	}
	return nil
}

func (h *todoReadHandler) Execute(ctx context.Context, env ToolEnv, args map[string]any) (ToolResult, error) {

	// Read the conversation-scoped manager when one is wired, falling back
	// to the process-default scope. The legacy TodoRead() helper reads
	// only the default scope and would silently report an empty list in a
	// chat whose todos live elsewhere.
	mgr := env.TodoManager
	if mgr == nil {
		mgr = ManagerForChat("")
	}
	todos := mgr.Read()
	if len(todos) == 0 {
		return ToolResult{Output: "No todos"}, nil
	}

	// Status can be empty for items restored by a non-coercing write path,
	// so never slice the raw string before checking it.
	statusInitial := func(status string) string {
		if status == "in_progress" {
			status = "active"
		}
		if status == "" {
			return "?"
		}
		return status[:1]
	}

	var sb strings.Builder
	for _, todo := range todos {
		fmt.Fprintf(&sb, "- [%s] %s\n", statusInitial(todo.Status), todo.Content)
	}
	return ToolResult{Output: sb.String()}, nil
}

func (h *todoReadHandler) Aliases() []string      { return []string{"TodoRead"} }
func (h *todoReadHandler) Timeout() time.Duration { return 0 }
func (h *todoReadHandler) MaxResultSize() int     { return 0 }
func (h *todoReadHandler) SafeForParallel() bool  { return false }
func (h *todoReadHandler) Interactive() bool      { return false }
