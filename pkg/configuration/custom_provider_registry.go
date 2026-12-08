package configuration

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

const ProvidersDirName = "providers"

type ProviderDiscoveryModel struct {
	ID            string   `json:"id"`
	Name          string   `json:"name,omitempty"`
	Description   string   `json:"description,omitempty"`
	ContextLength int      `json:"context_length,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}

// GetGlobalProvidersDir returns the providers directory in the global config
// home (globalConfigDir), where every custom provider is read and written.
func GetGlobalProvidersDir() (string, error) {
	configDir, err := globalConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to get global config directory: %w", err)
	}
	providersDir := filepath.Join(configDir, ProvidersDirName)
	if err := os.MkdirAll(providersDir, 0700); err != nil {
		return "", fmt.Errorf("failed to create providers directory: %w", err)
	}
	return providersDir, nil
}

// GetProvidersDir returns the global providers directory. Kept as an alias
// for GetGlobalProvidersDir for backward compatibility with callers that
// display or reference the providers directory (e.g. cmd/diag.go).
func GetProvidersDir() (string, error) {
	return GetGlobalProvidersDir()
}

// GetCustomProviderPath returns the path where a custom provider JSON
// file is stored. Always resolves to the global providers directory
// (~/.config/sprout/providers/) so that save, load, and delete all
// agree on the same location regardless of SPROUT_CONFIG.
func GetCustomProviderPath(name string) (string, error) {
	providersDir, err := GetGlobalProvidersDir()
	if err != nil {
		return "", fmt.Errorf("failed to get providers directory: %w", err)
	}
	normalized, err := CanonicalizeCustomProviderName(name)
	if err != nil {
		return "", fmt.Errorf("failed to normalize provider name: %w", err)
	}
	return filepath.Join(providersDir, normalized+".json"), nil
}

// HasCustomProvider reports whether a custom provider of this name is
// configured: inline in cfg, or as a file in the global providers dir.
func HasCustomProvider(cfg *Config, name string) bool {
	if cfg != nil {
		if _, ok := cfg.CustomProviders[name]; ok {
			return true
		}
	}
	// The error reports skipped files, not a failed read; the map is usable.
	customs, _ := LoadCustomProviders()
	_, ok := customs[name]
	return ok
}

// LoadCustomProviders loads all custom provider configs: the files in the
// global providers dir, and, at lowest priority, a legacy inline
// custom_providers block still in the global config.json. Custom providers
// are global only; a providers dir beside an isolated or project config is
// not read.
func LoadCustomProviders() (map[string]CustomProviderConfig, error) {
	merged, globalDir, err := loadCustomProviderFiles()
	if err != nil {
		return nil, err
	}

	// A hand-written or seeded global config.json may still define providers
	// inline; a provider file wins on a name conflict.
	if inline, inlineErr := loadInlineCustomProviders(globalDir); inlineErr != nil {
		log.Printf("[config] warning: failed to read inline custom providers from %s: %v", globalDir, inlineErr)
	} else {
		for name, provider := range inline {
			if _, exists := merged[name]; !exists {
				merged[name] = provider
			}
		}
	}

	return merged, nil
}

// loadCustomProviderFiles loads the custom providers that have files. They
// live in one place, the global providers dir; it also answers the global
// config dir.
func loadCustomProviderFiles() (map[string]CustomProviderConfig, string, error) {
	globalDir, err := globalConfigDir()
	if err != nil {
		return nil, "", fmt.Errorf("get default config directory: %w", err)
	}
	// A partial read (some files skipped) still contributes its valid
	// providers — the error names what was skipped, it does not void the rest.
	providers, err := LoadCustomProvidersFromDir(filepath.Join(globalDir, ProvidersDirName))
	if err != nil {
		log.Printf("[config] warning: %v", err)
	}
	if providers == nil {
		providers = make(map[string]CustomProviderConfig)
	}
	return providers, globalDir, nil
}

// loadInlineCustomProviders reads the custom_providers block out of
// <dir>/config.json. A missing file or a config without the key is an empty
// set, not an error — the common case for a config sprout wrote itself.
func loadInlineCustomProviders(dir string) (map[string]CustomProviderConfig, error) {
	data, err := os.ReadFile(filepath.Join(dir, ConfigFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var raw struct {
		CustomProviders map[string]CustomProviderConfig `json:"custom_providers"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	inline := make(map[string]CustomProviderConfig, len(raw.CustomProviders))
	for name, provider := range raw.CustomProviders {
		if strings.TrimSpace(provider.Name) == "" {
			provider.Name = name
		}
		normalized, err := NormalizeCustomProviderConfig(provider)
		if err != nil {
			// A malformed inline entry must not hide the provider files.
			log.Printf("[config] warning: invalid inline custom provider %q in %s: %v", name, dir, err)
			continue
		}
		inline[normalized.Name] = normalized
	}
	return inline, nil
}

