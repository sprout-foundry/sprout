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
		name   string
		event  events.UIEvent
		want   map[string]any
		wantOK bool
		absent []string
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
			name:   "other events are not forwarded",
			event:  events.UIEvent{Type: events.EventTypeQueryStarted, Data: map[string]interface{}{}},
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

	// Events ACP cannot represent are dropped, not forwarded.
	bus.Publish(events.EventTypeQueryStarted, map[string]interface{}{})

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
