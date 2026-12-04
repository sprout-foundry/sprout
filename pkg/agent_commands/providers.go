package commands

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/agent"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	providers "github.com/sprout-foundry/sprout/pkg/agent_providers"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/console"
	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

// readInput reads a line of input from stdin without conflicting with other input systems
func readInput() string {
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}

// ProvidersCommand implements the /provider slash command
type ProvidersCommand struct {
	outputSink
}

// Name returns the command name
func (p *ProvidersCommand) Name() string {
	return "provider"
}

// SafeDuringSteer returns true - /provider is config for next turn only
func (p *ProvidersCommand) SafeDuringSteer() bool {
	return true
}

// Description returns the command description
func (p *ProvidersCommand) Description() string {
	return "Show current provider status and switch providers"
}

// Usage returns the detailed help text shown by `/help provider`.
func (p *ProvidersCommand) Usage() string {
	return strings.Join([]string{
		"/provider                Show current provider status and supported providers.",
		"/provider list           List available providers only.",
		"/provider select         Interactive provider picker.",
		"/provider <name>         Switch to <name> directly.",
		"/provider <name>:<model> Switch to <name> with an explicit model.",
		"",
		"Custom OpenAI-compatible endpoints:",
		"/provider add            Register a new endpoint (interactive wizard).",
		"/provider remove [name]  Remove a custom provider.",
		"/provider custom         List custom providers.",
		"",
		"Alias: /p",
		"",
		"Flags:",
		"  --json   Output the provider list as a JSON array",
	}, "\n")
}

// customSubcommandRunner is the seam through which /provider's
// add|remove|custom subcommands reach the `sprout custom` wizard. It is a
// package variable so tests can assert dispatch without spawning a real
// subprocess (the wizard blocks on stdin).
var customSubcommandRunner = runCustomSubcommand

// Execute runs the providers command
func (p *ProvidersCommand) Execute(args []string, chatAgent *agent.Agent) error {
	// SP-167: the custom-provider subcommands (add/remove/custom) delegate to
	// the `sprout custom` wizard and need no agent, so they are handled
	// before the config manager is touched. Dereferencing chatAgent up front
	// would panic for them when no agent is present.
	if len(args) > 0 {
		switch args[0] {
		case "add":
			return customSubcommandRunner("add", nil)
		case "remove", "rm", "delete":
			return customSubcommandRunner("remove", args[1:])
		case "custom":
			return customSubcommandRunner("list", nil)
		}
	}

	configManager := chatAgent.GetConfigManager()

	// If no arguments, show current status
	if len(args) == 0 {
		return p.showProviderStatus(configManager, chatAgent)
	}

	// Handle subcommands
	switch args[0] {
	case "list":
		return p.listProviders(configManager)
	case "select":
		return p.selectProvider(configManager, chatAgent)
	case "status":
		return p.showProviderStatus(configManager, chatAgent)
	default:
		// Try to set provider directly by name. The custom subcommands were
		// matched above, so `/provider add` cannot be mistaken for a request
		// to switch to a provider named "add".
		return p.setProvider(args[0], configManager, chatAgent)
	}
}

// Complete provides argument completions for /provider. Suggests
// subcommands and provider names from the configuration manager.
func (p *ProvidersCommand) Complete(args []string, chatAgent *agent.Agent) []string {
	if len(args) == 0 {
		// First argument: suggest subcommands plus available provider names.
		// Kept sorted: the completion contract requires sorted output, and
		// the early returns below bypass the final sort.
		basic := []string{"add", "custom", "list", "remove", "select", "status"}
		if chatAgent == nil {
			return basic
		}
		mgr := chatAgent.GetConfigManager()
		if mgr == nil {
			return basic
		}
		providers := mgr.GetAvailableProviders()
		all := make([]string, 0, len(basic)+len(providers))
		all = append(all, basic...)
		for _, p := range providers {
			all = append(all, string(p))
		}
		sort.Strings(all)
		return all
	}

	// Filter against both subcommands and provider names.
	prefix := strings.ToLower(args[len(args)-1])
	var matches []string

	// `remove` takes a custom provider name, not another subcommand — so it
	// is handled before the subcommand loop, which would otherwise match
	// every subcommand against an empty prefix.
	if args[0] == "remove" || args[0] == "rm" || args[0] == "delete" {
		var mgr *configuration.Manager
		if chatAgent != nil {
			mgr = chatAgent.GetConfigManager()
		}
		return customProviderNames(mgr, prefix)
	}

	// Check subcommands
	subcommands := []string{"add", "custom", "list", "remove", "select", "status"}
	for _, sub := range subcommands {
		if strings.HasPrefix(strings.ToLower(sub), prefix) {
			matches = append(matches, sub)
		}
	}

	// Check provider names (if agent available)
	if chatAgent != nil {
		mgr := chatAgent.GetConfigManager()
		if mgr != nil {
			providers := mgr.GetAvailableProviders()
			for _, p := range providers {
				id := string(p)
				if strings.HasPrefix(strings.ToLower(id), prefix) {
					matches = append(matches, id)
				}
			}
		}
	}

	sort.Strings(matches)
	return matches
}