// LoadCustomProvidersFromDir loads all custom provider JSON files from the
// given directory. Used by LoadCustomProviders for both the
// SPROUT_CONFIG-resolved dir and the global home dir (see the merge
// behavior in LoadCustomProviders for context).
//
// One unreadable or invalid file must not hide the healthy ones: a provider
// directory is hand-seeded, copied between machines, and volume-mounted, so
// a stray or half-written file is a normal condition. Each bad file is
// skipped with a warning naming it, and the valid providers still load. The
// returned error summarizes what was skipped — it is a warning, not a
// verdict: callers merge the returned map and surface the error, never
// discard the map on account of it.
func LoadCustomProvidersFromDir(providersDir string) (map[string]CustomProviderConfig, error) {

	files, err := filepath.Glob(filepath.Join(providersDir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("failed to list custom provider files: %w", err)
	}

	result := make(map[string]CustomProviderConfig, len(files))
	var skipped []string
	for _, path := range files {
		cfg, err := loadCustomProviderFile(path)
		if err != nil {
			log.Printf("[config] warning: skipping custom provider file %s: %v", path, err)
			skipped = append(skipped, filepath.Base(path))
			continue
		}
		result[cfg.Name] = cfg
	}

	if len(skipped) > 0 {
		return result, fmt.Errorf("skipped %d invalid custom provider file(s) in %s: %s",
			len(skipped), providersDir, strings.Join(skipped, ", "))
	}
	return result, nil
}

// loadCustomProviderFile reads and normalizes one provider JSON file. A
// failure says which stage failed so the warning points at the real problem
// (a truncated copy and an invalid name need different repairs).
func loadCustomProviderFile(path string) (CustomProviderConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return CustomProviderConfig{}, fmt.Errorf("read: %w", err)
	}
	var cfg CustomProviderConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return CustomProviderConfig{}, fmt.Errorf("parse JSON: %w", err)
	}
	cfg, err = NormalizeCustomProviderConfig(cfg)
	if err != nil {
		return CustomProviderConfig{}, fmt.Errorf("invalid provider config: %w", err)
	}
	return cfg, nil
}

func SaveCustomProvider(cfg CustomProviderConfig) error {
	providersDir, err := GetGlobalProvidersDir()
	if err != nil {
		return fmt.Errorf("failed to get providers directory: %w", err)
	}
	return saveCustomProviderToDir(providersDir, cfg)
}

// saveCustomProviderToDir writes one provider's file into providersDir.
func saveCustomProviderToDir(providersDir string, cfg CustomProviderConfig) error {
	normalized, err := NormalizeCustomProviderConfig(cfg)
	if err != nil {
		return fmt.Errorf("normalize custom provider config: %w", err)
	}
	fileName, err := CanonicalizeCustomProviderName(normalized.Name)
	if err != nil {
		return fmt.Errorf("failed to normalize provider name: %w", err)
	}
	if err := os.MkdirAll(providersDir, 0700); err != nil {
		return fmt.Errorf("failed to create providers directory: %w", err)
	}
	path := filepath.Join(providersDir, fileName+".json")

	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal custom provider config: %w", err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write custom provider config: %w", err)
	}

	return nil
}

