package mcp

import (
	"log"
	"sync"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

// Project-folder-scoped credential fallback.
//
// Credential resolution for MCP servers goes through credentials.GetFromActiveBackend,
// which resolves the store from the process environment (SPROUT_CONFIG or the
// global config dir). A project-folder-scoped `sprout login` stores the platform
// token in the project folder's own store, and a daemon that did not start inside
// that scope cannot see it — so the Authorization header built from a
// {{credential:...}} placeholder would silently resolve to nothing and every
// request would go out unauthenticated. The agent registers the project folder it
// serves here; resolution then falls back to that scope when the process's
// own store has no value for the key.
//
// Process-scoped, like the active backend itself: when one process serves
// several project folders the most recently registered one wins, and the fallback
// is only consulted for keys the process's own store does not hold.
var (
	projectFolderCredDirMu sync.Mutex
	projectFolderCredDir   string
)

// SetProjectFolderCredentialDir registers the config directory (the project folder's
// .sprout) whose credential store is consulted as a fallback when the
// process's active backend holds no value for a referenced key. An empty
// argument clears the fallback.
func SetProjectFolderCredentialDir(dir string) {
	projectFolderCredDirMu.Lock()
	defer projectFolderCredDirMu.Unlock()
	projectFolderCredDir = dir
}

// GetProjectFolderCredentialDir returns the currently registered fallback
// directory, or "" when none was set.
func GetProjectFolderCredentialDir() string {
	projectFolderCredDirMu.Lock()
	defer projectFolderCredDirMu.Unlock()
	return projectFolderCredDir
}

// Global-store credential fallback.
//
// The platform sign-in and its MCP token are user-scoped, not directory-scoped:
// a project-folder-scoped process must still find them. The agent registers the
// global config dir here; resolution then falls back to it when the process's
// own store and the project folder store both hold nothing for the key.
var (
	globalCredDirMu sync.Mutex
	globalCredDir   string
)

// SetGlobalCredentialDir registers the global config directory whose store is
// consulted as the final fallback when neither the process's own store nor the
// project folder store holds a referenced key. An empty argument clears it.
func SetGlobalCredentialDir(dir string) {
	globalCredDirMu.Lock()
	defer globalCredDirMu.Unlock()
	globalCredDir = dir
}

// GetGlobalCredentialDir returns the registered global credential directory, or
// "" when none was set.
func GetGlobalCredentialDir() string {
	globalCredDirMu.Lock()
	defer globalCredDirMu.Unlock()
	return globalCredDir
}

// getMCPHeaderCredential looks up a credential key, first in the process's
// active backend, then in the registered project folder store, then in the
// registered global store. It returns the value and where it came from
// ("stored", "project_folder" or "global"); both are empty when none scope
// holds the key.
func getMCPHeaderCredential(key string) (string, string) {
	value, source, err := credentials.GetFromActiveBackend(key)
	if err == nil && value != "" {
		return value, source
	}
	if dir := GetProjectFolderCredentialDir(); dir != "" {
		store, loadErr := credentials.LoadStoreFromDir(dir)
		if loadErr != nil {
			log.Printf("[mcp] project folder credential store %s unreadable: %v", dir, loadErr)
		} else if v, ok := store[key]; ok && v != "" {
			return v, "project_folder"
		}
	}
	if dir := GetGlobalCredentialDir(); dir != "" && dir != GetProjectFolderCredentialDir() {
		store, loadErr := credentials.LoadStoreFromDir(dir)
		if loadErr != nil {
			log.Printf("[mcp] global credential store %s unreadable: %v", dir, loadErr)
		} else if v, ok := store[key]; ok && v != "" {
			return v, "global"
		}
	}
	return "", ""
}
