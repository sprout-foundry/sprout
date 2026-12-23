//go:build !js

package tools

import (
	"context"
	"testing"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrowserProfileHandler_Validate(t *testing.T) {
	h := &browserProfileHandler{}

	// list needs no name
	assert.NoError(t, h.Validate(map[string]any{"action": "list"}))

	// name required for create/open/info/close
	for _, action := range []string{"create", "open", "info", "close"} {
		err := h.Validate(map[string]any{"action": action})
		require.Error(t, err, "expected action=%s without name to fail", action)
		assert.True(t, agenterrors.IsInvalidInput(err))
	}

	// bad names are rejected
	err := h.Validate(map[string]any{"action": "open", "name": "../escape"})
	require.Error(t, err)
	assert.True(t, agenterrors.IsInvalidInput(err))

	// create requires scope + valid scope
	err = h.Validate(map[string]any{"action": "create", "name": "work"})
	require.Error(t, err, "expected create without scope to fail")
	assert.True(t, agenterrors.IsInvalidInput(err))
	err = h.Validate(map[string]any{"action": "create", "name": "work", "scope": "http://example.com"})
	require.Error(t, err, "expected URL-shaped scope to fail")
	assert.True(t, agenterrors.IsInvalidInput(err))

	// valid calls pass
	assert.NoError(t, h.Validate(map[string]any{"action": "create", "name": "work", "scope": "example.com"}))
	assert.NoError(t, h.Validate(map[string]any{"action": "open", "name": "work"}))
	assert.NoError(t, h.Validate(map[string]any{"action": "open", "name": "work", "url": "https://example.com/dashboard"}))
	assert.NoError(t, h.Validate(map[string]any{"action": "info", "name": "work"}))
	assert.NoError(t, h.Validate(map[string]any{"action": "close", "name": "work"}))

	// unknown action
	err = h.Validate(map[string]any{"action": "nuke"})
	require.Error(t, err)
	assert.True(t, agenterrors.IsInvalidInput(err))

	// missing action
	err = h.Validate(map[string]any{})
	require.Error(t, err)
	assert.True(t, agenterrors.IsInvalidInput(err))
}

func TestBrowserProfileHandler_ExecuteRejectsBadInputWithoutManager(t *testing.T) {
	h := &browserProfileHandler{}
	result, err := h.Execute(context.Background(), ToolEnv{}, map[string]any{"action": "nuke"})
	require.Error(t, err)
	assert.True(t, agenterrors.IsInvalidInput(err))
	assert.True(t, result.IsError)
}
