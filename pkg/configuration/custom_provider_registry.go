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

// GetGlobalProvidersDir returns the global providers directory
// (~/.config/sprout/providers/). Custom providers are always stored here
// regardless of SPROUT_CONFIG — they are user-global resources, not
// project-scoped. This prevents a split-brain where a provider saved from
// a scoped session is invisible to another scope and can't be deleted
// from a different scope.
//
// Uses getDefaultConfigDir (HOME-based, ignores SPROUT_CONFIG) so the
// location is stable across all sessions.
func GetGlobalProvidersDir() (string, error) {
	configDir, err := getDefaultConfigDir()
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

// getScopedProvidersDir returns the SPROUT_CONFIG-resolved providers
// directory, if SPROUT_CONFIG is set. Returns ("", nil) when it is not
// set or differs from the global dir. Used by DeleteCustomProvider to
// clean up stale copies from before the global-only fix.
func getScopedProvidersDir() (string, error) {
	configDir, err := GetConfigDir()
	if err != nil {
		return "", err
	}
	globalDir, err := getDefaultConfigDir()
	if err != nil {
		return "", err
	}
	if configDir == globalDir {
		return "", nil
	}
	return filepath.Join(configDir, ProvidersDirName), nil
}

// LoadCustomProviders loads all custom provider configs. It merges
// providers from the global home directory (~/.config/sprout/providers/)
// and the SPROUT_CONFIG-resolved directory, with the scoped directory
// winning on name conflicts — the project-scoped override, matching how
// the layered manager merges its providers dirs. Every consumer (the
// /provider listing via the manager, and the factory/creation path via
// this function) therefore resolves the same definition for a given name.
//
// Without the merge, a user running sprout from a project project folder with
// SPROUT_CONFIG overridden sees custom providers listed (via the
// layered manager) but receives a "not registered as a custom
// provider" error when trying to switch to one (via LoadCustomProviders,
// which would otherwise only see the SPROUT_CONFIG-resolved dir).
func LoadCustomProviders() (map[string]CustomProviderConfig, error) {
	merged, globalDir, err := loadCustomProviderFiles()
	if err != nil {
		return nil, err
	}

	// A provider may also be defined inline in the global config.json
	// (custom_providers). Sprout never writes that key itself — Save strips
	// it — but a seeded or hand-written config carries it, and a run whose
	// active config directory is elsewhere (an isolated project folder layer)
	// has no other way to see the definition: the provider files live under
	// the global dir, and the isolated config never holds the key. Lowest
	// priority, so a provider file still wins on a name conflict.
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

// loadCustomProviderFiles loads the custom providers that have files: the
// global home dir's, then the SPROUT_CONFIG-resolved dir's, which win on a
// name conflict. It also answers the global config dir.
func loadCustomProviderFiles() (map[string]CustomProviderConfig, string, error) {
	// Read from both the global home dir and the SPROUT_CONFIG-resolved
	// dir. Custom providers are always saved to the global dir; a file in
	// the scoped dir is a deliberate project-scoped override and wins.
	scopedDir, err := GetConfigDir()
	if err != nil {
		return nil, "", fmt.Errorf("get scoped config directory: %w", err)
	}
	scopedProvidersDir := filepath.Join(scopedDir, ProvidersDirName)
	globalDir, err := getDefaultConfigDir()
	if err != nil {
		return nil, "", fmt.Errorf("get default config directory: %w", err)
	}
	globalProvidersDir := filepath.Join(globalDir, ProvidersDirName)

	merged := make(map[string]CustomProviderConfig)

	// Global first (lowest priority). A partial read (some files skipped)
	// still contributes its valid providers — the error names what was
	// skipped, it does not void the rest.
	globalProviders, globalErr := LoadCustomProvidersFromDir(globalProvidersDir)
	if globalErr != nil {
		log.Printf("[config] warning: %v", globalErr)
	}
	for name, provider := range globalProviders {
		merged[name] = provider
	}

	// Then the scoped dir; same-named entries override (matching the
	// layered manager: the project layer wins on conflicts).
	scopedProviders, scopedErr := LoadCustomProvidersFromDir(scopedProvidersDir)
	if scopedErr != nil {
		log.Printf("[config] warning: %v", scopedErr)
	}
	for name, provider := range scopedProviders {
		merged[name] = provider
	}

	return merged, globalDir, nil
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

	// Also clean up any stale copy in the scoped dir (SPROUT_CONFIG-resolved).
	// Providers saved before this fix may still live there. A missing file
	// is expected and not an error.
	if scopedDir, scopedErr := getScopedProvidersDir(); scopedErr == nil {
		scopedFile := filepath.Join(scopedDir, normalized+".json")
		if err := os.Remove(scopedFile); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove scoped custom provider %s: %w", name, err)
		}
	}

	return nil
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

	url := strings.TrimSuffix(normalized.Endpoint, "/") + "/models"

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
