package configuration

// Package configuration: config loading, reload, and save-locking (split from manager.go)

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// GetConfig returns the current configuration
func (m *Manager) GetConfig() *Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneConfig(m.config)
}

// GetAPIKeys returns the current API keys
func (m *Manager) GetAPIKeys() *APIKeys {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneAPIKeys(m.apiKeys)
}

// GetConfigDir returns the stored config directory for this manager.
// Returns empty string if the manager uses the default (env-based) location.
func (m *Manager) GetConfigDir() string {
	return m.configDir
}

// LoadConfigWithLayers loads configuration from three layers:
// globalPath -> projectFolderPath -> sessionPath (each overrides previous)
// Each layer is optional; missing layers are skipped.
// Custom providers come from the global providers dir only.
//
// Local override files (config.local.json / project.local.json) are
// automatically loaded as a higher-precedence sibling within their
// scope: global config.json is overridden by global config.local.json,
// project folder project.json by project.local.json. The session layer
// (highest) remains unchanged.
func LoadConfigWithLayers(globalPath, projectFolderPath, sessionPath string) (*Config, error) {
	// The project persona scope is <project folder>/.sprout/personas. Callers that
	// know the project folder pass it explicitly (loadConfigWithLayers);
	// this entry point infers it from the project folder config file, which is only
	// correct when projectFolderPath really is <project folder>/.sprout/<file>.
	projectFolderDir := ""
	if projectFolderPath != "" {
		projectFolderDir = filepath.Dir(projectFolderPath)
	}
	return loadConfigWithLayers(globalPath, projectFolderPath, sessionPath, projectFolderDir)
}

