package providers

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

const (
	BillingPayPerToken  = "pay_per_token" // default — real USD per token
	BillingSubscription = "subscription"  // flat-rate, quota/rate-limited
	BillingFree         = "free"          // self-hosted, zero marginal cost
	// BillingPlatform marks the sprout CLI's platform-managed provider: the
	// platform serves the model and meters credits, so the client never
	// estimates a dollar cost or applies a USD budget.
	BillingPlatform = "platform"
)

// ProviderConfig defines the configuration for a generic provider
type ProviderConfig struct {
	Name        string `json:"name"`
	BillingType string `json:"billing_type,omitempty"`
	// DisplayName is the user-facing label (e.g. "GLM Coding Plan").
	// Carried in the JSON config so onboarding menus, the env-var
	// credential sweep, and the model picker can label remote-only
	// providers (published to GitHub Pages but not embedded) without
	// a binary rebuild. Optional — callers should fall back to the
	// static knownProviderDisplayNames map and then the raw Name.
	DisplayName string            `json:"display_name,omitempty"`
	Endpoint    string            `json:"endpoint"`
	Auth        AuthConfig        `json:"auth"`
	Headers     map[string]string `json:"headers"`
	Defaults    RequestDefaults   `json:"defaults"`
	Conversion  MessageConversion `json:"message_conversion"`
	Streaming   StreamingConfig   `json:"streaming"`
	// Backend identifies the serving backend type. When set to "auto"
	// (default), the provider probes the endpoint to detect the backend.
	// Explicit values ("openai", "vllm", "llamacpp") skip detection.
	Backend string      `json:"backend,omitempty"`
	Models  ModelConfig `json:"models"`
	Retry   RetryConfig `json:"retry"`
	Cost    CostConfig  `json:"cost"`
	// SendChatID adds the chat's id to each request body as chat_id.
	SendChatID bool `json:"send_chat_id,omitempty"`
}

// AuthConfig defines authentication configuration
type AuthConfig struct {
	Type   string `json:"type"`    // "bearer", "api_key", "basic", "oauth"
	EnvVar string `json:"env_var"` // Environment variable containing the auth token
	Key    string `json:"-"`       // Runtime-only API key; injected at startup, never persisted
}

// RequestDefaults defines default request parameters
type RequestDefaults struct {
	Model       string                 `json:"model"`
	Temperature *float64               `json:"temperature"`
	MaxTokens   *int                   `json:"max_tokens"`
	TopP        *float64               `json:"top_p"`
	Parameters  map[string]interface{} `json:"parameters,omitempty"` // Provider-specific parameters
}

