package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/agent"
	"github.com/sprout-foundry/sprout/pkg/console"
	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

// UsageCommand implements the /usage slash command — a visual dashboard
// with Unicode bar charts for context window, cache efficiency, and cost.
type UsageCommand struct{}

// Name returns the command name
func (u *UsageCommand) Name() string {
	return "usage"
}

// Description returns the command description
func (u *UsageCommand) Description() string {
	return "Show visual usage dashboard with bar charts"
}

// Usage returns the detailed help text shown by `/help usage`.
func (u *UsageCommand) Usage() string {
	return strings.Join([]string{
		"/usage   Show a visual usage dashboard with Unicode bar charts.",
		"",
		"Displays context window fill, cache efficiency, token breakdown,",
		"cost (total and per-turn), and cache savings.",
		"Also prints the signed-in account's platform credit allocation.",
		"Alias: /stats",
		"",
		"Flags:",
		"  --json   Output the same data as a JSON object",
	}, "\n")
}

// Execute renders the usage dashboard
func (u *UsageCommand) Execute(args []string, chatAgent *agent.Agent) error {
	if chatAgent == nil {
		fmt.Println(console.GlyphInfo.Prefix() + "No usage data yet — start a conversation to see metrics.")
		credits, signedIn := fetchPlatformCredits()
		printPlatformCreditsSection(credits, signedIn, os.Stdout)
		return nil
	}
	if chatAgent.GetTotalTokens() == 0 {
		fmt.Println(console.GlyphInfo.Prefix() + "No usage data yet — start a conversation to see metrics.")
		credits, signedIn := fetchPlatformCredits()
		printPlatformCreditsSection(credits, signedIn, os.Stdout)
		return nil
	}

	// Gather metrics
	totalTokens := chatAgent.GetTotalTokens()
	promptTokens := chatAgent.GetPromptTokens()
	completionTokens := chatAgent.GetCompletionTokens()
	cachedTokens := chatAgent.GetCachedTokens()
	cacheWriteTokens := chatAgent.GetCacheWriteTokens()
	currentContext := chatAgent.GetCurrentContextTokens()
	maxContext := chatAgent.GetMaxContextTokens()
	totalCost := chatAgent.GetTotalCost()
	iterations := chatAgent.GetCurrentIteration()
	estimatedResponses := chatAgent.GetEstimatedTokenResponses()

	// Computed values (matching summary.go)
	processedPromptTokens := promptTokens - cachedTokens
	if processedPromptTokens < 0 {
		processedPromptTokens = 0
	}
	processedTokens := processedPromptTokens + completionTokens

	// Model info for header — model name is already unique, don't
	// concatenate provider onto it.
	modelLabel := chatAgent.GetModel()

	// Header line
	fmt.Println()
	fmt.Printf("Session Usage                    %s · %d turns\n", modelLabel, iterations)
	fmt.Println("──────────────────────────────────────────────────────────────────")

	// Context bar
	if maxContext > 0 {
		contextBar := renderBar(currentContext, maxContext, 16)
		contextPct := float64(currentContext) / float64(maxContext) * 100
		fmt.Printf(" Context    %s  %s / %s   (%.1f%%)\n",
			contextBar,
			formatTokens(currentContext),
			formatTokens(maxContext),
			contextPct)
	} else {
		fmt.Printf(" Context    %s  %s (limit unavailable)\n",
			renderBar(0, 1, 16),
			formatTokens(currentContext))
	}

	// Cached bar (cached / prompt)
	if promptTokens > 0 {
		cacheBar := renderBar(cachedTokens, promptTokens, 16)
		cachePct := float64(cachedTokens) / float64(promptTokens) * 100
		fmt.Printf(" Cached     %s  %s / %s  (%.1f%% reused)\n",
			cacheBar,
			formatTokens(cachedTokens),
			formatTokens(promptTokens),
			cachePct)
	} else {
		fmt.Printf(" Cached     %s  %s / %s  (0.0%% reused)\n",
			renderBar(0, 1, 16),
			formatTokens(cachedTokens),
			formatTokens(promptTokens))
	}

	// Token breakdown
	fmt.Println()
	fmt.Printf(" Tokens     Prompt: %s    Completion: %s    Cache write: %s\n",
		formatTokens(promptTokens),
		formatTokens(completionTokens),
		formatTokens(cacheWriteTokens))

	// Platform-billed sessions never carry a dollar cost — the platform
	// meters credits against the account — so the line names the billing
	// model instead of printing a misleading "$0.000000" (mirrors the
	// footer's "credits" badge).
	platformBilling := chatAgent.ResolveBillingType() == agent.BillingPlatform
	if platformBilling {
		fmt.Printf(" Cost       %-16s\n", "credits")
	} else {
		costStr := fmt.Sprintf("$%.6f", totalCost)
		if iterations > 0 {
			costPerTurn := totalCost / float64(iterations)
			fmt.Printf(" Cost       %-16s ($%.3f/turn)\n", costStr, costPerTurn)
		} else {
			fmt.Printf(" Cost       %s\n", costStr)
		}
	}

	// Estimated token note
	if estimatedResponses > 0 {
		fmt.Printf("            Token usage includes estimates for %d response(s).\n", estimatedResponses)
	}

	// Cache savings and efficiency
	if cachedTokens > 0 {
		efficiency := 0.0
		if totalTokens > 0 {
			efficiency = float64(cachedTokens) / float64(totalTokens) * 100
		}

		savingsStr := chatAgent.FormatCacheSavings()
		ratingGlyph, ratingText := getEfficiencyRating(efficiency)

		fmt.Println()
		fmt.Printf(" Cache savings  %-16s Efficiency: %s (%.1f%% cached)\n",
			savingsStr,
			ratingGlyph.Prefix()+ratingText,
			efficiency)
	}

	// Per-role breakdown: attribute the session's
	// tokens and cost to the model role each call was made under. Omitted
	// when no usage was recorded with a role, so an empty session renders
	// exactly as before.
	if roleUsage := chatAgent.GetRoleUsage(); len(roleUsage) > 0 {
		fmt.Println()
		fmt.Println(" By role")
		for _, ru := range roleUsage {
			// Cost is the effective spend for the role: the charged cost
			// (pay-per-token) or the estimated token cost (subscription /
			// free) — at most one is non-zero per call. Platform-billed
			// roles never carry a dollar cost; the session is metered in
			// credits against the account.
			if platformBilling {
				fmt.Printf("   %-12s %8s tokens  credits\n", ru.Role, formatTokens(ru.Tokens))
				continue
			}
			fmt.Printf("   %-12s %8s tokens  $%.6f\n",
				ru.Role, formatTokens(ru.Tokens), ru.ChargedCost+ru.TokenCost)
		}
	}

	// Delegation summary: the share of delegated work the worker model
	// handled and the credits saved versus running it on the coder model.
	// Omitted when no delegated (subagent) task has completed, so a session
	// without delegation renders exactly as before.
	if delegation := chatAgent.GetDelegationSummary(); delegation.TaskCount > 0 {
		fmt.Println()
		fmt.Println(" Delegation")
		for _, line := range renderDelegation(delegation) {
			fmt.Println(line)
		}
	}

	// Platform credits — account-level, so it shows even when no session
	// usage has been recorded.
	credits, signedIn := fetchPlatformCredits()
	printPlatformCreditsSection(credits, signedIn, os.Stdout)

	fmt.Println("──────────────────────────────────────────────────────────────────")
	fmt.Println()

	// Processed tokens summary line
	console.GlyphInfo.Fprintf(os.Stdout, "Processed: %s (%d prompt + %d completion)\n",
		formatTokens(processedTokens), processedPromptTokens, completionTokens)

	return nil
}

