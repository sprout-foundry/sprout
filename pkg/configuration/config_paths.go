package configuration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/envutil"
)

// CredentialsDirName is the subdirectory under the config dir that holds
// sensitive files (api_keys.json, key.age, mode files). Created 0700.
const CredentialsDirName = "credentials"

// GetConfigDir returns the configuration directory path
func GetConfigDir() (string, error) {
	return envutil.GetConfigDir()
}

// getDefaultConfigDir returns the home/XDG config directory, ignoring
// SPROUT_CONFIG_DIR and SPROUT_CONFIG.
func getDefaultConfigDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "sprout"), nil
	}
	hd, err := envutil.HomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(hd, ".config", "sprout"), nil
}

// DefaultConfigDir returns the user's global config directory ($XDG_CONFIG_HOME
// or ~/.config), ignoring SPROUT_CONFIG — which isolated-config mode points
// at the project folder's own directory.
func DefaultConfigDir() (string, error) {
	return getDefaultConfigDir()
}

// GlobalConfigDir is where global things such as custom providers and the
// platform sign-in live: a relocated config home (SPROUT_CONFIG_DIR, as a
// runner's dev space or a task container sets) or the home/XDG default.
// SPROUT_CONFIG is never read: isolated-config mode points it at a project
// folder.
func GlobalConfigDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("SPROUT_CONFIG_DIR")); dir != "" {
		return filepath.Clean(dir), nil
	}
	return getDefaultConfigDir()
}

// CredentialsDir returns the credentials subdirectory under the config
// root, creating it with mode 0700 if missing.
func CredentialsDir() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", fmt.Errorf("get config dir for credentials: %w", err)
	}
	credDir := filepath.Join(configDir, CredentialsDirName)
	if err := os.MkdirAll(credDir, 0o700); err != nil {
		return "", fmt.Errorf("create credentials directory: %w", err)
	}
	return credDir, nil
}

// CredentialsDirFromDir returns the credentials subdirectory under an
// explicit base, creating it with mode 0700 if missing.
func CredentialsDirFromDir(base string) (string, error) {
	credDir := filepath.Join(base, CredentialsDirName)
	if err := os.MkdirAll(credDir, 0o700); err != nil {
		return "", fmt.Errorf("create credentials directory: %w", err)
	}
	return credDir, nil
}

// GetConfigPath returns the full path to the config file
func GetConfigPath() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get config directory: %w", err)
	}
	return filepath.Join(configDir, ConfigFileName), nil
}

// GetConfigLocalPath returns the path to the user-scope local override
// file (config.local.json). The file may not exist; callers should stat
// before reading.
func GetConfigLocalPath() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get config directory: %w", err)
	}
	return filepath.Join(configDir, ConfigLocalFileName), nil
}

// ProjectFolderConfigDir returns the .sprout directory for a project folder, or
// "" when the project folder is the user's home directory.
//
// $HOME never gets a project folder layer. It is not a project, and the global
// config already *is* the config for a user working out of their home — a
// second layer there adds no expressiveness and one large footgun:
// NewManagerWithLayers makes the project folder dir the SAVE target, so a daemon
// running with project folder=$HOME (which is exactly what `sprout service install`
// produces) writes the full merged config to ~/.sprout/project.json on the
// first settings save. On the next start that machine-written file is read
// back as a deliberate per-project-folder opt-in — which is how a global
// preference turned into a per-home-directory project folder override.
//
// Returning "" here makes every caller degrade to "no project folder layer", which
// NewManagerWithLayers already handles by saving to the global dir instead.
func ProjectFolderConfigDir(projectFolder string) string {
	if projectFolder == "" || isHomeDir(projectFolder) {
		return ""
	}
	return filepath.Join(projectFolder, ConfigDirName)
}

// projectFolderGitignoreContent is the .gitignore shipped into every
// project folder .sprout/ directory. It covers personal overrides and
// per-project-folder state that should never be committed.
const projectFolderGitignoreContent = projectFolderGitignoreHeader + `
# This file itself: sprout recreates it, so it needn't be committed and
# doesn't leave an untracked file in every repository sprout opens.
.gitignore
# Personal overrides (machine-specific settings)
*.local.json
# Settings sprout writes here for this machine — they carry command history
# from other projects, approved commands and MCP servers
config.json
project.json
workspace.json
# Machine state
credentials/
providers/
instances.json
instances.json.lock
instances.json.tmp.*
.config_api_keys_migrated
# Per-project-folder state directories
changes/
revisions/
runlogs/
bg-processes/
# Task worktrees (/task): checked out inside the project folder, so they must
# never read as untracked files here.
tasks/
`

const projectFolderGitignoreHeader = "# Auto-generated by sprout — do not edit."

// ProjectFolderGitignoreHeader returns the marker line that identifies a
// sprout-generated project folder .gitignore. Callers that must not disturb the
// generated file (it is refreshed by exact content match) can use this to
// tell it apart from a user-written one.
func ProjectFolderGitignoreHeader() string { return projectFolderGitignoreHeader }

