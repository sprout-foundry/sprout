package acp

import (
	"strings"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/events"
)

func TestMapEvent(t *testing.T) {
	toolStart := events.ToolStartEvent("write_file", "call-1", `{"path":"a.txt"}`, "Write file", "", false, "", 0)
	toolStartNoDisplay := events.ToolStartEvent("read_file", "call-2", `{}`, "", "", false, "", 1)

	cases := []struct {
		name     string
		event    events.UIEvent
		want     map[string]any
		wantOK   bool
		absent   []string
		absentTS bool
	}{
		{
			name:   "text chunk becomes an agent message chunk",
			event:  events.UIEvent{Type: events.EventTypeStreamChunk, Data: events.StreamChunkEvent("hello", "text")},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateAgentMessageChunk,
				"content":       map[string]any{"type": "text", "text": "hello"},
			},
		},
		{
			name:   "assistant_text chunk is a message chunk",
			event:  events.UIEvent{Type: events.EventTypeStreamChunk, Data: events.StreamChunkEvent("hello", "assistant_text")},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateAgentMessageChunk,
				"content":       map[string]any{"type": "text", "text": "hello"},
			},
		},
		{
			name:   "reasoning chunk becomes an agent thought chunk",
			event:  events.UIEvent{Type: events.EventTypeStreamChunk, Data: events.StreamChunkEvent("thinking", "reasoning")},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateAgentThoughtChunk,
				"content":       map[string]any{"type": "thought", "text": "thinking"},
			},
		},
		{
			name:   "tool start becomes an in-progress tool call",
			event:  events.UIEvent{Type: events.EventTypeToolStart, Data: toolStart},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateToolCall,
				"toolCallId":    "call-1",
				"title":         "Write file",
				"kind":          "edit",
				"status":        "in_progress",
				"rawInput":      map[string]any{"path": "a.txt"},
			},
		},
		{
			name:   "tool start without a display name falls back to the tool name",
			event:  events.UIEvent{Type: events.EventTypeToolStart, Data: toolStartNoDisplay},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateToolCall,
				"toolCallId":    "call-2",
				"title":         "read_file",
				"kind":          "read",
				"status":        "in_progress",
				"rawInput":      map[string]any{},
			},
		},
		{
			name:   "completed tool end becomes a tool call update with its result",
			event:  events.UIEvent{Type: events.EventTypeToolEnd, Data: events.ToolEndEvent("call-1", "write_file", "completed", "wrote 3 bytes", "", time.Second)},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateToolCallUpdate,
				"toolCallId":    "call-1",
				"status":        "completed",
				"rawOutput":     "wrote 3 bytes",
			},
			absent: []string{"title"},
		},
		{
			name:   "failed tool end reports the error text as its output",
			event:  events.UIEvent{Type: events.EventTypeToolEnd, Data: events.ToolEndEvent("call-2", "read_file", "failed", "", "no such file", time.Second)},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateToolCallUpdate,
				"toolCallId":    "call-2",
				"status":        "failed",
				"rawOutput":     "no such file",
			},
			absent: []string{"title"},
		},
		{
			name:   "tool start without an id cannot be correlated",
			event:  events.UIEvent{Type: events.EventTypeToolStart, Data: map[string]interface{}{"tool_name": "x"}},
			wantOK: false,
		},
		{
			name:   "tool end without an id cannot be correlated",
			event:  events.UIEvent{Type: events.EventTypeToolEnd, Data: map[string]interface{}{"status": "completed"}},
			wantOK: false,
		},
		{
			name:   "file_changed becomes a diff with path, action and size",
			event:  events.UIEvent{Type: events.EventTypeFileChanged, Data: events.FileChangedEvent("pkg/acp/updates.go", "edit", "content-xyz")},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateDiff,
				"path":          "pkg/acp/updates.go",
				"action":        "edit",
				"size":          len("content-xyz"),
			},
			// ts is a wall-clock timestamp; asserted by presence, not value.
			absentTS: true,
		},
		{
			name:   "file_changed without a path is not forwarded",
			event:  events.UIEvent{Type: events.EventTypeFileChanged, Data: map[string]interface{}{"action": "edit"}},
			wantOK: false,
		},
		{
			name:   "todo_update becomes a plan with one entry per item",
			event:  events.UIEvent{Type: events.EventTypeTodoUpdate, Data: events.TodoUpdateEvent([]map[string]interface{}{{"content": "write tests", "status": "in_progress", "priority": "high"}, {"content": "verify", "status": "pending"}})},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updatePlan,
				"entries": []map[string]any{
					{"content": "write tests", "status": "in_progress", "priority": "high"},
					{"content": "verify", "status": "pending", "priority": "medium"},
				},
			},
		},
		{
			name:   "todo_update with no content is dropped, not emitted",
			event:  events.UIEvent{Type: events.EventTypeTodoUpdate, Data: events.TodoUpdateEvent([]map[string]interface{}{{"status": "completed"}})},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updatePlan,
				"entries":       []map[string]any{},
			},
		},
		{
			name:   "query_started becomes a running status update",
			event:  events.UIEvent{Type: events.EventTypeQueryStarted, Data: events.QueryStartedEventWithDisplay("raw query", "display line", "user", "openai", "gpt-5")},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateStatus,
				"state":         "running",
				"display":       "display line",
				"provider":      "openai",
				"model":         "gpt-5",
			},
		},
		{
			name:   "query_completed becomes a completed status update with the termination reason",
			event:  events.UIEvent{Type: events.EventTypeQueryCompleted, Data: map[string]interface{}{"query": "q", "response": "r", "tokens_used": 120, "cost": 0.04, "duration_ms": 1500, "status": "max_iterations"}},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateStatus,
				"state":         "completed",
				"status":        "max_iterations",
				"tokensUsed":    120,
				"cost":          0.04,
				"durationMs":    1500,
			},
		},
		{
			name:   "query_completed without a termination reason omits the status field",
			event:  events.UIEvent{Type: events.EventTypeQueryCompleted, Data: events.QueryCompletedEvent("q", "r", 42, 0.0, time.Second)},
			wantOK: true,
			want: map[string]any{
				"sessionUpdate": updateStatus,
				"state":         "completed",
				"tokensUsed":    42,
				"durationMs":    1000,
			},
			absent: []string{"status", "cost"},
		},
		{
			name:   "other events are not forwarded",
			event:  events.UIEvent{Type: events.EventTypeError, Data: map[string]interface{}{}},
			wantOK: false,
		},
		{
			name:   "non-map data is not forwarded",
			event:  events.UIEvent{Type: events.EventTypeStreamChunk, Data: "not a map"},
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			update, ok := MapEvent("sess_test", tc.event)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (update %v)", ok, tc.wantOK, update)
			}
			if !tc.wantOK {
				if update != nil {
					t.Fatalf("update = %v, want nil", update)
				}
				return
			}
			if tc.absentTS {
				// ts is present but wall-clock; do not require exact length.
				if _, present := update["ts"]; !present {
					t.Errorf("update[%q] missing: want a ts timestamp", "ts")
				}
				want := map[string]any{}
				for k, v := range tc.want {
					if k == "ts" {
						continue
					}
					want[k] = v
				}
				if len(update) != len(want)+1 { // +1 for ts
					t.Fatalf("update = %v, want %v + ts", update, want)
				}
				for key, want := range want {
					if got := update[key]; !equalValue(got, want) {
						t.Errorf("update[%q] = %#v, want %#v", key, got, want)
					}
				}
				for _, key := range tc.absent {
					if _, present := update[key]; present {
						t.Errorf("update[%q] = %#v, want absent", key, update[key])
					}
				}
				return
			}
			if len(update) != len(tc.want) {
				t.Fatalf("update = %v, want %v", update, tc.want)
			}
			for key, want := range tc.want {
				if got := update[key]; !equalValue(got, want) {
					t.Errorf("update[%q] = %#v, want %#v", key, got, want)
				}
			}
			for _, key := range tc.absent {
				if _, present := update[key]; present {
					t.Errorf("update[%q] = %#v, want absent", key, update[key])
				}
			}
			if disc, _ := update["sessionUpdate"].(string); disc == "" {
				t.Errorf("update %v has no sessionUpdate discriminator", update)
			}
		})
	}
}