// loadConfigWithLayers is LoadConfigWithLayers with the project folder config
// directory named explicitly. A caller that stages a project folder layer in a
// temporary file (project folder pruning, the conflict-merge reload) passes "" so
// no project persona I/O happens at all.
func loadConfigWithLayers(globalPath, projectFolderPath, sessionPath, projectFolderDir string) (*Config, error) {
	var result *Config
	// baseInline is the base layer's legacy inline custom_providers block.
	var baseInline map[string]CustomProviderConfig

	// Providers still inline in the session's own config reach their files
	// before the layer is read (a save drops the inline list). A manager on
	// another directory leaves its file as it is.
	if globalPath != "" && isActiveConfigPath(globalPath) {
		if err := MigrateConfigFileCustomProviders(globalPath); err != nil {
			log.Printf("[config] warning: custom provider migration failed: %v", err)
		}
	}

	// 1. Load global config (base)
	if globalPath != "" {
		if data, err := os.ReadFile(globalPath); err == nil {
			var cfg Config
			if err := unmarshalLayer(data, &cfg); err != nil {
				log.Printf("[config] warning: failed to parse global config %s: %v", globalPath, err)
			} else {
				result = &cfg
				baseInline = cfg.CustomProviders
			}
		}
		// 1b. Merge global-local override (config.local.json) if present
		localPath := filepath.Join(filepath.Dir(globalPath), ConfigLocalFileName)
		if localPath != globalPath {
			if data, err := os.ReadFile(localPath); err == nil {
				var localCfg Config
				if err := unmarshalLayer(data, &localCfg); err != nil {
					log.Printf("[config] warning: failed to parse global-local config %s: %v", localPath, err)
				} else {
					if result == nil {
						result = NewConfig()
					}
					result = MergeConfig(result, &localCfg)
				}
			}
		}
	}

	if result == nil {
		result = NewConfig()
	}

	// 2. Merge project folder config if exists
	if projectFolderPath != "" {
		if data, err := os.ReadFile(projectFolderPath); err == nil {
			var projectFolderCfg Config
			if err := unmarshalLayer(data, &projectFolderCfg); err != nil {
				log.Printf("[config] warning: failed to parse project folder config %s: %v", projectFolderPath, err)
			} else {
				ignoreLayerCustomProviders(&projectFolderCfg, projectFolderPath)
				result = MergeConfig(result, &projectFolderCfg)
			}
		}
		// 2b. Merge project-folder-local override (project.local.json) if present
		localWsPath := ProjectFolderLocalFile(filepath.Dir(projectFolderPath))
		if localWsPath != projectFolderPath {
			if data, err := os.ReadFile(localWsPath); err == nil {
				var localWsCfg Config
				if err := unmarshalLayer(data, &localWsCfg); err != nil {
					log.Printf("[config] warning: failed to parse project-folder-local config %s: %v", localWsPath, err)
				} else {
					ignoreLayerCustomProviders(&localWsCfg, localWsPath)
					result = MergeConfig(result, &localWsCfg)
				}
			}
		}
	}

	// 3. Merge session config if exists (highest priority)
	if sessionPath != "" {
		if data, err := os.ReadFile(sessionPath); err == nil {
			var sessionCfg Config
			if err := unmarshalLayer(data, &sessionCfg); err != nil {
				log.Printf("[config] warning: failed to parse session config %s: %v", sessionPath, err)
			} else {
				ignoreLayerCustomProviders(&sessionCfg, sessionPath)
				result = MergeConfig(result, &sessionCfg)
			}
		}
	}

	// 4. Custom providers are global only: the files in the global providers
	// dir, then (lowest priority) a legacy inline block still in the global
	// config.json or in this manager's base layer. Project-folder and
	// session layers do not define custom providers.
	providers, err := LoadCustomProviders()
	if err != nil {
		log.Printf("[config] warning: %v", err)
	}
	if providers == nil {
		providers = make(map[string]CustomProviderConfig)
	}
	for name, provider := range baseInline {
		if strings.TrimSpace(provider.Name) == "" {
			provider.Name = name
		}
		normalized, nerr := NormalizeCustomProviderConfig(provider)
		if nerr != nil {
			log.Printf("[config] warning: invalid inline custom provider %q in %s: %v", name, globalPath, nerr)
			continue
		}
		if _, exists := providers[normalized.Name]; !exists {
			providers[normalized.Name] = normalized
		}
	}
	result.CustomProviders = providers

	// Same self-heal as Load() — a stale "test" sentinel on disk
	// shouldn't drive the real CLI.
	sanitizeTestProvider(result)

	// Personas are catalog-fixed and never read from disk; hydrate from the
	// embedded catalog so every layered-load path matches the regular Load().
	// Custom personas (SP-175) are merged in after core from the user scope
	// and, when a project folder layer is present, the project scope.
	result.SubagentTypes = defaultSubagentTypes()
	HydrateCustomPersonas(result, projectFolderDir)

	// Merge missing default (built-in) skills so that a hot-reload via
	// Manager.Reload() picks up new builtins added to the embedded library
	// without requiring a process restart. Mirrors what Load() does.
	if result.Skills == nil {
		result.Skills = make(map[string]Skill)
	}
	mergeMissingDefaultSkills(result)

	// Discover user-level and project-specific skills so that hot-reload
	// paths (Manager.Reload -> LoadConfigWithLayers) pick up new SKILL.md
	// files without requiring a process restart.
	if discovered := result.discoverSkills(); len(discovered) > 0 {
		log.Printf("[skills] Discovered %d skill(s): %s",
			len(discovered), strings.Join(discovered, ", "))
	}

	// Migrate legacy approved_shell_commands to unified command_policies
	MigrateCommandPolicies(result)
	upgradeLegacyWakeupBudget(result)

	return result, nil
}

// saveConfigLocked persists the in-memory config to disk.
// If m.configDir is set, it uses SaveToDir (bypassing env vars).
// Otherwise it falls back to Config.Save() (which reads env vars).
//
// On ConfigConflictError (another process modified the file since we loaded),
// it reloads the on-disk config, merges pending in-memory changes on top,
// and retries once. Caller must hold m.mu.
func (m *Manager) saveConfigLocked() error {
	err := m.saveConfigDirectLocked()
	if err == nil || !IsConfigConflict(err) {
		return err
	}

	// Config changed on disk (likely another process); reload and merge our pending changes.
	log.Printf("[config] merged external config change: %v", err)
	if mergeErr := m.reloadAndMergeLocked(); mergeErr != nil {
		return fmt.Errorf("config conflict, reload-merge failed: %w (original: %v)", mergeErr, err)
	}

	// Retry save with the merged config.
	return m.saveConfigDirectLocked()
}

