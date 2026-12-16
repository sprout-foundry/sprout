package tools

import (
	"testing"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrowseURLHandler_ProfileConflicts(t *testing.T) {
	h := &browseURLHandler{}

	cases := []struct {
		name string
		args map[string]any
	}{
		{"session_id", map[string]any{"url": "https://example.com", "profile": "work", "session_id": "x"}},
		{"persist_session", map[string]any{"url": "https://example.com", "profile": "work", "persist_session": true}},
		{"close_session", map[string]any{"url": "https://example.com", "profile": "work", "close_session": true}},
		{"cookies", map[string]any{"url": "https://example.com", "profile": "work", "cookies": map[string]any{"a": "b"}}},
		{"headers", map[string]any{"url": "https://example.com", "profile": "work", "headers": map[string]any{"x": "y"}}},
		{"allow_file_url", map[string]any{"url": "https://example.com", "profile": "work", "allow_file_url": true}},
		{"bad profile name", map[string]any{"url": "https://example.com", "profile": "../escape"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := h.Validate(tc.args)
			require.Error(t, err)
			assert.True(t, agenterrors.IsInvalidInput(err))
		})
	}

	// valid profile args pass validation
	err := h.Validate(map[string]any{"url": "https://example.com", "profile": "work"})
	assert.NoError(t, err)
}
