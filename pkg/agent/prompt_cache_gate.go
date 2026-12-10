package agent

import (
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	providers "github.com/sprout-foundry/sprout/pkg/agent_providers"
)

// supportsPromptCaching reports whether the client serves the prompt-prefix
// cache. Providers without cache support (local endpoints, the scripted test
// client, anything that cannot carry cache_control markers) must not be
// handed the whole-session continuation summary — its prefix would be
// reprocessed from scratch every pass.
func supportsPromptCaching(client api.ClientInterface) bool {
	if client == nil {
		return false
	}
	c, ok := client.(providers.PromptCacheCapable)
	return ok && c.SupportsPromptCaching()
}