// usageJSONPayload is the JSON representation produced by /usage --json.
type usageJSONPayload struct {
	Model string `json:"model"`
	// BillingType is the effective billing model for the session
	// (pay_per_token / subscription / free / platform). Platform sessions
	// are metered in credits against the account, never in dollars.
	BillingType      string  `json:"billing_type,omitempty"`
	Turns            int     `json:"turns"`
	TotalTokens      int     `json:"total_tokens"`
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	CachedTokens     int     `json:"cached_tokens"`
	CacheWriteTokens int     `json:"cache_write_tokens"`
	ProcessedPrompt  int     `json:"processed_prompt_tokens"`
	ProcessedTotal   int     `json:"processed_total_tokens"`
	CurrentContext   int     `json:"current_context_tokens"`
	MaxContext       int     `json:"max_context_tokens"`
	ContextPct       float64 `json:"context_pct"`
	CachePct         float64 `json:"cache_pct"`
	TotalCost        float64 `json:"total_cost"`
	CostPerTurn      float64 `json:"cost_per_turn"`
	CacheSavings     float64 `json:"cache_savings"`
	// CacheSavingsKnown is false when no cached response could determine
	// savings (no actual cost and no usable catalog rate). Consumers must
	// render "unknown" rather than $0 in that case.
	CacheSavingsKnown  bool    `json:"cache_savings_known"`
	CacheEfficiencyPct float64 `json:"cache_efficiency_pct"`
	EstimatedResponses int     `json:"estimated_responses"`
	// RoleUsage is the per-role token/cost breakdown:
	// how much of the session's tokens and cost was attributed to
	// each model role. Empty (omitted) when no usage was recorded with a
	// role.
	RoleUsage []agent.RoleUsage `json:"role_usage,omitempty"`
	// Delegation is the session's delegated-work summary: the share of the
	// delegated work the worker model completed and the credits saved versus
	// running it on the coder model. TaskCount is 0 (no delegated work)
	// until a subagent task completes.
	Delegation agent.DelegationSummary `json:"delegation"`
	// PlatformCredits is the signed-in account's platform credit allocation:
	// plan, allowance/welcome/packs, and totals. Omitted when the user has
	// not signed in — no credits exist for a session without an account.
	PlatformCredits *platformauth.Credits `json:"platform_credits,omitempty"`
}

