package credentials

import (
	"encoding/json"
	"fmt"

	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sprout-foundry/sprout/pkg/envutil"
)

const (
	// backendModeFileName is the name of the file that tracks the active storage backend
	backendModeFileName = "backend.mode"
	// keyringProvidersFileName tracks which providers have entries in the keyring
	keyringProvidersFileName = "keyring_providers.json"
)

// Package-level caching for GetStorageBackend() to avoid repeated auto-detection.
// Uses sync.Once to ensure the backend is resolved exactly once per process lifetime.
var (
	backendOnce      sync.Once
	cachedBackend    Backend
	cachedBackendErr error
)

// StorageMode represents the active credential storage backend.
// Valid values: "keyring", "file", "" (unset/auto-detect)
type StorageMode string

const (
	// StorageModeKeyring uses OS-native keyring (GNOME Keyring, macOS Keychain, Windows Credential Manager)
	StorageModeKeyring StorageMode = "keyring"
	// StorageModeFile uses encrypted JSON file storage
	StorageModeFile StorageMode = "file"
	// StorageModeUnset means auto-detect on first use
	StorageModeUnset StorageMode = ""
)

// getBackendModePath returns the path to the backend mode file.
// backend.mode is a machine property, so it lives in the machine-global
// credentials dir (never the ambient SPROUT_CONFIG, which isolated-config
// mode repoints at <repo>/.sprout). getTrackedKeyringProviders and
// GetStorageMode read the legacy ambient location as a fallback.
func getBackendModePath() (string, error) {
	globalRoot, err := envutil.GlobalConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get global config directory: %w", err)
	}
	return filepath.Join(globalRoot, credentialsDirName, backendModeFileName), nil
}

// getLegacyBackendModePath returns the pre-global backend mode path under the
// ambient credentials dir. Repos bootstrapped before the global move persisted
// their mode file there; it is read as a fallback but never written.
func getLegacyBackendModePath() (string, error) {
	credDir, err := ConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get credentials dir: %w", err)
	}
	return filepath.Join(credDir, backendModeFileName), nil
}

// getKeyringProvidersPath returns the path to the keyring providers tracking file.
// This file tracks WHICH providers have entries in the keyring (just names, no secrets).
// Like backend.mode, it is machine state and resolves from the global credentials
// dir, with the legacy ambient location as a read fallback.
func getKeyringProvidersPath() (string, error) {
	globalRoot, err := envutil.GlobalConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get global config directory: %w", err)
	}
	return filepath.Join(globalRoot, credentialsDirName, keyringProvidersFileName), nil
}

// getLegacyKeyringProvidersPath returns the pre-global keyring providers path
// under the ambient credentials dir. Read as a fallback, never written.
func getLegacyKeyringProvidersPath() (string, error) {
	credDir, err := ConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get credentials dir: %w", err)
	}
	return filepath.Join(credDir, keyringProvidersFileName), nil
}

// getTrackedKeyringProviders loads the list of providers tracked in the keyring.
// Returns an empty list (not error) if the file doesn't exist. Reads the global
// root first; when that file is absent, falls back to the legacy ambient
// location so pre-global installs keep their tracked list.
func getTrackedKeyringProviders() ([]string, error) {
	path, err := getKeyringProvidersPath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to read keyring providers file: %w", err)
		}
		legacyPath, legacyErr := getLegacyKeyringProvidersPath()
		if legacyErr != nil {
			return nil, legacyErr
		}
		data, err = os.ReadFile(legacyPath)
		if err != nil {
			if os.IsNotExist(err) {
				return []string{}, nil // No providers tracked yet
			}
			return nil, fmt.Errorf("failed to read keyring providers file: %w", err)
		}
	}

	var providers []string
	if err := json.Unmarshal(data, &providers); err != nil {
		return nil, fmt.Errorf("failed to parse keyring providers file: %w", err)
	}

	return providers, nil
}

// saveTrackedKeyringProviders persists the list of providers tracked in the keyring.
func saveTrackedKeyringProviders(providers []string) error {
	path, err := getKeyringProvidersPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("failed to create keyring providers directory: %w", err)
	}

	data, err := json.MarshalIndent(providers, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal keyring providers: %w", err)
	}

	if err := AtomicWriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to write keyring providers file: %w", err)
	}

	return nil
}

