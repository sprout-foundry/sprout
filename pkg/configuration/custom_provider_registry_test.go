package configuration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	providers "github.com/sprout-foundry/sprout/pkg/agent_providers"
	"github.com/sprout-foundry/sprout/pkg/credentials"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeCustomProviderConfigNormalizesEndpoint(t *testing.T) {

	// GetCustomProviderPath always resolves to the global dir
	// (~/.config/sprout/providers/) regardless of SPROUT_CONFIG.
	// Custom providers are user-global resources.
	t.Run("GetCustomProviderPath resolves to global dir regardless of SPROUT_CONFIG", func(t *testing.T) {
		globalHome := t.TempDir()
		scopedDir := t.TempDir()
		t.Setenv("HOME", globalHome)
		t.Setenv("SPROUT_CONFIG", scopedDir)
		t.Setenv("XDG_CONFIG_HOME", "")

		path, err := GetCustomProviderPath("my-provider")
		require.NoError(t, err)

		// Must be under the global HOME dir, NOT the SPROUT_CONFIG-scoped dir
		assert.Contains(t, path, globalHome)
		assert.NotContains(t, path, scopedDir)
		assert.Contains(t, path, "providers")
		assert.Contains(t, path, "my-provider.json")
	})

	cfg, err := NormalizeCustomProviderConfig(CustomProviderConfig{
		Name:     "My-Gateway",
		Endpoint: "https://example.com/v1/models",
		EnvVar:   "MY_GATEWAY_API_KEY",
	})
	require.NoError(t, err)

	assert.Equal(t, "my-gateway", cfg.Name)
	assert.Equal(t, "https://example.com/v1/chat/completions", cfg.Endpoint)
	assert.Equal(t, "https://example.com/v1/models", cfg.ModelsEndpoint())
	assert.True(t, cfg.RequiresAPIKey)
	assert.Equal(t, 32768, cfg.ContextSize)
}

func TestSaveAndLoadCustomProviders(t *testing.T) {
	// SaveCustomProvider writes to the global providers directory
	// (~/.config/sprout/providers/), even when SPROUT_CONFIG points
	// elsewhere. LoadCustomProviders merges from both the scoped dir
	// and the global home dir.
	globalHome := t.TempDir()
	scopedDir := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", scopedDir)
	t.Setenv("XDG_CONFIG_HOME", "")

	err := SaveCustomProvider(CustomProviderConfig{
		Name:     "gateway",
		Endpoint: "https://example.com/v1",
		EnvVar:   "GATEWAY_API_KEY",
	})
	require.NoError(t, err)

	// File must be in the global dir, not scoped
	globalProvidersDir := filepath.Join(globalHome, ".config", "sprout", "providers")
	require.FileExists(t, filepath.Join(globalProvidersDir, "gateway.json"))
	scopedProvidersDir := filepath.Join(scopedDir, "providers")
	_, scopedErr := os.Stat(filepath.Join(scopedProvidersDir, "gateway.json"))
	assert.True(t, os.IsNotExist(scopedErr), "provider file should NOT exist in scoped dir")

	providers, err := LoadCustomProviders()
	require.NoError(t, err)
	require.Contains(t, providers, "gateway")

	assert.Equal(t, "https://example.com/v1/chat/completions", providers["gateway"].Endpoint)
	assert.Equal(t, "GATEWAY_API_KEY", providers["gateway"].EnvVar)
}

func TestConfigSaveOmitsInlineCustomProviders(t *testing.T) {
	globalHome := t.TempDir()
	configDir := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", configDir)
	t.Setenv("XDG_CONFIG_HOME", "")

	cfg := NewConfig()
	cfg.CustomProviders["gateway"] = CustomProviderConfig{
		Name:     "gateway",
		Endpoint: "https://example.com/v1",
	}

	require.NoError(t, SaveCustomProvider(cfg.CustomProviders["gateway"]))
	require.NoError(t, cfg.Save())

	data, err := os.ReadFile(filepath.Join(configDir, ConfigFileName))
	require.NoError(t, err)

	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &raw))
	_, exists := raw["custom_providers"]
	assert.False(t, exists)
}