// ExecuteWithJSONOutput emits the usage dashboard data as JSON.
func (u *UsageCommand) ExecuteWithJSONOutput(args []string, chatAgent *agent.Agent, ctx *CommandContext) error {
	credits, _ := fetchPlatformCredits()
	if chatAgent == nil || chatAgent.GetTotalTokens() == 0 {
		payload := usageJSONPayload{}
		if chatAgent != nil {
			payload.BillingType = chatAgent.ResolveBillingType()
		}
		if credits != nil {
			payload.PlatformCredits = credits
		}
		return WriteJSONToOutput(payload)
	}
	payload := buildUsageJSONPayload(chatAgent)
	if credits != nil {
		payload.PlatformCredits = credits
	}
	return WriteJSONToOutput(payload)
}

// buildUsageJSONPayload assembles the /usage --json payload from the agent's
// metrics. It is factored out of ExecuteWithJSONOutput so tests can assert on
// the payload (including the per-role totals) without capturing
// stdout.
func buildUsageJSONPayload(chatAgent *agent.Agent) usageJSONPayload {
	totalTokens := chatAgent.GetTotalTokens()
	promptTokens := chatAgent.GetPromptTokens()
	completionTokens := chatAgent.GetCompletionTokens()
	cachedTokens := chatAgent.GetCachedTokens()
	cacheWriteTokens := chatAgent.GetCacheWriteTokens()
	currentContext := chatAgent.GetCurrentContextTokens()
	maxContext := chatAgent.GetMaxContextTokens()
	totalCost := chatAgent.GetTotalCost()
	iterations := chatAgent.GetCurrentIteration()
	cachedSavings := chatAgent.GetCachedCostSavings()
	estimatedResponses := chatAgent.GetEstimatedTokenResponses()

	processedPromptTokens := promptTokens - cachedTokens
	if processedPromptTokens < 0 {
		processedPromptTokens = 0
	}
	processedTokens := processedPromptTokens + completionTokens

	contextPct := 0.0
	if maxContext > 0 {
		contextPct = float64(currentContext) / float64(maxContext) * 100
	}

	cachePct := 0.0
	if promptTokens > 0 {
		cachePct = float64(cachedTokens) / float64(promptTokens) * 100
	}

	costPerTurn := 0.0
	if iterations > 0 {
		costPerTurn = totalCost / float64(iterations)
	}

	cacheEfficiencyPct := 0.0
	if totalTokens > 0 {
		cacheEfficiencyPct = float64(cachedTokens) / float64(totalTokens) * 100
	}

	return usageJSONPayload{
		Model:              chatAgent.GetModel(),
		BillingType:        chatAgent.ResolveBillingType(),
		Turns:              iterations,
		TotalTokens:        totalTokens,
		PromptTokens:       promptTokens,
		CompletionTokens:   completionTokens,
		CachedTokens:       cachedTokens,
		CacheWriteTokens:   cacheWriteTokens,
		ProcessedPrompt:    processedPromptTokens,
		ProcessedTotal:     processedTokens,
		CurrentContext:     currentContext,
		MaxContext:         maxContext,
		ContextPct:         contextPct,
		CachePct:           cachePct,
		TotalCost:          totalCost,
		CostPerTurn:        costPerTurn,
		CacheSavings:       cachedSavings,
		CacheSavingsKnown:  !chatAgent.GetCacheSavingsUnknown() || cachedSavings > 0,
		CacheEfficiencyPct: cacheEfficiencyPct,
		EstimatedResponses: estimatedResponses,
		RoleUsage:          chatAgent.GetRoleUsage(),
		Delegation:         chatAgent.GetDelegationSummary(),
	}
}

