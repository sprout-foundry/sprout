package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/agent"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
)

// newAgentForUsageTest builds an agent against an isolated config dir (the
// primary agent is the coder role) so the /usage per-role assertions never
// touch the real config or a live provider.
func newAgentForUsageTest(t *testing.T) *agent.Agent {
	t.Helper()
	mgr, cleanup := configuration.NewTestManager(t)
	t.Cleanup(cleanup)
	client := agent.NewMockLLMProviderWithLimit(128_000)
	chatAgent, err := agent.NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient failed: %v", err)
	}
	t.Cleanup(func() { chatAgent.Shutdown() })
	return chatAgent
}

// TestUsageJSONPayload_IncludesRoleUsage pins that the /usage --json payload
// carries the per-role token/cost totals.
func TestUsageJSONPayload_IncludesRoleUsage(t *testing.T) {
	chatAgent := newAgentForUsageTest(t)
	if got := chatAgent.GetRole(); got == "" {
		t.Fatalf("precondition: agent role = %q, want non-empty (coder)", got)
	}

	// One model call on the agent's own role.
	chatAgent.TrackMetricsFromResponse(100, 50, 150, 0.01, 0, 0, 0, 0)

	payload := buildUsageJSONPayload(chatAgent)
	if len(payload.RoleUsage) == 0 {
		t.Fatalf("payload.RoleUsage is empty, want the per-role totals")
	}
	var found bool
	for _, ru := range payload.RoleUsage {
		if ru.Role != chatAgent.GetRole() {
			continue
		}
		found = true
		if ru.PromptTokens != 100 || ru.CompletionTokens != 50 || ru.Tokens != 150 {
			t.Errorf("%s role tokens = %+v, want 100 prompt / 50 completion / 150 total", ru.Role, ru)
		}
	}
	if !found {
		t.Errorf("payload.RoleUsage = %+v, want an entry for role %q", payload.RoleUsage, chatAgent.GetRole())
	}
}

// TestUsageJSONPayload_EmptyRoleUsage pins that an agent with no role-attributed
// usage yields an empty (nil) RoleUsage, and the dashboard renders without
// error (the empty case must not break the layout).
func TestUsageJSONPayload_EmptyRoleUsage(t *testing.T) {
	chatAgent := newAgentForUsageTest(t)

	payload := buildUsageJSONPayload(chatAgent)
	if len(payload.RoleUsage) != 0 {
		t.Errorf("no-usage agent RoleUsage = %+v, want empty", payload.RoleUsage)
	}

	// The dashboard renders the no-data case without error.
	cmd := &UsageCommand{}
	if err := cmd.Execute(nil, chatAgent); err != nil {
		t.Errorf("Execute (no usage) returned error: %v", err)
	}
}

func TestUsageCommand_Name(t *testing.T) {
	cmd := &UsageCommand{}
	if got := cmd.Name(); got != "usage" {
		t.Errorf("Name() = %q, want %q", got, "usage")
	}
}

func TestUsageCommand_Description(t *testing.T) {
	cmd := &UsageCommand{}
	desc := cmd.Description()
	if desc == "" {
		t.Error("Description() returned empty string")
	}
}

func TestRenderBar_HalfFilled(t *testing.T) {
	bar := renderBar(50, 100, 16)
	if len([]rune(bar)) != 16 {
		t.Fatalf("bar rune count = %d, want 16", len([]rune(bar)))
	}

	fullCount := strings.Count(bar, "█")
	emptyCount := strings.Count(bar, "░")
	if fullCount != 8 {
		t.Errorf("full segments = %d, want 8", fullCount)
	}
	if emptyCount != 8 {
		t.Errorf("empty segments = %d, want 8", emptyCount)
	}
}

func TestRenderBar_Empty(t *testing.T) {
	bar := renderBar(0, 100, 16)
	if len([]rune(bar)) != 16 {
		t.Fatalf("bar rune count = %d, want 16", len([]rune(bar)))
	}
	if bar != strings.Repeat("░", 16) {
		t.Errorf("bar = %q, want all empty", bar)
	}
}

func TestRenderBar_Full(t *testing.T) {
	bar := renderBar(100, 100, 16)
	if len([]rune(bar)) != 16 {
		t.Fatalf("bar rune count = %d, want 16", len([]rune(bar)))
	}
	if bar != strings.Repeat("█", 16) {
		t.Errorf("bar = %q, want all full", bar)
	}
}

func TestRenderBar_ZeroDivision(t *testing.T) {
	bar := renderBar(0, 0, 16)
	if len([]rune(bar)) != 16 {
		t.Fatalf("bar rune count = %d, want 16", len([]rune(bar)))
	}
	if bar != strings.Repeat("░", 16) {
		t.Errorf("bar = %q, want all empty (zero division)", bar)
	}
}

