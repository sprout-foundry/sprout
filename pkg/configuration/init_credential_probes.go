package configuration

import (
	"os"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

// hasStoredProviderAuth reports whether any key-requiring provider holds a
// credential in the encrypted file store or the OS keyring — never the
// environment. The platform default must not shadow that.
func hasStoredProviderAuth() bool {
	for _, name := range KnownProviderNames() {
		metadata, err := GetProviderAuthMetadata(name)
		if err != nil || !metadata.RequiresAPIKey {
			continue
		}
		// Non-rotating presence check — ResolveProvider would advance the
		// key-pool rotation as a side effect of a read-only probe.
		value, _, err := credentials.GetFromActiveBackend(name)
		if err != nil {
			continue
		}
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// hasPlaintextCredential reports whether the populated apiKeys map (legacy
// env/blob injection) already holds a key for any key-requiring provider —
// the same explicitness as a stored key.
func hasPlaintextCredential(apiKeys *APIKeys) bool {
	if apiKeys == nil {
		return false
	}
	for _, name := range KnownProviderNames() {
		metadata, err := GetProviderAuthMetadata(name)
		if err != nil || !metadata.RequiresAPIKey {
			continue
		}
		if strings.TrimSpace(apiKeys.GetAPIKey(name)) != "" {
			return true
		}
	}
	return false
}

func hasPlaintextKey(apiKeys *APIKeys, provider string) bool {
	return apiKeys != nil && strings.TrimSpace(apiKeys.GetAPIKey(provider)) != ""
}

// providersWithEnvCredentials lists providers whose API key arrives via an
// environment variable — those are explicit user choices and take priority
// over the sign-in default.
func providersWithEnvCredentials() []string {
	found := []string{}
	for _, name := range KnownProviderNames() {
		metadata, err := GetProviderAuthMetadata(name)
		if err != nil {
			continue
		}
		if metadata.RequiresAPIKey && metadata.EnvVar != "" && os.Getenv(metadata.EnvVar) != "" {
			found = append(found, name)
		}
	}
	return found
}
