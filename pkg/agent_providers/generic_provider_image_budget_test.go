package providers

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

func imageBudgetTestProvider() *GenericProvider {
	return &GenericProvider{config: &ProviderConfig{
		Name:       "ai-worker",
		Conversion: MessageConversion{IncludeToolCallID: true},
		Defaults:   RequestDefaults{Model: "inkling-2-mini"},
		Models:     ModelConfig{SupportsVision: boolPtr(true)},
	}}
}

// imageReadHistory is a user request followed by n single-image read_file
// batches — the shape of a turn that inspects many images in a row.
func imageReadHistory(n int) []api.Message {
	msgs := []api.Message{{Role: "user", Content: "rebuild the deck with better visuals"}}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("c%d", i)
		msgs = append(msgs,
			api.Message{Role: "assistant", ToolCalls: []api.ToolCall{{ID: id, Type: "function",
				Function: api.ToolCallFunction{Name: "read_file", Arguments: "{}"}}}},
			api.Message{Role: "tool", ToolCallID: id,
				Content: fmt.Sprintf("[image: img%d.png (10 bytes, image/png) attached]", i),
				Images:  []api.ImageData{{Base64: fmt.Sprintf("aW1n%d", i), Type: "image/png"}}},
		)
	}
	return msgs
}

func countWireImages(out []map[string]interface{}) int {
	n := 0
	for _, m := range out {
		parts, _ := m["content"].([]map[string]interface{})
		for _, part := range parts {
			if t, _ := part["type"].(string); t == "image_url" {
				n++
			}
		}
	}
	return n
}

func TestRequestImageBudgetCapsWholeHistory(t *testing.T) {
	p := imageBudgetTestProvider()
	msgs := imageReadHistory(68)

	out := p.convertMessages(msgs, "")
	got := countWireImages(out)
	if got > defaultRequestImageBudget || got == 0 {
		t.Fatalf("wire carries %d images; want 1..%d", got, defaultRequestImageBudget)
	}

	// The newest image always survives; the oldest is dropped with a note.
	last, _ := json.Marshal(out[len(out)-1])
	if !strings.Contains(string(last), "aW1n67") {
		t.Errorf("newest image missing from the final delivery: %s", last)
	}
	if s, _ := out[2]["content"].(string); !strings.Contains(s, "image no longer attached") {
		t.Errorf("oldest tool result should carry the dropped note, got %q", s)
	}
	if len(msgs[2].Images) != 1 || strings.Contains(msgs[2].Content, "no longer attached") {
		t.Fatal("budget must not mutate the caller's messages")
	}
}

func TestRequestImageBudgetUnderLimitUntouched(t *testing.T) {
	p := imageBudgetTestProvider()
	out := p.convertMessages(imageReadHistory(defaultRequestImageBudget), "")
	if got := countWireImages(out); got != defaultRequestImageBudget {
		t.Fatalf("expected all %d images, got %d", defaultRequestImageBudget, got)
	}
}

// The drop boundary moves in budget/2 steps, so consecutive iterations keep
// a byte-stable prefix until another step's worth of images arrives.
func TestRequestImageBudgetDropBoundaryIsStepped(t *testing.T) {
	p := imageBudgetTestProvider()
	a := p.convertMessages(imageReadHistory(defaultRequestImageBudget+1), "")
	b := p.convertMessages(imageReadHistory(defaultRequestImageBudget+2), "")
	for i := range a {
		x, _ := json.Marshal(a[i])
		y, _ := json.Marshal(b[i])
		if string(x) != string(y) {
			t.Fatalf("message %d changed between iterations within one drop step", i)
		}
	}
}

func TestToolImageDeliveryNoteLabelsImagesAsToolOutput(t *testing.T) {
	p := imageBudgetTestProvider()
	out := p.convertMessages(imageReadHistory(1), "")
	parts, ok := out[len(out)-1]["content"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected multimodal delivery, got %T", out[len(out)-1]["content"])
	}
	var text string
	for _, part := range parts {
		if t, _ := part["type"].(string); t == "text" {
			text, _ = part["text"].(string)
		}
	}
	for _, want := range []string{"not a new request", "1. [image: img0.png", "task already in progress"} {
		if !strings.Contains(text, want) {
			t.Errorf("delivery note missing %q:\n%s", want, text)
		}
	}
}
