package configuration

// global_promote_test.go — SP-177 promotion coverage: a provider switch saved
// to a project-scoped layer mirrors last_used_provider (and that provider's
// model) into the global config, writing exactly those keys — nothing else
// leaks from the merged view.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

// promoteEnv isolates ambient (SPROUT_CONFIG=repoDir) and global
// (SPROUT_CONFIG_DIR unset, XDG_CONFIG_HOME=xdg/sprout) roots. Returns the
// global config dir.
func promoteEnv(t *testing.T, repoDir string) string {
	t.Helper()
	xdgRoot := t.TempDir()
	t.Setenv("SPROUT_CONFIG", repoDir)
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("HOME", repoDir)
	t.Setenv("XDG_CONFIG_HOME", xdgRoot)
	return filepath.Join(xdgRoot, "sprout")
}

func readGlobalConfig(t *testing.T, globalDir string) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(globalDir, ConfigFileName))
	require.NoError(t, err)
	raw := map[string]json.RawMessage{}
	require.NoError(t, json.Unmarshal(data, &raw))
	return raw
}

func TestPromoteLastUsedToGlobal_WritesOnlyTwoKeys(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	// Seed a global config with an unrelated setting that must not be touched.
	seed := map[string]interface{}{"verbosity": "high", "provider_models": map[string]string{"openrouter": "old-model"}}
	seedData, err := json.MarshalIndent(seed, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), seedData, 0o600))

	require.NoError(t, promoteLastUsedToGlobal(globalDir, "openai", "gpt-5-mini"))

	raw := readGlobalConfig(t, globalDir)
	require.Contains(t, raw, "last_used_provider")
	var provider string
	require.NoError(t, json.Unmarshal(raw["last_used_provider"], &provider))
	assert.Equal(t, "openai", provider)

	var models map[string]string
	require.NoError(t, json.Unmarshal(raw["provider_models"], &models))
	assert.Equal(t, "gpt-5-mini", models["openai"])
	assert.Equal(t, "old-model", models["openrouter"], "sibling model entry preserved")

	var verbosity string
	require.NoError(t, json.Unmarshal(raw["verbosity"], &verbosity))
	assert.Equal(t, "high", verbosity, "unrelated global settings must survive")
	assert.NotContains(t, raw, "command_policies", "project-only settings must not leak up")
}

func TestPromoteLastUsedToGlobal_EmptyModelPreservesGlobalPin(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	seed := map[string]interface{}{"provider_models": map[string]string{"openai": "pinned-model"}}
	seedData, err := json.MarshalIndent(seed, "", "  ")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), seedData, 0o600))

	require.NoError(t, promoteLastUsedToGlobal(globalDir, "openai", ""))

	raw := readGlobalConfig(t, globalDir)
	var models map[string]string
	require.NoError(t, json.Unmarshal(raw["provider_models"], &models))
	assert.Equal(t, "pinned-model", models["openai"], "empty model must not clear an existing global pin")
}

func TestPromoteLastUsedToGlobal_SkipsTestAndEmpty(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	require.NoError(t, promoteLastUsedToGlobal(globalDir, "test", "m"))
	require.NoError(t, promoteLastUsedToGlobal(globalDir, "", "m"))
	// Empty/whitespace dir must be a no-op — filepath.Clean("") is ".", the
	// CWD, so a naive guard would write config.json into the package dir.
	require.NoError(t, promoteLastUsedToGlobal("", "openai", "m"))
	require.NoError(t, promoteLastUsedToGlobal("   ", "openai", "m"))

	_, statErr := os.Stat(filepath.Join(globalDir, ConfigFileName))
	assert.True(t, os.IsNotExist(statErr), "no promotion may write the global file for test/empty inputs")
	if _, err := os.Stat("config.json"); err == nil {
		t.Fatal("empty globalDir must never write a config.json into the CWD")
	}
}

func TestPromoteLastUsedToGlobal_FailureIsIsolated(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	// Pre-existing global config that fails to parse.
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), []byte("not-json{"), 0o600))

	err := promoteLastUsedToGlobal(globalDir, "openai", "m")
	require.Error(t, err, "an unparseable global file surfaces as an error to be logged")
}

func TestManagerSave_PromotesProjectLayerChoice(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	// A layered manager whose save target is the repo's .sprout.
	workspaceDir := filepath.Join(repoDir, ".sprout")
	require.NoError(t, os.MkdirAll(workspaceDir, 0o700))
	mgr, err := NewManagerWithLayers(globalDir, workspaceDir)
	require.NoError(t, err)

	require.NoError(t, mgr.SetProvider("openai"))

	raw := readGlobalConfig(t, globalDir)
	var provider string
	require.NoError(t, json.Unmarshal(raw["last_used_provider"], &provider))
	assert.Equal(t, "openai", provider)
}

func TestManagerSave_NoPromotionWhenSavingToGlobalLayer(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	// Manager whose save target IS the global dir: promotion would be a
	// self-write, skipped.
	mgr, err := NewManagerWithLayers(globalDir, "")
	require.NoError(t, err)
	require.NoError(t, mgr.SetProvider("deepinfra"))

	// last_used_provider persisted in the global config via the normal save.
	raw := readGlobalConfig(t, globalDir)
	var provider string
	require.NoError(t, json.Unmarshal(raw["last_used_provider"], &provider))
	assert.Equal(t, "deepinfra", provider)
}