func TestMigrateConfigFileAPIKeys(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", configDir)

	// Create a config.json with custom_providers containing api_key values
	configPath := filepath.Join(configDir, ConfigFileName)
	configData := `{
  "version": "2.0",
  "custom_providers": {
    "my-gateway": {
      "name": "my-gateway",
      "endpoint": "https://example.com/v1/chat/completions",
      "env_var": "MY_GATEWAY_KEY",
      "api_key": "sk-test-old-key-12345"
    }
  }
}`
	require.NoError(t, os.WriteFile(configPath, []byte(configData), 0600))

	// Call the migration function
	err := MigrateConfigFileAPIKeys(configPath)
	require.NoError(t, err)

	// Verify api_key was removed from config.json
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)

	var rawConfig map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &rawConfig))

	customProviders, ok := rawConfig["custom_providers"].(map[string]interface{})
	require.True(t, ok)

	myGateway, ok := customProviders["my-gateway"].(map[string]interface{})
	require.True(t, ok)

	// Verify api_key was removed
	_, hasAPIKey := myGateway["api_key"]
	assert.False(t, hasAPIKey, "api_key should be removed from config.json")

	// Verify the key was stored in the credential store
	storedKey, _, err := credentials.GetFromActiveBackend("my-gateway")
	require.NoError(t, err)
	assert.Equal(t, "sk-test-old-key-12345", storedKey)
}

func TestMigrateConfigFileAPIKeys_NoAPIKeys(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", configDir)

	// Create a config.json without api_key values
	configPath := filepath.Join(configDir, ConfigFileName)
	configData := `{
  "version": "2.0",
  "custom_providers": {
    "my-gateway": {
      "name": "my-gateway",
      "endpoint": "https://example.com/v1/chat/completions",
      "env_var": "MY_GATEWAY_KEY"
    }
  }
}`
	require.NoError(t, os.WriteFile(configPath, []byte(configData), 0600))

	// Call the migration function
	err := MigrateConfigFileAPIKeys(configPath)
	require.NoError(t, err)

	// Verify config.json is still valid JSON
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)

	var rawConfig map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &rawConfig))

	customProviders, ok := rawConfig["custom_providers"].(map[string]interface{})
	require.True(t, ok)

	myGateway, ok := customProviders["my-gateway"].(map[string]interface{})
	require.True(t, ok)

	// Verify no api_key was added
	_, hasAPIKey := myGateway["api_key"]
	assert.False(t, hasAPIKey, "api_key should not be present")

	// Verify the file is still valid JSON (may have formatting changes but should be valid)
	assert.NotNil(t, rawConfig)
}

func TestMigrateConfigFileAPIKeys_Idempotent(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", configDir)

	// Create a config.json with custom_providers containing api_key values
	configPath := filepath.Join(configDir, ConfigFileName)
	configData := `{
  "version": "2.0",
  "custom_providers": {
    "my-gateway": {
      "name": "my-gateway",
      "endpoint": "https://example.com/v1/chat/completions",
      "env_var": "MY_GATEWAY_KEY",
      "api_key": "sk-test-old-key-12345"
    }
  }
}`
	require.NoError(t, os.WriteFile(configPath, []byte(configData), 0600))

	// Call the migration function twice
	err := MigrateConfigFileAPIKeys(configPath)
	require.NoError(t, err)

	err = MigrateConfigFileAPIKeys(configPath)
	require.NoError(t, err)

	// Verify config.json is still valid and api_key is not present
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)

	var rawConfig map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &rawConfig))

	customProviders, ok := rawConfig["custom_providers"].(map[string]interface{})
	require.True(t, ok)

	myGateway, ok := customProviders["my-gateway"].(map[string]interface{})
	require.True(t, ok)

	_, hasAPIKey := myGateway["api_key"]
	assert.False(t, hasAPIKey, "api_key should be removed after first migration")
}

