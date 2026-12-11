// Package agent: LLM response generation and cost tracking.
package agent

import (
	"context"
	"fmt"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	providers "github.com/sprout-foundry/sprout/pkg/agent_providers"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/providercatalog"
	"github.com/sprout-foundry/sprout/pkg/utils"
)

// GenerateResponse generates a simple response using the current model without tool calls.
func (a *Agent) GenerateResponse(messages []api.Message) (string, error) {
	// InterruptCtx (not the raw field) so between-turns callers get a
	// healed context after a stopped turn; during an active query this
	// returns the same live ctx the field holds.
	resp, err := a.getClient().SendChatRequest(a.InterruptCtx(), messages, nil, "", false) // No tools, no reasoning, no disableThinking
	if err != nil {
		return "", agenterrors.NewProviderError("failed to generate response", err, a.GetProvider(), a.GetModel())
	}

	if len(resp.Choices) == 0 {
		return "", agenterrors.NewProviderError(fmt.Sprintf("no response generated for %d messages", len(messages)), nil, a.GetProvider(), a.GetModel())
	}

	// Track cost so gate calls in the TODO loop and other GenerateResponse callers contribute to fleetUsdBudget.
	a.accumulateResponseCost(resp)

	return resp.Choices[0].Message.Content, nil
}