// MessageConversion defines how messages should be converted
type MessageConversion struct {
	IncludeToolCallID     bool   `json:"include_tool_call_id"`
	ConvertToolRoleToUser bool   `json:"convert_tool_role_to_user"`
	ReasoningContentField string `json:"reasoning_content_field"`
	// PreserveReasoningDetails replays the structured reasoning_details array
	// (OpenRouter unified reasoning blocks — encrypted/signed/summary) on
	// assistant history messages verbatim. Required for preserved thinking on
	// models whose reasoning cannot round-trip as a plain string (Anthropic).
	// Takes precedence over ReasoningContentField string replay when both exist.
	PreserveReasoningDetails bool `json:"preserve_reasoning_details,omitempty"`
	// UnifiedReasoningParam emits the unified top-level `reasoning` object
	// ({"effort": ...}) instead of provider-native thinking knobs. This is
	// OpenRouter's canonical control surface and the only way to steer
	// reasoning effort on Anthropic models through it.
	UnifiedReasoningParam bool `json:"unified_reasoning_param,omitempty"`
	// ReasoningEffortParam is the provider-native request field that carries a
	// reasoning effort level (e.g. "reasoning_effort", "thinking_budget"). It
	// is the per-provider (host) knob for steering thinking depth on
	// reasoning-capable models — the same model family can take a different
	// knob on different hosts (DeepInfra's `reasoning_effort` vs a vendor
	// API's `thinking`). When set, applyReasoningEffort emits the effort (or
	// the family's default depth) into this field for a reasoning-capable
	// model. When empty, the provider exposes no effort knob and reasoning
	// depth is whatever the model defaults to (always-thinking families) or
	// is steered via the unified object (OpenRouter).
	ReasoningEffortParam string `json:"reasoning_effort_param,omitempty"`
	// ChatTemplateKwargs are merged into the per-request
	// chat_template_kwargs object for template-driven local servers
	// (vLLM, llama.cpp, LM Studio). Only emitted for localhost endpoints —
	// hosted APIs reject unknown request fields.
	ChatTemplateKwargs       map[string]interface{} `json:"chat_template_kwargs,omitempty"`
	ArgumentsAsJSON          bool                   `json:"arguments_as_json"`
	SkipToolExecutionSummary bool                   `json:"skip_tool_execution_summary"` // For providers with strict role alternation
	ForceToolCallType        string                 `json:"force_tool_call_type"`        // Force tool call type to specific value (e.g., "function" for Mistral)
	// NeutralizeSpecialTokens replaces special-token literals (<|im_end|> etc.)
	// in message content with inert look-alikes before sending. Opt-in: enable
	// only for providers whose tokenizer treats those byte sequences as control
	// tokens (Qwen-family via vLLM, Llama). Trade-off: the model reads a
	// visually-near-identical but byte-different string, so sessions that must
	// round-trip the exact literal (e.g. writing tokenizer code) should not
	// enable it. Tool-call arguments are never touched (work product).
	NeutralizeSpecialTokens bool `json:"neutralize_special_tokens,omitempty"`
	// CacheControl enables provider prompt-prefix caching (Anthropic-style
	// cache_control: {type: "ephemeral"} markers). When true, cache breakpoints
	// are injected at three locations:
	//   1. The system message (static prefix)
	//   2. The last tool definition (static tool schema)
	//   3. The last conversation message (growing conversation prefix — highest impact)
	// Anthropic allows up to 4 breakpoints; we use 3, leaving headroom for future use.
	CacheControl bool `json:"cache_control,omitempty"`
	// FillMissingArrayItems walks every tool schema in the outgoing request
	// and fills any array-typed property that lacks an "items" key with a
	// permissive fallback ({"type": ArrayItemsFallback}). Opt-in per provider.
	// Required for Google Gemini 3.x strict function-calling validation, which
	// rejects the entire request (HTTP 400, e.g. via OpenRouter) when any
	// array property has no "items" — Gemini 2.5 tolerated them. Defense in
	// depth: native tool definitions already declare items, but the seed
	// registry's wire schema (and any third-party/MCP tool) may not, so the
	// shim guarantees a valid items on the wire for strict validators.
	FillMissingArrayItems bool `json:"fill_missing_array_items,omitempty"`
	// ArrayItemsFallback is the JSON-schema type used for the permissive items
	// fallback when filling missing array items. "object" (default, most
	// permissive) or "string". Only read when FillMissingArrayItems is true.
	ArrayItemsFallback string `json:"array_items_fallback,omitempty"`
}

// StreamingConfig defines streaming behavior
type StreamingConfig struct {
	Format string `json:"format"` // "sse", "json_lines", "raw"
	// ChunkTimeoutMs overrides the streaming HTTP client timeout and the
	// inter-chunk idle deadline (legacy single knob; default 900s/120s).
	ChunkTimeoutMs int `json:"chunk_timeout_ms"`
	// FirstChunkTimeoutMs overrides the deadline for the FIRST chunk of a
	// stream (default 10m). Slow or locally-hosted models routinely spend
	// several minutes in prompt prefill before emitting the first token —
	// the inter-chunk deadline must not apply to that window or every
	// attempt is killed and retried in an invisible loop.
	FirstChunkTimeoutMs int `json:"first_chunk_timeout_ms"`
	// IdleChunkTimeoutMs overrides only the inter-chunk idle deadline after
	// the first chunk (default 120s). Takes precedence over ChunkTimeoutMs;
	// unlike ChunkTimeoutMs it does NOT shorten the HTTP client timeout,
	// which would kill legitimately long streams.
	IdleChunkTimeoutMs int    `json:"idle_chunk_timeout_ms"`
	DoneMarker         string `json:"done_marker"`
	// IncludeUsage controls stream_options: {"include_usage": true} on
	// streaming requests. Strict-OpenAI backends (vLLM, SGLang, llama.cpp
	// server, OpenAI) omit the usage block from the SSE stream unless the
	// client asks for it, so token/cost/cache tracking would read zero. On
	// when unset; false opts a provider out. A server that rejects the field
	// is retried without it once and not asked again (WantsUsage).
	IncludeUsage *bool `json:"include_usage,omitempty"`
}

