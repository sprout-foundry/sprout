package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/agent_audit"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	modelsettings "github.com/sprout-foundry/sprout/pkg/model_settings"
	"github.com/sprout-foundry/sprout/pkg/secretdetect"
	"github.com/sprout-foundry/sprout/pkg/utils"
)

// buildChatRequest builds the request body for chat completion
func (p *GenericProvider) buildChatRequest(messages []api.Message, tools []api.Tool, reasoning string, disableThinking bool, stream bool) ([]byte, error) {
	if err := p.ensureModel(); err != nil {
		return nil, agenterrors.NewNetwork("ensure model", err)
	}

	// Snapshot the model name under lock after ensureModel() resolved it.
	p.mu.RLock()
	model := p.model
	p.mu.RUnlock()
	model = p.canonicalizeModelID(model)

	// Convert messages according to provider configuration
	convertedMessages := p.convertMessages(messages, reasoning)

	// Defense in depth: strip any leading assistant messages that might conflict
	// with thinking mode. This catches edge cases where the message preparation
	// didn't fully strip prefill messages before reaching the provider layer.
	// We only need to do this when thinking is NOT disabled (i.e., thinking is enabled).
	if !disableThinking && len(convertedMessages) > 1 {
		// Find first non-system message index
		nonSystemStart := 0
		for nonSystemStart < len(convertedMessages) && convertedMessages[nonSystemStart]["role"] == "system" {
			nonSystemStart++
		}
		if nonSystemStart < len(convertedMessages) && convertedMessages[nonSystemStart]["role"] == "assistant" {
			// Count leading assistant messages to strip (without tool_calls)
			stripEnd := nonSystemStart
			for stripEnd < len(convertedMessages) && convertedMessages[stripEnd]["role"] == "assistant" {
				if tc, hasToolCalls := convertedMessages[stripEnd]["tool_calls"]; hasToolCalls && tc != nil {
					break // Preserve assistant messages with tool_calls
				}
				stripEnd++
			}
			if stripEnd > nonSystemStart {
				// Keep system messages + everything after the stripped assistant prefills
				system := convertedMessages[:nonSystemStart]
				rest := convertedMessages[stripEnd:]
				newMessages := make([]map[string]interface{}, 0, len(system)+len(rest))
				newMessages = append(newMessages, system...)
				newMessages = append(newMessages, rest...)
				convertedMessages = newMessages
			}
		}
	}

	request := map[string]interface{}{
		"model":    model,
		"messages": convertedMessages,
		"stream":   stream,
	}

	// Ask for the usage block on streams. Strict-OpenAI backends stream no
	// token counts without it, and every response would track as zero
	// tokens / zero cost / zero cache for the session. Left out when the
	// config opts out, or once the server rejected it.
	if stream && p.config.Streaming.WantsUsage() && !p.streamUsageRefused.Load() {
		request["stream_options"] = map[string]interface{}{"include_usage": true}
	}

	// Apply output token budgeting against context limits.
	contextLimit, _ := p.GetModelContextLimit()
	completionLimit := p.getModelCompletionLimit()

	p.maxTokensHintMu.RLock()
	hint := p.maxTokensHint
	p.maxTokensHintMu.RUnlock()

	var budgetedMax int
	if hint > 0 {
		// Use the caller's pre-computed hint (from the token anchor) — it's
		// more accurate than recomputing from the raw heuristic.
		budgetedMax = hint
	} else {
		budgetedMax = CalculateMaxTokensWithLimits(contextLimit, completionLimit, messages, tools)
	}
	if p.config.Defaults.MaxTokens != nil && *p.config.Defaults.MaxTokens > 0 {
		if budgetedMax > *p.config.Defaults.MaxTokens {
			budgetedMax = *p.config.Defaults.MaxTokens
		}
	}

	// Apply a global 64K cap to max_tokens for safety across all providers.
	// Most providers support up to 64K output tokens; capping here prevents
	// errors from providers with stricter limits (e.g., ZAI's 131072 limit).
	const maxRequestCompletionTokens = 64000
	if budgetedMax > maxRequestCompletionTokens {
		budgetedMax = maxRequestCompletionTokens
	}

	request["max_tokens"] = budgetedMax

	// Apply model-specific defaults and suppress unsupported fields.
	// instruct=true when thinking is disabled, so models with a distinct
	// non-thinking recommendation (e.g. Qwen3.6, Qwen3.8) get the correct
	// parameters.
	applyModelSpecificSettings(model, request, disableThinking)
	// Config wins over the built-in catalog: re-apply the resolved sampling
	// after the model-settings pass so an operator's per-model (or explicit
	// provider-level) temperature/top_p/parameters are not silently replaced
	// by the catalog defaults. Only values that are actually configured are
	// re-applied; unset knobs keep whatever the catalog decision produced.
	p.applyResolvedSampling(model, request, blockedParams(model, disableThinking))
	// Disable wins: when thinking is being turned off, the effort level is
	// meaningless and would overwrite the disable-targeting reasoning object.
	if !disableThinking {
		p.applyReasoningEffort(model, reasoning, request)
	}
	p.applyDisableThinking(model, disableThinking, request)
	p.applyChatTemplateKwargs(model, disableThinking, request)

	// Add tools if provided
	if len(tools) > 0 {
		// Defense in depth for strict function-calling validators (Gemini 3.x):
		// fill any array property missing "items" so the request is always
		// well-formed. No-op for providers that haven't opted in.
		if p.config.Conversion.FillMissingArrayItems {
			tools = fillMissingArrayItems(tools, p.config.Conversion.ArrayItemsFallback)
		}
		if p.config.Conversion.CacheControl {
			// Convert tools to map form so we can attach cache_control to the
			// last tool, marking the tool definitions as cacheable prefix.
			toolMaps := make([]map[string]interface{}, 0, len(tools))
			for i, tool := range tools {
				tm := map[string]interface{}{
					"type": tool.Type,
					"function": map[string]interface{}{
						"name":        tool.Function.Name,
						"description": tool.Function.Description,
						"parameters":  tool.Function.Parameters,
					},
				}
				if i == len(tools)-1 {
					tm["cache_control"] = map[string]interface{}{"type": "ephemeral"}
				}
				toolMaps = append(toolMaps, tm)
			}
			request["tools"] = toolMaps
		} else {
			request["tools"] = tools
		}
	}

	return json.Marshal(request)
}

