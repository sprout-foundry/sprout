package configuration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

// A config whose custom provider is still inline (the legacy shape) keeps it
// through a layered manager's save: the save drops the inline list, so the
// provider must have reached its file first. Without that, a daemon whose
// project folder has no layer of its own (a folder that is not a git
// repository) saved the global layer and lost the provider.
func TestLayeredManagerKeepsInlineCustomProvidersAcrossASave(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	globalDir := filepath.Join(home, "cfg", "sprout")
	t.Setenv("SPROUT_CONFIG_DIR", globalDir)
	t.Setenv("SPROUT_CONFIG", globalDir)
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), []byte(`{
  "last_used_provider": "llm-bridge",
  "custom_providers": {
    "llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1", "context_size": 32768}
  }
}`), 0o600))

	mgr, err := NewManagerWithLayers(globalDir, "")
	require.NoError(t, err)
	require.Contains(t, mgr.GetConfig().CustomProviders, "llm-bridge")
	require.NoError(t, mgr.SaveConfig())

	again, err := NewManagerWithLayers(globalDir, "")
	require.NoError(t, err)
	p, ok := again.GetConfig().CustomProviders["llm-bridge"]
	require.True(t, ok, "the custom provider was lost by the save")
	assert.Contains(t, p.Endpoint, "127.0.0.1:8080/v1")
	assert.Equal(t, "m1", p.ModelName)
}

// Load moves an inline custom provider to its file even though the inline
// fallback already lists it, so a save (which drops the inline list) and a
// reload keep it.
func TestLoadMigratesAnInlineProviderTheFallbackAlreadyLists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	globalDir := filepath.Join(home, "cfg", "sprout")
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", "")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), []byte(`{
  "last_used_provider": "llm-bridge",
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))

	cfg, err := Load()
	require.NoError(t, err)
	require.Contains(t, cfg.CustomProviders, "llm-bridge")
	_, err = os.Stat(filepath.Join(globalDir, ProvidersDirName, "llm-bridge.json"))
	require.NoError(t, err, "the inline provider was not written to its file")

	require.NoError(t, cfg.Save())
	again, err := Load()
	require.NoError(t, err)
	assert.Contains(t, again.CustomProviders, "llm-bridge", "the provider was lost by the save")
}

