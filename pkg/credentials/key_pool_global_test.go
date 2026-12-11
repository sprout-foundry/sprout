package credentials

// key_pool_global_test.go — SP-177 file-backend fallback coverage: the
// ambient (repo-scoped) store wins over the machine-global store; the global
// store serves providers with no ambient key; env vars beat both; an
// unreadable global store degrades to empty rather than erroring.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupGlobalFallbackEnv points the ambient config root at repoDir (via
// SPROUT_CONFIG — SPROUT_CONFIG_DIR must stay unset: it takes precedence in
// envutil.ConfigDir and would collapse ambient onto the global root) and the
// machine-global root at a fresh temp dir (via XDG_CONFIG_HOME/sprout).
// Returns the global config root — pass it to SaveToDir/LoadFromDir, whose
// <root>/credentials/ layout both helpers share.
func setupGlobalFallbackEnv(t *testing.T, repoDir string) string {
	t.Helper()
	xdgRoot := t.TempDir()
	globalDir := filepath.Join(xdgRoot, "sprout")
	t.Setenv("SPROUT_CONFIG", repoDir)
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	t.Setenv("HOME", repoDir)
	t.Setenv("XDG_CONFIG_HOME", xdgRoot)
	ResetStorageBackend()
	t.Cleanup(ResetStorageBackend)
	return globalDir
}

func TestLoadKeyPool_RepoKeyWinsOverGlobal(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := setupGlobalFallbackEnv(t, repoDir)

	require.NoError(t, SaveToDir(Store{"openai": "sk-repo-key"}, repoDir))
	require.NoError(t, SaveToDir(Store{"openai": "sk-global-key"}, globalDir))

	result, err := LoadKeyPool("openai")
	require.NoError(t, err)
	assert.Equal(t, []string{"sk-repo-key"}, result.Pool.Keys)
	assert.Equal(t, "stored", result.Source)
}

func TestLoadKeyPool_GlobalServesWhenRepoStoreEmpty(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := setupGlobalFallbackEnv(t, repoDir)

	// An empty ambient store exists (created, no keys).
	require.NoError(t, SaveToDir(Store{}, repoDir))
	require.NoError(t, SaveToDir(Store{"openai": "sk-global-key"}, globalDir))

	result, err := LoadKeyPool("openai")
	require.NoError(t, err)
	assert.Equal(t, []string{"sk-global-key"}, result.Pool.Keys)
	assert.Equal(t, "stored-global", result.Source, "source label must distinguish the global fallback")
}

func TestLoadKeyPool_GlobalUsedWhenRepoStoreMissing(t *testing.T) {
	repoDir := t.TempDir() // never written to
	globalDir := setupGlobalFallbackEnv(t, repoDir)

	require.NoError(t, SaveToDir(Store{"openrouter": "sk-or-global"}, globalDir))

	result, err := LoadKeyPool("openrouter")
	require.NoError(t, err)
	assert.Equal(t, []string{"sk-or-global"}, result.Pool.Keys)
	assert.Equal(t, "stored-global", result.Source)
}

func TestLoadKeyPool_NoFallbackWhenAmbientIsGlobal(t *testing.T) {
	xdgRoot := t.TempDir()
	dir := filepath.Join(xdgRoot, "sprout")
	// Ambient root == global root: the fallback must not run (same store).
	t.Setenv("SPROUT_CONFIG", dir)
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", xdgRoot)
	ResetStorageBackend()
	t.Cleanup(ResetStorageBackend)

	result, err := LoadKeyPool("openai")
	require.NoError(t, err)
	assert.Empty(t, result.Pool.Keys)
	assert.Equal(t, "stored", result.Source, "ambient==global: no separate fallback label, and the shared store is empty")
}

func TestLoadKeyPool_UnreadableGlobalStoreDegradesToEmpty(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := setupGlobalFallbackEnv(t, repoDir)

	// Corrupt global store: encrypted-looking garbage that no key can decrypt.
	credDir := filepath.Join(globalDir, "credentials")
	require.NoError(t, os.MkdirAll(credDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(credDir, apiKeysFileName), []byte("age-encryption.org/v1/garbage"), 0o600))

	result, err := LoadKeyPool("openai")
	require.NoError(t, err, "unreadable global store must not surface as an error")
	assert.Empty(t, result.Pool.Keys)
}

func TestLoadKeyPool_EnvVarWinsOverGlobal(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := setupGlobalFallbackEnv(t, repoDir)

	require.NoError(t, SaveToDir(Store{"openai": "sk-global-key"}, globalDir))
	t.Setenv("OPENAI_API_KEY", "sk-from-env")

	resolved, err := ResolveProvider("openai")
	require.NoError(t, err)
	assert.Equal(t, "sk-from-env", resolved.Value)
	assert.Equal(t, "environment", resolved.Source)
}

func TestBackendModePath_ResolvesFromGlobalRoot(t *testing.T) {
	xdgRoot := t.TempDir()
	globalDir := filepath.Join(xdgRoot, "sprout")
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	t.Setenv("HOME", globalDir)
	t.Setenv("XDG_CONFIG_HOME", xdgRoot)
	ResetStorageBackend()
	t.Cleanup(ResetStorageBackend)

	require.NoError(t, SetStorageMode("file"))

	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "file", mode)

	// The mode file lives under the global root, not the ambient repo dir.
	globalPath := filepath.Join(globalDir, "credentials", backendModeFileName)
	_, statErr := os.Stat(globalPath)
	assert.NoError(t, statErr, "mode file must be written under the global root")
}

func TestGetStorageMode_LegacyAmbientFallback(t *testing.T) {
	repoDir := t.TempDir()
	setupGlobalFallbackEnv(t, repoDir)

	// A pre-global install persisted its mode in the ambient (repo) dir.
	credDir := filepath.Join(repoDir, "credentials")
	require.NoError(t, os.MkdirAll(credDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(credDir, backendModeFileName), []byte("file\n"), 0o600))

	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "file", mode, "legacy ambient mode file must still apply when the global one is absent")
}

func TestSetToDirBackend_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ResetStorageBackend()
	t.Cleanup(ResetStorageBackend)

	require.NoError(t, SetToDirBackend("openai", " sk-dir-key ", dir))

	store, err := LoadFromDir(dir)
	require.NoError(t, err)
	assert.Equal(t, "sk-dir-key", store["openai"])

	require.NoError(t, DeleteFromDirBackend("openai", dir))
	store, err = LoadFromDir(dir)
	require.NoError(t, err)
	assert.NotContains(t, store, "openai")
}
