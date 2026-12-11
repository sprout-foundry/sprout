package credentials

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/envutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

// TestOSKeyringBackend_SetGetDelete tests full round-trip using MockInit
func TestOSKeyringBackend_SetGetDelete(t *testing.T) {
	// Initialize mock keyring (in-memory store)
	keyring.MockInit()
	backend := NewOSKeyringBackend()

	// Test Set
	err := backend.Set("test-provider", "test-secret-value")
	require.NoError(t, err)

	// Test Get
	value, err := backend.Get("test-provider")
	require.NoError(t, err)
	assert.Equal(t, "test-secret-value", value)

	// Test Delete
	err = backend.Delete("test-provider")
	require.NoError(t, err)

	// Verify deleted
	value, err = backend.Get("test-provider")
	require.NoError(t, err)
	assert.Equal(t, "", value)
}

// TestOSKeyringBackend_GetNotFound returns empty, no error
func TestOSKeyringBackend_GetNotFound(t *testing.T) {
	keyring.MockInit()

	backend := NewOSKeyringBackend()

	value, err := backend.Get("non-existent-provider")
	require.NoError(t, err)
	assert.Equal(t, "", value)
}

// TestOSKeyringBackend_DeleteNotFound should not error
func TestOSKeyringBackend_DeleteNotFound(t *testing.T) {
	keyring.MockInit()

	backend := NewOSKeyringBackend()

	err := backend.Delete("non-existent-provider")
	require.NoError(t, err)
}

// TestOSKeyringBackend_EmptyProvider returns error
func TestOSKeyringBackend_EmptyProvider(t *testing.T) {
	keyring.MockInit()

	backend := NewOSKeyringBackend()

	// Empty provider should error
	err := backend.Set("", "value")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider name cannot be empty")

	_, err = backend.Get("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider name cannot be empty")

	err = backend.Delete("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider name cannot be empty")
}

// TestFileBackend_SetGetDelete tests full round-trip using temp dir
func TestFileBackend_SetGetDelete(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	backend := NewFileBackend()

	// Test Set
	err := backend.Set("test-provider", "test-secret-value")
	require.NoError(t, err)

	// Test Get
	value, err := backend.Get("test-provider")
	require.NoError(t, err)
	assert.Equal(t, "test-secret-value", value)

	// Test Delete
	err = backend.Delete("test-provider")
	require.NoError(t, err)

	// Verify deleted
	value, err = backend.Get("test-provider")
	require.NoError(t, err)
	assert.Equal(t, "", value)
}

// TestFileBackend_GetNotFound returns empty, no error
func TestFileBackend_GetNotFound(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	backend := NewFileBackend()

	value, err := backend.Get("non-existent-provider")
	require.NoError(t, err)
	assert.Equal(t, "", value)
}

// TestFileBackend_EmptyProvider returns error
func TestFileBackend_EmptyProvider(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	backend := NewFileBackend()

	// Empty provider should error
	err := backend.Set("", "value")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider name cannot be empty")

	_, err = backend.Get("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider name cannot be empty")

	err = backend.Delete("")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "provider name cannot be empty")
}

// TestGetStorageBackend_AutoDetect with mocked keyring should auto-detect keyring
func TestGetStorageBackend_AutoDetect(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Clear any persisted mode (global root is the isolated HOME from TestMain)
	globalRoot, err := envutil.GlobalConfigDir()
	require.NoError(t, err)
	_ = os.Remove(filepath.Join(globalRoot, "credentials", backendModeFileName))
	_ = os.Remove(filepath.Join(tmpDir, "credentials", backendModeFileName))

	// Mock keyring is available
	keyring.MockInit()

	// Clear env var
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "")

	// Opt into the autodetect path despite running in a test binary.  See
	// resolveBackend() in backend.go for the rationale.
	t.Setenv("SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT", "1")

	backend, err := GetStorageBackend()
	require.NoError(t, err)

	// Should auto-detect and use keyring
	_, ok := backend.(*OSKeyringBackend)
	assert.True(t, ok, "expected OSKeyringBackend after auto-detect")

	// Should have persisted the mode
	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "keyring", mode)
}

// TestGetStorageBackend_ForceFile SPROUT_CREDENTIAL_BACKEND=file should return FileBackend
func TestGetStorageBackend_ForceFile(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force file backend via env var
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")

	backend, err := GetStorageBackend()
	require.NoError(t, err)

	_, ok := backend.(*FileBackend)
	assert.True(t, ok, "expected FileBackend when forced via env var")
}