// addTrackedProvider adds a provider to the tracked list.
func addTrackedProvider(provider string) error {
	providers, err := getTrackedKeyringProviders()
	if err != nil {
		return err
	}

	// Check if already tracked
	for _, p := range providers {
		if p == provider {
			return nil // Already tracked
		}
	}

	providers = append(providers, provider)
	return saveTrackedKeyringProviders(providers)
}

// removeTrackedProvider removes a provider from the tracked list.
func removeTrackedProvider(provider string) error {
	providers, err := getTrackedKeyringProviders()
	if err != nil {
		return err
	}

	// Remove the provider
	newProviders := make([]string, 0, len(providers))
	for _, p := range providers {
		if p != provider {
			newProviders = append(newProviders, p)
		}
	}

	if len(newProviders) == len(providers) {
		return nil // Not found
	}

	return saveTrackedKeyringProviders(newProviders)
}

// GetBackendModePath returns the path to the backend mode file.
// This is the exported version of getBackendModePath() for use by external packages.
func GetBackendModePath() (string, error) {
	return getBackendModePath()
}

// GetStorageMode returns the persisted storage mode ("keyring", "file", or "").
// Returns empty string if no mode file exists (will be auto-detected on first use).
// Reads the global root first; when that file is absent, falls back to the
// legacy ambient location so a mode persisted before the global move still applies.
func GetStorageMode() (string, error) {
	path, err := getBackendModePath()
	if err != nil {
		return "", fmt.Errorf("failed to get backend mode path: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("failed to read backend mode file: %w", err)
		}
		legacyPath, legacyErr := getLegacyBackendModePath()
		if legacyErr != nil {
			return "", legacyErr
		}
		data, err = os.ReadFile(legacyPath)
		if err != nil {
			if os.IsNotExist(err) {
				return "", nil // No mode file yet - will auto-detect
			}
			return "", fmt.Errorf("failed to read backend mode file: %w", err)
		}
	}

	mode := strings.TrimSpace(string(data))
	if mode == "keyring" || mode == "file" {
		return mode, nil
	}
	return "", nil // Invalid mode treated as unset
}