// A provider file that is present but does not parse is the person's to
// repair: neither migration overwrites it with the inline definition.
func TestMigrationNeverOverwritesAnUnreadableProviderFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	globalDir := filepath.Join(home, "cfg", "sprout")
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", "")
	providersDir := filepath.Join(globalDir, ProvidersDirName)
	require.NoError(t, os.MkdirAll(providersDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), []byte(`{
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))
	truncated := []byte(`{"name": "llm-bridge", "endpo`)
	path := filepath.Join(providersDir, "llm-bridge.json")
	require.NoError(t, os.WriteFile(path, truncated, 0o600))

	_, err := Load()
	require.NoError(t, err)
	require.NoError(t, MigrateConfigFileCustomProviders(filepath.Join(globalDir, ConfigFileName)))
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(truncated), string(got), "the unreadable file was overwritten")
	cfgBytes, err := os.ReadFile(filepath.Join(globalDir, ConfigFileName))
	require.NoError(t, err)
	assert.Contains(t, string(cfgBytes), "custom_providers", "the inline copy was removed while its file is unreadable")
}

// An isolated project folder carries a copy of the global config, inline
// providers included; the migration writes them to the global providers dir,
// never into the project folder, so they do not become project-scoped
// overrides that shadow later edits to the global provider.
func TestLayeredMigrationWritesToTheGlobalProvidersDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	repoConfig := filepath.Join(home, "repo", ".sprout")
	t.Setenv("SPROUT_CONFIG_DIR", repoConfig)
	t.Setenv("SPROUT_CONFIG", repoConfig)
	require.NoError(t, os.MkdirAll(repoConfig, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(repoConfig, ConfigFileName), []byte(`{
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))

	_, err := NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(repoConfig, ProvidersDirName))
	assert.True(t, os.IsNotExist(err), "a providers dir was created inside the project folder")
	_, err = os.Stat(filepath.Join(home, "cfg", "sprout", ProvidersDirName, "llm-bridge.json"))
	assert.NoError(t, err, "the provider did not reach the global providers dir")
}

func isolatedProviderFixture(t *testing.T) (home, repoConfig string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	repoConfig = filepath.Join(home, "repo", ".sprout")
	t.Setenv("SPROUT_CONFIG_DIR", repoConfig)
	t.Setenv("SPROUT_CONFIG", repoConfig)
	require.NoError(t, os.MkdirAll(filepath.Join(repoConfig, ProvidersDirName), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(repoConfig, ConfigFileName), []byte(`{
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))
	return home, repoConfig
}

// The copy an earlier migration left in an isolated project folder (exactly
// the inline entry) is removed, so an edit to the global provider applies.
func TestLayeredMigrationRemovesAnEarlierMigratedCopy(t *testing.T) {
	home, repoConfig := isolatedProviderFixture(t)
	normalized, err := NormalizeCustomProviderConfig(CustomProviderConfig{Name: "llm-bridge", Endpoint: "http://127.0.0.1:8080/v1", ModelName: "m1"})
	require.NoError(t, err)
	copyBytes, err := json.MarshalIndent(normalized, "", "  ")
	require.NoError(t, err)
	scoped := filepath.Join(repoConfig, ProvidersDirName, "llm-bridge.json")
	require.NoError(t, os.WriteFile(scoped, copyBytes, 0o600))

	_, err = NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	_, err = os.Stat(scoped)
	assert.True(t, os.IsNotExist(err), "the earlier migrated copy is still shadowing the global provider")

	edited := normalized
	edited.ModelName = "m2"
	require.NoError(t, SaveCustomProvider(edited))
	mgr, err := NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	assert.Equal(t, "m2", mgr.GetConfig().CustomProviders["llm-bridge"].ModelName, "the global edit did not apply")
	_, err = os.Stat(filepath.Join(home, "cfg", "sprout", ProvidersDirName, "llm-bridge.json"))
	assert.NoError(t, err)
}

// A scoped provider file that differs from the inline entry is a deliberate
// project override: it is kept.
func TestLayeredMigrationKeepsADeliberateScopedOverride(t *testing.T) {
	_, repoConfig := isolatedProviderFixture(t)
	scoped := filepath.Join(repoConfig, ProvidersDirName, "llm-bridge.json")
	override := []byte(`{"name": "llm-bridge", "endpoint": "http://10.0.0.5:8080/v1", "model_name": "project-model"}`)
	require.NoError(t, os.WriteFile(scoped, override, 0o600))

	mgr, err := NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	got, err := os.ReadFile(scoped)
	require.NoError(t, err)
	assert.Equal(t, string(override), string(got), "a deliberate project override was removed or rewritten")
	assert.Equal(t, "project-model", mgr.GetConfig().CustomProviders["llm-bridge"].ModelName)
}

func TestProjectFolderGitignoreCoversProviders(t *testing.T) {
	assert.Contains(t, projectFolderGitignoreContent, "\nproviders/\n")
}

// Once every inline provider has its file, the inline block leaves the config
// (the rest of it kept), a save after the load does not trip the conflict
// check, and a provider deleted later does not come back.
func TestLoadMovesInlineProvidersOutAndADeletedOneStaysDeleted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	globalDir := filepath.Join(home, "cfg", "sprout")
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", "")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	cfgPath := filepath.Join(globalDir, ConfigFileName)
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "last_used_provider": "llm-bridge",
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))

	cfg, err := Load()
	require.NoError(t, err)
	assert.Contains(t, cfg.CustomProviders, "llm-bridge")
	assert.Equal(t, "llm-bridge", cfg.LastUsedProvider)
	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "custom_providers", "the inline block stayed after its provider reached a file")
	assert.Contains(t, string(raw), `"last_used_provider"`, "the rest of the config was lost")
	require.NoError(t, cfg.Save(), "a save right after the load tripped the conflict check")

	require.NoError(t, DeleteCustomProvider("llm-bridge"))
	again, err := Load()
	require.NoError(t, err)
	assert.NotContains(t, again.CustomProviders, "llm-bridge", "a deleted provider came back")
}

