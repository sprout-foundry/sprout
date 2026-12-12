package configuration

// global_promote.go — mirrors a deliberate provider switch up into the global
// config layer so the machine-wide default always holds the latest provider
// known to work. A repo's project layer still overrides global on read; this
// only changes what a *fresh* repo starts with.

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// promoteLastUsedToGlobal writes provider and (optionally) the provider's
// model into <globalDir>/config.json. It is a read-modify-write of exactly
// those keys on the raw JSON — never a whole-Config marshal, which would
// persist the merged (global+project) view and copy project-only settings
// into the user layer.
//
// model may be empty; the provider's existing model entry in the global file
// is then left untouched. Skips the "test" sentinel provider (same rule as
// sanitizeTestProvider). Errors are returned for the caller to log as a
// warning; a failed promotion never invalidates the local save.
func promoteLastUsedToGlobal(globalDir, provider, model string) error {
	// filepath.Clean("") would yield "." (the CWD) — reject emptiness first.
	if strings.TrimSpace(globalDir) == "" {
		return nil
	}
	globalDir = filepath.Clean(strings.TrimSpace(globalDir))
	provider = providerSanitizeForPromotion(provider)
	if provider == "" {
		return nil
	}

	if err := os.MkdirAll(globalDir, 0700); err != nil {
		return fmt.Errorf("create global config dir %q: %w", globalDir, err)
	}
	configPath := filepath.Join(globalDir, ConfigFileName)

	// Raw-map read-modify-write: preserve every other key and its order.
	raw := map[string]json.RawMessage{}
	if data, err := os.ReadFile(configPath); err == nil {
		if err := json.Unmarshal(data, &raw); err != nil {
			return fmt.Errorf("parse global config %q: %w", configPath, err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read global config %q: %w", configPath, err)
	}

	raw["last_used_provider"], _ = json.Marshal(provider)
	if model != "" {
		models := map[string]string{}
		if existing, ok := raw["provider_models"]; ok {
			_ = json.Unmarshal(existing, &models)
			if models == nil {
				models = map[string]string{}
			}
		}
		models[provider] = model
		raw["provider_models"], _ = json.Marshal(models)
	}

	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal global config: %w", err)
	}
	if err := writeFileAtomic(configPath, data, 0600); err != nil {
		return fmt.Errorf("write global config %q: %w", configPath, err)
	}
	return nil
}

// providerSanitizeForPromotion returns "" for providers that must never be
// promoted to the global default, else the trimmed provider name.
func providerSanitizeForPromotion(provider string) string {
	provider = strings.TrimSpace(provider)
	if provider == string(api.TestClientType) {
		return ""
	}
	return provider
}

// promoteProviderChoice promotes provider/model into the global layer when
// the ambient save path differs from the global config path — i.e. the choice
// was saved somewhere project-scoped, and the global default should follow.
// On failure it logs a warning; the ambient save has already succeeded and
// stands.
func promoteProviderChoice(provider, model string) {
	provider = providerSanitizeForPromotion(provider)
	if provider == "" {
		return
	}

	globalDir, err := GlobalConfigDir()
	if err != nil {
		log.Printf("[config] warning: cannot resolve global config dir for provider promotion: %v", err)
		return
	}
	ambientPath, ambientErr := GetConfigPath()
	if ambientErr == nil && sameFilePath(ambientPath, filepath.Join(globalDir, ConfigFileName)) {
		// The ambient save path IS the global config — nothing to mirror up.
		return
	}

	if err := promoteLastUsedToGlobal(globalDir, provider, model); err != nil {
		log.Printf("[config] warning: failed to promote provider %q to global config: %v", provider, err)
	}
}

// sameFilePath reports whether two paths refer to the same file, tolerating
// symlinks and relative segments.
func sameFilePath(a, b string) bool {
	if a == b {
		return true
	}
	ea, aErr := filepath.EvalSymlinks(a)
	eb, bErr := filepath.EvalSymlinks(b)
	if aErr != nil || bErr != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ea == eb
}
