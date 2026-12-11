package agent

import (
	"testing"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

func TestParseBrowseSteps_Empty(t *testing.T) {
	t.Parallel()
	steps, err := parseBrowseSteps([]interface{}{})
	if err != nil {
		t.Fatalf("expected no error for empty steps, got %v", err)
	}
	if len(steps) != 0 {
		t.Errorf("expected 0 steps, got %d", len(steps))
	}
}

func TestParseBrowseSteps_NilSlice(t *testing.T) {
	t.Parallel()
	steps, err := parseBrowseSteps(nil)
	if err != nil {
		t.Fatalf("expected no error for nil steps, got %v", err)
	}
	if steps == nil || len(steps) != 0 {
		t.Errorf("expected empty steps, got %v", steps)
	}
}

func TestParseBrowseSteps_ValidSteps(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		map[string]interface{}{
			"action":   "click",
			"selector": "#submit-btn",
		},
		map[string]interface{}{
			"action":   "type",
			"selector": "#username",
			"value":    "admin",
		},
		map[string]interface{}{
			"action": "wait",
			"millis": float64(5000),
		},
	}

	steps, err := parseBrowseSteps(rawSteps)
	if err != nil {
		t.Fatalf("expected no error for valid steps, got %v", err)
	}
	if len(steps) != 3 {
		t.Fatalf("expected 3 steps, got %d", len(steps))
	}

	if steps[0].Action != "click" {
		t.Errorf("steps[0].Action = %q, expected 'click'", steps[0].Action)
	}
	if steps[0].Selector != "#submit-btn" {
		t.Errorf("steps[0].Selector = %q, expected '#submit-btn'", steps[0].Selector)
	}

	if steps[1].Action != "type" {
		t.Errorf("steps[1].Action = %q, expected 'type'", steps[1].Action)
	}
	if steps[1].Value != "admin" {
		t.Errorf("steps[1].Value = %q, expected 'admin'", steps[1].Value)
	}

	if steps[2].Action != "sleep" {
		// "wait" is accepted as an alias: with no selector it means a fixed
		// delay, i.e. the canonical "sleep" verb.
		t.Errorf("steps[2].Action = %q, expected 'sleep' (alias of 'wait')", steps[2].Action)
	}
	if steps[2].Millis != 5000 {
		t.Errorf("steps[2].Millis = %d, expected 5000", steps[2].Millis)
	}
}

func TestParseBrowseSteps_MissingAction(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		map[string]interface{}{
			"selector": "#btn",
		},
	}

	_, err := parseBrowseSteps(rawSteps)
	if err == nil {
		t.Fatal("expected error for missing action")
	}
	if !agenterrors.IsInvalidInput(err) {
		t.Errorf("expected InvalidInput error, got %T: %v", err, err)
	}
}

func TestParseBrowseSteps_EmptyAction(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		map[string]interface{}{
			"action":   "",
			"selector": "#btn",
		},
	}

	_, err := parseBrowseSteps(rawSteps)
	if err == nil {
		t.Fatal("expected error for empty action")
	}
}

func TestParseBrowseSteps_WhitespaceOnlyAction(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		map[string]interface{}{
			"action":   "   ",
			"selector": "#btn",
		},
	}

	_, err := parseBrowseSteps(rawSteps)
	if err == nil {
		t.Fatal("expected error for whitespace-only action")
	}
}

func TestParseBrowseSteps_NonMapStep(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		"not a map",
	}

	_, err := parseBrowseSteps(rawSteps)
	if err == nil {
		t.Fatal("expected error for non-map step")
	}
}

func TestParseBrowseSteps_MixedInvalidAndValid(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		map[string]interface{}{
			"selector": "#btn", // missing action
		},
		map[string]interface{}{
			"action":   "click",
			"selector": "#valid",
		},
	}

	_, err := parseBrowseSteps(rawSteps)
	if err == nil {
		t.Fatal("expected error for first step missing action")
	}
}

func TestParseBrowseSteps_NumbersAndBooleans(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		map[string]interface{}{
			"action":   "click",
			"selector": "#btn",
			"count":    float64(3),
		},
	}

	steps, err := parseBrowseSteps(rawSteps)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(steps) != 1 {
		t.Fatalf("expected 1 step, got %d", len(steps))
	}
	if steps[0].Action != "click" {
		t.Errorf("expected action 'click', got %q", steps[0].Action)
	}
}

func TestParseBrowseSteps_UnmarshalableStep(t *testing.T) {
	t.Parallel()
	// Use a channel which cannot be marshaled to JSON
	rawSteps := []interface{}{
		map[string]interface{}{
			"action": "click",
			"bad":    make(chan int),
		},
	}

	_, err := parseBrowseSteps(rawSteps)
	if err == nil {
		t.Fatal("expected error for unmarshalable step")
	}
}

func TestParseBrowseSteps_BrowseStepTypeFields(t *testing.T) {
	t.Parallel()
	rawSteps := []interface{}{
		map[string]interface{}{
			"action":   "screenshot",
			"selector": "#image",
		},
	}

	steps, err := parseBrowseSteps(rawSteps)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(steps) != 1 {
		t.Fatalf("expected 1 step, got %d", len(steps))
	}
	// "screenshot" is accepted as an alias for the element-capture step when
	// a selector is present; the canonical verb is stored back.
	if steps[0].Action != "screenshot_selector" {
		t.Errorf("expected action 'screenshot_selector', got %q", steps[0].Action)
	}
	if steps[0].Selector != "#image" {
		t.Errorf("expected selector '#image', got %q", steps[0].Selector)
	}
}

func TestNumericArg_IntAndFloat(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args map[string]interface{}
		want float64
		ok   bool
	}{
		{"float64", map[string]interface{}{"v": float64(1.5)}, 1.5, true},
		{"int", map[string]interface{}{"v": 42}, 42, true},
		{"int64", map[string]interface{}{"v": int64(42)}, 42, true},
		{"int32", map[string]interface{}{"v": int32(42)}, 42, true},
		{"uint", map[string]interface{}{"v": uint(42)}, 42, true},
		{"uint64", map[string]interface{}{"v": uint64(42)}, 42, true},
		{"float32", map[string]interface{}{"v": float32(1.5)}, 1.5, true},
		{"string rejected", map[string]interface{}{"v": "42"}, 0, false},
		{"missing rejected", map[string]interface{}{}, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := numericArg(tc.args, "v")
			if tc.ok {
				if !ok || got != tc.want {
					t.Errorf("numericArg(%v) = (%v, %v), want (%v, true)", tc.args, got, ok, tc.want)
				}
				return
			}
			if ok {
				t.Errorf("numericArg(%v) = (%v, true), want not-ok", tc.args, got)
			}
		})
	}
}
