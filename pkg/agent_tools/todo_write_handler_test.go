package tools

import (
	"context"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/events"
)

// TestTodoWriteHandler_NonObjectElementsNoPanic ensures Execute does not panic
// when the LLM passes a todos array containing non-object elements (e.g. plain
// strings). Regression test for a production panic at todo_write_handler.go:68
// where an unchecked type assertion `todoRaw.(map[string]interface{})` crashed.
func TestTodoWriteHandler_NonObjectElementsNoPanic(t *testing.T) {
	h := &todoWriteHandler{}

	// A string element where an object is expected. Must not panic.
	args := map[string]any{
		"todos": []interface{}{
			"not a todo object",
		},
	}

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Execute panicked on non-object todos element: %v", r)
		}
	}()

	result, err := h.Execute(context.Background(), ToolEnv{}, args)
	// No panic is the primary assertion. The handler should gracefully skip
	// the invalid element and return an empty result (or an error — either is
	// acceptable as long as it doesn't crash the agent process).
	_ = result
	_ = err
}

// TestTodoWriteHandler_NonArrayTodosNoPanic ensures Execute does not panic
// when the LLM passes a non-array value for the todos parameter.
func TestTodoWriteHandler_NonArrayTodosNoPanic(t *testing.T) {
	h := &todoWriteHandler{}

	args := map[string]any{
		"todos": "not an array",
	}

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Execute panicked on non-array todos: %v", r)
		}
	}()

	_, err := h.Execute(context.Background(), ToolEnv{}, args)
	if err == nil {
		t.Error("expected error for non-array todos, got nil")
	}
}

// TestTodoWriteHandler_MixedValidAndInvalidElements ensures valid todos are
// still processed when invalid elements are mixed in.
func TestTodoWriteHandler_MixedValidAndInvalidElements(t *testing.T) {
	h := &todoWriteHandler{}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{
				"content": "valid task",
				"status":  "pending",
			},
			"invalid string element",
			map[string]interface{}{
				"content": "another valid task",
				"status":  "in_progress",
			},
		},
	}

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Execute panicked on mixed elements: %v", r)
		}
	}()

	result, err := h.Execute(context.Background(), ToolEnv{}, args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The result should mention 2 todos (the invalid one was skipped).
	if result.Output == "" {
		t.Error("expected non-empty output for mixed valid/invalid todos")
	}
}

// TestTodoWriteHandler_Scope pins the seed-path extraction of the optional plan
// scope ID: Execute reads the "scope" field off each todo item
// and carries it onto the TodoItem it writes, so the live dispatch path
// (todo_write via the seed registry) preserves the plan link. A todo with no
// scope key yields an empty Scope (unlinked).
func TestTodoWriteHandler_Scope(t *testing.T) {
	h := &todoWriteHandler{}
	mgr := NewTodoManager()
	env := ToolEnv{TodoManager: mgr}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{
				"content": "Implement login",
				"status":  "in_progress",
				"scope":   "s1",
			},
			map[string]interface{}{
				"content": "Build session UI",
				"status":  "pending",
			},
		},
	}

	_, err := h.Execute(context.Background(), env, args)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	todos := mgr.Read()
	if len(todos) != 2 {
		t.Fatalf("expected 2 todos in the manager, got %d", len(todos))
	}
	if todos[0].Scope != "s1" {
		t.Errorf("todo[0].Scope = %q, want %q (the plan scope id)", todos[0].Scope, "s1")
	}
	if todos[1].Scope != "" {
		t.Errorf("todo[1].Scope = %q, want empty (no scope provided)", todos[1].Scope)
	}
}