// applyChatTemplateKwargs merges configured chat_template_kwargs into the
// request for template-driven local servers (vLLM, llama.cpp, LM Studio),
// where template flags like preserve_thinking/enable_thinking only take
// effect inside that object. Restricted to localhost endpoints: hosted APIs
// reject unknown request fields. For Qwen3.6+ models preserve_thinking is
// defaulted on (unless explicitly configured false) so prior-turn reasoning
// replayed via reasoning_content renders back into the prompt; it is
// suppressed when thinking is disabled for the request.
func (p *GenericProvider) applyChatTemplateKwargs(model string, disableThinking bool, request map[string]interface{}) {
	if !p.isLoopbackEndpoint() {
		return
	}
	merged, _ := request["chat_template_kwargs"].(map[string]interface{})
	if merged == nil {
		merged = map[string]interface{}{}
	}
	for k, v := range p.config.Conversion.ChatTemplateKwargs {
		merged[k] = v
	}
	if !disableThinking && isQwen36PlusModel(model) {
		if _, explicit := merged["preserve_thinking"]; !explicit {
			merged["preserve_thinking"] = true
		}
	} else if disableThinking {
		delete(merged, "preserve_thinking")
	}
	if len(merged) == 0 {
		return
	}
	request["chat_template_kwargs"] = merged
}

// isLoopbackEndpoint reports whether the configured endpoint targets a
// local server. Template kwargs (and other server-specific extras) are only
// safe to send there.
func (p *GenericProvider) isLoopbackEndpoint() bool {
	endpoint := strings.ToLower(p.config.Endpoint)
	return strings.Contains(endpoint, "127.0.0.1") ||
		strings.Contains(endpoint, "localhost") ||
		strings.Contains(endpoint, "[::1]")
}

// isQwen36PlusModel matches Qwen families whose chat templates implement
// preserve_thinking (Qwen3.6 and newer, including 3.7+/Qwen3.8).
func isQwen36PlusModel(model string) bool {
	m := strings.ToLower(model)
	if !strings.Contains(m, "qwen") {
		return false
	}
	for _, prefix := range []string{"qwen3.6", "qwen3.7", "qwen3.8", "qwen3.9", "qwen4"} {
		if strings.Contains(m, prefix) {
			return true
		}
	}
	return false
}

func (p *GenericProvider) ensureModel() error {
	p.mu.RLock()
	currentModel := p.model
	p.mu.RUnlock()
	if strings.TrimSpace(currentModel) != "" {
		return nil
	}

	models, err := p.ListModels(context.Background())
	if err != nil {
		return agenterrors.NewNetwork(fmt.Sprintf("failed to discover models for provider %s", p.config.Name), err)
	}
	if len(models) == 0 || strings.TrimSpace(models[0].ID) == "" {
		// NOTE: Kept as fmt.Errorf — test TestGenericProviderErrorsWhenNoModelConfiguredOrDiscoverable
		// asserts strings.Contains(err.Error(), "did not return any models") which would break
		// with NewNotFound's auto-appended " not found" suffix
		return fmt.Errorf("provider %s did not return any models", p.config.Name)
	}

	p.mu.Lock()
	p.model = strings.TrimSpace(models[0].ID)
	p.mu.Unlock()
	return nil
}