// WantsUsage reports whether streaming requests ask for the usage block:
// unless the config turns it off.
func (s StreamingConfig) WantsUsage() bool {
	return s.IncludeUsage == nil || *s.IncludeUsage
}

// PatternOverride defines context limit overrides for model patterns
type PatternOverride struct {
	Pattern      string `json:"pattern"`
	ContextLimit int    `json:"context_limit"`
}

// VisionLimitsSpec holds optional per-model vision limits on a model_info
// entry (SP-140 Phase 1). Every field is optional: a zero value means
// "unspecified" and falls through to the provider's capability table, then
// to the package defaults. Most models need no entry at all.
type VisionLimitsSpec struct {
	MaxImageBytes     int `json:"max_image_bytes,omitempty"`
	MaxImageCount     int `json:"max_image_count,omitempty"`
	MaxImageDimension int `json:"max_dimension,omitempty"`
}

// SamplingParams holds optional per-model sampling overrides. Every field is
// a pointer so "not configured" is distinguishable from an explicit zero
// (temperature 0 is a meaningful value). Parameters carries free-form
// request fields (e.g. frequency_penalty, presence_penalty) that are copied
// onto the request body verbatim — unknown keys are passed through, never
// rejected, because new provider knobs appear faster than this schema
// changes.
type SamplingParams struct {
	Temperature *float64               `json:"temperature,omitempty"`
	TopP        *float64               `json:"top_p,omitempty"`
	Parameters  map[string]interface{} `json:"parameters,omitempty"`
}

// ReasoningSpec is the per-model reasoning control surface (rel.1). It tells
// the provider which host-native knob carries the thinking effort, the
// recommended default depth for agentic use, and whether the model always
// thinks (no knob). The same model family can take a different knob on
// different hosts, so this lives on the per-model (provider × family)
// entry, not in one global value.
type ReasoningSpec struct {
	// Param is the request field that carries the effort level for this
	// model on this host (e.g. "reasoning_effort", "thinking_budget").
	// Empty means the model has no effort knob — it either always thinks or
	// is steered via a unified object.
	Param string `json:"param,omitempty"`
	// DefaultEffort is the recommended depth for agentic/tool use when no
	// effort is configured. "medium" is the fallback when unset (per the
	// catalog-freshness lane, catalogued families should carry the vendor's
	// recommended depth here).
	DefaultEffort string `json:"default_effort,omitempty"`
	// AlwaysThinking marks models that always produce reasoning (e.g.
	// DeepSeek-R1, QwQ). They have no effort knob and cannot be turned off.
	AlwaysThinking bool `json:"always_thinking,omitempty"`
	// Levels are the effort levels the model accepts, when it accepts only
	// some: a configured effort outside them gets DefaultEffort instead, since
	// the model would refuse the request. Empty accepts any level.
	Levels []string `json:"levels,omitempty"`
}

// ModelInfo represents information about a model (simplified version for config)
type ModelInfo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name,omitempty"`
	Description   string   `json:"description,omitempty"`
	ContextLength int      `json:"context_length"`
	Tags          []string `json:"tags,omitempty"`
	// Per-model vision limits (SP-140 Phase 1): override the provider's
	// capability table for this model only. Optional.
	VisionLimits *VisionLimitsSpec `json:"vision_limits,omitempty"`
	// Sampling holds per-model request-parameter overrides (temperature,
	// top_p, and free-form extra parameters). When set, these win over the
	// provider-level defaults for this model. Optional.
	Sampling *SamplingParams `json:"sampling,omitempty"`
	// Reasoning holds the per-model reasoning control surface (rel.1): the
	// host-native effort knob, the recommended default depth for agentic use,
	// and whether the model always thinks. Optional.
	Reasoning *ReasoningSpec `json:"reasoning,omitempty"`
	// Pricing (USD per million tokens) — optional, used by enrich_registry
	// to estimate probe cost for models sourced from embedded configs.
	InputCost  float64 `json:"input_cost,omitempty"`
	OutputCost float64 `json:"output_cost,omitempty"`
	CachedCost float64 `json:"cached_input_cost,omitempty"`
}

