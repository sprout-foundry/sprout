package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

// generic_provider_models.go — model listing: backend detection and the
// per-backend (OpenAI / vLLM / llama.cpp) model lists, plus the cache and
// fallback. Split out of generic_provider.go.

// modelregistryFetchTimeout bounds the registry lookup in GetModelContextLimit to prevent stalling the agent loop.
const modelregistryFetchTimeout = 2 * time.Second

// ListModels returns available models, dispatching to a backend-specific fetcher (openai, vllm, llamacpp, or auto).
// Results are cached per provider, and the endpoint list is shared across all
// GenericProvider instances in this process so session, subagents, and
// context-size/capability lookups pay one fetch per endpoint.
func (p *GenericProvider) ListModels(ctx context.Context) ([]api.ModelInfo, error) {
	p.mu.RLock()
	if p.modelsCached && len(p.models) > 0 {
		models := p.models
		p.mu.RUnlock()
		return models, nil
	}
	p.mu.RUnlock()

	if p.config.Models.DisableDiscovery {
		return p.fallbackToConfigOrCurrent()
	}

	// Shared per-endpoint cache: reused by every provider instance, with
	// concurrent fetches collapsed into one in-flight request.
	if models, ok := sharedModels(p.config.Endpoint, func() ([]api.ModelInfo, error) {
		return p.fetchEndpointModels(ctx)
	}); ok {
		p.setCachedModels(models, true)
		return models, nil
	}

	return p.fallbackToConfigOrCurrent()
}

// fetchEndpointModels fetches the model list from the provider's own endpoint
// (without caching), dispatching to the configured backend.
func (p *GenericProvider) fetchEndpointModels(ctx context.Context) ([]api.ModelInfo, error) {
	backend := p.effectiveBackend()
	if backend == BackendAuto {
		backend = p.detectAndCacheBackend(ctx)
	}

	switch backend {
	case BackendVLLM:
		return p.listModelsVLLM(ctx)
	case BackendLlamaCPP:
		return p.listModelsLlamaCPP(ctx)
	default:
		return p.listModelsOpenAI(ctx)
	}
}