func TestMigrateConfigFileAPIKeys_MultipleProviders(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", configDir)

	// Create a config.json with multiple custom_providers, some with api_key, some without
	configPath := filepath.Join(configDir, ConfigFileName)
	configData := `{
  "version": "2.0",
  "custom_providers": {
    "provider-with-key": {
      "name": "provider-with-key",
      "endpoint": "https://example1.com/v1/chat/completions",
      "api_key": "sk-key-1"
    },
    "provider-without-key": {
      "name": "provider-without-key",
      "endpoint": "https://example2.com/v1/chat/completions"
    },
    "provider-with-empty-key": {
      "name": "provider-with-empty-key",
      "endpoint": "https://example3.com/v1/chat/completions",
      "api_key": ""
    }
  }
}`
	require.NoError(t, os.WriteFile(configPath, []byte(configData), 0600))

	// Call the migration function
	err := MigrateConfigFileAPIKeys(configPath)
	require.NoError(t, err)

	// Verify config.json
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)

	var rawConfig map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &rawConfig))

	customProviders, ok := rawConfig["custom_providers"].(map[string]interface{})
	require.True(t, ok)

	// Check provider-with-key
	provider1, ok := customProviders["provider-with-key"].(map[string]interface{})
	require.True(t, ok)
	_, hasAPIKey1 := provider1["api_key"]
	assert.False(t, hasAPIKey1, "api_key should be removed from provider-with-key")

	// Check provider-without-key (should remain unchanged)
	provider2, ok := customProviders["provider-without-key"].(map[string]interface{})
	require.True(t, ok)
	_, hasAPIKey2 := provider2["api_key"]
	assert.False(t, hasAPIKey2, "api_key should not be present in provider-without-key")

	// Check provider-with-empty-key (empty api_key should remain unchanged)
	provider3, ok := customProviders["provider-with-empty-key"].(map[string]interface{})
	require.True(t, ok)
	_, hasAPIKey3 := provider3["api_key"]
	assert.True(t, hasAPIKey3, "empty api_key should remain in provider-with-empty-key")

	// Verify only the provider with a non-empty api_key was migrated
	storedKey1, _, err := credentials.GetFromActiveBackend("provider-with-key")
	require.NoError(t, err)
	assert.Equal(t, "sk-key-1", storedKey1)
}

func TestLoad_MigratesConfigFileAPIKeys(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", configDir)

	// Create a config.json with custom_providers containing api_key
	configPath := filepath.Join(configDir, ConfigFileName)
	configData := `{
  "version": "2.0",
  "custom_providers": {
    "my-gateway": {
      "name": "my-gateway",
      "endpoint": "https://example.com/v1/chat/completions",
      "env_var": "MY_GATEWAY_KEY",
      "api_key": "sk-test-old-key-12345"
    }
  }
}`
	require.NoError(t, os.WriteFile(configPath, []byte(configData), 0600))

	// Call Load() which triggers the migration
	cfg, err := Load()
	require.NoError(t, err)
	require.NotNil(t, cfg)

	// Verify the key was migrated to the credential store
	storedKey, _, err := credentials.GetFromActiveBackend("my-gateway")
	require.NoError(t, err)
	assert.Equal(t, "sk-test-old-key-12345", storedKey)

	// Verify the config.json on disk no longer contains api_key
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)

	assert.NotContains(t, string(data), "sk-test-old-key-12345", "api_key should be removed from config.json after Load()")

	// The provider itself moved to its file, without the key.
	providersDir, err := GetGlobalProvidersDir()
	require.NoError(t, err)
	file, err := os.ReadFile(filepath.Join(providersDir, "my-gateway.json"))
	require.NoError(t, err, "the inline provider did not reach its file")
	assert.NotContains(t, string(file), "sk-test-old-key-12345", "the api_key reached the provider file")
	assert.Contains(t, cfg.CustomProviders, "my-gateway")
}

func TestMigrateConfigFileAPIKeys_NonStringAPIKey(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", configDir)

	// Create a config.json with a non-string api_key (should be silently left alone)
	configPath := filepath.Join(configDir, ConfigFileName)
	configData := `{
  "version": "2.0",
  "custom_providers": {
    "numeric-key": {
      "name": "numeric-key",
      "endpoint": "https://example.com/v1/chat/completions",
      "api_key": 12345
    }
  }
}`
	require.NoError(t, os.WriteFile(configPath, []byte(configData), 0600))

	err := MigrateConfigFileAPIKeys(configPath)
	require.NoError(t, err)

	// Verify the non-string api_key was not migrated
	storedKey, _, err := credentials.GetFromActiveBackend("numeric-key")
	require.NoError(t, err)
	assert.Equal(t, "", storedKey, "non-string api_key should not be migrated to credential store")

	// Verify the config.json is still valid and has the api_key field untouched
	data, err := os.ReadFile(configPath)
	require.NoError(t, err)

	var rawConfig map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &rawConfig))

	customProviders, ok := rawConfig["custom_providers"].(map[string]interface{})
	require.True(t, ok)

	numericProvider, ok := customProviders["numeric-key"].(map[string]interface{})
	require.True(t, ok)

	// The api_key should still be present (non-string values are not migrated)
	_, hasAPIKey := numericProvider["api_key"]
	assert.True(t, hasAPIKey, "non-string api_key should remain untouched")
}