func equalValue(got, want any) bool {
	if m, ok := want.(map[string]any); ok {
		gm, ok := got.(map[string]any)
		if !ok || len(gm) != len(m) {
			return false
		}
		for k, v := range m {
			if !equalValue(gm[k], v) {
				return false
			}
		}
		return true
	}
	if s, ok := want.([]map[string]any); ok {
		gs, ok := got.([]map[string]any)
		if !ok || len(gs) != len(s) {
			return false
		}
		for i, entry := range s {
			if !equalValue(gs[i], entry) {
				return false
			}
		}
		return true
	}
	return got == want
}

func TestSubscriberForwardsMappedEvents(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sess, err := c.srv.Sessions().CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	bus := events.NewEventBus()
	handle := c.srv.startSubscriber(sess.ID, bus)

	bus.Publish(events.EventTypeStreamChunk, events.StreamChunkEvent("hi", "text"))
	notification := c.awaitNotification()
	params := notification["params"].(map[string]any)
	update := params["update"].(map[string]any)
	if update["sessionUpdate"] != updateAgentMessageChunk {
		t.Fatalf("update = %v, want %s", update, updateAgentMessageChunk)
	}

	handle.stop()
	if got := bus.SubscriberCount(); got != 0 {
		t.Errorf("SubscriberCount() = %d after stop, want 0", got)
	}

	// Publishing to a bus nobody listens to must not panic or block.
	bus.Publish(events.EventTypeStreamChunk, events.StreamChunkEvent("late", "text"))

	if msgs := decodeLines(t, c.out.String()); len(msgs) != 1 {
		t.Errorf("got %d messages, want exactly the one update: %v", len(msgs), msgs)
	}
}

