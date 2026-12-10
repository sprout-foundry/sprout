//go:build !js

package webui

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"github.com/sprout-foundry/sprout/pkg/envutil"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	defaultConsentTTL = 2 * time.Minute
)

type fileConsentGrant struct {
	CanonicalPath string
	Operation     string
	ExpiresAt     time.Time
}

type fileConsentManager struct {
	mutex  sync.Mutex
	grants map[string]fileConsentGrant
}

func newFileConsentManager() *fileConsentManager {
	return &fileConsentManager{grants: make(map[string]fileConsentGrant)}
}

func (m *fileConsentManager) issue(canonicalPath, operation string, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		ttl = defaultConsentTTL
	}
	// Resolve symlinks so the stored path matches what canonicalizePath
	// produces (macOS /var → /private/var).
	if evaled, err := filepath.EvalSymlinks(canonicalPath); err == nil {
		canonicalPath = evaled
	}
	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return "", time.Time{}, fmt.Errorf("failed to generate consent token: %w", err)
	}
	token := hex.EncodeToString(tokenBytes)
	expiresAt := time.Now().Add(ttl)

	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.cleanupExpiredLocked()
	m.grants[token] = fileConsentGrant{
		CanonicalPath: canonicalPath,
		Operation:     operation,
		ExpiresAt:     expiresAt,
	}

	return token, expiresAt, nil
}

func (m *fileConsentManager) consume(token, canonicalPath, operation string) bool {
	if token == "" {
		return false
	}

	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.cleanupExpiredLocked()

	grant, ok := m.grants[token]
	if !ok {
		return false
	}
	if grant.CanonicalPath != canonicalPath || grant.Operation != operation {
		return false
	}

	delete(m.grants, token)
	return true
}

func (m *fileConsentManager) cleanupExpiredLocked() {
	now := time.Now()
	for token, grant := range m.grants {
		if now.After(grant.ExpiresAt) {
			delete(m.grants, token)
		}
	}
}

func (m *fileConsentManager) clearAll() {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.grants = make(map[string]fileConsentGrant)
}

// pathNotExistError reports a read path whose file does not exist. The
// handler maps it to 404 (absent) rather than 400 (client error) — the webui
// readAsset contract treats 404 as "no file" and builds empty documents for
// optional sidecars (§4d feedback).
type pathNotExistError struct {
	path string
}

// Error deliberately omits path: the resolved path is absolute, and this
// string reaches HTTP clients through the file API's 404 body.
func (e *pathNotExistError) Error() string {
	return "path does not exist"
}

func canonicalizePath(path string, projectFolder string, forWrite bool) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", fmt.Errorf("file path is required")
	}

	cleaned := filepath.Clean(trimmed)
	if !filepath.IsAbs(cleaned) {
		cleaned = filepath.Join(projectFolder, cleaned)
	}

	absPath, err := filepath.Abs(cleaned)
	if err != nil {
		return "", fmt.Errorf("failed to resolve absolute path: %w", err)
	}

	if !forWrite {
		resolved, err := filepath.EvalSymlinks(absPath)
		if err != nil {
			if os.IsNotExist(err) {
				// A missing file is a normal read outcome (optional §4d
				// feedback sidecars), not a client error: report it as a
				// typed error the handler can map to 404 instead of 400.
				return "", &pathNotExistError{path: absPath}
			}
			return "", fmt.Errorf("failed to resolve path: %w", err)
		}
		return resolved, nil
	}

	// For writes, the file might not exist yet. Resolve symlinks on the nearest existing parent.
	relativeSuffix := ""
	probe := absPath
	for {
		info, err := os.Stat(probe)
		if err == nil {
			if !info.IsDir() && probe == absPath {
				// Existing file path.
				resolved, err := filepath.EvalSymlinks(absPath)
				if err != nil {
					return "", fmt.Errorf("failed to resolve path: %w", err)
				}
				return resolved, nil
			}
			resolvedParent, err := filepath.EvalSymlinks(probe)
			if err != nil {
				return "", fmt.Errorf("failed to resolve path: %w", err)
			}
			if relativeSuffix == "" {
				return resolvedParent, nil
			}
			return filepath.Join(resolvedParent, relativeSuffix), nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("failed to inspect path: %w", err)
		}

		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}

		base := filepath.Base(probe)
		if relativeSuffix == "" {
			relativeSuffix = base
		} else {
			relativeSuffix = filepath.Join(base, relativeSuffix)
		}
		probe = parent
	}

	return absPath, nil
}

func isWithinProjectFolder(path, projectFolder string) bool {
	rel, err := filepath.Rel(projectFolder, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

// allowExternalAccessForRequest reports whether the request can touch
// `canonicalPath` even though it's outside the project folder. Returns true
// only when the active chat agent has the path on its session folder
// allowlist (set via the filesystem approval dialog). Callers should
// use this AFTER isWithinProjectFolder returns false but BEFORE writing
// the "path outside project folder" error response — it's the bridge that
// lets file_ops / list_directory / etc. honor the same allowlist as
// the agent's read_file/write_file tools.
func (ws *ReactWebServer) allowExternalAccessForRequest(r *http.Request, canonicalPath string) bool {
	if canonicalPath == "" {
		return false
	}
	a := ws.getActiveAgentForRequest(r)
	if a == nil {
		return false
	}
	return a.IsFolderSessionAllowed(canonicalPath)
}

// isAppConfigPath returns true if the path is inside the sprout configuration
// directory (e.g. ~/.config/sprout/). These are project-folder-owned
// config files and should never trigger the external-path consent prompt.
func isAppConfigPath(path string) bool {
	configDir, err := getConfigDir()
	if err != nil || configDir == "" {
		return false
	}
	absConfDir, err := filepath.Abs(configDir)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absConfDir, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

// getConfigDir returns the sprout configuration directory, memoized across calls.
// It uses the same logic as configuration.GetConfigDir but is kept in the webui
// package to avoid pulling in the full configuration import graph.
var configDirCache string
var configDirErr error
var configDirOnce sync.Once

func getConfigDir() (string, error) {
	configDirOnce.Do(func() {
		configDirCache, configDirErr = resolveConfigDir()
	})
	if configDirErr != nil {
		return "", fmt.Errorf("failed to get config directory: %w", configDirErr)
	}
	return configDirCache, nil
}

func resolveConfigDir() (string, error) {
	if d := strings.TrimSpace(envutil.GetEnvSimple("CONFIG")); d != "" {
		abs, err := filepath.Abs(d)
		if err != nil {
			return "", fmt.Errorf("resolve SPROUT_CONFIG path: %w", err)
		}
		return abs, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get user home directory: %w", err)
	}

	configHome := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME"))
	if configHome != "" {
		abs, err := filepath.Abs(configHome)
		if err != nil {
			return "", fmt.Errorf("resolve XDG_CONFIG_HOME path: %w", err)
		}
		return filepath.Join(abs, "sprout"), nil
	}

	return filepath.Join(homeDir, ".config", "sprout"), nil
}