// TestTodoWriteHandler_PublishesTodoUpdateEvent pins the production contract:
// executing todo_write surfaces a todo_update event through the agent's
// PublishEvent hook, so the WebUI panel and the ACP plan update both see the
// list. A standalone env (no PublishEvent) must not fail the write.
func TestTodoWriteHandler_PublishesTodoUpdateEvent(t *testing.T) {
	h := &todoWriteHandler{}
	mgr := NewTodoManager()

	var published []map[string]interface{}
	env := ToolEnv{
		TodoManager: mgr,
		ToolFuncs: &ToolFuncSet{
			PublishEvent: func(eventType string, data map[string]any) {
				if eventType != events.EventTypeTodoUpdate {
					return
				}
				raw, _ := data["todos"].([]map[string]interface{})
				published = append(published, raw...)
			},
		},
	}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{"content": "write tests", "status": "in_progress", "priority": "high", "scope": "s1", "activeForm": "Writing tests"},
			map[string]interface{}{"content": "verify", "status": "pending"},
		},
	}

	if _, err := h.Execute(context.Background(), env, args); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if len(published) != 2 {
		t.Fatalf("expected 2 published todo entries, got %d", len(published))
	}
	first := published[0]
	if first["content"] != "write tests" || first["status"] != "in_progress" || first["priority"] != "high" {
		t.Errorf("published entry 0 = %v, want write tests / in_progress / high", first)
	}
	if first["activeForm"] != "Writing tests" || first["scope"] != "s1" {
		t.Errorf("published entry 0 = %v, want activeForm/scope carried", first)
	}
	if published[1]["content"] != "verify" || published[1]["status"] != "pending" {
		t.Errorf("published entry 1 = %v, want verify / pending", published[1])
	}
}

// TestTodoWriteHandler_NilPublishEventNoPanic pins that a standalone env
// (no PublishEvent hook) does not fail the write.
func TestTodoWriteHandler_NilPublishEventNoPanic(t *testing.T) {
	h := &todoWriteHandler{}
	mgr := NewTodoManager()
	env := ToolEnv{TodoManager: mgr}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{"content": "task", "status": "pending"},
		},
	}
	if _, err := h.Execute(context.Background(), env, args); err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

// TestTodoWriteHandler_ObservesScopeMilestones pins the hook: executing
// todo_write with a scope-carrying todo drives the agent's milestone
// tracker through ObserveScopeMilestones with the pre-write snapshot and the
// new list, so progress_milestone events fire in the seed path too (the
// legacy handleTodoWrite is the only other caller).
func TestTodoWriteHandler_ObservesScopeMilestones(t *testing.T) {
	h := &todoWriteHandler{}
	mgr := NewTodoManager()
	mgr.Write([]TodoItem{{ID: "todo_1", Content: "old", Status: "pending", Scope: "s1"}})

	var gotPrev, gotNext []TodoItem
	env := ToolEnv{
		TodoManager: mgr,
		ToolFuncs: &ToolFuncSet{
			ObserveScopeMilestones: func(prev, next []TodoItem) {
				gotPrev, gotNext = prev, next
			},
		},
	}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{"content": "Implement login", "status": "in_progress", "scope": "s1"},
		},
	}

	if _, err := h.Execute(context.Background(), env, args); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if len(gotPrev) != 1 || gotPrev[0].Scope != "s1" || gotPrev[0].Content != "old" {
		t.Errorf("prev = %v, want the pre-write snapshot (1 todo, scope s1)", gotPrev)
	}
	if len(gotNext) != 1 || gotNext[0].Scope != "s1" || gotNext[0].Status != "in_progress" {
		t.Errorf("next = %v, want the written snapshot (1 todo, scope s1, in_progress)", gotNext)
	}
}

// TestTodoWriteHandler_NoMilestoneHookNoPanic pins that an env without the
// milestone hook (standalone) still writes.
func TestTodoWriteHandler_NoMilestoneHookNoPanic(t *testing.T) {
	h := &todoWriteHandler{}
	mgr := NewTodoManager()
	env := ToolEnv{TodoManager: mgr}

	args := map[string]any{
		"todos": []interface{}{
			map[string]interface{}{"content": "task", "status": "pending", "scope": "s1"},
		},
	}
	if _, err := h.Execute(context.Background(), env, args); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := mgr.Read(); len(got) != 1 {
		t.Errorf("manager has %d todos, want 1", len(got))
	}
}