// showProviderStatus displays current provider information
func (p *ProvidersCommand) showProviderStatus(configManager *configuration.Manager, chatAgent *agent.Agent) error {
	p.println()
	console.GlyphInfo.Fprintln(p.out(), "Provider Status:")

	// Show current active provider
	currentProvider := chatAgent.GetProviderType()
	currentModel := chatAgent.GetModel()
	console.GlyphSuccess.Fprintf(p.out(), "Active Provider: %s", getProviderDisplayName(currentProvider))
	console.GlyphInfo.Fprintf(p.out(), "Current Model: %s", currentModel)
	p.println()

	// Show all supported providers
	available := configManager.GetAvailableProviders()
	console.GlyphInfo.Fprintln(p.out(), "Supported Providers:")

	for _, provider := range available {
		displayName := getProviderDisplayName(provider)
		model := configManager.GetModelForProvider(provider)

		// Check if provider is ready to use
		isReady := p.isProviderReady(configManager, provider)

		statusGlyph := console.GlyphError
		statusText := "(API key required)"
		if isReady {
			statusGlyph = console.GlyphSuccess
			statusText = "(configured)"
			if provider == currentProvider {
				statusGlyph = console.GlyphAction
				statusText = "(active)"
			}
		}

		p.printf("%s**%s** %s\n", statusGlyph.Prefix(), displayName, statusText)
		p.printf("   Model: %s\n", model)
		p.println()
	}

	p.println("Usage:")
	p.println("  /provider                    - Show this status")
	p.println("  /provider list              - List available providers only")
	p.println("  /provider select            - Interactive provider selection")
	p.println("  /provider <provider_name>   - Switch to specific provider")
	p.println("  /provider add               - Register an OpenAI-compatible endpoint")

	return nil
}

// listProviders shows all supported providers
func (p *ProvidersCommand) listProviders(configManager *configuration.Manager) error {
	available := configManager.GetAvailableProviders()
	config := configManager.GetConfig()

	p.println()
	console.GlyphInfo.Fprintln(p.out(), "All Providers:")

	for i, provider := range available {
		name := getProviderDisplayName(provider)
		model := configManager.GetModelForProvider(provider)

		// Check if provider is ready
		isReady := p.isProviderReady(configManager, provider)

		status := console.GlyphError.Prefix() + "(API key required)"
		if isReady {
			status = console.GlyphSuccess.Prefix() + "(ready)"
		}

		// SP-161g: mark user-registered endpoints so it is clear which
		// entries came from /custom add and which ship built in.
		suffix := ""
		if config != nil && config.CustomProviders != nil {
			if _, isCustom := config.CustomProviders[string(provider)]; isCustom {
				suffix = " [custom]"
			}
		}

		p.printf("%d. **%s** %s - %s%s\n", i+1, name, status, model, suffix)
	}

	// SP-167: the user who needs this is exactly the one whose endpoint is
	// not in the list above, so always offer the way to add one.
	p.println()
	console.GlyphDim.Fprintf(p.out(), "Add an OpenAI-compatible endpoint: /provider add")

	return nil
}