// ModelConfig defines model-related configuration
type ModelConfig struct {
	DefaultContextLimit        int `json:"default_context_limit"`
	DefaultMaxCompletionTokens int `json:"default_max_completion_tokens,omitempty"`
	// DefaultModelPatterns defines preference patterns for auto-selecting a default model.
	// Patterns are tried in order; the first model whose ID contains all substrings in a pattern wins.
	// Example: []string{"deepseek.*instruct", "deepseek", "llama"}
	DefaultModelPatterns       []string          `json:"default_model_patterns,omitempty"`
	ModelOverrides             map[string]int    `json:"model_overrides"`
	MaxCompletionOverrides     map[string]int    `json:"max_completion_overrides,omitempty"`
	PatternOverrides           []PatternOverride `json:"pattern_overrides"`
	CompletionPatternOverrides []PatternOverride `json:"completion_pattern_overrides,omitempty"`
	// Config-based model definitions (fallback when endpoint fetch fails or lacks details)
	ModelInfo []ModelInfo `json:"model_info,omitempty"`
	// DisableDiscovery makes the configuration the only source of model
	// metadata: no /models listing, no backend probes, no model-registry
	// lookup. For an endpoint whose host states the model (its id and
	// context window) and serves nothing else, so a turn goes straight to
	// the chat request.
	DisableDiscovery bool `json:"disable_discovery,omitempty"`
	// Legacy fields for backward compatibility
	ContextLimit int `json:"context_limit,omitempty"`
	// SupportsVision is tri-state: nil (absent) means vision is assumed
	// available, true is an explicit yes, false is an explicit opt-out.
	// Almost every current model is multimodal, so the default is "yes" and
	// a provider must say otherwise. Only a provider whose transport cannot
	// carry image parts at all (a text-only engine) should set false.
	SupportsVision  *bool    `json:"supports_vision,omitempty"`
	VisionModel     string   `json:"vision_model"`
	DefaultModel    string   `json:"default_model"`
	AvailableModels []string `json:"available_models"`
}

// SeesImages reports whether this model table permits image input, applying
// the tri-state default: only an explicit false withholds vision.
func (m ModelConfig) SeesImages() bool {
	return m.SupportsVision == nil || *m.SupportsVision
}

// RetryConfig defines retry behavior
type RetryConfig struct {
	MaxAttempts       int      `json:"max_attempts"`
	BaseDelayMs       int      `json:"base_delay_ms"`
	BackoffMultiplier float64  `json:"backoff_multiplier"`
	MaxDelayMs        int      `json:"max_delay_ms"`
	RetryableErrors   []string `json:"retryable_errors"`
}

// CostConfig defines cost tracking configuration
type CostConfig struct {
	InputTokenCost  float64 `json:"input_token_cost"`
	OutputTokenCost float64 `json:"output_token_cost"`
	Currency        string  `json:"currency"`
}

// ProviderRegistry holds all provider configurations
type ProviderRegistry struct {
	DefaultProvider  string                    `json:"default_provider"`
	EnabledProviders []string                  `json:"enabled_providers"`
	ProviderConfigs  map[string]ProviderConfig `json:"provider_configs"`
}

// LoadProviderConfig loads a provider configuration from a JSON file
func LoadProviderConfig(configPath string) (*ProviderConfig, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, agenterrors.NewConfig(fmt.Sprintf("failed to read provider config file %s", configPath), err)
	}

	var config ProviderConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, agenterrors.NewConfig(fmt.Sprintf("failed to parse provider config file %s", configPath), err)
	}

	return &config, nil
}