func TestMigrateEmbeddedAPIKeys_MigratesKey(t *testing.T) {
	globalHome := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	// Create a provider JSON file with an embedded api_key
	providersDir, err := GetProvidersDir()
	require.NoError(t, err)
	providerFile := filepath.Join(providersDir, "my-provider.json")
	require.NoError(t, os.WriteFile(providerFile, []byte(`{
  "name": "my-provider",
  "endpoint": "https://example.com/v1/chat/completions",
  "env_var": "MY_PROVIDER_KEY",
  "api_key": "sk-legacy-embedded-key-12345"
}`), 0600))

	providers := map[string]CustomProviderConfig{
		"my-provider": {Name: "my-provider", Endpoint: "https://example.com/v1/chat/completions"},
	}
	require.NoError(t, MigrateEmbeddedAPIKeys(providers))

	// Verify api_key was removed from the provider JSON file
	data, err := os.ReadFile(providerFile)
	require.NoError(t, err)
	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &raw))
	_, hasAPIKey := raw["api_key"]
	assert.False(t, hasAPIKey, "api_key should be removed from provider JSON file")

	// Verify the key was migrated to the credential store
	storedKey, _, err := credentials.GetFromActiveBackend("my-provider")
	require.NoError(t, err)
	assert.Equal(t, "sk-legacy-embedded-key-12345", storedKey)

	// Verify the marker file was created
	markerPath := filepath.Join(providersDir, apiKeysMigratedMarker)
	_, err = os.Stat(markerPath)
	assert.NoError(t, err, "migration marker should be created")
}

func TestMigrateEmbeddedAPIKeys_SkipsWhenMarkerExists(t *testing.T) {
	globalHome := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	providersDir, err := GetProvidersDir()
	require.NoError(t, err)

	// Pre-create the marker
	markerPath := filepath.Join(providersDir, apiKeysMigratedMarker)
	require.NoError(t, os.WriteFile(markerPath, nil, 0600))

	// Create a provider JSON file with an embedded api_key
	providerFile := filepath.Join(providersDir, "my-provider.json")
	require.NoError(t, os.WriteFile(providerFile, []byte(`{
  "name": "my-provider",
  "endpoint": "https://example.com/v1/chat/completions",
  "api_key": "sk-should-not-migrate"
}`), 0600))

	providers := map[string]CustomProviderConfig{
		"my-provider": {Name: "my-provider", Endpoint: "https://example.com/v1/chat/completions"},
	}
	require.NoError(t, MigrateEmbeddedAPIKeys(providers))

	// api_key should NOT be migrated because the marker already exists
	storedKey, _, err := credentials.GetFromActiveBackend("my-provider")
	require.NoError(t, err)
	assert.Equal(t, "", storedKey, "api_key should not be migrated when marker already exists")

	// api_key should still be present in the file
	data, err := os.ReadFile(providerFile)
	require.NoError(t, err)
	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &raw))
	_, hasAPIKey := raw["api_key"]
	assert.True(t, hasAPIKey, "api_key should remain in file when marker exists")
}

func TestMigrateEmbeddedAPIKeys_Idempotent(t *testing.T) {
	globalHome := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	providersDir, err := GetProvidersDir()
	require.NoError(t, err)

	providerFile := filepath.Join(providersDir, "my-provider.json")
	require.NoError(t, os.WriteFile(providerFile, []byte(`{
  "name": "my-provider",
  "endpoint": "https://example.com/v1/chat/completions",
  "api_key": "sk-test-key"
}`), 0600))

	providers := map[string]CustomProviderConfig{
		"my-provider": {Name: "my-provider", Endpoint: "https://example.com/v1/chat/completions"},
	}

	// First call migrates and creates marker
	require.NoError(t, MigrateEmbeddedAPIKeys(providers))

	// Second call is a no-op due to marker
	require.NoError(t, MigrateEmbeddedAPIKeys(providers))

	// Verify key was migrated exactly once
	storedKey, _, err := credentials.GetFromActiveBackend("my-provider")
	require.NoError(t, err)
	assert.Equal(t, "sk-test-key", storedKey)

	// Marker should exist
	markerPath := filepath.Join(providersDir, apiKeysMigratedMarker)
	_, err = os.Stat(markerPath)
	assert.NoError(t, err, "migration marker should exist after first call")
}

func TestMigrateEmbeddedAPIKeys_CreatesMarkerWithNoProviders(t *testing.T) {
	globalHome := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	providersDir, err := GetProvidersDir()
	require.NoError(t, err)

	// No provider files, empty providers map
	providers := map[string]CustomProviderConfig{}
	require.NoError(t, MigrateEmbeddedAPIKeys(providers))

	// Marker should still be created
	markerPath := filepath.Join(providersDir, apiKeysMigratedMarker)
	_, err = os.Stat(markerPath)
	assert.NoError(t, err, "migration marker should be created even with no providers")
}