// effectiveBackend returns the backend type for model discovery (explicit config or auto-detected and cached).
func (p *GenericProvider) effectiveBackend() BackendType {
	if b := p.config.BackendResolved(); b != BackendAuto {
		return b
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.backendDetected {
		return p.detectedBackend
	}
	return BackendAuto
}

// detectAndCacheBackend probes the endpoint once, caches the result, and
// returns the detected BackendType.
func (p *GenericProvider) detectAndCacheBackend(ctx context.Context) BackendType {
	p.mu.RLock()
	if p.backendDetected {
		detected := p.detectedBackend
		p.mu.RUnlock()
		return detected
	}
	client := p.httpClient
	endpoint := p.config.Endpoint
	p.mu.RUnlock()

	detected := detectBackend(ctx, client, endpoint)

	p.mu.Lock()
	p.detectedBackend = detected
	p.backendDetected = true
	p.mu.Unlock()

	return detected
}

// listModelsOpenAI fetches models from the standard OpenAI-compatible /models endpoint.
func (p *GenericProvider) listModelsOpenAI(ctx context.Context) ([]api.ModelInfo, error) {
	var models []api.ModelInfo

	modelsEndpoint := strings.TrimSuffix(p.config.Endpoint, "/chat/completions") + "/models"
	req, err := http.NewRequestWithContext(ctx, "GET", modelsEndpoint, nil)
	if err != nil {
		return nil, err
	}

	token, err := p.config.GetAuthToken()
	if err != nil {
		if strings.Contains(p.config.Endpoint, "127.0.0.1") || strings.Contains(p.config.Endpoint, "localhost") {
			// No auth needed for local instances
		} else {
			return nil, err
		}
	} else {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")

	for key, value := range p.config.Headers {
		req.Header.Set(key, value)
	}

	p.mu.RLock()
	client := p.httpClient
	p.mu.RUnlock()

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, agenterrors.NewNetwork(fmt.Sprintf("list models: HTTP %d", resp.StatusCode), nil)
	}

	var modelsResponse struct {
		Data []struct {
			ID            string `json:"id"`
			Object        string `json:"object"`
			Created       int64  `json:"created"`
			OwnedBy       string `json:"owned_by"`
			ContextLength int    `json:"context_length,omitempty"`
			MaxModelLen   int    `json:"max_model_len,omitempty"`
			Pricing       *struct {
				Prompt     string `json:"prompt,omitempty"`
				Completion string `json:"completion,omitempty"`
			} `json:"pricing,omitempty"`
			// Metadata is where some providers (DeepInfra) put a model's
			// context length and its prices in USD per million tokens.
			Metadata *providerModelMetadata `json:"metadata,omitempty"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&modelsResponse); err != nil {
		return nil, agenterrors.NewNetwork("failed to decode models response", err)
	}

	models = make([]api.ModelInfo, 0, len(modelsResponse.Data))
	for _, model := range modelsResponse.Data {
		modelInfo := api.ModelInfo{
			ID:       model.ID,
			Name:     model.ID,
			Provider: p.config.Name,
		}

		if model.ContextLength > 0 {
			modelInfo.ContextLength = model.ContextLength
		} else if model.MaxModelLen > 0 {
			modelInfo.ContextLength = model.MaxModelLen
		} else if model.Metadata != nil && model.Metadata.ContextLength > 0 {
			modelInfo.ContextLength = model.Metadata.ContextLength
		}
		if md := model.Metadata; md != nil && md.Pricing != nil && model.Pricing == nil {
			modelInfo.InputCost = md.Pricing.InputTokens
			modelInfo.OutputCost = md.Pricing.OutputTokens
		}

		if model.Pricing != nil {
			if promptCost, err := strconv.ParseFloat(model.Pricing.Prompt, 64); err == nil && promptCost >= 0 {
				modelInfo.InputCost = promptCost
			}
			if completionCost, err := strconv.ParseFloat(model.Pricing.Completion, 64); err == nil && completionCost >= 0 {
				modelInfo.OutputCost = completionCost
			}
		}

		if configModelInfo := p.config.GetModelInfo(model.ID); configModelInfo != nil {
			if configModelInfo.Name != "" {
				modelInfo.Name = configModelInfo.Name
			}
			if configModelInfo.Description != "" {
				modelInfo.Description = configModelInfo.Description
			}
			if len(configModelInfo.Tags) > 0 {
				modelInfo.Tags = configModelInfo.Tags
			}
		}

		// Use GetContextLimit for the full priority chain (model_overrides → pattern_overrides → model_info → default)
		if modelInfo.ContextLength <= 0 {
			modelInfo.ContextLength = p.config.GetContextLimit(model.ID)
		}

		models = append(models, modelInfo)
	}

	if len(models) == 0 {
		return nil, agenterrors.NewValidation("endpoint listed no models", nil)
	}

	return models, nil
}

// listModelsVLLM fetches models from /models and enriches context length from vLLM's /get_model_info.
func (p *GenericProvider) listModelsVLLM(ctx context.Context) ([]api.ModelInfo, error) {
	p.mu.RLock()
	endpoint := p.config.Endpoint
	client := p.httpClient
	currentModel := p.model
	p.mu.RUnlock()

	token, _ := p.config.GetAuthToken()

	// Fetch context limit from vLLM-specific endpoint
	vllmCtx, hasVLLMCtx := fetchVLLMContextLimit(ctx, client, endpoint, token)

	// Fetch model list from OpenAI-compat /models
	rawModels, hasModels := fetchRawModelList(ctx, client, endpoint, token)

	if !hasVLLMCtx && !hasModels {
		return nil, agenterrors.NewNetwork("vLLM endpoints unreachable", nil)
	}

	var models []api.ModelInfo

	if hasModels {
		models = make([]api.ModelInfo, 0, len(rawModels))
		for _, raw := range rawModels {
			mi := api.ModelInfo{
				ID:       raw.ID,
				Name:     raw.ID,
				Provider: p.config.Name,
			}
			// Prefer vLLM's get_model_info, then endpoint fields, then config
			if hasVLLMCtx {
				mi.ContextLength = vllmCtx
			} else if ctxLen := parseContextLengthFromRaw(raw); ctxLen > 0 {
				mi.ContextLength = ctxLen
			} else {
				mi.ContextLength = p.config.GetContextLimit(raw.ID)
			}
			models = append(models, mi)
		}
	} else if currentModel != "" {
		ctxLen := vllmCtx
		if ctxLen == 0 {
			ctxLen = p.config.GetContextLimit(currentModel)
		}
		models = []api.ModelInfo{{
			ID:            currentModel,
			Name:          currentModel,
			Provider:      p.config.Name,
			ContextLength: ctxLen,
		}}
	}

	if len(models) == 0 {
		return nil, agenterrors.NewValidation("endpoint listed no models", nil)
	}

	return models, nil
}

// listModelsLlamaCPP fetches models from /models and enriches context length from llama.cpp's /props.
func (p *GenericProvider) listModelsLlamaCPP(ctx context.Context) ([]api.ModelInfo, error) {
	p.mu.RLock()
	endpoint := p.config.Endpoint
	client := p.httpClient
	currentModel := p.model
	p.mu.RUnlock()

	token, _ := p.config.GetAuthToken()

	// Fetch context limit from llama.cpp-specific endpoint
	llamaCtx, hasLlamaCtx := fetchLlamaCPPContextLimit(ctx, client, endpoint, token)

	// Fetch model list from OpenAI-compat /models
	rawModels, hasModels := fetchRawModelList(ctx, client, endpoint, token)

	if !hasLlamaCtx && !hasModels {
		return nil, agenterrors.NewNetwork("llama.cpp endpoints unreachable", nil)
	}

	var models []api.ModelInfo

	if hasModels {
		models = make([]api.ModelInfo, 0, len(rawModels))
		for _, raw := range rawModels {
			mi := api.ModelInfo{
				ID:       raw.ID,
				Name:     raw.ID,
				Provider: p.config.Name,
			}
			if hasLlamaCtx {
				mi.ContextLength = llamaCtx
			} else if ctxLen := parseContextLengthFromRaw(raw); ctxLen > 0 {
				mi.ContextLength = ctxLen
			} else {
				mi.ContextLength = p.config.GetContextLimit(raw.ID)
			}
			models = append(models, mi)
		}
	} else if currentModel != "" {
		ctxLen := llamaCtx
		if ctxLen == 0 {
			ctxLen = p.config.GetContextLimit(currentModel)
		}
		models = []api.ModelInfo{{
			ID:            currentModel,
			Name:          currentModel,
			Provider:      p.config.Name,
			ContextLength: ctxLen,
		}}
	}

	if len(models) == 0 {
		return nil, agenterrors.NewValidation("endpoint listed no models", nil)
	}

	return models, nil
}

// setCachedModels stores the fetched model list and marks the cache warm.
// fromEndpoint records whether the list came from the provider's own
// /models endpoint (true) or a config fallback (false).
func (p *GenericProvider) setCachedModels(models []api.ModelInfo, fromEndpoint bool) {
	p.mu.Lock()
	p.models = models
	p.modelsCached = true
	p.modelsFromEndpoint = fromEndpoint
	p.mu.Unlock()
}

// ModelsFromEndpoint reports whether the cached model list came from the
// provider's own /models endpoint. False when no list is cached, or when the
// list was synthesized from config. The vision model probe uses this to
// avoid "verifying" a model against the config that declared it.
func (p *GenericProvider) ModelsFromEndpoint() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.modelsCached && p.modelsFromEndpoint
}

// fallbackToConfigOrCurrent returns config model_info or current model as fallback
func (p *GenericProvider) fallbackToConfigOrCurrent() ([]api.ModelInfo, error) {
	// First try to use config model_info
	if len(p.config.Models.ModelInfo) > 0 {
		models := make([]api.ModelInfo, len(p.config.Models.ModelInfo))
		for i, mi := range p.config.Models.ModelInfo {
			models[i] = api.ModelInfo{
				ID:            mi.ID,
				Name:          mi.Name,
				Description:   mi.Description,
				Provider:      p.config.Name,
				ContextLength: mi.ContextLength,
				Tags:          mi.Tags,
			}
		}
		p.setCachedModels(models, false)
		return models, nil
	}

	// Next try to use available_models list (legacy)
	if len(p.config.Models.AvailableModels) > 0 {
		models := make([]api.ModelInfo, len(p.config.Models.AvailableModels))
		for i, modelName := range p.config.Models.AvailableModels {
			// Try to enrich with config model_info
			modelInfo := api.ModelInfo{
				ID:       modelName,
				Name:     modelName,
				Provider: p.config.Name,
			}
			if configMi := p.config.GetModelInfo(modelName); configMi != nil {
				if configMi.Name != "" {
					modelInfo.Name = configMi.Name
				}
				if configMi.ContextLength > 0 {
					modelInfo.ContextLength = configMi.ContextLength
				}
				modelInfo.Description = configMi.Description
				modelInfo.Tags = configMi.Tags
			}
			if modelInfo.ContextLength <= 0 {
				modelInfo.ContextLength = p.config.GetContextLimit(modelName)
			}
			models[i] = modelInfo
		}
		p.setCachedModels(models, false)
		return models, nil
	}

	// Final fallback: return just the current model.
	p.mu.RLock()
	currentModel := p.model
	p.mu.RUnlock()
	models := []api.ModelInfo{{
		ID:            currentModel,
		Name:          currentModel,
		Provider:      p.config.Name,
		ContextLength: p.config.GetContextLimit(currentModel),
	}}
	p.setCachedModels(models, false)
	return models, nil
}

// SupportsVision is defined in generic_provider_vision.go

// providerModelMetadata is a model entry's metadata object, as DeepInfra's
// OpenAI-compatible model list sends it: the context length, and prices in
// USD per million tokens (the unit ModelInfo's costs use).
type providerModelMetadata struct {
	ContextLength int `json:"context_length,omitempty"`
	Pricing       *struct {
		InputTokens  float64 `json:"input_tokens,omitempty"`
		OutputTokens float64 `json:"output_tokens,omitempty"`
	} `json:"pricing,omitempty"`
}
