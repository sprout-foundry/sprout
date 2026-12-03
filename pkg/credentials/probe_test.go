package credentials

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubProbeInteractive and stubProbe are test seams; they must be restored
// by each test.
func stubProbeInteractive(t *testing.T, interactive bool) {
	t.Helper()
	orig := probeInteractive
	probeInteractive = func() bool { return interactive }
	t.Cleanup(func() { probeInteractive = orig })
}

func stubProbeTimeout(t *testing.T, probe func() bool, timeout time.Duration) {
	t.Helper()
	origProbe := keyringProbe
	origTimeout := keyringProbeTimeout
	keyringProbe = probe
	keyringProbeTimeout = timeout
	t.Cleanup(func() {
		keyringProbe = origProbe
		keyringProbeTimeout = origTimeout
	})
}

// TestResolveBackend_ProbeTimeout_ReturnsFileBackend — a probe whose Get never
// returns (the locked-keyring unlock prompt hang) must not hang startup: the
// bounded wrapper treats it as unavailable and resolves to the file backend
// within the deadline.
func TestResolveBackend_ProbeTimeout_ReturnsFileBackend(t *testing.T) {
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "")
	t.Setenv("SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT", "1")

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	stubProbeInteractive(t, true)

	// A probe that never returns: simulates the locked-keyring unlock prompt,
	// where go-keyring's handlePrompt blocks forever on a channel.
	stubProbeTimeout(t, func() bool {
		select {} // never returns
	}, 150*time.Millisecond)

	ResetStorageBackend()

	start := time.Now()
	backend, err := GetStorageBackend()
	elapsed := time.Since(start)

	require.NoError(t, err)
	_, ok := backend.(*FileBackend)
	assert.True(t, ok, "expected FileBackend after probe timeout, got %T", backend)

	// Must return within the deadline plus slack, not hang indefinitely.
	assert.Less(t, elapsed, 2*time.Second,
		"probe timeout should resolve to file backend promptly, took %v", elapsed)

	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "file", mode, "expected file mode to be persisted")
}

// TestResolveBackend_NonInteractive_SkipsProbe — in a non-interactive session
// (no TTY, -y/--daemon, CI) the probe must never be started: a locked keyring
// would show an unlock prompt nobody can answer. The file backend is selected
// and keyring mode is never persisted.
func TestResolveBackend_NonInteractive_SkipsProbe(t *testing.T) {
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "")
	t.Setenv("SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT", "1")

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	stubProbeInteractive(t, false)

	probeStarted := false
	origProbe := keyringProbe
	keyringProbe = func() bool {
		probeStarted = true
		return true
	}
	t.Cleanup(func() { keyringProbe = origProbe })

	ResetStorageBackend()

	backend, err := GetStorageBackend()
	require.NoError(t, err)
	_, ok := backend.(*FileBackend)
	assert.True(t, ok, "expected FileBackend for non-interactive session, got %T", backend)
	assert.False(t, probeStarted, "probe must never be started in a non-interactive session")

	// Non-interactive runs must not permanently lock the config dir into the
	// file backend: no mode file is written, so a later interactive run still
	// probes and may persist keyring.
	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "", mode, "expected no persisted mode change from a non-interactive run")

	data, err := os.ReadFile(filepath.Join(tmpDir, "credentials", "backend.mode"))
	if err == nil {
		assert.NotContains(t, string(data), "keyring")
	}
}

// TestResolveBackend_Interactive_PersistsKeyring — an interactive session
// with a healthy keyring persists keyring mode.
func TestResolveBackend_Interactive_PersistsKeyring(t *testing.T) {
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "")
	t.Setenv("SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT", "1")

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	stubProbeInteractive(t, true)

	origProbe := keyringProbe
	keyringProbe = func() bool { return true }
	t.Cleanup(func() { keyringProbe = origProbe })

	ResetStorageBackend()

	backend, err := GetStorageBackend()
	require.NoError(t, err)
	_, ok := backend.(*OSKeyringBackend)
	assert.True(t, ok, "expected OSKeyringBackend for interactive probe, got %T", backend)

	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "keyring", mode, "expected keyring mode to be persisted")
}

