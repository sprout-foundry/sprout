package configuration

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

const (
	apiKeysMigratedMarker       = ".api_keys_migrated"
	configApiKeysMigratedMarker = ".config_api_keys_migrated"
)

// MigrateLegacyCustomProviders copies any custom_providers entries that lived
// inline in config.json into the new file-per-provider format under
// ~/.config/sprout/providers/. Existing files win — the inline entry is only
// promoted when no file with the same name already exists.
func MigrateLegacyCustomProviders(cfg *Config) (map[string]CustomProviderConfig, error) {
	if cfg == nil || len(cfg.CustomProviders) == 0 {
		// LoadCustomProviders' error reports files it skipped (a stray or
		// invalid JSON in the providers dir), not a failed read — the valid
		// providers came back with it. Propagating that error here would
		// fail every Load() and make the app unusable over one bad file.
		fileProviders, err := LoadCustomProviders()
		if err != nil {
			log.Printf("[config] warning: custom providers partially loaded: %v", err)
		}
		return fileProviders, nil
	}

	// Compare against the provider files only: LoadCustomProviders also
	// answers the inline entries themselves, which would make every inline
	// provider look migrated, and the next save (which drops the inline
	// list) would lose it.
	fileProviders, _, err := loadCustomProviderFiles()
	if err != nil {
		// Partial load: the healthy providers are still the migration
		// target's baseline; only the skipped files are lost.
		log.Printf("[config] warning: custom providers partially loaded: %v", err)
	}
	if fileProviders == nil {
		fileProviders = make(map[string]CustomProviderConfig)
	}

	globalProvidersDir, dirErr := GetGlobalProvidersDir()
	for name, provider := range cfg.CustomProviders {
		if _, exists := fileProviders[name]; exists {
			continue
		}
		// A file that is there but unreadable (truncated, being repaired)
		// is the person's: never overwrite it with the inline definition.
		if dirErr == nil && customProviderFileExists(globalProvidersDir, name) {
			continue
		}
		legacy := provider
		if legacy.Name == "" {
			legacy.Name = name
		}
		if err := SaveCustomProvider(legacy); err != nil {
			return nil, fmt.Errorf("failed to migrate custom provider %s: %w", name, err)
		}
		fileProviders[name] = legacy
	}

	return fileProviders, nil
}

