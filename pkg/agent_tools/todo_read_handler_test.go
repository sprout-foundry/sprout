package tools

import (
	"context"
	"strings"
	"testing"
)

// Regression: todo_read panicked (status[:1]) when an item in the manager
// carried an empty Status — e.g. restored by a write path that skipped
// coercion. Execute must never panic and must render a safe marker.
func TestTodoReadHandler_EmptyStatusNoPanic(t *testing.T) {
	h := &todoReadHandler{}
	mgr := NewTodoManager()
	mgr.Write([]TodoItem{
		{ID: "todo_1", Content: "survive a corrupt item", Status: ""},
		{ID: "todo_2", Content: "a healthy item", Status: "pending"},
	})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Execute panicked on empty-status item: %v", r)
		}
	}()

	result, err := h.Execute(context.Background(), ToolEnv{TodoManager: mgr}, map[string]any{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(result.Output, "?") {
		t.Errorf("expected empty-status item to render a safe marker, got: %q", result.Output)
	}
	if !strings.Contains(result.Output, "a healthy item") {
		t.Errorf("healthy item missing from output: %q", result.Output)
	}
}

// Regression: the seed dispatch path (and the interface handler in general)
// never runs Validate(), so Execute itself must coerce. MiniMax-style
// items (alternative field names, "done" status) must land in the manager
// with normalized status — not silently write empty-status items that
// later crash todo_read.
func TestTodoWriteHandler_MinimalStatusCoercedBeforeRead(t *testing.T) {
	w := &todoWriteHandler{}
	r := &todoReadHandler{}
	mgr := NewTodoManager()
	env := ToolEnv{TodoManager: mgr}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{"text": "Implement the feature", "state": "done"},
			"bare string item",
		},
	}

	if _, err := w.Execute(context.Background(), env, args); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	todos := mgr.Read()
	if len(todos) != 2 {
		t.Fatalf("expected 2 todos in the manager, got %d: %v", len(todos), todos)
	}
	for i, todo := range todos {
		if todo.Status == "" {
			t.Errorf("todo[%d] has empty status — would crash todo_read: %+v", i, todo)
		}
	}
	if todos[0].Status != "completed" {
		t.Errorf("todo[0].Status = %q, want %q (normalized from \"done\")", todos[0].Status, "completed")
	}

	// The read handler must not panic on the written list.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("todo_read panicked on the written list: %v", r)
		}
	}()
	if _, err := r.Execute(context.Background(), env, map[string]any{}); err != nil {
		t.Fatalf("todo_read Execute: %v", err)
	}
}

// A malformed item must be skipped (not written, not panicked on) and must
// not hide healthy siblings. The write stays nil-error so the model still
// sees a confirmation for the todos that did land.
func TestTodoWriteHandler_MalformedItemSkipped(t *testing.T) {
	w := &todoWriteHandler{}
	mgr := NewTodoManager()
	env := ToolEnv{TodoManager: mgr}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{"content": "healthy", "status": "pending"},
			map[string]interface{}{"status": "pending"}, // no content
			"bare string item",
		},
	}

	result, err := w.Execute(context.Background(), env, args)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	todos := mgr.Read()
	if len(todos) != 2 {
		t.Fatalf("expected 2 todos in the manager, got %d: %v", len(todos), todos)
	}
	for _, todo := range todos {
		if todo.Status == "" {
			t.Errorf("todo has empty status — would crash todo_read: %+v", todo)
		}
	}
	if !strings.Contains(result.Output, "Skipped") {
		t.Errorf("expected skip note in output, got: %q", result.Output)
	}
}

// Every item malformed: fail the write loudly instead of clearing the list.
func TestTodoWriteHandler_AllItemsMalformedFailsWrite(t *testing.T) {
	w := &todoWriteHandler{}
	mgr := NewTodoManager()
	mgr.Write([]TodoItem{{ID: "todo_1", Content: "keep me", Status: "pending"}})
	env := ToolEnv{TodoManager: mgr}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{"status": "pending"},    // no content
			map[string]interface{}{"content": "no status"}, // no status
		},
	}

	if _, err := w.Execute(context.Background(), env, args); err == nil {
		t.Fatal("expected error when every item is malformed, got nil")
	}
	if got := mgr.Read(); len(got) != 1 || got[0].Content != "keep me" {
		t.Errorf("pre-existing list was clobbered: %v", got)
	}
}

// Direct seed-path regression: an LLM tool call with no arguments must not
// crash the read handler (the original crash was inside Execute, which runs
// without Validate in the seed registry path).
func TestTodoReadHandler_EmptyArgs(t *testing.T) {
	h := &todoReadHandler{}
	mgr := NewTodoManager()
	mgr.Write([]TodoItem{{ID: "todo_1", Content: "task", Status: "active"}})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Execute panicked on empty args: %v", r)
		}
	}()

	result, err := h.Execute(context.Background(), ToolEnv{TodoManager: mgr}, map[string]any{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Output == "" {
		t.Error("expected non-empty output")
	}
}