// isProviderReady checks if a provider is ready to use (has API key if needed)
func (p *ProvidersCommand) isProviderReady(configManager *configuration.Manager, provider api.ClientType) bool {
	// Local provider that doesn't need API keys or cloud credentials.
	if provider == api.SproutLocalClientType {
		return true
	}

	// The platform's managed models are credentialed by the CLI's sign-in,
	// not a key (the check lives with the platform auth client).
	if provider == api.PlatformClientType {
		_, _, ok := platformauth.Load()
		return ok
	}

	// Built-in providers that are available without API keys
	if api.IsProviderAvailable(provider) {
		return true
	}

	// Check if this is a custom provider that doesn't require an API key
	config := configManager.GetConfig()
	if config.CustomProviders != nil {
		if customProvider, exists := config.CustomProviders[string(provider)]; exists && !customProvider.RequiresAPIKey {
			return true
		}
	}

	// For all other providers, check if they have an API key
	return configManager.HasAPIKey(provider)
}

// selectProvider drives the interactive provider picker. SP-057
// Phase 5 — replaces the prior "Interactive provider selection not
// available" stub with a SelectList over the configured providers.
// The Detail column shows credential readiness so the picker doubles
// as a configuration overview. Picking a provider that needs an API
// key chains into setProvider, which already handles the EnsureAPIKey
// prompt flow.
func (p *ProvidersCommand) selectProvider(configManager *configuration.Manager, chatAgent *agent.Agent) error {
	providers := configManager.GetAvailableProviders()
	if len(providers) == 0 {
		console.GlyphInfo.Fprintln(p.out(), "No providers configured.")
		return nil
	}

	current := chatAgent.GetProviderType()
	items := make([]console.SelectItem, 0, len(providers))
	for _, provider := range providers {
		isReady := p.isProviderReady(configManager, provider)
		var detail string
		switch {
		case provider == current:
			detail = "active"
		case !isReady:
			detail = "needs API key"
		default:
			detail = "ready"
		}
		items = append(items, console.SelectItem{
			Label:  getProviderDisplayName(provider),
			Detail: detail,
			Value:  string(provider),
		})
	}

	picker := console.NewSelectList(console.SelectListOptions{
		Title:    "Select provider",
		Items:    items,
		PageSize: 12,
	})
	chosen, ok, err := picker.Run(context.Background())
	if err != nil {
		return fmt.Errorf("provider picker: %w", err)
	}
	if !ok || chosen == "" {
		p.println("Provider selection cancelled.")
		return nil
	}
	return p.setProvider(chosen, configManager, chatAgent)
}