func TestRenderBar_ExceedsTotal(t *testing.T) {
	bar := renderBar(200, 100, 16)
	if bar != strings.Repeat("█", 16) {
		t.Errorf("bar = %q, want all full when filled > total", bar)
	}
}

func TestRenderBar_ZeroWidth(t *testing.T) {
	bar := renderBar(50, 100, 0)
	if bar != "" {
		t.Errorf("bar = %q, want empty string for width=0", bar)
	}
}

func TestRenderBar_Rounding(t *testing.T) {
	// 33/100 * 16 = 5.28 → rounds to 5
	bar := renderBar(33, 100, 16)
	fullCount := strings.Count(bar, "█")
	if fullCount != 5 {
		t.Errorf("full segments = %d, want 5 (33%% of 16)", fullCount)
	}

	// 67/100 * 16 = 10.72 → rounds to 11
	bar = renderBar(67, 100, 16)
	fullCount = strings.Count(bar, "█")
	if fullCount != 11 {
		t.Errorf("full segments = %d, want 11 (67%% of 16)", fullCount)
	}
}

func TestFormatTokens_Raw(t *testing.T) {
	tests := []struct {
		input  int
		expect string
	}{
		{0, "0"},
		{1, "1"},
		{999, "999"},
		{847, "847"},
	}
	for _, tt := range tests {
		if got := formatTokens(tt.input); got != tt.expect {
			t.Errorf("formatTokens(%d) = %q, want %q", tt.input, got, tt.expect)
		}
	}
}

func TestFormatTokens_Kilo(t *testing.T) {
	tests := []struct {
		input  int
		expect string
	}{
		{1000, "1.0k"},
		{47200, "47.2k"},
		{999999, "1000.0k"},
	}
	for _, tt := range tests {
		if got := formatTokens(tt.input); got != tt.expect {
			t.Errorf("formatTokens(%d) = %q, want %q", tt.input, got, tt.expect)
		}
	}
}

func TestFormatTokens_Mega(t *testing.T) {
	tests := []struct {
		input  int
		expect string
	}{
		{1000000, "1.0M"},
		{1200000, "1.2M"},
		{5500000, "5.5M"},
	}
	for _, tt := range tests {
		if got := formatTokens(tt.input); got != tt.expect {
			t.Errorf("formatTokens(%d) = %q, want %q", tt.input, got, tt.expect)
		}
	}
}

func TestGetEfficiencyRating(t *testing.T) {
	tests := []struct {
		efficiency float64
		wantText   string
		wantGlyph  string // "success" or "warning"
	}{
		{60, "Excellent", "success"},
		{50, "Excellent", "success"},
		{40, "Good", "success"},
		{30, "Good", "success"},
		{25, "Average", "warning"},
		{15, "Average", "warning"},
		{10, "Low", "warning"},
		{0, "Low", "warning"},
	}
	for _, tt := range tests {
		glyph, text := getEfficiencyRating(tt.efficiency)
		if text != tt.wantText {
			t.Errorf("efficiency=%.0f: text = %q, want %q", tt.efficiency, text, tt.wantText)
		}
		runeVal := glyph.Rune()
		// GlyphSuccess is ✓, GlyphWarning is ⚠
		if tt.wantGlyph == "success" && runeVal != "✓" {
			t.Errorf("efficiency=%.0f: glyph rune = %q, want success glyph (✓)", tt.efficiency, runeVal)
		}
		if tt.wantGlyph == "warning" && runeVal != "⚠" {
			t.Errorf("efficiency=%.0f: glyph rune = %q, want warning glyph (⚠)", tt.efficiency, runeVal)
		}
	}
}

func TestExecute_NilAgent(t *testing.T) {
	// Nil agent should handle gracefully (empty state message)
	cmd := &UsageCommand{}
	err := cmd.Execute(nil, nil)
	if err != nil {
		t.Errorf("Execute with nil agent returned error: %v", err)
	}
}

func TestExecute_ZeroTokens(t *testing.T) {
	// We can't easily mock an Agent with zero tokens in a unit test,
	// but we verify the command struct is valid
	cmd := &UsageCommand{}
	if cmd.Name() != "usage" {
		t.Error("command name mismatch")
	}
}