// SetStorageMode persists the storage mode.
// mode must be "keyring" or "file".
func SetStorageMode(mode string) error {
	if mode != "keyring" && mode != "file" {
		return fmt.Errorf("invalid storage mode: %q (must be 'keyring' or 'file')", mode)
	}

	path, err := getBackendModePath()
	if err != nil {
		return fmt.Errorf("failed to get backend mode path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("failed to create backend mode directory: %w", err)
	}

	if err := AtomicWriteFile(path, []byte(mode+"\n"), 0600); err != nil {
		return fmt.Errorf("failed to write backend mode file: %w", err)
	}

	debugLogf("[credentials] Storage mode set to: %s", mode)
	return nil
}

// GetStorageBackend returns the active backend based on configuration and auto-detection.
// Resolution order:
// 1. If SPROUT_CREDENTIAL_BACKEND=keyring → OSKeyringBackend
// 2. If SPROUT_CREDENTIAL_BACKEND=file → FileBackend
// 3. Auto-detect: try OSKeyringBackend.Get("__sprout_probe__") to check availability
//   - If available → use OSKeyringBackend (persist mode as "keyring")
//   - If unavailable → fallback to FileBackend (persist mode as "file")
//
// The backend is resolved once per process lifetime using sync.Once caching.
// Call ResetStorageBackend() to force re-detection (useful for tests).
func GetStorageBackend() (Backend, error) {
	backendOnce.Do(func() {
		cachedBackend, cachedBackendErr = resolveBackend()
	})
	return cachedBackend, cachedBackendErr
}

// resolveBackend performs the actual backend resolution logic.
// This is extracted from GetStorageBackend() to allow caching via sync.Once.
func resolveBackend() (Backend, error) {
	// Check environment variable first
	envMode := strings.TrimSpace(envutil.GetEnvSimple("CREDENTIAL_BACKEND"))
	if envMode == "keyring" {
		debugLogf("[credentials] Using keyring backend (forced via SPROUT_CREDENTIAL_BACKEND)")
		return NewOSKeyringBackend(), nil
	}
	if envMode == "file" {
		debugLogf("[credentials] Using file backend (forced via SPROUT_CREDENTIAL_BACKEND)")
		return NewFileBackend(), nil
	}

	// Under `go test`, skip keyring entirely and pick the file backend,
	// regardless of what mode is persisted on disk.  This prevents test data
	// from leaking into the developer's real login keychain and avoids
	// confusing failures when Save() (file path) and Resolve() (active
	// backend) target different stores.
	//
	// Escape hatch: tests that need to verify the persisted-mode or autodetect
	// paths set SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT=1 and use
	// keyring.MockInit() to keep the probe in-memory.
	if inTestBinary() && strings.TrimSpace(os.Getenv("SPROUT_CREDENTIALS_TEST_ALLOW_AUTODETECT")) == "" {
		debugLogf("[credentials] Test binary detected — using file backend (skipping keyring auto-detect)")
		return NewFileBackend(), nil
	}

	// Check persisted mode
	persistedMode, err := GetStorageMode()
	if err != nil {
		return nil, fmt.Errorf("failed to get storage mode: %w", err)
	}

	if persistedMode == "keyring" {
		debugLogf("[credentials] Using keyring backend (persisted mode)")
		return NewOSKeyringBackend(), nil
	}
	if persistedMode == "file" {
		debugLogf("[credentials] Using file backend (persisted mode)")
		return NewFileBackend(), nil
	}

	// Auto-detect: try to use keyring, fall back to file.

	debugLogf("[credentials] Auto-detecting storage backend...")
	if IsKeyringAvailable() {
		debugLogf("[credentials] OS keyring available, using keyring backend")
		if err := SetStorageMode("keyring"); err != nil {
			debugLogf("[credentials] Warning: failed to persist keyring mode: %v", err)
		}
		return NewOSKeyringBackend(), nil
	}

	debugLogf("[credentials] OS keyring not available, using file backend")
	if err := SetStorageMode("file"); err != nil {
		debugLogf("[credentials] Warning: failed to persist file mode: %v", err)
	}
	return NewFileBackend(), nil
}

// inTestBinary reports whether the current process is a Go test binary.
// See pkg/providercatalog/catalog.go for the rationale — `go test` produces
// a binary whose name ends in `.test`, which is the cleanest signal that's
// observable from production code without importing the testing package.
func inTestBinary() bool {
	if len(os.Args) == 0 {
		return false
	}
	return strings.HasSuffix(os.Args[0], ".test") ||
		strings.Contains(os.Args[0], "/_test/") ||
		strings.HasSuffix(os.Args[0], ".test.exe")
}

// ResetStorageBackend resets the cached backend, forcing re-detection on next call.
// This is primarily useful for tests that need to verify different backend configurations.
func ResetStorageBackend() {
	backendOnce = sync.Once{}
	cachedBackend = nil
	cachedBackendErr = nil
}

// ListKeyringProviders returns the list of providers that have entries in the keyring.
func ListKeyringProviders() ([]string, error) {
	return getTrackedKeyringProviders()
}

// DeleteFromActiveBackend deletes a credential using the active backend.
func DeleteFromActiveBackend(provider string) error {
	backend, err := GetStorageBackend()
	if err != nil {
		return fmt.Errorf("failed to get active backend: %w", err)
	}

	if err := backend.Delete(provider); err != nil {
		return fmt.Errorf("failed to delete credential: %w", err)
	}

	// If using keyring backend, also remove from tracking
	if _, ok := backend.(*OSKeyringBackend); ok {
		if err := removeTrackedProvider(provider); err != nil {
			debugLogf("[credentials] Warning: failed to remove %q from tracking: %v", provider, err)
		}
	}

	return nil
}

// SetToActiveBackend sets a credential using the active backend.
func SetToActiveBackend(provider, value string) error {
	backend, err := GetStorageBackend()
	if err != nil {
		return fmt.Errorf("failed to get active backend: %w", err)
	}

	if err := backend.Set(provider, value); err != nil {
		return fmt.Errorf("failed to set credential: %w", err)
	}

	// If using keyring backend, add to tracking
	if _, ok := backend.(*OSKeyringBackend); ok {
		if err := addTrackedProvider(provider); err != nil {
			debugLogf("[credentials] Warning: failed to track %q: %v", provider, err)
		}
	}

	return nil
}

// GetFromActiveBackend gets a credential using the active backend.
// Returns the value, source ("keyring" or "file"), and error.
func GetFromActiveBackend(provider string) (string, string, error) {
	backend, err := GetStorageBackend()
	if err != nil {
		return "", "", fmt.Errorf("failed to get active backend: %w", err)
	}

	value, err := backend.Get(provider)
	if err != nil {
		return "", "", fmt.Errorf("failed to get credential: %w", err)
	}

	return value, backend.Source(), nil
}
