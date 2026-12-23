package tools

import (
	"strings"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
)

// configuredModelForProvider returns the model the user selected for the
// provider in config.json (provider_models) — the model the turn actually
// runs on.
func configuredModelForProvider(providerType api.ClientType) string {
	configManager, err := configuration.NewManagerSilent()
	if err != nil {
		return ""
	}
	cfg := configManager.GetConfig()
	if cfg == nil {
		return ""
	}
	return strings.TrimSpace(cfg.GetModelForProvider(string(providerType)))
}