// LoadProviderRegistry loads the provider registry from a JSON file
func LoadProviderRegistry(registryPath string) (*ProviderRegistry, error) {
	data, err := os.ReadFile(registryPath)
	if err != nil {
		return nil, agenterrors.NewConfig(fmt.Sprintf("failed to read provider registry file %s", registryPath), err)
	}

	var registry ProviderRegistry
	if err := json.Unmarshal(data, &registry); err != nil {
		return nil, agenterrors.NewConfig(fmt.Sprintf("failed to parse provider registry file %s", registryPath), err)
	}

	return &registry, nil
}

// GetAuthToken retrieves the authentication token based on the auth configuration.
//
// For "bearer" and "api_key" auth types, token resolution follows this precedence:
//  1. Auth.Key — runtime-resolved key injected by the provider factory via the
//     unified credential path (credentials.ResolveProvider). This is the primary
//     source because it checks env vars, keyring, and the encrypted file store.
//  2. Auth.EnvVar — direct os.Getenv lookup as a fallback (only used when the
//     factory did not pre-resolve credentials, e.g., in unit tests).
//
// Auth.Key is runtime-only and must never be persisted to disk.
func (c *ProviderConfig) GetAuthToken() (string, error) {
	switch c.Auth.Type {
	case "none":
		// No authentication required
		return "", nil
	case "bearer", "api_key":
		// Priority 1: Runtime-resolved key (injected by factory via unified credential path)
		if c.Auth.Key != "" {
			return c.Auth.Key, nil
		}
		// Priority 2: Direct env var lookup (fallback for non-factory paths)
		if c.Auth.EnvVar != "" {
			token := os.Getenv(c.Auth.EnvVar)
			if token == "" {
				return "", agenterrors.NewValidation(fmt.Sprintf("environment variable %s is not set", c.Auth.EnvVar), nil)
			}
			return token, nil
		}
		return "", errors.New("no authentication token configured")
	case "basic":
		// For basic auth, we'd need username/password - not implemented yet
		return "", errors.New("basic authentication not yet implemented")
	case "oauth":
		// OAuth would need flow implementation - not implemented yet
		return "", errors.New("OAuth authentication not yet implemented")
	default:
		return "", agenterrors.NewValidation(fmt.Sprintf("unsupported authentication type: %s", c.Auth.Type), nil)
	}
}

// BillingTypeResolved returns the effective billing model for this provider.
// Explicit config value takes priority; otherwise heuristics apply:
//   - localhost / 127.0.0.1 endpoints → free
//   - zai-coding → subscription
//   - everything else → pay_per_token (default)
func (c *ProviderConfig) BillingTypeResolved() string {
	if c.BillingType != "" {
		return c.BillingType
	}
	endpoint := strings.ToLower(c.Endpoint)
	if strings.Contains(endpoint, "127.0.0.1") || strings.Contains(endpoint, "localhost") {
		return BillingFree
	}
	if c.Name == "zai-coding" {
		return BillingSubscription
	}
	return BillingPayPerToken
}

// BackendResolved returns the effective backend type, defaulting to "auto".
func (c *ProviderConfig) BackendResolved() BackendType {
	if c.Backend == "" {
		return BackendAuto
	}
	return BackendType(c.Backend)
}

// Validate validates the provider configuration
func (c *ProviderConfig) Validate() error {
	if c.Name == "" {
		return errors.New("provider name is required")
	}
	if c.Endpoint == "" {
		return errors.New("provider endpoint is required")
	}
	if c.Auth.Type == "" {
		return errors.New("authentication type is required")
	}
	// Validate model configuration
	if err := c.validateModelConfig(); err != nil {
		return fmt.Errorf("invalid model configuration: %w", err)
	}

	return nil
}

