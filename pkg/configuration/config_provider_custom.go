package configuration

import (
	"github.com/sprout-foundry/sprout/pkg/agent_providers"
)

// LanguageServerOverride allows users to customize or add language server
// configurations beyond the built-in defaults. When a matching ID exists
// in the default set, this override replaces it entirely. New IDs are
// appended to the merged list.
type LanguageServerOverride struct {
	ID          string   `json:"id" yaml:"id"`                                         // Unique server ID (e.g. "go", "typescript")
	Binary      string   `json:"binary" yaml:"binary"`                                 // Path to the binary (e.g. "gopls", "typescript-language-server")
	Args        []string `json:"args,omitempty" yaml:"args,omitempty"`                 // Command-line arguments (e.g. ["--stdio"])
	LanguageIDs []string `json:"language_ids,omitempty" yaml:"language_ids,omitempty"` // Language IDs this server handles (e.g. ["go"])
	InstallHint string   `json:"install_hint,omitempty" yaml:"install_hint,omitempty"` // Installation instructions
}

// SamplingOverride carries per-model sampling parameters in a custom provider
// config. It mirrors the per-model sampling shape of the provider config
// (temperature, top_p, and free-form extra request parameters); unknown
// parameter keys pass straight through to the request body.
type SamplingOverride struct {
	Temperature *float64               `json:"temperature,omitempty"`
	TopP        *float64               `json:"top_p,omitempty"`
	Parameters  map[string]interface{} `json:"parameters,omitempty"`
}

// CustomProviderConfig represents a custom model provider configuration
type CustomProviderConfig struct {
	Name                   string                      `json:"name"`
	Endpoint               string                      `json:"endpoint"`
	ModelName              string                      `json:"model_name"`
	ContextSize            int                         `json:"context_size"`                  // Default context size for provider
	ModelContextSizes      map[string]int              `json:"model_context_sizes,omitempty"` // Per-model context sizes (e.g., "my-model": 131072)
	ModelSampling          map[string]SamplingOverride `json:"model_sampling,omitempty"`      // Per-model sampling overrides (temperature, top_p, extra parameters)
	ReasoningEffort        string                      `json:"reasoning_effort,omitempty"`    // Optional provider-specific reasoning effort override
	Temperature            *float64                    `json:"temperature,omitempty"`         // Optional default temperature
	TopP                   *float64                    `json:"top_p,omitempty"`               // Optional default top_p
	Parameters             map[string]interface{}      `json:"parameters,omitempty"`          // Optional provider-specific default parameters
	RequiresAPIKey         bool                        `json:"requires_api_key"`
	ToolCalls              []string                    `json:"tool_calls,omitempty"`               // Optional explicit tool allowlist; when set, only these tools are exposed. An entry ending in "*" admits a prefix ("mcp_*": every MCP tool)
	EnvVar                 string                      `json:"env_var,omitempty"`                  // Environment variable name for API key
	ChunkTimeoutMs         int                         `json:"chunk_timeout_ms,omitempty"`         // Whole non-streaming request timeout in milliseconds; the idle deadline when idle_chunk_timeout_ms is unset
	FirstChunkTimeoutMs    int                         `json:"first_chunk_timeout_ms,omitempty"`   // Deadline for the response headers and first streamed chunk
	IdleChunkTimeoutMs     int                         `json:"idle_chunk_timeout_ms,omitempty"`    // Deadline between chunks after the first
	IncludeUsage           *bool                       `json:"include_usage,omitempty"`            // Request usage stats in streaming responses (stream_options.include_usage); on unless false
	Conversion             providers.MessageConversion `json:"message_conversion,omitempty"`       // Message conversion configuration
	SupportsVision         *bool                       `json:"supports_vision,omitempty"`          // Tri-state: nil assumes vision, false opts out
	VisionModel            string                      `json:"vision_model,omitempty"`             // Vision-capable model for this provider
	VisionFallbackProvider string                      `json:"vision_fallback_provider,omitempty"` // Optional fallback provider for vision
	VisionFallbackModel    string                      `json:"vision_fallback_model,omitempty"`    // Optional fallback model for vision provider
	BillingType            string                      `json:"billing_type,omitempty"`             // Billing model: pay_per_token (default), subscription, free
	// DisableModelDiscovery takes the model's metadata from this config
	// alone (model_name, context_size, supports_vision): the provider never
	// lists /models, probes the backend or asks the model registry.
	DisableModelDiscovery bool `json:"disable_model_discovery,omitempty"`
	// SendChatID adds the chat's id to each request body as chat_id, for a
	// gateway that bills per conversation.
	SendChatID bool `json:"send_chat_id,omitempty"`
}
