// Package platformauth is the sprout CLI's sign-in to a platform account
// (`sprout login`): a device-code flow approved in the browser mints an
// access token that can read who the account is, link this machine to it
// (as a runner or a GPU), and use the platform's MCP server for the person:
// their projects and tasks. It has no direct git access, but tasks it adds
// change the person's repositories as any task does. With it, `sprout runner
// link` and `sprout gpu link` link straight to the signed-in account instead
// of asking for a browser approval each time, and sprout's agent gets the
// platform's tools through the MCP server login adds (mcp.go).
//
// The platform side is the platform repo's internal/api/cli_login.go.
package platformauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/credentials"
	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// credentialKey names the sign-in token in sprout's credential store.
const credentialKey = "sprout-platform-login" //nolint:gosec // G101: a credential-store entry *name*, not a credential value

// ErrNotSignedIn is a CLI with no sign-in (or one the platform refused).
var ErrNotSignedIn = errors.New("not signed in: run `sprout login`")

// Login is the saved sign-in. The token is not part of it: it lives in the
// credential store.
type Login struct {
	PlatformURL string `json:"platform_url"`
	Email       string `json:"email"`
}

// signInDir is the user-scoped directory the sign-in lives in: the relocated
// config home (SPROUT_CONFIG_DIR) or the home/XDG default — never the
// project-folder directory isolated-config mode points at. The sign-in is the
// CLI's account identity, shared across every project folder.
func signInDir() (string, error) {
	return configuration.GlobalConfigDir()
}

func loginPath() (string, error) {
	base, err := signInDir()
	if err != nil {
		return "", fmt.Errorf("locating config dir: %w", err)
	}
	return filepath.Join(base, "platform", "login.json"), nil
}

// Load returns the saved sign-in and its token; ok is false when the CLI is
// not signed in.
func Load() (*Login, string, bool) {
	adoptLegacySignIn()
	path, err := loginPath()
	if err != nil {
		return nil, "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", false
	}
	var l Login
	if json.Unmarshal(data, &l) != nil || l.PlatformURL == "" {
		return nil, "", false
	}
	token, err := loadSecret(credentialKey)
	if err != nil || token == "" {
		return nil, "", false
	}
	return &l, token, true
}

// SignedInTo returns the token when the CLI is signed in to platformURL.
func SignedInTo(platformURL string) (*Login, string, bool) {
	l, token, ok := Load()
	if !ok || !samePlatform(l.PlatformURL, platformURL) {
		return nil, "", false
	}
	return l, token, true
}