// validateModelConfig validates the model configuration
func (c *ProviderConfig) validateModelConfig() error {
	// When a backend is explicitly configured (including "auto"), the context
	// limit can be inferred from the endpoint at runtime — skip the requirement.
	// Only enforce for legacy configs that don't set a backend at all.
	if c.Backend == "" {
		if c.Models.DefaultContextLimit == 0 && c.Models.ContextLimit == 0 {
			return errors.New("either default_context_limit or context_limit must be set (or set backend to \"auto\" for endpoint inference)")
		}
	}

	// Validate model overrides are positive
	for modelName, contextLimit := range c.Models.ModelOverrides {
		if contextLimit <= 0 {
			return agenterrors.NewValidation(fmt.Sprintf("model override for '%s' must have positive context limit", modelName), nil)
		}
		if contextLimit > 2097152 { // 2M tokens is a practical upper bound
			return agenterrors.NewValidation(fmt.Sprintf("model override for '%s' has context limit %d which exceeds reasonable maximum (2M tokens)", modelName, contextLimit), nil)
		}
	}

	// Validate pattern overrides
	for i, patternOverride := range c.Models.PatternOverrides {
		if patternOverride.Pattern == "" {
			return agenterrors.NewValidation(fmt.Sprintf("pattern override at index %d has empty pattern", i), nil)
		}
		if patternOverride.ContextLimit <= 0 {
			return agenterrors.NewValidation(fmt.Sprintf("pattern override '%s' must have positive context limit", patternOverride.Pattern), nil)
		}
		if patternOverride.ContextLimit > 2097152 { // 2M tokens is a practical upper bound
			return agenterrors.NewValidation(fmt.Sprintf("pattern override '%s' has context limit %d which exceeds reasonable maximum (2M tokens)", patternOverride.Pattern, patternOverride.ContextLimit), nil)
		}

		// Test if pattern is valid regex
		if _, err := regexp.Compile(patternOverride.Pattern); err != nil {
			return agenterrors.NewValidation(fmt.Sprintf("pattern override '%s' has invalid regex pattern: %v", patternOverride.Pattern, err), nil)
		}
	}

	// Validate max completion overrides are positive
	for modelName, maxCompletion := range c.Models.MaxCompletionOverrides {
		if maxCompletion <= 0 {
			return agenterrors.NewValidation(fmt.Sprintf("max completion override for '%s' must have positive value", modelName), nil)
		}
		if maxCompletion > 2097152 {
			return agenterrors.NewValidation(fmt.Sprintf("max completion override for '%s' has value %d which exceeds reasonable maximum (2M tokens)", modelName, maxCompletion), nil)
		}
	}

	// Validate completion pattern overrides
	for i, patternOverride := range c.Models.CompletionPatternOverrides {
		if patternOverride.Pattern == "" {
			return agenterrors.NewValidation(fmt.Sprintf("completion pattern override at index %d has empty pattern", i), nil)
		}
		if patternOverride.ContextLimit <= 0 {
			return agenterrors.NewValidation(fmt.Sprintf("completion pattern override '%s' must have positive limit", patternOverride.Pattern), nil)
		}
		if patternOverride.ContextLimit > 2097152 {
			return agenterrors.NewValidation(fmt.Sprintf("completion pattern override '%s' has limit %d which exceeds reasonable maximum (2M tokens)", patternOverride.Pattern, patternOverride.ContextLimit), nil)
		}
		if _, err := regexp.Compile(patternOverride.Pattern); err != nil {
			return agenterrors.NewValidation(fmt.Sprintf("completion pattern override '%s' has invalid regex pattern: %v", patternOverride.Pattern, err), nil)
		}
	}

	// Validate per-model sampling overrides. Temperature and top_p are
	// validated for range; the free-form parameters map is intentionally
	// unrestricted (unknown keys pass straight through to the request).
	for i := range c.Models.ModelInfo {
		mi := &c.Models.ModelInfo[i]
		if mi.Sampling == nil {
			continue
		}
		if mi.Sampling.Temperature != nil {
			t := *mi.Sampling.Temperature
			if t < 0 || t > 2 {
				return agenterrors.NewValidation(fmt.Sprintf("model_info[%d] ('%s') sampling temperature %v is outside the valid range [0, 2]", i, mi.ID, t), nil)
			}
		}
		if mi.Sampling.TopP != nil {
			p := *mi.Sampling.TopP
			if p < 0 || p > 1 {
				return agenterrors.NewValidation(fmt.Sprintf("model_info[%d] ('%s') sampling top_p %v is outside the valid range [0, 1]", i, mi.ID, p), nil)
			}
		}
	}

	return nil
}