// MigrateEmbeddedAPIKeys moves any api_key values found in custom provider JSON files
// into the unified credential store, then strips the key from the file.
// Called on every Load() but exits immediately if the migration marker exists.
func MigrateEmbeddedAPIKeys(providers map[string]CustomProviderConfig) error {
	// Check if migration has already been completed. Use the global dir
	// since custom providers are stored globally.
	providersDir, err := GetGlobalProvidersDir()
	if err != nil {
		return err
	}
	markerPath := filepath.Join(providersDir, apiKeysMigratedMarker)
	if _, err := os.Stat(markerPath); err == nil {
		// Marker exists, migration already completed
		return nil
	}

	// Even with zero providers in memory, scan the providers directory for any
	// legacy JSON files that may contain api_key values, then create the marker.
	files, err := filepath.Glob(filepath.Join(providersDir, "*.json"))
	if err != nil {
		return err
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw struct {
			Name   string `json:"name"`
			APIKey string `json:"api_key"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		if strings.TrimSpace(raw.APIKey) == "" {
			continue
		}
		providerName := raw.Name
		if providerName == "" {
			providerName = strings.TrimSuffix(filepath.Base(path), ".json")
		}
		if err := credentials.SetToActiveBackend(providerName, strings.TrimSpace(raw.APIKey)); err != nil {
			log.Printf("[migration] failed to migrate api_key for %s to credential store: %v", providerName, err)
			continue
		}
		var cfgMap map[string]interface{}
		if err := json.Unmarshal(data, &cfgMap); err != nil {
			continue
		}
		delete(cfgMap, "api_key")
		cleaned, err := json.MarshalIndent(cfgMap, "", "  ")
		if err != nil {
			continue
		}
		if err := os.WriteFile(path, cleaned, 0600); err != nil {
			log.Printf("[migration] failed to clean api_key from %s: %v", path, err)
			continue
		}
		log.Printf("[migration] migrated api_key for provider %q to credential store", providerName)
	}
	// Migration complete - create marker file to prevent re-running
	if err := os.WriteFile(markerPath, nil, 0600); err != nil {
		log.Printf("[migration] failed to create marker file: %v", err)
	}
	return nil
}

// MigrateConfigFileAPIKeys migrates any api_key values found in config.json's
// custom_providers entries into the unified credential store, then strips the keys
// from the config file. Called on every Load() but exits immediately if the
// migration marker exists.
//
// This is necessary because the CustomProviderConfig struct no longer has an APIKey
// field, so json.Unmarshal would silently drop these values.
func MigrateConfigFileAPIKeys(configPath string) error {
	// Extract config directory from config path
	configDir := filepath.Dir(configPath)
	markerPath := filepath.Join(configDir, configApiKeysMigratedMarker)

	// Check if migration has already been completed
	if _, err := os.Stat(markerPath); err == nil {
		// Marker exists, migration already completed
		return nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	var rawConfig map[string]interface{}
	if err := json.Unmarshal(data, &rawConfig); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	// Check for custom_providers map
	customProviders, ok := rawConfig["custom_providers"].(map[string]interface{})
	if !ok || len(customProviders) == 0 {
		// No custom providers or not a map, still create marker to indicate completion
		return os.WriteFile(markerPath, nil, 0600)
	}

	// Track if we need to write changes
	needsWrite := false

	// Iterate through each provider entry
	for providerName, providerData := range customProviders {
		providerMap, ok := providerData.(map[string]interface{})
		if !ok {
			continue // Not a valid provider entry
		}

		// Try to get the name from the provider's name field first
		nameFromField, hasNameField := providerMap["name"].(string)
		if hasNameField && strings.TrimSpace(nameFromField) != "" {
			providerName = nameFromField
		}

		// Check for api_key field
		apiKey, hasAPIKey := providerMap["api_key"].(string)
		if !hasAPIKey {
			continue // No api_key in this provider
		}

		// Skip if api_key is empty after trimming
		apiKey = strings.TrimSpace(apiKey)
		if apiKey == "" {
			continue
		}

		// Migrate to credential store
		if err := credentials.SetToActiveBackend(providerName, apiKey); err != nil {
			log.Printf("[migration] failed to migrate api_key for config-embedded provider %q: %v", providerName, err)
			continue
		}
		log.Printf("[migration] migrated api_key for config-embedded provider %q to credential store", providerName)

		// Remove api_key from the map
		delete(providerMap, "api_key")
		needsWrite = true
	}

	// Only write if we found and migrated at least one api_key
	if needsWrite {
		cleaned, err := json.MarshalIndent(rawConfig, "", "  ")
		if err != nil {
			return fmt.Errorf("failed to marshal cleaned config: %w", err)
		}
		if err := os.WriteFile(configPath, cleaned, 0600); err != nil {
			return fmt.Errorf("failed to write cleaned config: %w", err)
		}
	}

	// Migration complete - create marker file to prevent re-running
	if err := os.WriteFile(markerPath, nil, 0600); err != nil {
		log.Printf("[migration] failed to create config marker file: %v", err)
	}
	return nil
}

// MigrateConfigFileCustomProviders moves the custom providers still inline in
// the config file at configPath to the global providers dir, where every
// provider write goes, then removes the inline block from that file. Every
// save drops the inline list, so leaving it would lose a provider that never
// reached its file; and a block left behind after its files exist would
// bring back a provider deleted later. The block is removed only when every
// entry has a valid file: a provider file that is there but unreadable is
// neither overwritten nor left without its inline copy. Copies an earlier
// migration made beside a non-global layer are cleaned up on the way.
//
// It runs before a loader reads the file (as MigrateConfigFileAPIKeys does),
// so the rewrite never trips the loaded-file conflict check.
func MigrateConfigFileCustomProviders(configPath string) error {
	return migrateConfigFileCustomProviders(configPath, true)
}

// migrateConfigFileCustomProviders is MigrateConfigFileCustomProviders; with
// migrateKeys false the file's api_keys are left where they are (and a block
// holding one stays), for a file that belongs to another credential scope
// than the running session's: the global config migrated from an isolated
// session, whose credential store is the project folder's.
func migrateConfigFileCustomProviders(configPath string, migrateKeys bool) error {
	// Keys first: a provider's api_key goes to the credential store before
	// its entry can leave the file (the provider file has no key field).
	if migrateKeys {
		if err := MigrateConfigFileAPIKeys(configPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			log.Printf("[config] warning: config.json api_key migration failed: %v", err)
		}
	}
	data, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", configPath, err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil // the loader reports a config that does not parse
	}
	block, ok := raw["custom_providers"]
	if !ok {
		return nil
	}
	var entries map[string]CustomProviderConfig
	if err := json.Unmarshal(block, &entries); err != nil {
		return fmt.Errorf("%s: custom_providers is not a provider map: %w", configPath, err)
	}
	// An entry still carrying an api_key (its migration failed or was
	// skipped) keeps the block: removing it would lose the credential.
	keyLeft := inlineEntryHasAPIKey(block)
	globalDir, err := GetGlobalProvidersDir()
	if err != nil {
		return err
	}

	inline := make(map[string]CustomProviderConfig, len(entries))
	allMoved := true
	for name, provider := range entries {
		if strings.TrimSpace(provider.Name) == "" {
			provider.Name = name
		}
		normalized, err := NormalizeCustomProviderConfig(provider)
		if err != nil {
			log.Printf("[config] warning: inline custom provider %q in %s is kept: %v", name, configPath, err)
			allMoved = false
			continue
		}
		inline[normalized.Name] = normalized
		switch {
		case validCustomProviderFile(globalDir, normalized.Name):
		case customProviderFileExists(globalDir, normalized.Name):
			// Present but unreadable: the person's to repair; keep the
			// inline copy too.
			allMoved = false
		default:
			if err := saveCustomProviderToDir(globalDir, normalized); err != nil {
				log.Printf("[config] warning: migrate custom provider %s: %v", normalized.Name, err)
				allMoved = false
			}
		}
	}
	removeMigratedScopedCopies(filepath.Dir(configPath), globalDir, inline)
	if !allMoved || keyLeft {
		return nil
	}

	delete(raw, "custom_providers")
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	perm := os.FileMode(0o600)
	if info, err := os.Stat(configPath); err == nil {
		perm = info.Mode().Perm()
	}
	return writeFileAtomic(configPath, out, perm)
}

// removeMigratedScopedCopies removes the project-scoped provider files an
// earlier migration wrote beside a layer that is not the global one: a file
// in <dir>/providers that is exactly the normalised inline entry of
// <dir>/config.json is that copy, and left in place it would shadow later
// edits to the global provider. A scoped file that differs is a deliberate
// override and is kept, as is any copy whose provider has no global file that
// loads: then the copy may be the only one left.
func removeMigratedScopedCopies(dir, globalProvidersDir string, inline map[string]CustomProviderConfig) {
	scopedDir := filepath.Join(dir, ProvidersDirName)
	if sameDir(scopedDir, globalProvidersDir) {
		return
	}
	for name, provider := range inline {
		fileName, err := CanonicalizeCustomProviderName(name)
		if err != nil || !validCustomProviderFile(globalProvidersDir, name) {
			continue
		}
		path := filepath.Join(scopedDir, fileName+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		normalized, err := NormalizeCustomProviderConfig(provider)
		if err != nil {
			continue
		}
		migrated, err := json.MarshalIndent(normalized, "", "  ")
		if err != nil || !bytes.Equal(data, migrated) {
			continue
		}
		if err := os.Remove(path); err != nil {
			log.Printf("[config] warning: remove migrated copy of custom provider %s: %v", name, err)
		}
	}
	// The directory goes too once nothing is left in it.
	_ = os.Remove(scopedDir)
}

// sameDir reports whether two paths name the same directory.
func sameDir(a, b string) bool { return samePath(a, b) }

// samePath reports whether two paths name the same file or directory.
func samePath(a, b string) bool {
	if ra, err := filepath.EvalSymlinks(a); err == nil {
		a = ra
	}
	if rb, err := filepath.EvalSymlinks(b); err == nil {
		b = rb
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// migrateGlobalConfigCustomProviders also moves the inline providers of the
// global config.json when the active config is another file (isolated-config
// mode). The inline fallback reads the global file, so a provider left inline
// there could never be deleted: it would be read back on the next load.
func migrateGlobalConfigCustomProviders(activeConfigPath string) {
	dir, err := getDefaultConfigDir()
	if err != nil {
		return
	}
	globalPath := filepath.Join(dir, ConfigFileName)
	if samePath(globalPath, activeConfigPath) {
		return
	}
	// Its api_keys stay: this session's credential store is not the global
	// one, so a key moved here would be lost to a non-isolated session.
	if err := migrateConfigFileCustomProviders(globalPath, false); err != nil {
		log.Printf("[config] warning: custom provider migration failed for %s: %v", globalPath, err)
	}
}

// inlineEntryHasAPIKey reports whether any entry of a custom_providers block
// still carries an api_key: anything but an absent key or a blank string,
// since MigrateConfigFileAPIKeys leaves a non-string value where it is.
func inlineEntryHasAPIKey(block json.RawMessage) bool {
	var raw map[string]map[string]any
	if err := json.Unmarshal(block, &raw); err != nil {
		// Defensive: the caller has already parsed the block as a provider
		// map, so this does not happen today; if it did, keep the block.
		return true
	}
	for _, entry := range raw {
		key, present := entry["api_key"]
		if !present || key == nil {
			continue
		}
		if s, ok := key.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		return true
	}
	return false
}

// validCustomProviderFile reports whether providersDir holds a provider file
// for name that loads.
func validCustomProviderFile(providersDir, name string) bool {
	fileName, err := CanonicalizeCustomProviderName(name)
	if err != nil {
		return false
	}
	_, err = loadCustomProviderFile(filepath.Join(providersDir, fileName+".json"))
	return err == nil
}

// customProviderFileExists reports whether a provider's file is present in
// providersDir, whether or not it parses: a file that exists is never
// overwritten by a migration.
func customProviderFileExists(providersDir, name string) bool {
	fileName, err := CanonicalizeCustomProviderName(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(providersDir, fileName+".json"))
	return err == nil
}