// TestGetStorageBackend_ForceKeyring SPROUT_CREDENTIAL_BACKEND=keyring should return OSKeyringBackend
func TestGetStorageBackend_ForceKeyring(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	backend, err := GetStorageBackend()
	require.NoError(t, err)

	_, ok := backend.(*OSKeyringBackend)
	assert.True(t, ok, "expected OSKeyringBackend when forced via env var")
}

// TestGetStorageBackend_PersistedMode uses persisted mode
func TestGetStorageBackend_PersistedMode(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Set persisted mode to file
	err := SetStorageMode("file")
	require.NoError(t, err)

	// Clear env var
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "")

	backend, err := GetStorageBackend()
	require.NoError(t, err)

	_, ok := backend.(*FileBackend)
	assert.True(t, ok, "expected FileBackend from persisted mode")
}

// TestMigrateFileToKeyring set up file with keys, migrate to keyring, verify keyring has them
func TestMigrateFileToKeyring(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Set up file backend with some keys
	fileBackend := NewFileBackend()
	err := fileBackend.Set("openai", "sk-openai-123")
	require.NoError(t, err)
	err = fileBackend.Set("anthropic", "sk-anthropic-456")
	require.NoError(t, err)

	// Initialize mock keyring
	keyring.MockInit()

	// Migrate to keyring
	migrated, err := MigrateFileToKeyring(false) // Don't clear file
	require.NoError(t, err)
	assert.Len(t, migrated, 2)
	assert.Contains(t, migrated, "openai")
	assert.Contains(t, migrated, "anthropic")

	// Verify keyring has the keys
	keyringBackend := NewOSKeyringBackend()
	value, err := keyringBackend.Get("openai")
	require.NoError(t, err)
	assert.Equal(t, "sk-openai-123", value)

	value, err = keyringBackend.Get("anthropic")
	require.NoError(t, err)
	assert.Equal(t, "sk-anthropic-456", value)

	// Verify tracking file exists
	providers, err := getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.Contains(t, providers, "openai")
	assert.Contains(t, providers, "anthropic")
}

// TestMigrateKeyringToFile reverse migration
func TestMigrateKeyringToFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Initialize mock keyring and set some keys
	keyring.MockInit()
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("openai", "sk-openai-123")
	require.NoError(t, err)
	err = keyringBackend.Set("anthropic", "sk-anthropic-456")
	require.NoError(t, err)

	// Manually add to tracking (since mock keyring doesn't auto-track)
	err = addTrackedProvider("openai")
	require.NoError(t, err)
	err = addTrackedProvider("anthropic")
	require.NoError(t, err)

	// Migrate to file
	migrated, err := MigrateKeyringToFile(false) // Don't clear keyring
	require.NoError(t, err)
	assert.Len(t, migrated, 2)
	assert.Contains(t, migrated, "openai")
	assert.Contains(t, migrated, "anthropic")

	// Verify file has the keys
	fileBackend := NewFileBackend()
	value, err := fileBackend.Get("openai")
	require.NoError(t, err)
	assert.Equal(t, "sk-openai-123", value)

	value, err = fileBackend.Get("anthropic")
	require.NoError(t, err)
	assert.Equal(t, "sk-anthropic-456", value)
}

// TestKeyringProviderTracking add/remove/list tracked providers
func TestKeyringProviderTracking(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// The tracking file is machine-global state; earlier tests in this
	// package may have written entries there. Start from none.
	globalRoot, err := envutil.GlobalConfigDir()
	require.NoError(t, err)
	_ = os.Remove(filepath.Join(globalRoot, "credentials", keyringProvidersFileName))
	require.NoError(t, os.MkdirAll(filepath.Join(globalRoot, "credentials"), 0o700))

	keyring.MockInit()

	// Initially empty
	providers, err := getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.Empty(t, providers)

	// Add providers
	err = addTrackedProvider("openai")
	require.NoError(t, err)
	err = addTrackedProvider("anthropic")
	require.NoError(t, err)

	providers, err = getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.Len(t, providers, 2)
	assert.Contains(t, providers, "openai")
	assert.Contains(t, providers, "anthropic")

	// Add duplicate (should not duplicate)
	err = addTrackedProvider("openai")
	require.NoError(t, err)

	providers, err = getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.Len(t, providers, 2)

	// Remove one provider
	err = removeTrackedProvider("anthropic")
	require.NoError(t, err)

	providers, err = getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.Len(t, providers, 1)
	assert.Contains(t, providers, "openai")
	assert.NotContains(t, providers, "anthropic")

	// Remove non-existent (should not error)
	err = removeTrackedProvider("non-existent")
	require.NoError(t, err)

	providers, err = getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.Len(t, providers, 1)
}