func applyModelSpecificSettings(model string, request map[string]interface{}, disableThinking bool) {
	settings := modelsettings.ResolveModelSettingsForMode(model, disableThinking)
	if !settings.Known {
		return
	}
	for param := range settings.Unsupported {
		delete(request, param)
	}
	for param, value := range settings.Parameters {
		if !settings.Supported[param] {
			continue
		}
		if value == nil {
			delete(request, param)
			continue
		}
		request[param] = value
	}
}

// blockedParams returns the set of request parameters the built-in catalog
// marks as unsupported for a model — a backend constraint that config-sourced
// sampling must not override.
func blockedParams(model string, disableThinking bool) map[string]bool {
	return modelsettings.ResolveModelSettingsForMode(model, disableThinking).Unsupported
}

// applyResolvedSampling writes the config-resolved sampling parameters onto
// the request last, so an explicitly configured value beats any decision the
// built-in model-settings catalog made. Only configured values are applied —
// an unset knob leaves the catalog's choice (or its absence) in place.
//
// The catalog's Unsupported set is a backend constraint (e.g. gpt-5.x rejects
// temperature/top_p), not a sampling preference, so keys it blocks are never
// re-applied — a configured parameter can override a recommended value but
// cannot re-introduce a field the backend refuses.
func (p *GenericProvider) applyResolvedSampling(model string, request map[string]interface{}, unsupported map[string]bool) {
	blocked := func(key string) bool {
		return unsupported[strings.ToLower(strings.TrimSpace(key))]
	}
	if temperature := p.config.ResolveTemperature(model); temperature != nil && !blocked("temperature") {
		request["temperature"] = *temperature
	}
	if topP := p.config.ResolveTopP(model); topP != nil && !blocked("top_p") {
		request["top_p"] = *topP
	}
	for key, value := range p.config.ResolveParameters(model) {
		if blocked(key) {
			continue
		}
		request[key] = value
	}
}

func shouldRetryWithMaxCompletionTokens(errBody []byte) bool {
	bodyLower := strings.ToLower(string(errBody))
	return strings.Contains(bodyLower, "max_tokens") &&
		strings.Contains(bodyLower, "max_completion_tokens") &&
		strings.Contains(bodyLower, "unsupported")
}

func rewriteMaxTokensToMaxCompletionTokens(requestBody []byte) ([]byte, bool, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(requestBody, &payload); err != nil {
		return nil, false, agenterrors.NewValidation(fmt.Sprintf("parse request body: %v", err), nil)
	}

	maxTokens, hasMaxTokens := payload["max_tokens"]
	if !hasMaxTokens {
		return requestBody, false, nil
	}
	if _, exists := payload["max_completion_tokens"]; exists {
		return requestBody, false, nil
	}

	payload["max_completion_tokens"] = maxTokens
	delete(payload, "max_tokens")

	updated, err := json.Marshal(payload)
	if err != nil {
		return nil, false, agenterrors.NewValidation(fmt.Sprintf("marshal updated request body: %v", err), nil)
	}
	return updated, true, nil
}

// buildHTTPRequest is a context.Background convenience wrapper kept for
// internal callers that don't carry a context (e.g. the retry path).
// New callers should use buildHTTPRequestCtx so the user's Stop button
// can abort in-flight LLM requests — see SP-034.
func (p *GenericProvider) buildHTTPRequest(body []byte, streaming bool) (*http.Request, error) {
	req, _, err := p.buildHTTPRequestCtx(context.Background(), body, streaming)
	return req, err
}

// withChatID prepends the calling chat's id to a JSON object body as chat_id
// when the provider asks for it; any other body is returned as is.
func (p *GenericProvider) withChatID(ctx context.Context, body []byte) []byte {
	if !p.config.SendChatID || len(body) < 2 || body[0] != '{' {
		return body
	}
	cc, ok := agent_audit.CallContextFrom(ctx)
	if !ok || cc.ChatID == "" {
		return body
	}
	id, err := json.Marshal(cc.ChatID)
	if err != nil {
		return body
	}
	rest := body[1:]
	out := make([]byte, 0, len(body)+len(id)+12)
	out = append(out, `{"chat_id":`...)
	out = append(out, id...)
	if trimmed := bytes.TrimSpace(rest); len(trimmed) > 0 && trimmed[0] != '}' {
		out = append(out, ',')
	}
	return append(out, rest...)
}