func TestMigrateEmbeddedAPIKeys_SkipsFilesWithoutAPIKey(t *testing.T) {
	globalHome := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	providersDir, err := GetProvidersDir()
	require.NoError(t, err)

	// Provider JSON without api_key
	providerFile := filepath.Join(providersDir, "my-provider.json")
	require.NoError(t, os.WriteFile(providerFile, []byte(`{
  "name": "my-provider",
  "endpoint": "https://example.com/v1/chat/completions",
  "env_var": "MY_PROVIDER_KEY"
}`), 0600))

	providers := map[string]CustomProviderConfig{
		"my-provider": {Name: "my-provider", Endpoint: "https://example.com/v1/chat/completions"},
	}
	require.NoError(t, MigrateEmbeddedAPIKeys(providers))

	// File should be untouched
	data, err := os.ReadFile(providerFile)
	require.NoError(t, err)
	assert.Contains(t, string(data), "env_var")

	// Marker should still be created
	markerPath := filepath.Join(providersDir, apiKeysMigratedMarker)
	_, err = os.Stat(markerPath)
	assert.NoError(t, err, "migration marker should be created even when no api_keys found")
}

func TestMigrateEmbeddedAPIKeys_SkipsEmptyAPIKey(t *testing.T) {
	globalHome := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")

	providersDir, err := GetProvidersDir()
	require.NoError(t, err)

	// Provider JSON with empty api_key
	providerFile := filepath.Join(providersDir, "my-provider.json")
	require.NoError(t, os.WriteFile(providerFile, []byte(`{
  "name": "my-provider",
  "endpoint": "https://example.com/v1/chat/completions",
  "api_key": ""
}`), 0600))

	providers := map[string]CustomProviderConfig{
		"my-provider": {Name: "my-provider", Endpoint: "https://example.com/v1/chat/completions"},
	}
	require.NoError(t, MigrateEmbeddedAPIKeys(providers))

	// Empty api_key should remain in the file (not migrated, not deleted)
	data, err := os.ReadFile(providerFile)
	require.NoError(t, err)
	var raw map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &raw))
	apiKey, hasAPIKey := raw["api_key"].(string)
	assert.True(t, hasAPIKey, "empty api_key should remain in file")
	assert.Equal(t, "", apiKey)

	// Nothing should be in the credential store
	storedKey, _, err := credentials.GetFromActiveBackend("my-provider")
	require.NoError(t, err)
	assert.Equal(t, "", storedKey)
}

