package configuration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

func TestInitialize_DebugPrintConfig(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	config := NewConfig()
	config.LastUsedProvider = "openrouter"
	config.Version = "2.1"
	apiKeys, err := LoadAPIKeys()
	require.NoError(t, err)
	assert.NotPanics(t, func() {
		DebugPrintConfig(config, apiKeys)
	})
}

func TestInitialize_GetAvailableProviders(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	providers := GetAvailableProviders()
	assert.NotEmpty(t, providers, "should have at least some providers")
	providerSet := make(map[string]bool)
	for _, p := range providers {
		providerSet[p] = true
	}
	assert.True(t, providerSet["ollama-local"], "should include ollama-local")
	assert.True(t, providerSet["editor"], "should include editor")
	assert.False(t, providerSet["test"], "test must not be a selectable provider")
}

func TestInitialize_LoadOrInitConfig_SkipPrompt(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	config, err := LoadOrInitConfig(true)
	require.NoError(t, err)
	require.NotNil(t, config)
	assert.Equal(t, "2.1", config.Version)
}

func TestInitialize_ValidateProviderSetup_Editor(t *testing.T) {
	err := validateProviderSetup("editor")
	assert.NoError(t, err, "editor mode should always validate")
}

func TestInitialize_ValidateProviderSetup_Empty(t *testing.T) {
	err := validateProviderSetup("")
	assert.Error(t, err, "empty provider should fail validation")
}

func TestInitialize_ValidateProviderSetup_Test(t *testing.T) {
	t.Setenv("CI", "1")
	defer t.Setenv("CI", "")
	err := validateProviderSetup("test")
	assert.NoError(t, err, "test provider should validate")
}

func TestInitialize_ShowWelcomeMessage(t *testing.T) {
	assert.NotPanics(t, func() {
		ShowWelcomeMessage()
	})
}

func TestInitialize_ShowNextSteps(t *testing.T) {
	assert.NotPanics(t, func() {
		ShowNextSteps("editor", "/tmp/test-config")
	})
	assert.NotPanics(t, func() {
		ShowNextSteps("openrouter", "/tmp/test-config")
	})
}

func TestInitialize_CIEnvironment(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("CI", "1")
	config, apiKeys, err := Initialize()
	require.NoError(t, err)
	require.NotNil(t, config)
	require.NotNil(t, apiKeys)
}

func TestInitialize_CISignedIn_PlatformDefault(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	// The global dir is read for custom providers — keep real ones out.
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("CI", "1")
	t.Setenv("GITHUB_ACTIONS", "")
	for _, p := range KnownProviderNames() {
		metadata, err := GetProviderAuthMetadata(p)
		if err != nil || metadata.EnvVar == "" {
			continue
		}
		t.Setenv(metadata.EnvVar, "")
	}
	withPlatformSignIn(t, true)

	config, _, err := Initialize()
	require.NoError(t, err)
	require.NotNil(t, config)
	assert.Equal(t, "platform", config.LastUsedProvider, "a signed-in install with no keys must default to the platform")
}

func TestInitialize_CISignedInWithStoredCredential_StoredWins(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	// The global dir is read for custom providers — keep real ones out.
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("CI", "1")
	t.Setenv("GITHUB_ACTIONS", "")
	for _, p := range KnownProviderNames() {
		metadata, err := GetProviderAuthMetadata(p)
		if err != nil || metadata.EnvVar == "" {
			continue
		}
		t.Setenv(metadata.EnvVar, "")
	}
	// A user who stored an API key outside the environment has an explicit
	// choice — the platform default must not shadow it.
	require.NoError(t, credentials.SetToActiveBackend("openai", "sk-test-12345"))
	withPlatformSignIn(t, true)

	config, _, err := Initialize()
	require.NoError(t, err)
	require.NotNil(t, config)
	assert.Equal(t, "openai", config.LastUsedProvider, "stored credential must beat the platform default")
}

func TestHasProviderAuth_LocalProviders(t *testing.T) {
	assert.True(t, HasProviderAuth("ollama-local"))
	assert.True(t, HasProviderAuth("test"))
	assert.True(t, HasProviderAuth("editor"))
}

// TestInitialize_CISignedIn_NeedsSetupPlatformDefault covers the same gate on
// the needsSetup-only path: a persisted LastUsedProvider that requires a key
// (openai) with no credentials anywhere resolves to the platform, not the
// test provider — the platform is available and needs none.
func TestInitialize_CISignedIn_NeedsSetupPlatformDefault(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	// The global dir is read for custom providers — keep real ones out.
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("CI", "1")
	t.Setenv("GITHUB_ACTIONS", "")
	for _, p := range KnownProviderNames() {
		metadata, err := GetProviderAuthMetadata(p)
		if err != nil || metadata.EnvVar == "" {
			continue
		}
		t.Setenv(metadata.EnvVar, "")
	}
	seeded := NewConfig()
	seeded.LastUsedProvider = "openai"
	require.NoError(t, seeded.Save())
	withPlatformSignIn(t, true)

	config, _, err := Initialize()
	require.NoError(t, err)
	require.NotNil(t, config)
	assert.Equal(t, "platform", config.LastUsedProvider, "signed-in, credential-less needsSetup install must default to the platform")
}

// TestInitialize_CISignedIn_PlaintextEnvKeyWins pins that a key injected via
// the plaintext blob is explicit user choice — the platform default must not
// shadow it, and the chain must pick the provider it names.
func TestInitialize_CISignedIn_PlaintextEnvKeyWins(t *testing.T) {
	t.Setenv("SPROUT_CONFIG", t.TempDir())
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("CI", "1")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("SPROUT_API_KEYS_JSON", `{"openai":"sk-plaintext-test"}`)
	for _, p := range KnownProviderNames() {
		metadata, err := GetProviderAuthMetadata(p)
		if err != nil || metadata.EnvVar == "" {
			continue
		}
		t.Setenv(metadata.EnvVar, "")
	}
	withPlatformSignIn(t, true)

	config, _, err := Initialize()
	require.NoError(t, err)
	require.NotNil(t, config)
	assert.Equal(t, "openai", config.LastUsedProvider, "plaintext blob key must beat the platform default")
}
