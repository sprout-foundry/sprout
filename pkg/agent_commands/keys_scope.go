package commands

// keys_scope.go — the /keys set scope machinery (keyScope, --global/--local
// parsing, and config-root resolution for each scope), split out of keys.go
// to respect the 500-line file budget.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/credentials"
	"github.com/sprout-foundry/sprout/pkg/envutil"
)

// keyScope selects which credential store a `/keys set` writes to. The
// store root is normally repointed at <repo>/.sprout inside a git repo, so
// a key set in one repo is invisible from another; --global writes to the
// user-level config instead.
type keyScope int

const (
	// keyScopeDefault uses whatever root the process resolved (repo-local
	// inside a git repo, user-level otherwise). This is the historical
	// behaviour and stays the default.
	keyScopeDefault keyScope = iota
	// keyScopeGlobal forces the user-level config root.
	keyScopeGlobal
	// keyScopeLocal forces the project folder .sprout root.
	keyScopeLocal
	// keyScopeConflict is reported when --global and --local are both given.
	keyScopeConflict
)

// parseKeyScope pulls --global/--local out of the argument list and returns
// the requested scope plus the remaining positional arguments.
func parseKeyScope(args []string) (keyScope, []string) {
	scope := keyScopeDefault
	seen := false
	conflict := false
	rest := make([]string, 0, len(args))
	for _, arg := range args {
		var next keyScope
		switch arg {
		case "--global", "-g":
			next = keyScopeGlobal
		case "--local", "-l":
			next = keyScopeLocal
		default:
			rest = append(rest, arg)
			continue
		}
		if seen && next != scope {
			conflict = true
		}
		scope = next
		seen = true
	}
	if conflict {
		return keyScopeConflict, rest
	}
	return scope, rest
}

// setKey stores a credential for a provider in the process's resolved store.
func (k *KeysCommand) setKey(configManager *configuration.Manager, provider string, apiKey string) error {
	return k.setKeyScoped(configManager, provider, apiKey, keyScopeDefault, "")
}