func DeleteCustomProvider(name string) error {
	normalized, err := CanonicalizeCustomProviderName(name)
	if err != nil {
		return fmt.Errorf("normalize provider name: %w", err)
	}

	// Delete from the global dir (the canonical location after the
	// split-brain fix). This is where GetCustomProviderPath resolves to.
	globalPath, err := GetGlobalProvidersDir()
	if err != nil {
		return fmt.Errorf("get global providers directory: %w", err)
	}
	globalFile := filepath.Join(globalPath, normalized+".json")
	if err := os.Remove(globalFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove custom provider %s: %w", name, err)
	}

	// A legacy inline entry of the same provider would bring it back on the
	// next load: remove it from the global config and the session's own.
	paths := []string{}
	if globalDir, err := globalConfigDir(); err == nil {
		paths = append(paths, filepath.Join(globalDir, ConfigFileName))
	}
	if active, err := GetConfigPath(); err == nil && (len(paths) == 0 || !samePath(active, paths[0])) {
		paths = append(paths, active)
	}
	for _, path := range paths {
		if err := removeInlineCustomProvider(path, normalized); err != nil {
			return fmt.Errorf("remove inline custom provider %s from %s: %w", name, path, err)
		}
	}

	return nil
}

// removeInlineCustomProvider removes the provider called name (canonical)
// from the custom_providers block of the config at path, keeping the rest of
// the file; the block goes when it is left empty. A missing file or block is
// not an error.
func removeInlineCustomProvider(path, name string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil // not ours to repair; the loader reports it
	}
	block, ok := raw["custom_providers"]
	if !ok {
		return nil
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(block, &entries); err != nil {
		return nil
	}
	changed := false
	for key, entry := range entries {
		entryName := key
		var named struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(entry, &named) == nil && strings.TrimSpace(named.Name) != "" {
			entryName = named.Name
		}
		if canonical, err := CanonicalizeCustomProviderName(entryName); err == nil && canonical == name {
			delete(entries, key)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if len(entries) == 0 {
		delete(raw, "custom_providers")
	} else {
		rest, err := json.Marshal(entries)
		if err != nil {
			return err
		}
		raw["custom_providers"] = rest
	}
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	perm := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	return writeFileAtomic(path, out, perm)
}

// DiscoverCustomProviderModels lists the provider's models, authenticating
// with its configured env var or, failing that, the key stored for it in the
// credential store.
func DiscoverCustomProviderModels(cfg CustomProviderConfig) ([]ProviderDiscoveryModel, error) {
	return DiscoverCustomProviderModelsWithKey(cfg, "")
}

// DiscoverCustomProviderModelsWithKey is DiscoverCustomProviderModels with an
// explicit API key, for setup flows that discover models before the pasted
// key has been saved. An empty apiKey falls back to the configured sources.
func DiscoverCustomProviderModelsWithKey(cfg CustomProviderConfig, apiKey string) ([]ProviderDiscoveryModel, error) {
	normalized, err := NormalizeCustomProviderConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("normalize custom provider config: %w", err)
	}

	if normalized.Endpoint == "" {
		return nil, fmt.Errorf("endpoint URL cannot be empty")
	}

	// The normalized endpoint is the full chat endpoint (.../v1/chat/completions);
	// the models endpoint lives at the same base, not under the chat path.
	url := normalized.ModelsEndpoint()

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build discovery request: %w", err)
	}
	if key := discoveryAPIKey(normalized, apiKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("model discovery request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model discovery returned HTTP %d", resp.StatusCode)
	}

	var payload struct {
		Data []struct {
			ID            string   `json:"id"`
			Name          string   `json:"name,omitempty"`
			Description   string   `json:"description,omitempty"`
			ContextLength int      `json:"context_length,omitempty"`
			Tags          []string `json:"tags,omitempty"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode discovery response: %w", err)
	}

	models := make([]ProviderDiscoveryModel, 0, len(payload.Data))
	for _, model := range payload.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		models = append(models, ProviderDiscoveryModel{
			ID:            id,
			Name:          strings.TrimSpace(model.Name),
			Description:   strings.TrimSpace(model.Description),
			ContextLength: model.ContextLength,
			Tags:          normalizeUniqueStrings(model.Tags),
		})
	}

	sort.Slice(models, func(i, j int) bool {
		return models[i].ID < models[j].ID
	})

	return models, nil
}

func discoveryAPIKey(cfg CustomProviderConfig, explicit string) string {
	if key := strings.TrimSpace(explicit); key != "" {
		return key
	}
	if cfg.EnvVar != "" {
		if key := strings.TrimSpace(os.Getenv(cfg.EnvVar)); key != "" {
			return key
		}
	}
	if !cfg.RequiresAPIKey {
		return ""
	}
	if value, _, err := credentials.GetFromActiveBackend(cfg.Name); err == nil {
		return strings.TrimSpace(value)
	}
	return ""
}