// buildHTTPRequestCtx builds the HTTP request bound to ctx.
func (p *GenericProvider) buildHTTPRequestCtx(ctx context.Context, body []byte, streaming bool) (*http.Request, []byte, error) {
	// For local instances like LM Studio, skip auth check entirely if it would fail
	isLocalInstance := strings.Contains(p.config.Endpoint, "127.0.0.1") || strings.Contains(p.config.Endpoint, "localhost")

	// Egress redaction backstop: scan the outbound payload for any secrets
	// that escaped per-tool redaction (Layer 5) and replace them with opaque
	// [REDACTED] tokens. Skipped for local providers since the threat model
	// — third-party logging/training — only applies to remote endpoints.
	if !isLocalInstance && len(body) > 0 {
		original := body
		if redacted := secretdetect.RedactOpaqueJSON(string(body)); redacted != string(body) {
			utils.GetLogger(false).Logf("[security] egress backstop redacted secrets from outbound LLM request payload (per-tool redaction missed something — investigate if frequent)")
			body = []byte(redacted)
			// Defense in depth: RedactOpaqueJSON redacts each JSON string
			// value in its decoded form and re-encodes the document, so a
			// secret whose scan boundary spans a JSON escape can never
			// orphan the escape (the "rule boundary bug"). This check is
			// the final backstop: if a future change regresses that
			// guarantee and the body is no longer valid JSON, refuse to
			// send rather than emit corrupt bytes (the provider rejects
			// them with a hard 400 anyway) or leak the original secret by
			// reverting.
			if json.Valid(original) && !json.Valid(body) {
				utils.GetLogger(false).Logf("[security] egress redaction corrupted JSON body; refusing to send")
				return nil, body, agenterrors.NewValidation("egress redaction produced invalid JSON; refusing to send (rule boundary bug)", nil)
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, "POST", p.config.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, body, agenterrors.NewNetwork("failed to build HTTP request", err)
	}

	// Check if authentication is needed
	var token string

	if isLocalInstance && (p.config.Auth.Type == "bearer" || p.config.Auth.Type == "api_key") &&
		p.config.Auth.EnvVar == "" && p.config.Auth.Key == "" {
		// Local instance with no auth token configured - skip auth entirely
		token = ""
	} else {
		// Get authentication token normally
		var authErr error
		token, authErr = p.config.GetAuthToken()
		if authErr != nil {
			return nil, body, agenterrors.Wrap(authErr, "authentication failed")
		}
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")

	if token != "" {
		switch p.config.Auth.Type {
		case "bearer", "api_key":
			req.Header.Set("Authorization", "Bearer "+token)
		case "basic":
			req.Header.Set("Authorization", "Basic "+token)
		}
	}

	// Add custom headers
	for key, value := range p.config.Headers {
		req.Header.Set(key, value)
	}

	// Add streaming headers
	if streaming {
		switch p.config.Streaming.Format {
		case "sse":
			req.Header.Set("Accept", "text/event-stream")
		case "json_lines":
			req.Header.Set("Accept", "application/jsonl")
		default:
			req.Header.Set("Accept", "text/event-stream")
		}
	}

	return req, body, nil
}

// canonicalizeModelID maps a selected model ID to the provider's canonical
// form when an exact catalog match exists case-insensitively but not
// exactly. OpenRouter and most aggregators treat slugs as case-sensitive;
// a persisted mixed-case ID (e.g. "meta-llama/Llama-3.3-70B-Instruct" vs
// canonical "meta-llama/llama-3.3-70b-instruct") would otherwise 404 and,
// being an untyped HTTP error, get retried as transient before failing.
// Exact hits and unknown IDs pass through unchanged, so custom gateways
// and models absent from the catalog are unaffected.
func (p *GenericProvider) canonicalizeModelID(model string) string {
	if model == "" {
		return model
	}
	// Exact catalog hit (or exact hit via config) — nothing to fix.
	p.mu.RLock()
	models := p.models
	cached := p.modelsCached
	p.mu.RUnlock()
	if cached {
		for _, m := range models {
			if m.ID == model {
				return model
			}
		}
		for _, m := range models {
			if strings.EqualFold(m.ID, model) {
				return m.ID
			}
		}
	}
	// Fall back to the static provider config catalog.
	if mi := p.config.GetModelInfo(model); mi != nil {
		return model
	}
	for _, mi := range p.config.Models.ModelInfo {
		if strings.EqualFold(mi.ID, model) {
			return mi.ID
		}
	}
	return model
}