func TestSubscriberToleratesUnknownSession(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	bus := events.NewEventBus()
	handle := c.srv.startSubscriber("sess_absent", bus)
	defer handle.stop()

	// The publisher refuses updates for a session it does not know; the
	// subscriber logs and keeps running instead of failing the turn.
	bus.Publish(events.EventTypeStreamChunk, events.StreamChunkEvent("hi", "text"))

	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(c.errOut.String(), "sess_absent") {
		if time.Now().After(deadline) {
			t.Fatalf("unknown-session update was not logged: %q", c.errOut.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestSubscriberForwardsDiffPlanAndStatusUpdates(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sess, err := c.srv.Sessions().CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	bus := events.NewEventBus()
	handle := c.srv.startSubscriber(sess.ID, bus)
	defer handle.stop()

	// awaitNext returns the next not-yet-consumed session/update notification.
	seen := 0
	awaitNext := func() map[string]any {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for {
			var updates []map[string]any
			for _, msg := range decodeLines(t, c.out.String()) {
				if msg["method"] == NotificationSessionUpdate {
					updates = append(updates, msg)
				}
			}
			if len(updates) > seen {
				n := updates[seen]
				seen++
				return n
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for the next session/update notification: %s", c.out.String())
			}
			time.Sleep(2 * time.Millisecond)
		}
	}

	bus.Publish(events.EventTypeFileChanged, events.FileChangedEvent("pkg/acp/updates.go", "edit", "hello"))
	update := awaitNext()["params"].(map[string]any)["update"].(map[string]any)
	if update["sessionUpdate"] != updateDiff {
		t.Fatalf("update = %v, want a diff update", update)
	}
	if update["path"] != "pkg/acp/updates.go" || update["action"] != "edit" {
		t.Errorf("diff update = %v, want path/action", update)
	}

	bus.Publish(events.EventTypeTodoUpdate, events.TodoUpdateEvent([]map[string]interface{}{
		{"content": "write tests", "status": "in_progress", "priority": "high"},
	}))
	update = awaitNext()["params"].(map[string]any)["update"].(map[string]any)
	if update["sessionUpdate"] != updatePlan {
		t.Fatalf("update = %v, want a plan update", update)
	}
	entriesRaw, ok := update["entries"].([]any)
	if !ok || len(entriesRaw) != 1 {
		t.Fatalf("plan entries = %v, want one entry", update["entries"])
	}
	entries := entriesRaw[0].(map[string]any)
	if entries["content"] != "write tests" || entries["status"] != "in_progress" || entries["priority"] != "high" {
		t.Errorf("plan entry = %v, want the written entry", entries)
	}

	bus.Publish(events.EventTypeQueryStarted, events.QueryStartedEventWithDisplay("q", "display", "user", "openai", "gpt-5"))
	update = awaitNext()["params"].(map[string]any)["update"].(map[string]any)
	if update["sessionUpdate"] != updateStatus || update["state"] != "running" {
		t.Fatalf("update = %v, want a running status update", update)
	}

	bus.Publish(events.EventTypeQueryCompleted, events.QueryCompletedEvent("q", "r", 7, 0, time.Second))
	update = awaitNext()["params"].(map[string]any)["update"].(map[string]any)
	if update["sessionUpdate"] != updateStatus || update["state"] != "completed" {
		t.Fatalf("update = %v, want a completed status update", update)
	}
}
