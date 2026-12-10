// Load and dir-scoped load helpers.
package credentials

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/gofrs/flock"
)

// Load loads the API keys store from disk.
//
// This function reads the API keys file from the configured location, decrypts
// it if necessary (supporting both machine-key and passphrase encryption modes),
// and unmarshals the JSON into a Store.
//
// If the file does not exist, an empty Store is returned without error.
// This allows the application to start cleanly even if no API keys have been
// configured yet.
//
// Uses flock-based locking to prevent race conditions when multiple processes
// read the file concurrently.
func Load() (Store, error) {
	path, err := GetAPIKeysPath()
	if err != nil {
		return nil, fmt.Errorf("get API keys directory: %w", err)
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Store{}, nil
	}

	// Acquire shared lock for reading (allows concurrent reads)
	lockPath := path + ".lock"
	fileLock := flock.New(lockPath)
	locked, err := tryLock(fileLock, true, 15*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock for load: %w", err)
	}
	if !locked {
		return nil, fmt.Errorf("timed out waiting for load lock — another process may be saving (lock timeout is generous to allow for slow encryption)")
	}
	defer func() { _ = fileLock.Unlock() }()

	return loadFromPath(path, "")
}

// loadFromPath loads the API keys store from a specific path without acquiring a lock.
// The caller MUST hold a lock on the file if needed.
// configDir is the config root the store lives under; when non-empty, the
// store is decrypted with that root's own machine key (the dir-scoped file
// store). An empty configDir uses the ambient decrypt path, matching Load().
func loadFromPath(path, configDir string) (Store, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read API keys file: %w", err)
	}

	// Decrypt if encrypted
	if configDir != "" {
		data, err = decryptStoreFromDir(data, configDir)
	} else {
		data, err = DecryptStore(data)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt API keys: %w", err)
	}

	var store Store
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, fmt.Errorf("failed to parse API keys file: %w", err)
	}
	if store == nil {
		store = Store{}
	}
	return store, nil
}

// LoadFromDir loads the API keys store from a specific config directory.
//
// This function is like Load() but takes an explicit config directory instead
// of reading from environment variables. It's useful for test environments and
// other scenarios where you want to load from a specific location without
// mutating process state.
//
// Uses flock-based locking to prevent race conditions when multiple processes
// read the file concurrently.
func LoadFromDir(configDir string) (Store, error) {
	path, err := GetAPIKeysPathFromDir(configDir)
	if err != nil {
		return nil, fmt.Errorf("get API keys path: %w", err)
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Store{}, nil
	}

	// Acquire shared lock for reading (allows concurrent reads)
	lockPath := path + ".lock"
	fileLock := flock.New(lockPath)
	locked, err := tryLock(fileLock, true, 15*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock for load: %w", err)
	}
	if !locked {
		return nil, fmt.Errorf("timed out waiting for load lock — another process may be saving (lock timeout is generous to allow for slow encryption)")
	}
	defer func() { _ = fileLock.Unlock() }()

	return loadFromPath(path, configDir)
}