// EnsureProjectFolderConfigDir creates the project folder .sprout/ directory if
// missing and ships a .gitignore covering personal overrides and state
// directories. Idempotent — safe to call on every startup.
func EnsureProjectFolderConfigDir(projectFolder string) error {
	dir := ProjectFolderConfigDir(projectFolder)
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create project folder config directory: %w", err)
	}
	gitignorePath := filepath.Join(dir, ".gitignore")
	// Refresh a .gitignore sprout generated earlier (it's marked do-not-edit)
	// so existing project folders pick up newly ignored files; leave a
	// user-written one alone.
	if existing, err := os.ReadFile(gitignorePath); err == nil {
		if string(existing) == projectFolderGitignoreContent || !strings.HasPrefix(string(existing), projectFolderGitignoreHeader) {
			return nil
		}
	}
	return os.WriteFile(gitignorePath, []byte(projectFolderGitignoreContent), 0644)
}

// ProjectFolderConfigWritePath returns where project-folder-level config is written,
// or "" when there is no project folder layer (empty root, or $HOME — see
// ProjectFolderConfigDir): an existing workspace.json keeps being written,
// otherwise project.json. A legacy config.json is read but never written.
func ProjectFolderConfigWritePath(projectFolder string) string {
	dir := ProjectFolderConfigDir(projectFolder)
	if dir == "" {
		return ""
	}
	return projectFolderConfigWriteFile(dir)
}

func projectFolderConfigWriteFile(dir string) string {
	current := filepath.Join(dir, ProjectFolderConfigFileName)
	if earlier := filepath.Join(dir, LegacyProjectFolderConfigFileName); !fileExists(current) && fileExists(earlier) {
		return earlier
	}
	return current
}

// ProjectFolderLocalFile is the personal override file to read in a project
// folder config dir: project.local.json, else an existing workspace.local.json.
func ProjectFolderLocalFile(dir string) string {
	current := filepath.Join(dir, ProjectFolderLocalFileName)
	if earlier := filepath.Join(dir, LegacyProjectFolderLocalFileName); !fileExists(current) && fileExists(earlier) {
		return earlier
	}
	return current
}

// IsProjectFolderConfigFile reports whether name is the project folder config
// file under its current or earlier name.
func IsProjectFolderConfigFile(name string) bool {
	return name == ProjectFolderConfigFileName || name == LegacyProjectFolderConfigFileName
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// GetProjectFolderConfigPath returns the project-folder-level config file to READ, or
// "" when there is no project folder layer (empty root, or $HOME).
//
// Resolution: project.json, else workspace.json, else the legacy config.json,
// else the project.json path (so callers can stat it and find nothing). Existing
// project folders keep working untouched; nothing is moved or rewritten.
func GetProjectFolderConfigPath(projectFolder string) string {
	dir := ProjectFolderConfigDir(projectFolder)
	if dir == "" {
		return ""
	}
	return ResolveProjectFolderConfigFile(dir, false)
}

// ResolveProjectFolderConfigFile picks the project folder config file inside dir.
//
// dirIsHome disables the legacy fallback. This is load-bearing: `.sprout` is
// the per-directory sprout folder AND ~/.sprout is the user-level state
// directory, so at $HOME the legacy config.json is the user's global config,
// not a project folder config. Falling back to it there is precisely the aliasing
// this split exists to remove — and every existing install has that file, so
// without this guard the split would fix nothing for current users.
//
// A user who deliberately runs with $HOME as the project folder still gets a real
// project folder layer; it just has to be an explicit ~/.sprout/project.json.
func ResolveProjectFolderConfigFile(dir string, dirIsHome bool) string {
	if dir == "" {
		return ""
	}
	current := projectFolderConfigWriteFile(dir)
	if fileExists(current) {
		return current
	}
	current = filepath.Join(dir, ProjectFolderConfigFileName)
	if dirIsHome {
		return current
	}
	legacy := filepath.Join(dir, ConfigFileName)
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return current
}

// isHomeDir reports whether dir resolves to the user's home directory.
// Symlinks are evaluated on both sides so macOS /Users → /private/Users (or a
// symlinked home) doesn't produce a false negative.
func isHomeDir(dir string) bool {
	if dir == "" {
		return false
	}
	home, err := envutil.HomeDir()
	if err != nil || home == "" {
		return false
	}
	resolvedDir, dirErr := filepath.EvalSymlinks(dir)
	resolvedHome, homeErr := filepath.EvalSymlinks(home)
	if dirErr != nil || homeErr != nil {
		return filepath.Clean(dir) == filepath.Clean(home)
	}
	return resolvedDir == resolvedHome
}

// IsProjectFolderConfigPresent checks if a project folder config file exists
func IsProjectFolderConfigPresent(projectFolder string) bool {
	path := GetProjectFolderConfigPath(projectFolder)
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}