// TestResolve_WithKeyringBackend when keyring backend is active, Resolve should check keyring
func TestResolve_WithKeyringBackend(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var (the test-binary autodetect guard
	// in resolveBackend() would otherwise pick the file backend).  The
	// mocked keyring keeps the access in-memory — no real keychain writes.
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	keyring.MockInit()

	// Set key in keyring
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("test-provider", "keyring-value")
	require.NoError(t, err)

	// Clear file store
	err = Save(Store{})
	require.NoError(t, err)

	// Resolve should find it in keyring
	resolved, err := resolve("test-provider", "")
	require.NoError(t, err)
	assert.Equal(t, "test-provider", resolved.Provider)
	assert.Equal(t, "keyring-value", resolved.Value)
	assert.Equal(t, "keyring", resolved.Source)
}

// TestResolve_EnvironmentPriorityOverKeyring env var should still take priority over keyring
func TestResolve_EnvironmentPriorityOverKeyring(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	keyring.MockInit()

	// Set key in keyring
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("test-provider", "keyring-value")
	require.NoError(t, err)

	// Set env var with different value
	t.Setenv("TEST_PROVIDER_KEY", "env-value")

	// Resolve should prefer env var
	resolved, err := resolve("test-provider", "TEST_PROVIDER_KEY")
	require.NoError(t, err)
	assert.Equal(t, "test-provider", resolved.Provider)
	assert.Equal(t, "env-value", resolved.Value)
	assert.Equal(t, "environment", resolved.Source)
}

// TestResolve_KeyringPriorityOverFile keyring should be checked before file store
func TestResolve_KeyringPriorityOverFile(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var (the test-binary autodetect guard
	// in resolveBackend() would otherwise pick the file backend).  The
	// mocked keyring keeps the access in-memory — no real keychain writes.
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	keyring.MockInit()

	// Set different values in keyring and file
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("test-provider", "keyring-value")
	require.NoError(t, err)

	fileBackend := NewFileBackend()
	err = fileBackend.Set("test-provider", "file-value")
	require.NoError(t, err)

	// Resolve should prefer keyring (active backend)
	resolved, err := resolve("test-provider", "")
	require.NoError(t, err)
	assert.Equal(t, "keyring-value", resolved.Value)
	assert.Equal(t, "keyring", resolved.Source)
}

// TestResolve_NoCredential returns empty value
func TestResolve_NoCredential(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var (the test-binary autodetect guard
	// in resolveBackend() would otherwise pick the file backend).  The
	// mocked keyring keeps the access in-memory — no real keychain writes.
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	keyring.MockInit()

	// No credentials anywhere
	resolved, err := resolve("non-existent-provider", "")
	require.NoError(t, err)
	assert.Equal(t, "non-existent-provider", resolved.Provider)
	assert.Equal(t, "", resolved.Value)
	assert.Equal(t, "", resolved.Source)
}

// TestGetFromActiveBackend gets credential using active backend
func TestGetFromActiveBackend(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var (the test-binary autodetect guard
	// in resolveBackend() would otherwise pick the file backend).  The
	// mocked keyring keeps the access in-memory — no real keychain writes.
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	keyring.MockInit()

	// Set credential in keyring
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("test-provider", "test-value")
	require.NoError(t, err)

	// Get from active backend
	value, source, err := GetFromActiveBackend("test-provider")
	require.NoError(t, err)
	assert.Equal(t, "test-value", value)
	assert.Equal(t, "keyring", source)
}

// TestSetToActiveBackend sets credential using active backend
func TestSetToActiveBackend(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var (the test-binary autodetect guard
	// in resolveBackend() would otherwise pick the file backend).  The
	// mocked keyring keeps the access in-memory — no real keychain writes.
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	keyring.MockInit()

	// Set credential using active backend
	err := SetToActiveBackend("test-provider", "test-value")
	require.NoError(t, err)

	// Verify it was set in keyring
	keyringBackend := NewOSKeyringBackend()
	value, err := keyringBackend.Get("test-provider")
	require.NoError(t, err)
	assert.Equal(t, "test-value", value)

	// Verify tracking
	providers, err := getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.Contains(t, providers, "test-provider")
}

// TestDeleteFromActiveBackend deletes credential using active backend
func TestDeleteFromActiveBackend(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var (the test-binary autodetect guard
	// in resolveBackend() would otherwise pick the file backend).  The
	// mocked keyring keeps the access in-memory — no real keychain writes.
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	keyring.MockInit()

	// Set credential in keyring
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("test-provider", "test-value")
	require.NoError(t, err)

	// Delete using active backend
	err = DeleteFromActiveBackend("test-provider")
	require.NoError(t, err)

	// Verify deleted
	value, err := keyringBackend.Get("test-provider")
	require.NoError(t, err)
	assert.Equal(t, "", value)

	// Verify removed from tracking
	providers, err := getTrackedKeyringProviders()
	require.NoError(t, err)
	assert.NotContains(t, providers, "test-provider")
}

// TestIsKeyringAvailable with mock returns true
func TestIsKeyringAvailable(t *testing.T) {
	keyring.MockInit()

	// Keyring should be available with mock
	assert.True(t, IsKeyringAvailable())
}

// TestMigrateFileToKeyring_ClearFile clears file after migration
func TestMigrateFileToKeyring_ClearFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Set up file backend with a key
	fileBackend := NewFileBackend()
	err := fileBackend.Set("openai", "sk-openai-123")
	require.NoError(t, err)

	// Initialize mock keyring
	keyring.MockInit()

	// Migrate and clear file
	migrated, err := MigrateFileToKeyring(true) // Clear file
	require.NoError(t, err)
	assert.Len(t, migrated, 1)

	// Verify file is now empty
	store, err := Load()
	require.NoError(t, err)
	assert.Empty(t, store)

	// Verify keyring has the key
	keyringBackend := NewOSKeyringBackend()
	value, err := keyringBackend.Get("openai")
	require.NoError(t, err)
	assert.Equal(t, "sk-openai-123", value)
}

// TestMigrateKeyringToFile_ClearKeyring clears keyring after migration
func TestMigrateKeyringToFile_ClearKeyring(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Initialize mock keyring and set a key
	keyring.MockInit()
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("openai", "sk-openai-123")
	require.NoError(t, err)

	// Manually add to tracking (since mock keyring doesn't auto-track)
	err = addTrackedProvider("openai")
	require.NoError(t, err)

	// Migrate and clear keyring
	migrated, err := MigrateKeyringToFile(true) // Clear keyring
	require.NoError(t, err)
	assert.Len(t, migrated, 1)

	// Verify keyring is now empty
	value, err := keyringBackend.Get("openai")
	require.NoError(t, err)
	assert.Equal(t, "", value)

	// Verify file has the key
	fileBackend := NewFileBackend()
	value, err = fileBackend.Get("openai")
	require.NoError(t, err)
	assert.Equal(t, "sk-openai-123", value)
}

// TestSetStorageMode_InvalidMode returns error
func TestSetStorageMode_InvalidMode(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	err := SetStorageMode("invalid")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid storage mode")
}

// TestGetStorageMode_NoModeFile returns empty
func TestGetStorageMode_NoModeFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// The mode file is machine-global state; earlier tests in this package
	// may have persisted a mode there. Start from none.
	globalRoot, err := envutil.GlobalConfigDir()
	require.NoError(t, err)
	_ = os.Remove(filepath.Join(globalRoot, "credentials", backendModeFileName))

	mode, err := GetStorageMode()
	require.NoError(t, err)
	assert.Equal(t, "", mode)
}

// TestListKeyringProviders returns tracked providers
func TestListKeyringProviders(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	keyring.MockInit()

	// Add some providers
	err := addTrackedProvider("openai")
	require.NoError(t, err)
	err = addTrackedProvider("anthropic")
	require.NoError(t, err)

	providers, err := ListKeyringProviders()
	require.NoError(t, err)
	assert.Contains(t, providers, "openai")
	assert.Contains(t, providers, "anthropic")
}

// TestResolve_WhitespaceTrimmedProvider trims whitespace from provider name
func TestResolve_WhitespaceTrimmedProvider(t *testing.T) {
	ResetStorageBackend() // Reset backend cache for this test

	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	// Force keyring backend via env var (the test-binary autodetect guard
	// in resolveBackend() would otherwise pick the file backend).  The
	// mocked keyring keeps the access in-memory — no real keychain writes.
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "keyring")

	keyring.MockInit()

	// Set key with trimmed name
	keyringBackend := NewOSKeyringBackend()
	err := keyringBackend.Set("test-provider", "test-value")
	require.NoError(t, err)

	// Resolve with whitespace
	resolved, err := resolve("  test-provider  ", "")
	require.NoError(t, err)
	assert.Equal(t, "test-provider", resolved.Provider)
	assert.Equal(t, "test-value", resolved.Value)
}

// TestFileBackend_EmptyValue returns error
func TestFileBackend_EmptyValue(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)

	backend := NewFileBackend()

	err := backend.Set("test-provider", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "credential value cannot be empty")
}