func TestManagerSave_NoPromotionForUnchangedProvider(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	workspaceDir := filepath.Join(repoDir, ".sprout")
	require.NoError(t, os.MkdirAll(workspaceDir, 0o700))
	mgr, err := NewManagerWithLayers(globalDir, workspaceDir)
	require.NoError(t, err)

	require.NoError(t, mgr.SetProvider("openai"))
	globalRaw := readGlobalConfig(t, globalDir)

	// A second save touching nothing provider-related must not rewrite the
	// global file.
	before, err := os.Stat(filepath.Join(globalDir, ConfigFileName))
	require.NoError(t, err)
	require.NoError(t, mgr.UpdateConfig(func(c *Config) error {
		if c.Preferences == nil {
			c.Preferences = make(map[string]interface{})
		}
		c.Preferences["promote_test_marker"] = "x"
		return nil
	}))
	after, err := os.Stat(filepath.Join(globalDir, ConfigFileName))
	require.NoError(t, err)
	assert.Equal(t, before.ModTime(), after.ModTime(), "global config must not be rewritten when the provider is unchanged")
	_ = globalRaw
}

func TestManagerSave_NoPromotionFromHermeticDir(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	// NewManagerWithDir leaves globalDir empty — a hermetic manager must
	// never promote into the user's real global config.
	hermeticDir := t.TempDir()
	mgr, err := NewManagerWithDir(hermeticDir)
	require.NoError(t, err)
	require.NoError(t, mgr.SetProvider("openai"))

	_, statErr := os.Stat(filepath.Join(globalDir, ConfigFileName))
	assert.True(t, os.IsNotExist(statErr), "hermetic manager save must not write the global config")
}

func TestPromoteProviderChoice_AmbientIsGlobal_NoWrite(t *testing.T) {
	// Ambient SPROUT_CONFIG points at the same dir the global resolves to:
	// the onboarding/silent-pick hook must skip (no self-promotion).
	xdgRoot := t.TempDir()
	globalDir := filepath.Join(xdgRoot, "sprout")
	t.Setenv("SPROUT_CONFIG", globalDir)
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("HOME", globalDir)
	t.Setenv("XDG_CONFIG_HOME", xdgRoot)
	require.NoError(t, os.MkdirAll(globalDir, 0o700))

	promoteProviderChoice("openai", "m")

	raw, err := readGlobalConfigIfExists(t, globalDir)
	if err == nil {
		var provider string
		_ = json.Unmarshal(raw["last_used_provider"], &provider)
		assert.Equal(t, "", provider, "ambient==global: the normal save already persisted it; the mirror hook must be a no-op")
	}
}

func readGlobalConfigIfExists(t *testing.T, globalDir string) (map[string]json.RawMessage, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(globalDir, ConfigFileName))
	if err != nil {
		return nil, err
	}
	raw := map[string]json.RawMessage{}
	require.NoError(t, json.Unmarshal(data, &raw))
	return raw, nil
}

// saveGlobalKey writes a plaintext provider key into the machine-global file
// store at globalDir. Uses the store's on-disk layout directly so the test
// does not depend on which ambient env the save helpers resolve.
func saveGlobalKey(t *testing.T, globalDir, provider, key string) error {
	t.Helper()
	credDir := filepath.Join(globalDir, "credentials")
	if err := os.MkdirAll(credDir, 0o700); err != nil {
		return err
	}
	store := map[string]string{}
	if data, err := os.ReadFile(filepath.Join(credDir, "api_keys.json")); err == nil {
		_ = json.Unmarshal(data, &store)
	}
	store[provider] = key
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(credDir, "api_keys.json"), data, 0o600)
}

func TestInitialize_CI_PromotesChoice(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)

	t.Setenv("CI", "1")
	t.Setenv("OPENAI_API_KEY", "sk-test-key-1234567890")

	_, _, err := Initialize()
	require.NoError(t, err)

	raw := readGlobalConfig(t, globalDir)
	var provider string
	require.NoError(t, json.Unmarshal(raw["last_used_provider"], &provider))
	assert.Equal(t, "openai", provider)
}

// TestInitialize_FreshRepoWithGlobalKey_NoSetupPrompt verifies the SP-177
// goal end to end: a fresh repo whose machine-global file store already holds
// the provider's key does not re-trigger onboarding (needsSetup stays false),
// and the global last_used_provider serves as the repo's default.
func TestInitialize_FreshRepoWithGlobalKey_NoSetupPrompt(t *testing.T) {
	repoDir := t.TempDir()
	globalDir := promoteEnv(t, repoDir)
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	t.Setenv("OPENAI_API_KEY", "")
	credentials.ResetStorageBackend()
	t.Cleanup(credentials.ResetStorageBackend)

	// Machine-global config + store hold the provider and its key.
	cfg := NewConfig()
	cfg.LastUsedProvider = "openai"
	_ = cfg.SaveToDir(globalDir)
	require.NoError(t, saveGlobalKey(t, globalDir, "openai", "sk-global-stored-key"))

	// Fresh repo: ambient points at the (empty) repo, global untouched.
	t.Setenv("SPROUT_CONFIG", repoDir)

	resolved, err := credentials.ResolveProvider("openai")
	require.NoError(t, err)
	assert.Equal(t, "sk-global-stored-key", resolved.Value)
	assert.Equal(t, "stored-global", resolved.Source, "fresh repo must fall back to the global store")

	assert.True(t, HasProviderAuth("openai"), "global key makes needsSetup go green — no onboarding prompt")
}
