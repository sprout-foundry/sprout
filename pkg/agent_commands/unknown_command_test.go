package commands

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// Only an unknown command earns the "Type /help" hint, so the registry marks
// it apart from a known command that failed.
func TestExecute_UnknownCommandIsMarked(t *testing.T) {
	err := NewCommandRegistry().Execute("/frobnicate", nil)
	require.True(t, errors.Is(err, ErrUnknownCommand), "got %v", err)
	require.Contains(t, err.Error(), "unknown command /frobnicate")
}