// renderDelegation renders the delegation summary as dashboard lines: the
// share of delegated work the worker model completed and the credits saved
// versus running it on the coder model. Savings show "unknown" when the
// coder model's rate could not be determined (never a fabricated $0).
func renderDelegation(d agent.DelegationSummary) []string {
	savings := fmt.Sprintf("$%.6f", d.CreditsSaved)
	if !d.CreditsSavedKnown {
		savings = "unknown"
	}
	return []string{
		fmt.Sprintf("   Worker model  %5.1f%% of delegated work (%d/%d tasks, %s tokens)",
			d.WorkerTokenShare*100, d.WorkerTaskCount, d.TaskCount, formatTokens(d.WorkerTokens)),
		fmt.Sprintf("   Credits saved %s vs coder model", savings),
	}
}

// renderBar returns a bar string of the given width showing the filled/total ratio.
// Uses █ for filled and ░ for empty segments.
// Edge cases: total=0 returns all empty; filled>=total returns all full.
func renderBar(filled, total, width int) string {
	if width <= 0 {
		return ""
	}
	if total <= 0 {
		return strings.Repeat("░", width)
	}
	if filled >= total {
		return strings.Repeat("█", width)
	}

	filledSegs := float64(filled) / float64(total) * float64(width)
	filledSegsInt := int(filledSegs)
	// Round if close to next segment
	if filledSegs-float64(filledSegsInt) >= 0.5 {
		filledSegsInt++
	}
	if filledSegsInt > width {
		filledSegsInt = width
	}
	if filledSegsInt < 0 {
		filledSegsInt = 0
	}

	return strings.Repeat("█", filledSegsInt) + strings.Repeat("░", width-filledSegsInt)
}

// formatTokens formats token counts for display:
// <1000: raw number, 1000-999999: X.Xk, 1M+: X.XM
func formatTokens(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	if n < 1000000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return fmt.Sprintf("%.1fM", float64(n)/1000000)
}

// getEfficiencyRating returns the appropriate glyph and text for cache efficiency.
// Thresholds match summary.go: ≥50% Excellent, ≥30% Good, ≥15% Average, <15% Low.
func getEfficiencyRating(efficiency float64) (console.Glyph, string) {
	switch {
	case efficiency >= 50:
		return console.GlyphSuccess, "Excellent"
	case efficiency >= 30:
		return console.GlyphSuccess, "Good"
	case efficiency >= 15:
		return console.GlyphWarning, "Average"
	default:
		return console.GlyphWarning, "Low"
	}
}