// TestToProviderConfig_DefaultsEmptyBillingTypeToSubscription is a regression
// test for the bug where custom providers (e.g. `ai-worker`) added via
// ~/.config/sprout/providers/*.json had no embedded catalog entry, so
// BillingTypeResolved() fell through to its pay_per_token default. That
// caused the cost tracker to estimate a fake "charged cost" from the live
// pricing catalog even though the user pays nothing per token (subscription
// gateway with flat monthly fee). The fix in ToProviderConfig() defaults an
// empty BillingType on a custom provider to providers.BillingSubscription,
// so the cost-tracker gate at seed_provider.go:165-171 (which only fills
// chargedCost via the pricing fallback when billingType == BillingPayPerToken)
// correctly produces a $0 charged cost for these providers.
//
// Localhost/127.0.0.1 endpoints default to BillingFree instead — those are
// self-hosted (e.g., Ollama) and zero-marginal-cost regardless of plan intent.
func TestToProviderConfig_DefaultsEmptyBillingTypeToSubscription(t *testing.T) {
	t.Run("empty BillingType defaults to subscription", func(t *testing.T) {
		cfg := CustomProviderConfig{
			Name:     "ai-worker",
			Endpoint: "https://ai-worker.example.com/v1",
			EnvVar:   "AI_WORKER_API_KEY",
		}
		// Sanity: the input really has no billing_type set.
		require.Equal(t, "", cfg.BillingType)

		pc, err := cfg.ToProviderConfig()
		require.NoError(t, err)
		require.NotNil(t, pc)

		// Explicit subscription, so BillingTypeResolved() won't fall through
		// to its pay_per_token heuristic.
		assert.Equal(t, providers.BillingSubscription, pc.BillingType)
		assert.Equal(t, "subscription", pc.BillingType)

		// And critically: BillingTypeResolved() agrees with the explicit value,
		// which means the cost tracker won't fill a fake charged cost via the
		// pricing fallback for this provider.
		assert.Equal(t, providers.BillingSubscription, pc.BillingTypeResolved())
	})

	t.Run("localhost endpoint defaults to free (self-hosted)", func(t *testing.T) {
		cases := []string{
			"http://localhost:11434/v1",
			"http://127.0.0.1:11434/v1",
			"http://LOCALHOST:11434/v1", // case-insensitive match
		}
		for _, ep := range cases {
			t.Run(ep, func(t *testing.T) {
				cfg := CustomProviderConfig{
					Name:     "ollama-local",
					Endpoint: ep,
					EnvVar:   "",
				}
				require.Equal(t, "", cfg.BillingType)

				pc, err := cfg.ToProviderConfig()
				require.NoError(t, err)
				assert.Equal(t, providers.BillingFree, pc.BillingType,
					"localhost endpoint %q should default to free", ep)
			})
		}
	})

	t.Run("explicit subscription BillingType is preserved", func(t *testing.T) {
		cfg := CustomProviderConfig{
			Name:        "ai-worker",
			Endpoint:    "https://ai-worker.example.com/v1",
			EnvVar:      "AI_WORKER_API_KEY",
			BillingType: providers.BillingSubscription,
		}

		pc, err := cfg.ToProviderConfig()
		require.NoError(t, err)
		assert.Equal(t, providers.BillingSubscription, pc.BillingType)
	})

	t.Run("explicit pay_per_token BillingType is preserved", func(t *testing.T) {
		cfg := CustomProviderConfig{
			Name:        "pay-as-you-go",
			Endpoint:    "https://pay.example.com/v1",
			EnvVar:      "PAY_API_KEY",
			BillingType: providers.BillingPayPerToken,
		}

		pc, err := cfg.ToProviderConfig()
		require.NoError(t, err)
		assert.Equal(t, providers.BillingPayPerToken, pc.BillingType)
	})

	t.Run("explicit free BillingType is preserved", func(t *testing.T) {
		cfg := CustomProviderConfig{
			Name:        "self-hosted",
			Endpoint:    "https://selfhosted.example.com/v1",
			EnvVar:      "SELF_HOSTED_API_KEY",
			BillingType: providers.BillingFree,
		}

		pc, err := cfg.ToProviderConfig()
		require.NoError(t, err)
		assert.Equal(t, providers.BillingFree, pc.BillingType)
	})

	t.Run("explicit free on localhost endpoint still resolves to free", func(t *testing.T) {
		cfg := CustomProviderConfig{
			Name:        "ollama-local-explicit",
			Endpoint:    "http://localhost:11434/v1",
			EnvVar:      "",
			BillingType: providers.BillingFree,
		}
		pc, err := cfg.ToProviderConfig()
		require.NoError(t, err)
		assert.Equal(t, providers.BillingFree, pc.BillingType)
	})

	t.Run("default helper returns subscription for empty + non-localhost", func(t *testing.T) {
		assert.Equal(t, providers.BillingSubscription, defaultCustomProviderBillingType("", "https://example.com/v1"))
		assert.Equal(t, providers.BillingSubscription, defaultCustomProviderBillingType("subscription", "https://example.com/v1"))
		assert.Equal(t, providers.BillingPayPerToken, defaultCustomProviderBillingType("pay_per_token", "https://example.com/v1"))
		assert.Equal(t, providers.BillingFree, defaultCustomProviderBillingType("free", "https://example.com/v1"))
	})

	t.Run("default helper returns free for empty + localhost", func(t *testing.T) {
		assert.Equal(t, providers.BillingFree, defaultCustomProviderBillingType("", "http://localhost:11434/v1"))
		assert.Equal(t, providers.BillingFree, defaultCustomProviderBillingType("", "http://127.0.0.1:11434/v1"))
	})

	t.Run("explicit values win over localhost heuristic", func(t *testing.T) {
		// User explicitly said pay_per_token on a localhost endpoint? Honor it.
		assert.Equal(t, providers.BillingPayPerToken,
			defaultCustomProviderBillingType("pay_per_token", "http://localhost:11434/v1"))
		assert.Equal(t, providers.BillingSubscription,
			defaultCustomProviderBillingType("subscription", "http://127.0.0.1:11434/v1"))
	})
}

