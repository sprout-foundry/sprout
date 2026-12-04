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

// An isolated project folder's config moves its inline providers to the
// global providers dir, never into the project folder.
func TestLayeredMigrationWritesToTheGlobalProvidersDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	repoConfig := filepath.Join(home, "repo", ".sprout")
	t.Setenv("SPROUT_CONFIG_DIR", "")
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
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", repoConfig)
	require.NoError(t, os.MkdirAll(filepath.Join(repoConfig, ProvidersDirName), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(repoConfig, ConfigFileName), []byte(`{
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`), 0o600))
	return home, repoConfig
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

// An isolated session reads the global config's inline providers but does
// not rewrite that file; deleting the provider removes its inline entry, so
// it does not come back.
func TestDeleteFromAnIsolatedSessionRemovesTheGlobalInlineEntry(t *testing.T) {
	home, repoConfig := isolatedProviderFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(repoConfig, ConfigFileName), []byte(`{}`), 0o600))
	globalDir := filepath.Join(home, "cfg", "sprout")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	globalCfg := filepath.Join(globalDir, ConfigFileName)
	original := []byte(`{
  "theme": "dark",
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1", "api_key": "sk-global-only"}}
}`)
	require.NoError(t, os.WriteFile(globalCfg, original, 0o600))

	mgr, err := NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	assert.Contains(t, mgr.GetConfig().CustomProviders, "llm-bridge")
	raw, err := os.ReadFile(globalCfg)
	require.NoError(t, err)
	assert.Equal(t, string(original), string(raw), "an isolated session rewrote the global config")

	require.NoError(t, DeleteCustomProvider("llm-bridge"))
	raw, err = os.ReadFile(globalCfg)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "custom_providers")
	assert.Contains(t, string(raw), `"theme"`, "the rest of the global config was lost")
	again, err := Load()
	require.NoError(t, err)
	assert.NotContains(t, again.CustomProviders, "llm-bridge", "a deleted provider came back")
	mgr, err = NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	assert.NotContains(t, mgr.GetConfig().CustomProviders, "llm-bridge")
}

// An inline entry the migration has to keep (its api_key is not a string)
// is removed from the active config by a delete.
func TestDeleteRemovesAKeptInlineEntryFromTheActiveConfig(t *testing.T) {
	_, repoConfig := isolatedProviderFixture(t)
	cfgPath := filepath.Join(repoConfig, ConfigFileName)
	require.NoError(t, os.WriteFile(cfgPath, []byte(`{
  "theme": "dark",
  "custom_providers": {"num-gateway": {"name": "num-gateway", "endpoint": "https://example.com/v1/chat/completions", "api_key": 12345}}
}`), 0o600))

	cfg, err := Load()
	require.NoError(t, err)
	require.Contains(t, cfg.CustomProviders, "num-gateway")

	require.NoError(t, DeleteCustomProvider("num-gateway"))
	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "num-gateway")
	assert.Contains(t, string(raw), `"theme"`)
	again, err := Load()
	require.NoError(t, err)
	assert.NotContains(t, again.CustomProviders, "num-gateway", "a deleted provider came back")
}

// A providers dir beside an isolated config is not read by any loader.
func TestAProvidersDirBesideAnIsolatedConfigIsIgnored(t *testing.T) {
	home, repoConfig := isolatedProviderFixture(t)
	require.NoError(t, os.WriteFile(filepath.Join(repoConfig, ConfigFileName), []byte(`{}`), 0o600))
	writeProviderFiles(t, filepath.Join(repoConfig, ProvidersDirName), map[string]string{
		"project-only.json": `{"name": "project-only", "endpoint": "https://project.example.com/v1", "model_name": "p"}`,
		"shared.json":       `{"name": "shared", "endpoint": "https://project.example.com/v1", "model_name": "project-model"}`,
	})
	writeProviderFiles(t, filepath.Join(home, "cfg", "sprout", ProvidersDirName), map[string]string{
		"shared.json": `{"name": "shared", "endpoint": "https://global.example.com/v1", "model_name": "global-model"}`,
	})

	fromFiles, err := LoadCustomProviders()
	require.NoError(t, err)
	assert.NotContains(t, fromFiles, "project-only")
	assert.Equal(t, "global-model", fromFiles["shared"].ModelName)

	mgr, err := NewManagerWithLayers(repoConfig, "")
	require.NoError(t, err)
	mgr.EnrichCustomProviders()
	assert.NotContains(t, mgr.GetConfig().CustomProviders, "project-only")
	assert.Equal(t, "global-model", mgr.GetConfig().CustomProviders["shared"].ModelName)

	cfg, err := Load()
	require.NoError(t, err)
	assert.NotContains(t, cfg.CustomProviders, "project-only")
}