// saveConfigDirectLocked performs the actual config write without retry logic.
func (m *Manager) saveConfigDirectLocked() error {
	if m.configDir != "" && IsProjectFolderConfigFile(m.configFileName) {
		if err := m.config.SaveProjectFolderOverlay(m.configDir, m.configFileName, m.lastSaved); err != nil {
			return fmt.Errorf("save project folder config: %w", err)
		}
	} else if m.configDir != "" {
		if err := m.config.SaveToDirAs(m.configDir, m.configFileName); err != nil {
			return fmt.Errorf("save config: %w", err)
		}
	} else {
		if err := m.config.Save(); err != nil {
			return fmt.Errorf("save config: %w", err)
		}
	}
	m.maybePromoteLastUsedLocked()
	return nil
}

// maybePromoteLastUsedLocked mirrors a provider/model switch into the global
// config layer after a successful save. Only fires when the save landed in a
// project-scoped layer (a globalDir is known and the save target is not it)
// and the provider or its model actually changed since the last save — so a
// settings save that touched nothing provider-related never rewrites the
// global file. Failure is a warning; the local save above already stands.
// Caller must hold m.mu.
func (m *Manager) maybePromoteLastUsedLocked() {
	globalDir := strings.TrimSpace(m.globalDir)
	if globalDir == "" {
		return
	}
	globalConfigPath := filepath.Join(globalDir, ConfigFileName)
	if m.configDir != "" {
		if sameFilePath(m.configDir, globalDir) {
			return
		}
	} else if ambientPath, err := GetConfigPath(); err == nil &&
		sameFilePath(ambientPath, globalConfigPath) {
		// Env-based manager saving straight to the global config — a
		// promotion would rewrite the file the save just wrote.
		return
	}

	provider := m.config.LastUsedProvider
	model := ""
	if provider != "" {
		model = m.config.ProviderModels[provider]
	}

	prevProvider, prevModel := "", ""
	if m.lastSaved != nil {
		prevProvider = m.lastSaved.LastUsedProvider
		if prevProvider != "" {
			prevModel = m.lastSaved.ProviderModels[prevProvider]
		}
	}

	if provider == prevProvider && (model == prevModel || model == "") {
		return
	}

	if err := promoteLastUsedToGlobal(globalDir, provider, model); err != nil {
		log.Printf("[config] warning: failed to promote provider %q to global config: %v", provider, err)
	}
}

// reloadAndMergeLocked reloads the config from disk, then overlays the
// in-memory changes that haven't been persisted yet (diff of m.config vs
// m.lastSaved). Caller must hold m.mu.
func (m *Manager) reloadAndMergeLocked() error {
	// Capture pending changes (what m.config has that m.lastSaved doesn't).
	pending := m.pendingChangesLocked()

	// Reload from disk.
	var reloaded *Config
	var err error
	if m.configDir != "" {
		// Must match the file saveConfigDirectLocked writes, or the
		// conflict-merge path reloads a different file than it persists.
		fileName := m.configFileName
		if fileName == "" {
			fileName = ConfigFileName
		}
		configPath := filepath.Join(m.configDir, fileName)
		reloaded, err = LoadConfigWithLayers(configPath, "", "")
	} else {
		reloaded, err = Load()
	}
	if err != nil {
		return fmt.Errorf("reload: %w", err)
	}

	// Apply pending changes on top of the reloaded config.
	pending.applyTo(reloaded)

	// Swap in the merged config.
	m.config = reloaded
	return nil
}

// ignoreLayerCustomProviders drops a custom_providers block from a layer that
// may not define custom providers.
func ignoreLayerCustomProviders(cfg *Config, path string) {
	if len(cfg.CustomProviders) == 0 {
		return
	}
	log.Printf("[config] warning: ignoring custom_providers in %s; custom providers are global only", path)
	cfg.CustomProviders = nil
}

func isActiveConfigPath(path string) bool {
	active, err := GetConfigPath()
	return err == nil && samePath(path, active)
}