// The plain Load path (no layered manager) also removes the copy an earlier
// migration left in an isolated project folder.
func TestLoadRemovesAnEarlierMigratedCopyInIsolatedMode(t *testing.T) {
	_, repoConfig := isolatedProviderFixture(t)
	normalized, err := NormalizeCustomProviderConfig(CustomProviderConfig{Name: "llm-bridge", Endpoint: "http://127.0.0.1:8080/v1", ModelName: "m1"})
	require.NoError(t, err)
	copyBytes, err := json.MarshalIndent(normalized, "", "  ")
	require.NoError(t, err)
	scoped := filepath.Join(repoConfig, ProvidersDirName, "llm-bridge.json")
	require.NoError(t, os.WriteFile(scoped, copyBytes, 0o600))

	cfg, err := Load()
	require.NoError(t, err)
	assert.Contains(t, cfg.CustomProviders, "llm-bridge")
	_, err = os.Stat(scoped)
	assert.True(t, os.IsNotExist(err), "the earlier migrated copy survived the plain Load path")
}

// In isolated-config mode the person's global config.json is migrated too, so
// a provider deleted from an isolated session does not come back from the
// global file's inline block.
func TestIsolatedModeMigratesTheGlobalConfigSoADeleteSticks(t *testing.T) {
	home, repoConfig := isolatedProviderFixture(t)
	globalDir := filepath.Join(home, "cfg", "sprout")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	globalCfg := filepath.Join(globalDir, ConfigFileName)
	require.NoError(t, os.WriteFile(globalCfg, []byte(`{
  "theme": "dark",
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))

	_, err := Load()
	require.NoError(t, err)
	raw, err := os.ReadFile(globalCfg)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "custom_providers", "the global config's inline block was not moved")
	assert.Contains(t, string(raw), `"theme"`)

	require.NoError(t, DeleteCustomProvider("llm-bridge"))
	again, err := Load()
	require.NoError(t, err)
	assert.NotContains(t, again.CustomProviders, "llm-bridge", "a provider deleted in isolated mode came back")
	mgr, err := NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	assert.NotContains(t, mgr.GetConfig().CustomProviders, "llm-bridge", "the layered manager read the deleted provider back")
}

// A migrated-looking scoped copy is kept when the global file for its
// provider does not load: the copy may be the only one left.
func TestEarlierCopyIsKeptWhileTheGlobalFileIsUnreadable(t *testing.T) {
	home, repoConfig := isolatedProviderFixture(t)
	normalized, err := NormalizeCustomProviderConfig(CustomProviderConfig{Name: "llm-bridge", Endpoint: "http://127.0.0.1:8080/v1", ModelName: "m1"})
	require.NoError(t, err)
	copyBytes, err := json.MarshalIndent(normalized, "", "  ")
	require.NoError(t, err)
	scoped := filepath.Join(repoConfig, ProvidersDirName, "llm-bridge.json")
	require.NoError(t, os.WriteFile(scoped, copyBytes, 0o600))
	globalProviders := filepath.Join(home, "cfg", "sprout", ProvidersDirName)
	require.NoError(t, os.MkdirAll(globalProviders, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalProviders, "llm-bridge.json"), []byte(`{"name": "llm-bri`), 0o600))

	_, err = NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	_, err = Load()
	require.NoError(t, err)
	got, err := os.ReadFile(scoped)
	require.NoError(t, err, "the only loadable copy was deleted")
	assert.Equal(t, string(copyBytes), string(got))
}

// The layered loader moves an inline provider's api_key to the credential
// store before the entry leaves the file, as Load() does.
func TestLayeredMigrationKeepsAnInlineAPIKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	globalDir := filepath.Join(home, "cfg", "sprout")
	t.Setenv("SPROUT_CONFIG_DIR", globalDir)
	t.Setenv("SPROUT_CONFIG", globalDir)
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	cfgPath := filepath.Join(globalDir, ConfigFileName)
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "custom_providers": {"key-gateway": {"name": "key-gateway", "endpoint": "https://example.com/v1/chat/completions", "env_var": "KEY_GATEWAY_KEY", "api_key": "sk-layered-test-key"}}
}`), 0o600))

	mgr, err := NewManagerWithLayers(globalDir, "")
	require.NoError(t, err)
	assert.Contains(t, mgr.GetConfig().CustomProviders, "key-gateway")
	stored, _, err := credentials.GetFromActiveBackend("key-gateway")
	require.NoError(t, err)
	assert.Equal(t, "sk-layered-test-key", stored, "the layered path lost the inline api_key")
	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "sk-layered-test-key")
}

// A block whose entry still carries an api_key is kept.
func TestInlineEntryHasAPIKey(t *testing.T) {
	assert.True(t, inlineEntryHasAPIKey(json.RawMessage(`{"p": {"name": "p", "api_key": "sk-x"}}`)))
	assert.False(t, inlineEntryHasAPIKey(json.RawMessage(`{"p": {"name": "p", "api_key": "  "}}`)))
	assert.False(t, inlineEntryHasAPIKey(json.RawMessage(`{"p": {"name": "p"}}`)))
	assert.True(t, inlineEntryHasAPIKey(json.RawMessage(`{"p": {"name": "p", "api_key": 12345}}`)), "a non-string api_key is kept")
	assert.True(t, inlineEntryHasAPIKey(json.RawMessage(`{"p": {"name": "p", "api_key": {"ref": "vault"}}}`)), "an object api_key is kept")
	assert.False(t, inlineEntryHasAPIKey(json.RawMessage(`{"p": {"name": "p", "api_key": null}}`)))
}

// A non-string api_key, which the key migration leaves in place, keeps the
// whole block in the file: nothing of it is discarded.
func TestNonStringAPIKeyKeepsTheInlineBlock(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	globalDir := filepath.Join(home, "cfg", "sprout")
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", "")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	cfgPath := filepath.Join(globalDir, ConfigFileName)
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "custom_providers": {"num-gateway": {"name": "num-gateway", "endpoint": "https://example.com/v1/chat/completions", "api_key": 12345}}
}`), 0o600))

	_, err := Load()
	require.NoError(t, err)
	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "12345", "a non-string api_key was discarded")
}

