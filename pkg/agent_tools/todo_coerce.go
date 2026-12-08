package tools

import (
	"encoding/json"
	"fmt"
	"strings"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

// Coerced-todo helpers shared by the interface-based todo_write handler and
// the legacy handleTodoWrite path. They tolerate the malformed inputs small
// models produce: alternative top-level keys, alternative item field names,
// status/priority casing and punctuation, bare-string items, and
// JSON-stringified "todos" arrays. An item that cannot be coerced (missing
// content, missing/invalid status, non-object/non-string element) is an
// error — the caller decides whether to abort the write or skip the item.

// statusNormalizationMap maps canonical lookup keys to canonical status
// values. Keys are produced by normalizeKey: lower-cased, non-alphanumeric
// bytes stripped. So "in-progress", "inProgress", "In Progress", and
// "in_progress" all collapse to the same key "inprogress".
var statusNormalizationMap = map[string]string{
	// → pending
	"todo":       "pending",
	"notstarted": "pending",
	"new":        "pending",
	"pending":    "pending",
	// → in_progress
	"inprogress":  "in_progress",
	"started":     "in_progress",
	"active":      "in_progress",
	"doing":       "in_progress",
	"in progress": "in_progress",
	// → completed
	"done":      "completed",
	"complete":  "completed",
	"completed": "completed",
	"finished":  "completed",
	// → cancelled
	"cancelled": "cancelled",
	"canceled":  "cancelled",
	"skipped":   "cancelled",
	"cancel":    "cancelled",
}

// priorityNormalizationMap maps canonical lookup keys to canonical priority
// values. Same key normalization as statusNormalizationMap.
var priorityNormalizationMap = map[string]string{
	"high":    "high",
	"hi":      "high",
	"medium":  "medium",
	"med":     "medium",
	"normal":  "medium",
	"default": "medium",
	"low":     "low",
	"lo":      "low",
}

// todoTopLevelAlternatives is the handler-level fallback for the schema's
// parameter alternatives on "todos". Seed core's resolveAlternativeNames
// already remaps these at parse time, but keeping the list here means the
// handler is self-contained if it's ever called directly (tests, alternative
// dispatchers).
var todoTopLevelAlternatives = []string{"tasks", "items", "task_list", "todo_list"}

// normalizeStatus converts common status variants to canonical values.
// Returns the original string unchanged if no normalization applies.
func normalizeStatus(status string) string {
	if status == "" {
		return status
	}
	if canonical, ok := statusNormalizationMap[normalizeKey(status)]; ok {
		return canonical
	}
	return status
}

// normalizePriority converts common priority variants to canonical values.
// Returns empty string if input is empty; returns the original string
// unchanged if no normalization applies (IsValidPriority will reject
// non-canonical values downstream, which is the desired behavior — we
// don't want to silently coerce unknown priorities).
func normalizePriority(priority string) string {
	if priority == "" {
		return ""
	}
	if canonical, ok := priorityNormalizationMap[normalizeKey(priority)]; ok {
		return canonical
	}
	return priority
}

// normalizeKey produces a canonical lookup key from a free-form status or
// priority string: lower-cased with all non-alphanumeric bytes stripped.
// "in-progress" → "inprogress", "In Progress" → "inprogress",
// "inProgress" → "inprogress". Used so the normalization tables tolerate
// common punctuation and casing variations without enumerating every form.
func normalizeKey(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		case r >= '0' && r <= '9':
			return r
		default:
			return -1
		}
	}, s)
}

