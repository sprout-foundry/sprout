package tools

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildBrowseOptions_AcceptsIntValues(t *testing.T) {
	// Direct callers (tests, embedded tooling) may pass int for numeric
	// fields; the JSON wire produces float64. Both must be honored.
	got, err := buildBrowseOptions(map[string]any{
		"viewport_width":     390,
		"viewport_height":    800,
		"wait_timeout_ms":    2500,
		"response_max_chars": 5000,
	})
	assert.NoError(t, err)
	assert.Equal(t, 390, got.ViewportWidth)
	assert.Equal(t, 800, got.ViewportHeight)
	assert.Equal(t, 2500, got.WaitTimeoutMs)
	assert.Equal(t, 5000, got.ResponseMaxChars)
}

func TestBuildBrowseOptions_IntValuesAlongsideFloat64(t *testing.T) {
	got, err := buildBrowseOptions(map[string]any{
		"viewport_width":  float64(390),
		"viewport_height": 800,
		"wait_timeout_ms": int(2500),
	})
	assert.NoError(t, err)
	assert.Equal(t, 390, got.ViewportWidth)
	assert.Equal(t, 800, got.ViewportHeight)
	assert.Equal(t, 2500, got.WaitTimeoutMs)
}

func TestNumericArg(t *testing.T) {
	cases := []struct {
		name string
		key  string
		in   map[string]any
		want float64
	}{
		{"float64", "x", map[string]any{"x": float64(1.5)}, 1.5},
		{"int", "x", map[string]any{"x": 42}, 42},
		{"int64", "x", map[string]any{"x": int64(42)}, 42},
		{"int32", "x", map[string]any{"x": int32(42)}, 42},
		{"uint64", "x", map[string]any{"x": uint64(42)}, 42},
		{"string rejected", "x", map[string]any{"x": "42"}, -1},
		{"missing rejected", "x", map[string]any{}, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := numericArg(tc.in, tc.key)
			if tc.want == -1 {
				assert.False(t, ok, "must not parse")
				return
			}
			assert.True(t, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}
