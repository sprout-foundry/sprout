package configuration

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