// TestIsProbeInteractive_EnvFlags covers the interactive-detection rules.
func TestIsProbeInteractive_EnvFlags(t *testing.T) {
	t.Run("SPROUT_NON_INTERACTIVE skips", func(t *testing.T) {
		t.Setenv("SPROUT_NON_INTERACTIVE", "1")
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("SPROUT_DAEMON", "")
		t.Setenv("SPROUT_SERVICE", "")
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "")
		assert.False(t, isProbeInteractive())
	})

	t.Run("CI skips", func(t *testing.T) {
		t.Setenv("CI", "1")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("SPROUT_DAEMON", "")
		t.Setenv("SPROUT_SERVICE", "")
		t.Setenv("SPROUT_NON_INTERACTIVE", "")
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "")
		assert.False(t, isProbeInteractive())
	})

	t.Run("GITHUB_ACTIONS skips", func(t *testing.T) {
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "true")
		t.Setenv("SPROUT_DAEMON", "")
		t.Setenv("SPROUT_SERVICE", "")
		t.Setenv("SPROUT_NON_INTERACTIVE", "")
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "")
		assert.False(t, isProbeInteractive())
	})

	t.Run("daemon-mode env skips", func(t *testing.T) {
		t.Setenv("SPROUT_DAEMON", "1")
		t.Setenv("SPROUT_SERVICE", "")
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("SPROUT_NON_INTERACTIVE", "")
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "")
		assert.False(t, isProbeInteractive())
	})

	t.Run("service-mode env skips", func(t *testing.T) {
		t.Setenv("SPROUT_SERVICE", "1")
		t.Setenv("SPROUT_DAEMON", "")
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("SPROUT_NON_INTERACTIVE", "")
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "")
		assert.False(t, isProbeInteractive())
	})

	t.Run("SSH headless env skips", func(t *testing.T) {
		t.Setenv("BROWSER", "none")
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("SPROUT_DAEMON", "")
		t.Setenv("SPROUT_SERVICE", "")
		t.Setenv("SPROUT_NON_INTERACTIVE", "")
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "")
		assert.False(t, isProbeInteractive())
	})

	t.Run("force-interactive override wins over no-TTY", func(t *testing.T) {
		// Tests run without a TTY, so this exercises the override branch.
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "1")
		t.Setenv("SPROUT_NON_INTERACTIVE", "")
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("SPROUT_DAEMON", "")
		t.Setenv("SPROUT_SERVICE", "")
		t.Setenv("BROWSER", "")
		assert.True(t, isProbeInteractive())
	})

	t.Run("non-TTY without override skips", func(t *testing.T) {
		// The test process runs without a TTY on stdin, so this is the
		// default skip path.
		t.Setenv("SPROUT_FORCE_INTERACTIVE", "")
		t.Setenv("SPROUT_NON_INTERACTIVE", "")
		t.Setenv("CI", "")
		t.Setenv("GITHUB_ACTIONS", "")
		t.Setenv("SPROUT_DAEMON", "")
		t.Setenv("SPROUT_SERVICE", "")
		t.Setenv("BROWSER", "")
		assert.False(t, isProbeInteractive())
	})
}

// TestIsProbeInteractive_ForceInteractive_DoesNotOverrideHardGates — the
// force-interactive escape hatch only bypasses the no-TTY check, never the
// CI/daemon/headless gates above it.
func TestIsProbeInteractive_ForceInteractive_DoesNotOverrideHardGates(t *testing.T) {
	t.Setenv("CI", "1")
	t.Setenv("SPROUT_DAEMON", "1")
	t.Setenv("SPROUT_SERVICE", "1")
	t.Setenv("SPROUT_NON_INTERACTIVE", "1")
	t.Setenv("SPROUT_FORCE_INTERACTIVE", "1")
	assert.False(t, isProbeInteractive())
}

// TestResolveBackend_NonInteractive_PersistedKeyring — a persisted "keyring"
// choice in a non-interactive session is honoured when the bounded probe
// answers (the earlier interactive run succeeded, so no unlock prompt is
// expected); otherwise the run falls back to the file backend. The persisted
// choice is never rewritten either way.
func TestResolveBackend_NonInteractive_PersistedKeyring_HealthyProbe(t *testing.T) {
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "")
	t.Setenv("SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT", "1")

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	require.NoError(t, SetStorageMode("keyring"))

	stubProbeInteractive(t, false)
	stubProbeTimeout(t, func() bool { return true }, time.Second)

	ResetStorageBackend()

	backend, err := GetStorageBackend()
	require.NoError(t, err)
	_, ok := backend.(*OSKeyringBackend)
	assert.True(t, ok, "expected OSKeyringBackend after a healthy bounded probe, got %T", backend)

	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "keyring", mode, "persisted keyring choice must be left untouched")
}

// TestResolveBackend_NonInteractive_PersistedKeyring_ProbeTimeout — when the
// bounded probe times out, the run falls back to the file backend and the
// persisted "keyring" choice is left untouched for interactive use.
func TestResolveBackend_NonInteractive_PersistedKeyring_ProbeTimeout(t *testing.T) {
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "")
	t.Setenv("SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT", "1")

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	require.NoError(t, SetStorageMode("keyring"))

	stubProbeInteractive(t, false)
	stubProbeTimeout(t, func() bool {
		select {} // never returns — simulates a locked keyring unlock prompt
	}, 150*time.Millisecond)

	ResetStorageBackend()

	backend, err := GetStorageBackend()
	require.NoError(t, err)
	_, ok := backend.(*FileBackend)
	assert.True(t, ok, "expected FileBackend after probe timeout, got %T", backend)

	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "keyring", mode, "persisted keyring choice must be left untouched")
}