// customProviderNames returns the names of user-registered custom providers,
// optionally filtered by a lowercase prefix. It reads through the caller's
// config manager rather than re-loading from disk, so it sees exactly the
// config the command is operating on.
func customProviderNames(mgr *configuration.Manager, prefix string) []string {
	if mgr == nil {
		return nil
	}
	cfg := mgr.GetConfig()
	if cfg == nil {
		return nil
	}
	names := make([]string, 0, len(cfg.CustomProviders))
	for name := range cfg.CustomProviders {
		if prefix == "" || strings.HasPrefix(strings.ToLower(name), prefix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// providerDropdownItem implements agent.DropdownItem for providers
type providerDropdownItem struct {
	provider    api.ClientType
	displayName string
	available   bool
}

func (p *providerDropdownItem) Display() string    { return p.displayName }
func (p *providerDropdownItem) SearchText() string { return p.displayName }
func (p *providerDropdownItem) Value() interface{} { return p.provider }

// setProvider sets a specific provider by name, optionally with a model
// specified via the "provider:model" syntax.
func (p *ProvidersCommand) setProvider(providerArg string, configManager *configuration.Manager, chatAgent *agent.Agent) error {
	// Support "provider:model" syntax to explicitly specify a model
	providerName := providerArg
	var explicitModel string
	if idx := strings.Index(providerArg, ":"); idx > 0 {
		providerName = providerArg[:idx]
		explicitModel = providerArg[idx+1:]
	}

	// Convert name to provider type using the config manager to handle custom providers
	provider, err := configManager.MapStringToClientType(strings.ToLower(providerName))
	if err != nil {
		// Get list of available providers for better error message
		available := configManager.GetAvailableProviders()
		var names []string
		for _, p := range available {
			names = append(names, string(p))
		}
		// SP-161g: the usual cause of an unknown provider is a custom
		// OpenAI-compatible endpoint the user has not registered yet.
		// Point at the command that does it instead of leaving them to
		// guess. SP-167 made /provider the primary entry point.
		// No trailing period: ST1005 (staticcheck) rejects error strings
		// ending in punctuation.
		return fmt.Errorf("unknown provider '%s'. Available: %s\nTo add an OpenAI-compatible endpoint, use /provider add",
			providerName, strings.Join(names, ", "))
	}

	// Platform requires a sign-in: failing early here keeps the switch
	// from landing on a provider that cannot be created.
	if provider == api.PlatformClientType {
		if _, _, ok := platformauth.Load(); !ok {
			return fmt.Errorf("not signed in: run `sprout login` to use the platform's managed models")
		}
	}

	// If an explicit model was provided, persist it before switching so
	// SetProviderPersisted picks it up from the config.
	if explicitModel != "" {
		if err := configManager.SetModelForProvider(provider, explicitModel); err != nil {
			return fmt.Errorf("failed to set model for %s: %w", providerName, err)
		}
	}

	// Check if provider needs API key but doesn't have one
	if !p.isProviderReady(configManager, provider) {
		// Check if this is a custom provider that doesn't require an API key
		config := configManager.GetConfig()
		if config.CustomProviders != nil {
			if customProvider, exists := config.CustomProviders[string(provider)]; exists && !customProvider.RequiresAPIKey {
				// Custom provider doesn't require API key, skip the prompt
			} else {
				// Try to ensure API key
				err = configManager.EnsureAPIKey(provider)
				if err != nil {
					return fmt.Errorf("failed to configure %s: %w", getProviderDisplayName(provider), err)
				}
			}
		} else {
			// Try to ensure API key for non-custom providers
			err = configManager.EnsureAPIKey(provider)
			if err != nil {
				return fmt.Errorf("failed to configure %s: %w", getProviderDisplayName(provider), err)
			}
		}
	}

	// Switch to the provider
	console.GlyphDim.Fprintf(p.out(), "Switching to %s...", getProviderDisplayName(provider))

	// Switch the agent to the new provider (persisted for CLI use)
	err = chatAgent.SetProviderPersisted(provider)
	if err != nil {
		return fmt.Errorf("failed to switch to provider %s: %w", getProviderDisplayName(provider), err)
	}

	// Get the model that was set
	model := chatAgent.GetModel()

	console.GlyphSuccess.Fprintf(p.out(), "Provider switched to: %s", getProviderDisplayName(provider))
	console.GlyphInfo.Fprintf(p.out(), "Using model: %s", model)

	// For local providers, proactively start the LLM server so the first
	// chat request doesn't hit a connection-refused error.
	if provider == api.SproutLocalClientType {
		console.GlyphDim.Fprintln(p.out(), "Starting local model server...")
		if err := chatAgent.EnsureLocalServer(); err != nil {
			console.GlyphWarning.Fprintf(p.out(), "Could not start local model server: %v", err)
			console.GlyphInfo.Fprintln(p.out(), "The server will start automatically on your first request.")
		} else {
			console.GlyphSuccess.Fprintln(p.out(), "Local model server ready.")
		}
	}

	if note := chatAgent.ConsumePendingStrictSwitchNotice(); note != "" {
		p.println()
		console.GlyphInfo.Fprintln(p.out(), note)
	}

	return nil
}

// getProviderDisplayName returns a user-friendly name for the provider
func getProviderDisplayName(provider api.ClientType) string {
	switch provider {
	case api.OpenAIClientType:
		return "OpenAI"
	case api.ZAIClientType:
		return "Z.AI"
	case api.ZAICodingClientType:
		return "GLM Coding Plan"
	case api.DeepInfraClientType:
		return "DeepInfra"
	case api.DeepSeekClientType:
		return "DeepSeek"
	case api.OpenRouterClientType:
		return "OpenRouter"
	case api.OllamaClientType:
		return "Ollama"
	case api.OllamaLocalClientType:
		return "Ollama Local"
	case api.OllamaCloudClientType:
		return "Ollama Cloud"
	case api.LMStudioClientType:
		return "LM Studio"
	case api.TestClientType:
		return "Test (CI/Mock)"
	default:
		// Known generated providers get their display name from the provider
		// registry, which has "Local (Offline)" for sprout-local and others.
		if displayName, ok := providerDisplayNameFromRegistry(provider); ok {
			return displayName
		}
		return string(provider)
	}
}

// providerDisplayNameFromRegistry looks up a provider's display name from
// the agent_providers package's generated display-name map.
func providerDisplayNameFromRegistry(provider api.ClientType) (string, bool) {
	names := providers.ProviderDisplayNames()
	name, ok := names[string(provider)]
	return name, ok
}