// setKeyScoped stores a credential for a provider, honouring an explicit
// scope choice. --global and --local bypass the resolved backend and write
// straight to the file store under the chosen config root, because the
// keyring backend is process-wide and has no per-project-folder notion.
//
// projectFolder is the agent's authoritative project folder (not the raw
// cwd — from a repo subdirectory those differ, and using cwd would create
// a store the rest of the process never reads).
func (k *KeysCommand) setKeyScoped(configManager *configuration.Manager, provider string, apiKey string, scope keyScope, projectFolder string) error {
	// Validate provider exists
	providers := configManager.GetAvailableProviders()
	valid := false
	for _, p := range providers {
		if string(p) == provider {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("unknown provider '%s'. Use '/keys list' to see available providers", provider)
	}

	// If apiKey is empty, prompt for usage
	if apiKey == "" {
		envVar := credentials.ProviderEnvVar(provider)
		return fmt.Errorf("API key required. Usage: /keys set %s <api_key> [--global|--local]\nAlternatively, set the environment variable: export %s=<key>", provider, envVar)
	}

	// Explicit scope: write to the named config root's file store.
	if scope != keyScopeDefault {
		configDir, err := scopeConfigDir(scope, projectFolder)
		if err != nil {
			return err
		}
		if err := credentials.SetForDir(configDir, provider, apiKey); err != nil {
			return fmt.Errorf("failed to store credential: %w", err)
		}
		envVar := credentials.ProviderEnvVar(provider)
		if envVar != "" {
			k.printf("Credential set for %s (or set %s env var).\n", provider, envVar)
		} else {
			k.printf("Credential set for %s.\n", provider)
		}
		k.printf("Scope: %s\n", scopeLabel(scope))
		if path, err := credentials.GetAPIKeysPathFromDir(configDir); err == nil {
			k.printf("Stored in %s\n", path)
		}
		k.printf("Backend: file (explicit scope)\n")
		// The OS keyring is process-wide and takes precedence over the file
		// store on read, so an explicit-scope write can be shadowed by an
		// existing keyring entry for the same provider. Say so rather than
		// let the user wonder why their new key has no effect.
		if mode, err := credentials.GetStorageMode(); err == nil && mode == "keyring" {
			k.printf("Note: the OS keyring is active and takes precedence on read; remove it with '/keys remove %s' if this key seems ignored.\n", provider)
		}
		return nil
	}

	// Default scope: match `sprout keys set` — the central store when the
	// process is repo-isolated (ambient root differs from the machine-global
	// one), else the resolved ambient store. SetToDirBackend routes to the
	// OS keyring when it is the active backend (machine-wide, no dir notion).
	if err := credentials.SetToDirBackend(provider, apiKey, defaultKeySetTargetDir()); err != nil {
		return fmt.Errorf("failed to store credential: %w", err)
	}

	envVar := credentials.ProviderEnvVar(provider)
	if envVar != "" {
		k.printf("Credential set for %s (or set %s env var).\n", provider, envVar)
	} else {
		k.printf("Credential set for %s.\n", provider)
	}
	// SP-161f: the credential store is config-root scoped, and inside a git
	// repo the root command repoints that root at <repo>/.sprout. A key set
	// here is then invisible from another repo — so say where it landed
	// rather than let the user discover it by surprise.
	k.printf("Scope: %s\n", resolvedScopeLabel())
	if path, err := credentials.GetAPIKeysPath(); err == nil {
		k.printf("Stored in %s\n", path)
	}
	if mode, err := credentials.GetStorageMode(); err == nil && mode != "" {
		k.printf("Backend: %s\n", mode)
	}

	return nil
}

// scopeConfigDir resolves the config root for an explicit scope.
func scopeConfigDir(scope keyScope, projectFolder string) (string, error) {
	switch scope {
	case keyScopeGlobal:
		return configuration.DefaultConfigDir()
	case keyScopeLocal:
		return projectFolderConfigDir(projectFolder)
	default:
		return "", fmt.Errorf("internal error: scopeConfigDir called with default scope")
	}
}

// projectFolderConfigDir returns the project-folder-local .sprout config root. It
// prefers the agent's resolved project folder; only when that is unknown
// does it fall back to walking up from cwd to the enclosing git repo,
// mirroring the root command's auto-detection. Joining the raw cwd would
// be wrong: from a repo subdirectory it would create <subdir>/.sprout, a
// store the rest of the process never reads.
func projectFolderConfigDir(projectFolder string) (string, error) {
	if root := strings.TrimSpace(projectFolder); root != "" {
		return requireProjectFolderLayer(root)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to resolve working directory: %w", err)
	}
	dir := cwd
	for {
		// .git may be a directory (normal repo) or a file (worktree /
		// submodule gitdir pointer). Accept either, matching git's own
		// notion of a work tree.
		if _, statErr := os.Stat(filepath.Join(dir, ".git")); statErr == nil {
			return requireProjectFolderLayer(dir)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	// Not in a git repo: the project folder is the cwd itself.
	return requireProjectFolderLayer(cwd)
}

// requireProjectFolderLayer resolves root's .sprout layer, refusing when the
// root has none. configuration.ProjectFolderConfigDir deliberately returns ""
// for $HOME (a ~/.sprout layer is a documented footgun), so --local there
// must error rather than create a store nothing reads.
func requireProjectFolderLayer(root string) (string, error) {
	if dir := configuration.ProjectFolderConfigDir(root); dir != "" {
		return dir, nil
	}
	return "", fmt.Errorf("cannot use --local: %s has no project folder config layer (the home directory is not a project folder)", root)
}

func scopeLabel(scope keyScope) string {
	switch scope {
	case keyScopeGlobal:
		return "user-level (used outside a git repo; a repo reads its own .sprout)"
	case keyScopeLocal:
		return "project folder (.sprout in this repo)"
	default:
		return resolvedScopeLabel()
	}
}

// resolvedScopeLabel describes where the process's active config root points,
// so the user can tell a repo-local store from the user-level one. It
// compares the resolved root against the user-level default rather than
// guessing from the path shape, so a custom SPROUT_CONFIG is labelled
// correctly. The "Stored in" line that follows is authoritative regardless.
func resolvedScopeLabel() string {
	active, err := envutil.ConfigDir()
	if err != nil {
		return "unknown"
	}
	global, err := configuration.DefaultConfigDir()
	if err != nil {
		return "unknown"
	}
	if filepath.Clean(active) == filepath.Clean(global) {
		return "user-level"
	}
	if strings.HasSuffix(filepath.Clean(active), string(filepath.Separator)+".sprout") {
		return "project folder (this repo's .sprout)"
	}
	return fmt.Sprintf("custom (%s)", active)
}