// accumulateResponseCost tracks the cost of a chat response and debits the fleet USD budget.
func (a *Agent) accumulateResponseCost(resp *api.ChatResponse) {
	if a == nil || a.state == nil || resp == nil {
		return
	}
	billingType := a.resolveBillingType()
	chargedCost := api.UsageCost(resp.Usage)
	if chargedCost == 0 && billingType == BillingPayPerToken && resp.Usage.TotalTokens > 0 {
		chargedCost = a.estimateCostFromPricing(resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
	}
	// rel.3: a pay-per-token model with no provider-reported cost and no
	// catalog/registry pricing leaves chargedCost at 0, so the USD budget
	// guard below (guarded on chargedCost > 0) is a silent no-op. Warn once.
	if billingType == BillingPayPerToken && resp.Usage.TotalTokens > 0 && chargedCost == 0 {
		a.warnUncataloguedModel()
	}
	var tokenCost float64
	if billingType != BillingPayPerToken {
		tokenCost = a.estimateCostFromPricing(resp.Usage.PromptTokens, resp.Usage.CompletionTokens)
	}
	entry := CostEntry{
		BillingType:      billingType,
		Provider:         a.GetProvider(),
		Model:            a.GetModel(),
		Role:             a.GetRole(),
		ChargedCost:      chargedCost,
		TokenCost:        tokenCost,
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
		CachedTokens:     resp.Usage.CachedTokens,
		ImageTokens:      resp.Usage.ImageTokens,
	}
	a.state.AddCostEntry(entry)

	a.state.SetPromptTokens(a.state.GetPromptTokens() + resp.Usage.PromptTokens)
	a.state.SetCompletionTokens(a.state.GetCompletionTokens() + resp.Usage.CompletionTokens)
	a.state.SetLLMCallCount(a.state.GetLLMCallCount() + 1)

	// Only charged cost is debited; subscription/free providers don't consume the budget.
	if a.fleetUsdBudget != nil && chargedCost > 0 {
		spent, crossed, justExceeded := a.fleetUsdBudget.Add(chargedCost)
		_, limit := a.fleetUsdBudget.Snapshot()
		for _, t := range crossed {
			if cb, ok := a.budgetWarningCallback.Load().(func(threshold, spent, limit float64)); ok && cb != nil {
				cb(t, spent, limit)
			}
		}
		if justExceeded {
			a.fleetBudgetTrunc.Store(true)
			if cb, ok := a.budgetExceededCallback.Load().(func(spent, limit float64)); ok && cb != nil {
				cb(spent, limit)
			}
		}
	}

	if n := resp.Usage.CachedTokens; n > 0 {
		a.state.SetCachedTokens(a.state.GetCachedTokens() + n)
		// Cache-savings: prefer the provider-reported actual cost over catalog
		// rates; record "unknown" when neither can determine savings.
		if savings, known := a.calculateCachedTokenSavings(n, resp.Usage.PromptTokens, resp.Usage.Cost); known {
			a.state.SetCachedCostSavings(a.state.GetCachedCostSavings() + savings)
		} else {
			a.markCacheSavingsUnknown()
		}
	}
	if resp.Usage.CacheWriteTokens != nil {
		if n := *resp.Usage.CacheWriteTokens; n > 0 {
			a.state.SetCacheWriteTokens(a.state.GetCacheWriteTokens() + n)
		}
	}
	if n := resp.Usage.ImageTokens; n > 0 {
		a.state.SetImageTokens(a.state.GetImageTokens() + n)
	}
}

// resolveBillingType returns the billing model for the current provider.
// Explicit config billing_type always wins; local model-serving clients
// (ollama-local, lmstudio, sprout-local) have zero marginal cost and
// resolve to free regardless of endpoint (a LAN-hosted server is still
// free); everything else falls through to the endpoint heuristic.
func (a *Agent) resolveBillingType() string {
	if a == nil {
		return BillingPayPerToken
	}
	provider := a.GetProvider()
	cfg, err := providers.GlobalFactory().GetProviderConfig(provider)
	if err == nil && cfg != nil && cfg.BillingType != "" {
		return cfg.BillingType
	}
	switch a.getClientType() {
	case api.OllamaLocalClientType, api.LMStudioClientType, api.SproutLocalClientType:
		return BillingFree
	case api.PlatformClientType:
		// The platform provider is built in-memory (pkg/factory) and never
		// registered with the factory, so its config isn't reachable here.
		// Its usage is metered against the account's credits, not a dollar
		// estimate — resolve it explicitly so the footer shows "credits".
		return BillingPlatform
	}
	if err == nil && cfg != nil {
		return cfg.BillingTypeResolved()
	}
	if provider == "zai-coding" {
		return BillingSubscription
	}
	return BillingPayPerToken
}

// ResolveBillingType is the exported wrapper around resolveBillingType for the CLI footer.
func (a *Agent) ResolveBillingType() string {
	return a.resolveBillingType()
}

// estimateCostFromPricing computes a cost estimate from token counts and the
// current model's per-million pricing. Mirrors sproutProvider.estimateCostFromPricing.
func (a *Agent) estimateCostFromPricing(promptTokens, completionTokens int) float64 {
	if a == nil {
		return 0
	}
	client := a.getClient()
	if client == nil {
		return 0
	}
	model := client.GetModel()
	if model == "" {
		return 0
	}

	if models, err := api.GetModelsForProviderCtx(context.Background(), a.getClientType()); err == nil {
		for _, m := range models {
			if m.ID != model {
				continue
			}
			if m.InputCost > 0 || m.OutputCost > 0 {
				return float64(promptTokens)/1e6*m.InputCost + float64(completionTokens)/1e6*m.OutputCost
			}
			break
		}
	}

	provider := a.GetProvider()
	if inPerM, outPerM, _, ok := providercatalog.FindModelPricing(provider, model); ok {
		return float64(promptTokens)/1e6*inPerM + float64(completionTokens)/1e6*outPerM
	}

	return 0
}

// warnUncataloguedModel logs once per agent lifetime that a pay-per-token
// model has no usable pricing (registry or embedded catalog), so cost
// estimates fall to $0 and the USD budget guard is a no-op (rel.3). The
// warning names the model so the user knows cost tracking is blind.
func (a *Agent) warnUncataloguedModel() {
	if a == nil || a.costPricingUnknown.Load() {
		return
	}
	if !a.costPricingUnknown.CompareAndSwap(false, true) {
		return
	}
	utils.GetLogger(false).Logf(
		"[cost] %s/%s has no pricing in the provider registry or embedded catalog; cost estimates are $0 and the USD budget guard will not trip for this model — add a catalog entry or use a priced model",
		a.GetProvider(), a.GetModel(),
	)
}