// TestUsageJSONPayload_CacheSavingsUnknown pins that the /usage --json payload
// flags savings as unknown when no cached response could determine a value,
// rather than reporting a misleading 0.
func TestUsageJSONPayload_CacheSavingsUnknown(t *testing.T) {
	chatAgent := newAgentForUsageTest(t)
	// A cached response with no actual cost and no resolvable catalog rate.
	chatAgent.TrackMetricsFromResponse(100, 50, 150, 0, 30, 0, 0, 0)

	if got := chatAgent.GetCachedCostSavings(); got != 0 {
		t.Fatalf("precondition: savings = %f, want 0", got)
	}
	payload := buildUsageJSONPayload(chatAgent)
	if payload.CacheSavingsKnown {
		t.Errorf("CacheSavingsKnown = true, want false (savings undeterminable)")
	}
}

// TestUsageJSONPayload_CacheSavingsKnown pins that a determinable savings value
// reports as known.
func TestUsageJSONPayload_CacheSavingsKnown(t *testing.T) {
	chatAgent := newAgentForUsageTest(t)
	// Seed a known catalog rate for the agent's session model so the
	// catalog-rate path determines savings.
	api.ResetPricingResolver()
	t.Cleanup(api.ResetPricingResolver)
	api.SeedPricingForTest("mock", "mock-model", 0.2, 0.6, 0.006)

	chatAgent.TrackMetricsFromResponse(100, 50, 150, 0.01, 30, 0, 0, 0)

	payload := buildUsageJSONPayload(chatAgent)
	if !payload.CacheSavingsKnown {
		t.Errorf("CacheSavingsKnown = false, want true when the catalog rate determines savings")
	}
	if payload.CacheSavings <= 0 {
		t.Errorf("CacheSavings = %f, want > 0 from the seeded catalog rate", payload.CacheSavings)
	}
}

// TestUsageRender_ShowsUnknownNotZero captures the /usage dashboard and pins
// that an undeterminable savings figure renders as "unknown", never "$0".
func TestUsageRender_ShowsUnknownNotZero(t *testing.T) {
	chatAgent := newAgentForUsageTest(t)
	chatAgent.TrackMetricsFromResponse(100, 50, 150, 0, 30, 0, 0, 0)

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	var buf bytes.Buffer
	drained := make(chan struct{})
	go func() {
		_, _ = buf.ReadFrom(r)
		close(drained)
	}()

	cmd := &UsageCommand{}
	err := cmd.Execute(nil, chatAgent)

	_ = w.Close()
	os.Stdout = old
	<-drained
	output := buf.String()

	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if !strings.Contains(output, "unknown") {
		t.Errorf("dashboard output missing \"unknown\" savings label:\n%s", output)
	}
	if strings.Contains(output, "Cache savings  $0.000000") {
		t.Errorf("dashboard rendered misleading $0.000000 savings:\n%s", output)
	}
}

// TestUsageJSONPayload_IncludesDelegation pins that the /usage --json payload
// carries the delegation summary (the share of delegated work the worker model
// did and the credits saved). With no delegated work yet it reports zero tasks
// and, trivially, $0 saved (known, because there is no worker work to measure).
func TestUsageJSONPayload_IncludesDelegation(t *testing.T) {
	chatAgent := newAgentForUsageTest(t)

	payload := buildUsageJSONPayload(chatAgent)
	if payload.Delegation.TaskCount != 0 {
		t.Errorf("Delegation.TaskCount = %d, want 0 (no delegated work yet)", payload.Delegation.TaskCount)
	}
	if !payload.Delegation.CreditsSavedKnown {
		t.Errorf("Delegation.CreditsSavedKnown = false, want true when there is no worker work to measure")
	}
	if payload.Delegation.CreditsSaved != 0 {
		t.Errorf("Delegation.CreditsSaved = %f, want 0 with no delegated work", payload.Delegation.CreditsSaved)
	}
	// The delegation object must survive the JSON round-trip (the host reads
	// it from the payload), not be omitted.
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	if !strings.Contains(string(b), `"delegation"`) {
		t.Errorf("payload JSON missing the delegation object:\n%s", string(b))
	}
}

// TestRenderDelegation pins the dashboard text for the delegation summary: the
// worker share of delegated work and the credits saved, with "unknown" (never
// $0) when the coder rate could not be determined.
func TestRenderDelegation(t *testing.T) {
	known := agent.DelegationSummary{
		TaskCount: 4, WorkerTaskCount: 3, TotalTokens: 1000, WorkerTokens: 750,
		WorkerTokenShare: 0.75, CreditsSaved: 0.042, CreditsSavedKnown: true,
	}
	knownLines := strings.Join(renderDelegation(known), "\n")
	if !strings.Contains(knownLines, "75.0% of delegated work (3/4 tasks") {
		t.Errorf("known summary missing worker share line:\n%s", knownLines)
	}
	if !strings.Contains(knownLines, "$0.042000") {
		t.Errorf("known summary missing the credited saving amount:\n%s", knownLines)
	}

	unknown := agent.DelegationSummary{
		TaskCount: 2, WorkerTaskCount: 2, TotalTokens: 200, WorkerTokens: 200,
		WorkerTokenShare: 1.0, CreditsSaved: 0, CreditsSavedKnown: false,
	}
	unknownLines := strings.Join(renderDelegation(unknown), "\n")
	if !strings.Contains(unknownLines, "unknown") {
		t.Errorf("unknown summary must render the savings as \"unknown\":\n%s", unknownLines)
	}
	if strings.Contains(unknownLines, "$0.000000") {
		t.Errorf("unknown summary must not fabricate a $0.000000 saving:\n%s", unknownLines)
	}
}

