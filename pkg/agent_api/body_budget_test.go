package api

import (
	"fmt"
	"strings"
	"testing"
)

// toolTurn is a system prompt, one user request, then n tool exchanges —
// a long single turn with no later user message.
func toolTurn(n int, image string) []Message {
	msgs := []Message{{Role: "system", Content: "sys"}, {Role: "user", Content: "rebuild the deck"}}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("c%d", i)
		msgs = append(msgs,
			Message{Role: "assistant", ToolCalls: []ToolCall{{ID: id}}},
			Message{Role: "tool", ToolCallID: id, Content: fmt.Sprintf("r%d", i)},
		)
		if image != "" {
			msgs[len(msgs)-1].Images = []ImageData{{URL: image, Type: "image/png"}}
		}
	}
	return msgs
}

func TestTrimMessagesForBodyBudgetKeepsRequestInToolTurn(t *testing.T) {
	msgs := toolTurn(20, "")
	for _, keep := range []int{16, 8, 4, 2, 1} {
		got := TrimMessagesForBodyBudget(msgs, keep)
		if got[0].Role != "system" || got[1].Content != "rebuild the deck" {
			t.Fatalf("keep=%d: request lost: %+v", keep, got[:2])
		}
		if got[2].Role != "assistant" {
			t.Errorf("keep=%d: tail starts with %q, want the assistant that owns the tool results", keep, got[2].Role)
		}
		if len(got) >= len(msgs) {
			t.Errorf("keep=%d: nothing trimmed", keep)
		}
	}
}

func TestShrinkForBodyBudgetShedsImagesFirstWhenTheyDominate(t *testing.T) {
	msgs := toolTurn(10, "data:image/png;base64,"+strings.Repeat("A", 1000))
	got, shed := ShrinkForBodyBudget(msgs, 4)
	if !shed {
		t.Fatal("image-dominated request should shed images first")
	}
	if len(got) != len(msgs) {
		t.Errorf("text trimmed although images dominate: %d -> %d messages", len(msgs), len(got))
	}
	if before, after := MessagesBodyImageBytes(msgs), MessagesBodyImageBytes(got); after > before/2 {
		t.Errorf("image bytes %d -> %d, want at most half", before, after)
	}
}

func TestShrinkForBodyBudgetTrimsTextWhenTextDominates(t *testing.T) {
	msgs := toolTurn(20, "")
	for i := range msgs {
		if msgs[i].Role == "tool" {
			msgs[i].Content = strings.Repeat("x", 1000)
		}
	}
	msgs[len(msgs)-1].Images = []ImageData{{Base64: "AAAA", Type: "image/png"}}
	got, shed := ShrinkForBodyBudget(msgs, 4)
	if shed {
		t.Error("text-dominated request should trim text, not images")
	}
	if len(got) >= len(msgs) {
		t.Error("text was not trimmed")
	}
}