// Project-folder layers do not define custom providers.
func TestProjectFolderLayerCustomProvidersAreIgnored(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", "")
	globalDir := filepath.Join(home, "cfg", "sprout")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), []byte(`{}`), 0o600))
	projectFolderDir := filepath.Join(home, "proj", ".sprout")
	require.NoError(t, os.MkdirAll(projectFolderDir, 0o700))
	projectFile := filepath.Join(projectFolderDir, ProjectFolderConfigFileName)
	require.NoError(t, os.WriteFile(projectFile, []byte(`{
  "custom_providers": {"proj-gw": {"name": "proj-gw", "endpoint": "https://example.com/v1", "model_name": "m"}}
}`), 0o600))

	cfg, err := LoadConfigWithLayers(filepath.Join(globalDir, ConfigFileName), projectFile, "")
	require.NoError(t, err)
	assert.NotContains(t, cfg.CustomProviders, "proj-gw")
}

// A manager on a directory other than the active config's reads that
// directory's inline providers without rewriting the file or the global
// providers dir.
func TestAManagerOnAnotherDirLeavesItsConfigAlone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", "")
	otherDir := filepath.Join(home, "other")
	require.NoError(t, os.MkdirAll(otherDir, 0o700))
	cfgPath := filepath.Join(otherDir, ConfigFileName)
	original := []byte(`{
  "custom_providers": {"llm-bridge": {"name": "llm-bridge", "endpoint": "http://127.0.0.1:8080/v1", "model_name": "m1"}}
}`)
	require.NoError(t, os.WriteFile(cfgPath, original, 0o600))

	mgr, err := NewManagerWithLayers(otherDir, "")
	require.NoError(t, err)
	assert.Contains(t, mgr.GetConfig().CustomProviders, "llm-bridge")
	raw, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, string(original), string(raw))
	_, err = os.Stat(filepath.Join(home, "cfg", "sprout", ProvidersDirName, "llm-bridge.json"))
	assert.True(t, os.IsNotExist(err), "a provider file was written for another directory's config")
}

// A relocated config home (SPROUT_CONFIG_DIR, as a runner's dev space sets)
// is the global home: its providers dir is read. SPROUT_CONFIG alone (an
// isolated project folder) is not.
func TestARelocatedConfigHomeHoldsTheGlobalProviders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	devSpace := filepath.Join(home, "dev-space", "config")
	t.Setenv("SPROUT_CONFIG_DIR", devSpace)
	t.Setenv("SPROUT_CONFIG", "")
	writeProviderFiles(t, filepath.Join(devSpace, ProvidersDirName), map[string]string{
		"gateway.json": `{"name": "gateway", "endpoint": "https://example.com/v1", "env_var": "GATEWAY_KEY"}`,
	})
	got, err := LoadCustomProviders()
	require.NoError(t, err)
	assert.Contains(t, got, "gateway")
	dir, err := GetGlobalProvidersDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(devSpace, ProvidersDirName), dir, "providers are saved in the relocated home too")

	t.Setenv("SPROUT_CONFIG_DIR", "")
	t.Setenv("SPROUT_CONFIG", devSpace)
	got, err = LoadCustomProviders()
	require.NoError(t, err)
	assert.NotContains(t, got, "gateway", "an isolated project folder's providers dir is not read")
}

// An active config that keeps its inline block (an api_key the migration
// cannot move) still sees the global providers, the global config's inline
// ones included; a save before deleting one keeps the next save clean.
func TestAKeptInlineBlockStillSeesTheGlobalProviders(t *testing.T) {
	_, repoConfig := isolatedProviderFixture(t)
	t.Setenv("SPROUT_CONFIG_DIR", "")
	globalDir := filepath.Join(filepath.Dir(filepath.Dir(repoConfig)), "cfg", "sprout")
	require.NoError(t, os.MkdirAll(globalDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalDir, ConfigFileName), []byte(`{
  "custom_providers": {"global-gw": {"name": "global-gw", "endpoint": "https://example.com/v1"}}
}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(repoConfig, ConfigFileName), []byte(`{
  "custom_providers": {"num-gateway": {"name": "num-gateway", "endpoint": "https://example.com/v2", "api_key": 12345}}
}`), 0o600))

	cfg, err := Load()
	require.NoError(t, err)
	assert.Contains(t, cfg.CustomProviders, "global-gw", "the global inline provider was dropped")
	assert.Contains(t, cfg.CustomProviders, "num-gateway")

	require.NoError(t, cfg.Save())
	require.NoError(t, DeleteCustomProvider("num-gateway"))
	assert.NoError(t, cfg.Save(), "a save after save-then-delete must not see a conflict")
}