func samePlatform(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

// activeBackendIsKeyring reports whether the sign-in token belongs in the OS
// keyring — the only backend that is user-scoped on its own.
func activeBackendIsKeyring() bool {
	backend, err := credentials.GetStorageBackend()
	if err != nil {
		return false
	}
	_, ok := backend.(*credentials.OSKeyringBackend)
	return ok
}

// storeSecret stores a credential in the global store — the OS keyring when
// it is the active backend (already user-scoped), else the file store under
// the global config dir. A saved sign-in never lands in a project folder's
// directory-scoped store.
func storeSecret(key, value string) error {
	if activeBackendIsKeyring() {
		return credentials.SetToActiveBackend(key, value)
	}
	dir, err := signInDir()
	if err != nil {
		return err
	}
	return credentials.SetForDir(dir, key, value)
}

// loadSecret inverts storeSecret for one key. With a global marker, the
// global scope is the single source of truth: the keyring (when active) and
// the global file store — reading a stale project-folder copy would sign in
// with an account the global marker does not name. Without a marker (the
// legacy adoption is pending), the legacy directory-scoped store is read as
// a last resort — that is the pre-fix home of the sign-in.
func loadSecret(key string) (string, error) {
	globalMarker := ""
	if path, err := loginPath(); err == nil {
		if _, err := os.Stat(path); err == nil {
			globalMarker = path
		}
	}
	if activeBackendIsKeyring() {
		if value, _, err := credentials.GetFromActiveBackend(key); err == nil && value != "" {
			return value, nil
		}
	}
	if global, err := signInDir(); err == nil {
		if value := readFromDir(global, key); value != "" {
			return value, nil
		}
	}
	if globalMarker == "" {
		if legacy := legacySignInDir(); legacy != "" {
			if value := readFromDir(legacy, key); value != "" {
				return value, nil
			}
		}
	}
	return "", nil
}

// readFromDir returns the value for key in the dir-scoped file store, or ""
// when the store is missing or unreadable — the sign-in check is
// best-effort.
func readFromDir(dir, key string) string {
	if dir == "" {
		return ""
	}
	store, err := credentials.LoadStoreFromDir(dir)
	if err != nil {
		return ""
	}
	return store[key]
}

// deleteSecret drops one key from whichever global store holds it.
func deleteSecret(key string) error {
	if activeBackendIsKeyring() {
		if err := credentials.DeleteFromActiveBackend(key); err != nil {
			return err
		}
	}
	dir, err := signInDir()
	if err != nil {
		return err
	}
	// Clear the file store even when the keyring is active: a token saved in an
	// earlier file-backend session must not survive logout and resurface later.
	path := filepath.Join(dir, configuration.CredentialsDirName, configuration.APIKeysFileName)
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	return credentials.AtomicModifyForDir(dir, func(store credentials.Store) error {
		delete(store, key)
		return nil
	})
}

// legacySignInDir returns the directory isolated-config mode resolves to,
// when it is different from the global one — the pre-fix home of the sign-in.
// Empty when there is no such directory to adopt from.
func legacySignInDir() string {
	legacy, err := configuration.GetConfigDir()
	if err != nil || legacy == "" {
		return ""
	}
	global, err := signInDir()
	if err != nil || global == "" {
		return ""
	}
	if legacy == global {
		return ""
	}
	return legacy
}

// adoptLegacySignIn moves a directory-scoped sign-in (saved by a sprout
// that tied the login to the project folder) into the user-scoped global
// directory. Best-effort and idempotent: a missing legacy sign-in is the
// normal already-migrated state.
func adoptLegacySignIn() {
	legacyDir := legacySignInDir()
	if legacyDir == "" {
		return
	}
	// Nothing to adopt: without a legacy marker there is no legacy login to
	// move (a store alone holds nothing sign-in-specific).
	legacyPath := filepath.Join(legacyDir, "platform", "login.json")
	if _, err := os.Stat(legacyPath); err != nil {
		return
	}
	globalPath, err := loginPath()
	if err != nil {
		return
	}
	if _, err := os.Stat(globalPath); err == nil {
		// The sign-in already lives globally — the legacy marker is stale.
		// Drop it and scrub the legacy copies of the sign-in/MCP tokens:
		// the marker write happens only after the token is in the global
		// scope, so a surviving legacy copy could otherwise be resurrected
		// if the global marker is ever removed later. The global scope is
		// the single source of truth from here (loadSecret refuses the
		// legacy fallback once the marker exists).
		_ = os.Remove(legacyPath)
		_ = os.Remove(filepath.Join(legacyDir, "platform"))
		if _, err := os.Stat(filepath.Join(legacyDir, configuration.CredentialsDirName, configuration.APIKeysFileName)); err == nil {
			_ = credentials.AtomicModifyForDir(legacyDir, func(s credentials.Store) error {
				delete(s, credentialKey)
				delete(s, mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader))
				return nil
			})
		}
		return
	}

	if !migrateLegacyTokens(legacyDir) {
		return
	}
	if !globalSignInTokenExists() {
		return
	}

	data, err := os.ReadFile(legacyPath)
	if err != nil {
		return
	}
	var l Login
	if json.Unmarshal(data, &l) != nil || l.PlatformURL == "" {
		return
	}

	// The marker is written only after every token copy succeeds, so a
	// failure leaves the legacy sign-in in place for the next retry.
	l.PlatformURL = strings.TrimRight(l.PlatformURL, "/")
	data, err = json.MarshalIndent(l, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(globalPath), 0o700); err != nil {
		return
	}
	if err := os.WriteFile(globalPath, data, 0o600); err != nil {
		return
	}
	_ = os.Remove(legacyPath)
	_ = os.Remove(filepath.Join(legacyDir, "platform"))
}

