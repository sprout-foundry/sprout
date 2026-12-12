package credentials

// backend_dir.go — dir-scoped writes for the file backend. `sprout keys set
// --global` (SP-177) writes the machine-global store directly instead of the
// ambient one isolated-config mode repoints at <repo>/.sprout. The keyring
// backend is machine-wide and has no per-dir writes, so callers treat it as
// "the dir is the whole machine".

import (
	"fmt"
	"strings"
)

// SetToDirBackend stores a credential in the file store rooted at configDir
// (<configDir>/credentials/api_keys.json). An empty configDir delegates to the
// active backend. When the OS keyring is the active backend it is used
// regardless of configDir: the keyring is already machine-wide, so a
// "global" target is the keyring itself and a dir-scoped file write would be
// invisible to every read (the keyring wins on resolution).
func SetToDirBackend(provider, value, configDir string) error {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return fmt.Errorf("provider name cannot be empty")
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("credential value cannot be empty")
	}

	backend, err := GetStorageBackend()
	if err != nil {
		return fmt.Errorf("failed to get active backend: %w", err)
	}
	if _, isKeyring := backend.(*OSKeyringBackend); isKeyring || strings.TrimSpace(configDir) == "" {
		return SetToActiveBackend(provider, value)
	}

	return AtomicModifyForDir(configDir, func(store Store) error {
		store[provider] = value
		return nil
	})
}

// DeleteFromDirBackend removes a credential from the file store rooted at
// configDir. An empty configDir delegates to the active backend; the keyring
// backend is machine-wide and ignores the dir.
func DeleteFromDirBackend(provider, configDir string) error {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return fmt.Errorf("provider name cannot be empty")
	}

	backend, err := GetStorageBackend()
	if err != nil {
		return fmt.Errorf("failed to get active backend: %w", err)
	}
	if _, isKeyring := backend.(*OSKeyringBackend); isKeyring || strings.TrimSpace(configDir) == "" {
		return DeleteFromActiveBackend(provider)
	}

	return AtomicModifyForDir(configDir, func(store Store) error {
		delete(store, provider)
		return nil
	})
}