// TestLoadCustomProviders_FallsBackToGlobalHomeDir verifies that when
// SPROUT_CONFIG points to a project project folder but custom provider
// files actually live in the global home dir (~/.config/sprout/
// providers/), LoadCustomProviders still finds them. This is the
// regression for /provider listing providers that the switch path
// then refused to register.
func TestLoadCustomProviders_FallsBackToGlobalHomeDir(t *testing.T) {
	// Fake "global home" with a providers dir holding a real provider file.
	// getDefaultConfigDir() honors XDG_CONFIG_HOME first, so that's the
	// cheapest env var to point at a temp dir without touching HOME.
	fakeHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", fakeHome)
	t.Setenv("HOME", fakeHome)

	globalProviders := filepath.Join(fakeHome, "sprout", "providers")
	require.NoError(t, os.MkdirAll(globalProviders, 0o700))
	require.NoError(t, os.WriteFile(
		filepath.Join(globalProviders, "ai-worker.json"),
		[]byte(`{
  "name": "ai-worker",
  "endpoint": "https://example.com/v1/chat/completions",
  "model_name": "qwen3.6-27b",
  "requires_api_key": true,
  "env_var": "AI_WORKER_API_KEY"
}`),
		0o600,
	))

	// Now point SPROUT_CONFIG at a *different* directory — the user's
	// project project folder. Its providers/ dir is intentionally empty so
	// the only place "ai-worker" can come from is the global home dir.
	projDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", projDir)
	require.NoError(t, os.MkdirAll(filepath.Join(projDir, "providers"), 0o700))

	got, err := LoadCustomProviders()
	require.NoError(t, err)
	require.Contains(t, got, "ai-worker",
		"LoadCustomProviders must surface providers from the global home dir "+
			"even when SPROUT_CONFIG points to a project folder dir")
	assert.Equal(t, "qwen3.6-27b", got["ai-worker"].ModelName)
}

// TestLoadCustomProviders_MergesScopedAndGlobal verifies the merge
// semantics: providers from both the SPROUT_CONFIG-scoped dir and the
// global home dir are returned. Without the merge, the factory's
// switch path would silently miss whichever side the listing path
// showed, depending on which manager construction the chat agent used.
func TestLoadCustomProviders_MergesScopedAndGlobal(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", fakeHome)
	t.Setenv("HOME", fakeHome)

	// "global" provider
	globalProviders := filepath.Join(fakeHome, "sprout", "providers")
	require.NoError(t, os.MkdirAll(globalProviders, 0o700))
	require.NoError(t, os.WriteFile(
		filepath.Join(globalProviders, "alan-box.json"),
		[]byte(`{
  "name": "alan-box",
  "endpoint": "https://example.com/v1/chat/completions",
  "model_name": "qwen3.6-27b"
}`),
		0o600,
	))

	// SPROUT_CONFIG points at a project dir that has its OWN provider.
	projDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", projDir)
	require.NoError(t, os.MkdirAll(filepath.Join(projDir, "providers"), 0o700))
	require.NoError(t, os.WriteFile(
		filepath.Join(projDir, "providers", "local.json"),
		[]byte(`{
  "name": "local",
  "endpoint": "http://127.0.0.1:11434/v1/chat/completions",
  "model_name": "qwen3-coder"
}`),
		0o600,
	))

	got, err := LoadCustomProviders()
	require.NoError(t, err)
	assert.Contains(t, got, "alan-box", "global provider should be present")
	assert.Contains(t, got, "local", "scoped provider should be present")
}

// TestLoadCustomProviders_ScopedOverridesGlobal verifies that when the same
// provider name exists in both dirs, the SPROUT_CONFIG-scoped dir wins —
// the project-scoped override the layered manager documents ("global-first
// with optional project-scoped overrides"). Both paths must agree on the
// winner, or the endpoint the listing shows and the endpoint the factory
// creates can silently differ.
func TestLoadCustomProviders_ScopedOverridesGlobal(t *testing.T) {
	fakeHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", fakeHome)
	t.Setenv("HOME", fakeHome)

	globalProviders := filepath.Join(fakeHome, "sprout", "providers")
	require.NoError(t, os.MkdirAll(globalProviders, 0o700))
	require.NoError(t, os.WriteFile(
		filepath.Join(globalProviders, "shared.json"),
		[]byte(`{
  "name": "shared",
  "endpoint": "https://global.example.com/v1/chat/completions",
  "model_name": "global-model"
}`),
		0o600,
	))

	projDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", projDir)
	require.NoError(t, os.MkdirAll(filepath.Join(projDir, "providers"), 0o700))
	require.NoError(t, os.WriteFile(
		filepath.Join(projDir, "providers", "shared.json"),
		[]byte(`{
  "name": "shared",
  "endpoint": "https://scoped.example.com/v1/chat/completions",
  "model_name": "scoped-model"
}`),
		0o600,
	))

	got, err := LoadCustomProviders()
	require.NoError(t, err)
	require.Contains(t, got, "shared")
	assert.Equal(t, "scoped-model", got["shared"].ModelName,
		"the scoped dir is the project override and must win name conflicts, matching the layered manager")
}