// migrateLegacyTokens copies the legacy store's sign-in/MCP tokens into the
// global store (keyring or file, matching the active backend) and removes
// the copies from the legacy store — only when the global store was empty
// (a working global token is never overwritten). Returns false when any
// legacy entry could not be handled — the caller must not advance the
// marker past a failure.
func migrateLegacyTokens(legacyDir string) bool {
	legacyStore, err := credentials.LoadStoreFromDir(legacyDir)
	if err != nil {
		return false
	}
	globalDir, err := signInDir()
	if err != nil {
		return false
	}
	for _, key := range []string{credentialKey, mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader)} {
		value := legacyStore[key]
		if value == "" {
			continue
		}
		var copyErr error
		var copied bool
		if activeBackendIsKeyring() {
			existing, _, keyringErr := credentials.GetFromActiveBackend(key)
			if keyringErr != nil {
				return false
			}
			// A global file-store copy (written in an earlier file-backend
			// session) counts as present too — never duplicate it into the
			// keyring on top of it.
			if strings.TrimSpace(existing) == "" {
				existing = readFromDir(globalDir, key)
			}
			if strings.TrimSpace(existing) == "" {
				copyErr = credentials.SetToActiveBackend(key, value)
				copied = copyErr == nil
			}
		} else {
			globalStore, err := credentials.LoadStoreFromDir(globalDir)
			if err != nil {
				return false
			}
			if strings.TrimSpace(globalStore[key]) == "" {
				copyErr = credentials.SetForDir(globalDir, key, value)
				copied = copyErr == nil
			}
		}
		if copyErr != nil {
			return false
		}
		// Drop the legacy copy only after it landed globally. A legacy entry
		// we did not copy (the global store already held a value) is left
		// alone: we cannot tell which token is live.
		if copied {
			// Cleanup is best-effort; it must never block the marker.
			_ = credentials.AtomicModifyForDir(legacyDir, func(s credentials.Store) error {
				delete(s, key)
				return nil
			})
		}
	}
	return true
}

// globalSignInTokenExists reports whether the sign-in token lands anywhere
// in the global scope — the OS keyring, or the global file store.
func globalSignInTokenExists() bool {
	if activeBackendIsKeyring() {
		value, _, err := credentials.GetFromActiveBackend(credentialKey)
		return err == nil && strings.TrimSpace(value) != ""
	}
	global, err := signInDir()
	if err != nil {
		return false
	}
	store, err := credentials.LoadStoreFromDir(global)
	if err != nil {
		return false
	}
	return strings.TrimSpace(store[credentialKey]) != ""
}

// clearLegacySignIn removes legacy sign-in files after a fresh Save — they
// are overwritten by the globals, so leaving them behind would keep two
// sign-ins in the machine's state.
func clearLegacySignIn() {
	legacyDir := legacySignInDir()
	if legacyDir == "" {
		return
	}
	_ = os.Remove(filepath.Join(legacyDir, "platform", "login.json"))
	_ = os.Remove(filepath.Join(legacyDir, "platform"))
	_ = credentials.AtomicModifyForDir(legacyDir, func(s credentials.Store) error {
		delete(s, credentialKey)
		delete(s, mcp.HeaderCredentialKey(MCPServerName, mcpAuthHeader))
		return nil
	})
}

// Save stores the sign-in and its token.
func Save(l *Login, token string) (string, error) {
	path, err := loginPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("creating platform dir: %w", err)
	}
	source := "credential store"
	if !activeBackendIsKeyring() {
		source = "encrypted file store"
	}
	if err := storeSecret(credentialKey, token); err != nil {
		return "", fmt.Errorf("storing the sign-in: %w", err)
	}
	clearLegacySignIn()
	l.PlatformURL = strings.TrimRight(l.PlatformURL, "/")
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("writing the sign-in: %w", err)
	}
	return source, nil
}

// Remove forgets the sign-in on this machine.
func Remove() error {
	adoptLegacySignIn()
	_ = deleteSecret(credentialKey)
	clearLegacySignIn()
	path, err := loginPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func init() {
	// Give the configuration package the sign-in check it needs for the
	// platform implicit default (see configuration.SetPlatformSignInChecker).
	// The sign-in lives in the user's global config directory — not the
	// project folder's — so a signed-in CLI is signed in everywhere. The
	// full token check happens where the token is used.
	configuration.SetPlatformSignInChecker(func() bool {
		adoptLegacySignIn()
		path, err := loginPath()
		if err != nil {
			return false
		}
		_, err = os.Stat(path)
		return err == nil
	})

	// Give the model listing dispatch the live platform listing it needs
	// (see api.PlatformModelsProvider's doc comment). The listing is the
	// platform's own /internal/llm/v1/models — the same endpoint the factory's
	// client queries — so a signed-in CLI lists managed models live, like
	// every other provider.
	api.PlatformModelsProvider = func(ctx context.Context) ([]api.ModelInfo, error) {
		client, _, err := LoadPlatformClient()
		if err != nil {
			return nil, err
		}
		ids, err := client.Models(ctx)
		if err != nil {
			return nil, err
		}
		models := make([]api.ModelInfo, 0, len(ids))
		for _, id := range ids {
			models = append(models, api.ModelInfo{
				ID:       id,
				Name:     id,
				Provider: "platform",
			})
		}
		return models, nil
	}
}