// newPlatformAgentForUsageTest builds a mock-backed agent on the platform
// client type, so the platform billing resolution applies without touching
// the network.
func newPlatformAgentForUsageTest(t *testing.T) *agent.Agent {
	t.Helper()
	mgr, cleanup := configuration.NewTestManager(t)
	t.Cleanup(cleanup)
	client := agent.NewMockLLMProviderWithLimit(128_000)
	chatAgent, err := agent.NewAgentWithClient(client, api.PlatformClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient (platform) failed: %v", err)
	}
	t.Cleanup(func() { chatAgent.Shutdown() })
	return chatAgent
}

// TestExecute_PlatformBillingShowsCredits pins that a platform-billed
// session renders the cost line as "credits", not the misleading $0.000000
// the pay-per-token path would print for an unbilled session.
func TestExecute_PlatformBillingShowsCredits(t *testing.T) {
	chatAgent := newPlatformAgentForUsageTest(t)
	if got := chatAgent.ResolveBillingType(); got != agent.BillingPlatform {
		t.Fatalf("precondition: billing type = %q, want the platform billing model", got)
	}
	chatAgent.TrackMetricsFromResponse(100, 50, 150, 0, 0, 0, 0, 0)

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	var buf bytes.Buffer
	drained := make(chan struct{})
	go func() {
		_, _ = buf.ReadFrom(r)
		close(drained)
	}()

	cmd := &UsageCommand{}
	err := cmd.Execute(nil, chatAgent)

	_ = w.Close()
	os.Stdout = old
	<-drained
	output := buf.String()

	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if !strings.Contains(output, "credits") {
		t.Errorf("cost line missing the \"credits\" annotation:\n%s", output)
	}
	if strings.Contains(output, "$0.000000") {
		t.Errorf("platform session rendered misleading $0.000000 cost:\n%s", output)
	}
}

// TestUsageJSONPayload_IncludesBillingType pins that the --json payload
// carries the session's billing model.
func TestUsageJSONPayload_IncludesBillingType(t *testing.T) {
	platformAgent := newPlatformAgentForUsageTest(t)
	platformAgent.TrackMetricsFromResponse(100, 50, 150, 0, 0, 0, 0, 0)
	payload := buildUsageJSONPayload(platformAgent)
	if payload.BillingType != agent.BillingPlatform {
		t.Errorf("BillingType = %q, want %q", payload.BillingType, agent.BillingPlatform)
	}

	testAgent := newAgentForUsageTest(t)
	testAgent.TrackMetricsFromResponse(100, 50, 150, 0.01, 0, 0, 0, 0)
	payload2 := buildUsageJSONPayload(testAgent)
	if payload2.BillingType != agent.BillingPayPerToken {
		t.Errorf("BillingType = %q, want %q", payload2.BillingType, agent.BillingPayPerToken)
	}
}

// TestExecuteJSONOutput_PlatformBillingType pins that the no-usage JSON
// path also reports the billing model, so a fresh platform session's
// payload is distinguishable from a pay-per-token one.
func TestExecuteJSONOutput_PlatformBillingType(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	chatAgent := newPlatformAgentForUsageTest(t)
	cmd := &UsageCommand{}

	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w
	var buf bytes.Buffer
	drained := make(chan struct{})
	go func() {
		_, _ = buf.ReadFrom(r)
		close(drained)
	}()
	err := cmd.ExecuteWithJSONOutput(nil, chatAgent, nil)
	_ = w.Close()
	os.Stdout = old
	<-drained
	if err != nil {
		t.Fatalf("ExecuteWithJSONOutput returned error: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("payload not JSON: %v\n%s", err, buf.String())
	}
	if got := payload["billing_type"]; got != agent.BillingPlatform {
		t.Errorf("billing_type = %v, want %q", got, agent.BillingPlatform)
	}
	if _, present := payload["platform_credits"]; present {
		t.Error("platform_credits should be omitted for a signed-out session")
	}
}