// TestDeleteCustomProvider_GlobalScopedSplitBrain is the regression test
// for the exact bug the user hit: a provider saved to the global dir
// (~/.config/sprout/providers/) could not be deleted when SPROUT_CONFIG
// pointed at a different dir, because DeleteCustomProvider resolved the
// path via SPROUT_CONFIG. After the fix, DeleteCustomProvider always
// deletes from the global dir (plus cleans up any stale scoped copy).
func TestDeleteCustomProvider_GlobalScopedSplitBrain(t *testing.T) {
	globalHome := t.TempDir()
	scopedDir := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", scopedDir)
	t.Setenv("XDG_CONFIG_HOME", "")

	// Save a provider — goes to the global dir now.
	err := SaveCustomProvider(CustomProviderConfig{
		Name:     "ai-worker",
		Endpoint: "https://example.com/v1",
		EnvVar:   "AI_WORKER_API_KEY",
	})
	require.NoError(t, err)

	// Verify it's in the global dir.
	globalProvidersDir := filepath.Join(globalHome, ".config", "sprout", "providers")
	require.FileExists(t, filepath.Join(globalProvidersDir, "ai-worker.json"))

	// Verify it loads.
	providers, err := LoadCustomProviders()
	require.NoError(t, err)
	require.Contains(t, providers, "ai-worker")

	// Delete it — this used to silently no-op because it tried to delete
	// from the scoped dir, leaving the global file in place.
	require.NoError(t, DeleteCustomProvider("ai-worker"))

	// File must be gone from global dir.
	require.NoFileExists(t, filepath.Join(globalProvidersDir, "ai-worker.json"))

	// Must no longer be loadable.
	providers, err = LoadCustomProviders()
	require.NoError(t, err)
	assert.NotContains(t, providers, "ai-worker")
}

// TestDeleteCustomProvider_CleansScopedStaleCopy verifies that
// DeleteCustomProvider also removes a stale copy from the scoped dir
// when one exists (backward compat for providers saved before the
// global-only fix).
func TestDeleteCustomProvider_CleansScopedStaleCopy(t *testing.T) {
	globalHome := t.TempDir()
	scopedDir := t.TempDir()
	t.Setenv("HOME", globalHome)
	t.Setenv("SPROUT_CONFIG", scopedDir)
	t.Setenv("XDG_CONFIG_HOME", "")

	staleJSON := `{"name":"stale-prov","endpoint":"https://example.com/v1/chat/completions","requires_api_key":false}`

	// Place stale copies in both dirs (simulating pre-fix state).
	globalProvidersDir := filepath.Join(globalHome, ".config", "sprout", "providers")
	require.NoError(t, os.MkdirAll(globalProvidersDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(globalProvidersDir, "stale-prov.json"), []byte(staleJSON), 0o600))

	scopedProvidersDir := filepath.Join(scopedDir, "providers")
	require.NoError(t, os.MkdirAll(scopedProvidersDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(scopedProvidersDir, "stale-prov.json"), []byte(staleJSON), 0o600))

	// Delete must remove from BOTH dirs.
	require.NoError(t, DeleteCustomProvider("stale-prov"))

	require.NoFileExists(t, filepath.Join(globalProvidersDir, "stale-prov.json"))
	require.NoFileExists(t, filepath.Join(scopedProvidersDir, "stale-prov.json"))
}

// A custom provider can bound a stalled stream without shortening its whole
// request: the first-chunk and idle deadlines carry through, the request
// timeout stays chunk_timeout_ms.
func TestToProviderConfig_StreamDeadlines(t *testing.T) {
	cfg := CustomProviderConfig{
		Name:                "llm-bridge",
		Endpoint:            "http://127.0.0.1:8080/v1",
		ChunkTimeoutMs:      900000,
		FirstChunkTimeoutMs: 120000,
		IdleChunkTimeoutMs:  60000,
	}
	pc, err := cfg.ToProviderConfig()
	require.NoError(t, err)
	assert.Equal(t, 2*time.Minute, pc.GetFirstChunkTimeout())
	assert.Equal(t, time.Minute, pc.GetIdleChunkTimeout())
	assert.Equal(t, 15*time.Minute, pc.GetStreamingTimeout())
}