// With no isolated config file yet (a fresh project folder), Load still moves
// the global config's inline providers, so a later delete sticks.
func TestLoadMigratesTheGlobalConfigBeforeTheIsolatedOneExists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	repoConfig := filepath.Join(home, "repo", ".sprout")
	t.Setenv("SPROUT_CONFIG_DIR", repoConfig)
	t.Setenv("SPROUT_CONFIG", repoConfig)
	globalDir := filepath.Join(home, "cfg", "sprout")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	globalCfg := filepath.Join(globalDir, ConfigFileName)
	require.NoError(t, os.WriteFile(globalCfg, []byte(`{
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))

	_, err := Load()
	require.NoError(t, err)
	raw, err := os.ReadFile(globalCfg)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "custom_providers", "the global config was not migrated while the isolated one is missing")

	require.NoError(t, DeleteCustomProvider("llm-bridge"))
	again, err := Load()
	require.NoError(t, err)
	assert.NotContains(t, again.CustomProviders, "llm-bridge", "a deleted provider came back")
}

// Migrating the global config from an isolated session leaves its api_keys in
// the global file (this session's credential store is the project folder's),
// and keeps that provider's block, so a non-isolated session still has the
// key; providers without a key still move to their files.
func TestIsolatedSessionLeavesTheGlobalConfigsAPIKeys(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	repoConfig := filepath.Join(home, "repo", ".sprout")
	t.Setenv("SPROUT_CONFIG_DIR", repoConfig)
	t.Setenv("SPROUT_CONFIG", repoConfig)
	globalDir := filepath.Join(home, "cfg", "sprout")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	globalCfg := filepath.Join(globalDir, ConfigFileName)
	require.NoError(t, os.WriteFile(globalCfg, []byte(`{
  "custom_providers": {
    "keyed": {"name": "keyed", "endpoint": "https://example.com/v1/chat/completions", "env_var": "KEYED_KEY", "api_key": "sk-global-only"},
    "plain": {"name": "plain", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}
  }
}`), 0o600))

	_, err := Load()
	require.NoError(t, err)
	raw, err := os.ReadFile(globalCfg)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "sk-global-only", "the global config's api_key was taken by an isolated session")
	_, err = os.Stat(filepath.Join(globalDir, ProvidersDirName, "plain.json"))
	assert.NoError(t, err, "a provider without a key did not reach its file")
	_, err = os.Stat(filepath.Join(globalDir, configApiKeysMigratedMarker))
	assert.True(t, os.IsNotExist(err), "the global key migration was marked done from an isolated session")
}