// extractStringField extracts a string field from a map, trying the primary
// key first, then each alternative key. Returns empty string if not found
// or if the value is nil. Non-string values (numbers, bools) are stringified
// via fmt — nil is explicitly treated as absent so {"content": null} does
// not become the literal "<nil>".
func extractStringField(m map[string]interface{}, primary string, alternatives ...string) string {
	lookup := func(v interface{}) string {
		if v == nil {
			return ""
		}
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	if v, ok := m[primary]; ok {
		if s := lookup(v); s != "" {
			return s
		}
	}
	for _, alt := range alternatives {
		if v, ok := m[alt]; ok {
			if s := lookup(v); s != "" {
				return s
			}
		}
	}
	return ""
}

// RawTodosFromArgs extracts the raw todos array from tool args, handling
// alternative top-level keys and JSON-stringified arrays. Returns the
// elements (each an item object or a bare string). Returns an error if the
// array is missing or not an array — the item-level validation happens in
// CoerceTodoItem.
func RawTodosFromArgs(args map[string]interface{}) ([]interface{}, error) {
	todosRaw, ok := args["todos"]
	if !ok {
		// Fallback to alternative top-level keys. Seed core's
		// resolveAlternativeNames already remaps these at parse time, so
		// this branch only fires for direct (non-seed) callers — tests,
		// alternative dispatchers.
		for _, key := range todoTopLevelAlternatives {
			if v, altOk := args[key]; altOk {
				todosRaw = v
				ok = true
				break
			}
		}
	}
	if !ok {
		return nil, agenterrors.NewInvalidInputError("missing todos argument (expected key \"todos\", array of {content, status, ...})", nil)
	}

	// If the value is a string, attempt to JSON-decode it (some models
	// double-encode the array). Only fall back to the type error if the
	// string is genuinely not a JSON array — that preserves the original
	// "todos must be an array" error for malformed inputs that the LLM
	// can learn from.
	if s, isString := todosRaw.(string); isString {
		var decoded []interface{}
		if err := json.Unmarshal([]byte(s), &decoded); err == nil {
			todosRaw = decoded
		}
	}

	todosSlice, ok := todosRaw.([]interface{})
	if !ok {
		return nil, agenterrors.NewInvalidInputError("todos must be an array", nil)
	}
	return todosSlice, nil
}

// CoerceTodoItem converts a single todo entry (map or bare string) into a TodoItem.
func CoerceTodoItem(raw interface{}) (TodoItem, error) {
	var todo TodoItem

	// Bare-string item: treat the whole string as content with pending status
	if s, ok := raw.(string); ok {
		return TodoItem{
			Content: s,
			Status:  "pending",
		}, nil
	}

	todoMap, ok := raw.(map[string]interface{})
	if !ok {
		return todo, agenterrors.NewInvalidInputError("each todo must be an object or string", nil)
	}

	// Extract content with fallbacks
	todo.Content = extractStringField(todoMap, "content", "text", "title", "description", "task", "name")
	if todo.Content == "" {
		return todo, agenterrors.NewInvalidInputError("each todo requires content", nil)
	}

	// Extract status with fallbacks and normalization
	status := extractStringField(todoMap, "status", "state", "STATUS", "Status")
	if status != "" {
		status = normalizeStatus(status)
	}
	if status == "" {
		return todo, agenterrors.NewInvalidInputError("each todo requires status", nil)
	}
	// Validate normalized status
	if !IsValidStatus(status) {
		return todo, agenterrors.NewInvalidInputError(
			fmt.Sprintf("todo %q: %s", todo.Content, FormatTodoStatusError(status)), nil)
	}
	todo.Status = status

	// Extract priority with fallbacks and normalization
	priority := extractStringField(todoMap, "priority", "Priority")
	if priority != "" {
		priority = normalizePriority(priority)
	}
	// Validate priority (empty is allowed)
	if !IsValidPriority(priority) {
		return todo, agenterrors.NewInvalidInputError(
			fmt.Sprintf("todo %q: %s", todo.Content, FormatTodoPriorityError(priority)), nil)
	}
	todo.Priority = priority

	// Extract id with fallbacks
	id := extractStringField(todoMap, "id", "task_id")
	if id != "" {
		todo.ID = NormalizeTodoID(id)
	}

	// Extract activeForm with fallbacks
	todo.ActiveForm = extractStringField(todoMap, "activeForm", "active_form")

	// Extract scope (plan scope item ID). It is optional and
	// free-form: a todo's scope links it to a scope entry in .sprout/plan.json
	// so progress maps back to the plan and survives across sessions. No
	// normalization and no required check — an empty scope means the todo is
	// not linked to any plan scope.
	todo.Scope = extractStringField(todoMap, "scope", "scopeId", "scope_id", "planScope", "plan_scope")

	return todo, nil
}

// CoerceTodosFromArgs extracts and normalizes the todos array from tool args.
// Returns an error naming the first malformed item — the caller can either
// fail the write (the legacy handleTodoWrite) or skip the item (the
// interface-based todo_write handler).
func CoerceTodosFromArgs(args map[string]interface{}) ([]TodoItem, error) {
	todosSlice, err := RawTodosFromArgs(args)
	if err != nil {
		return nil, err
	}

	todos := make([]TodoItem, 0, len(todosSlice))
	for _, raw := range todosSlice {
		todo, err := CoerceTodoItem(raw)
		if err != nil {
			return nil, err
		}
		todos = append(todos, todo)
	}
	return todos, nil
}
