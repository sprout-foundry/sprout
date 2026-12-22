package tools

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// A failing command's output alone reads as success to the model and the
// transcript; the exit code must lead the result, output or not.
func TestBuildShellOutputWithStatus_NonZeroExitLeads(t *testing.T) {
	failed := errors.New("exit status 3")
	got := buildShellOutputWithStatus("some-output\n", "echo some-output; exit 3", 3, failed)
	require.Equal(t, "[exit code 3]\nsome-output\n", got)

	got = buildShellOutputWithStatus("", "false", 1, failed)
	require.Equal(t, "[exit code 1]\n(no output)", got)
}

func TestBuildShellOutputWithStatus_SuccessUnchanged(t *testing.T) {
	require.Equal(t, "hello\n", buildShellOutputWithStatus("hello\n", "echo hello", 0, nil))
	require.Equal(t, "[OK] Command completed with exit code 0 (SUCCESS)\n(no output)",
		buildShellOutputWithStatus("", "true", 0, nil))
}

func TestShellExitCodeFromResult(t *testing.T) {
	code, out, ok := ShellExitCodeFromResult(buildShellOutputWithStatus("boom\n", "x", 2, errors.New("x")))
	require.True(t, ok)
	require.Equal(t, 2, code)
	require.Equal(t, "boom\n", out)

	for _, notFailed := range []string{
		"hello",
		"[OK] Command completed with exit code 0 (SUCCESS)\n(no output)",
		"[exit code 0]\nx",
		"[exit code oops]\nx",
		"output that mentions [exit code 3] later",
	} {
		_, _, ok := ShellExitCodeFromResult(notFailed)
		require.False(t, ok, notFailed)
	}
}
