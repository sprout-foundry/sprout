//go:build !js

package cmd

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/sprout-foundry/sprout/pkg/cliui"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/console"
	"github.com/sprout-foundry/sprout/pkg/credentials"
	"github.com/sprout-foundry/sprout/pkg/mcp"
	"github.com/sprout-foundry/sprout/pkg/testutil"
)

func TestResolvePreferredCustomProviderModelAllowsNumericSelection(t *testing.T) {
	models := []configuration.ProviderDiscoveryModel{
		{ID: "qwen3.5-4b"},
		{ID: "qwen3.5-35-A3B"},
	}

	selected, err := resolvePreferredCustomProviderModel("2", models)
	if err != nil {
		t.Fatalf("expected numeric selection to succeed, got error: %v", err)
	}
	if selected != "qwen3.5-35-A3B" {
		t.Fatalf("expected second discovered model, got %q", selected)
	}
}

func TestResolvePreferredCustomProviderModelRejectsUnknownName(t *testing.T) {
	models := []configuration.ProviderDiscoveryModel{
		{ID: "qwen3.5-4b"},
	}

	if _, err := resolvePreferredCustomProviderModel("missing-model", models); err == nil {
		t.Fatal("expected unknown discovered model to fail validation")
	}
}

// TestRunCustomModelAdd_NonInteractiveGuard confirms the wizard fails
// fast with a non-interactive error when stdin isn't a terminal.
// `go test` pipes stdin, so this test naturally exercises the guard
// path without needing to fake a TTY.
func TestRunCustomModelAdd_NonInteractiveGuard(t *testing.T) {
	err := runCustomModelAdd()
	if err == nil {
		t.Fatal("expected non-interactive error from runCustomModelAdd, got nil")
	}
	if !strings.Contains(err.Error(), "non-interactive") &&
		!strings.Contains(err.Error(), "interactive terminal") {
		t.Errorf("error should mention interactive terminal requirement, got: %v", err)
	}
}

// runCustomModelAddKnown needs to be exported so tests in the same package
// can drive it directly with synthetic readers.
func TestRunCustomModelAddKnown_NoAuthRequired(t *testing.T) {
	// A "no-auth" provider like ollama shouldn't prompt for credentials.
	known := configuration.KnownProviderInfo{
		Source:         "custom",
		Name:           "my-local",
		DisplayName:    "my-local",
		EnvVar:         "",
		RequiresAPIKey: false,
		Endpoint:       "http://localhost:11434/v1",
		DefaultModel:   "llama3",
	}

	// Pass an empty reader; the function should print a message and return
	// without reading any input.
	reader := bufio.NewReader(strings.NewReader(""))
	if err := runCustomModelAddKnown(reader, known); err != nil {
		t.Errorf("runCustomModelAddKnown returned error: %v", err)
	}
}

func TestRunCustomModelAddKnown_UserDeclines(t *testing.T) {
	// User says "n" to "Set the API key now?"
	known := configuration.KnownProviderInfo{
		Source:         "custom",
		Name:           "ai-worker",
		DisplayName:    "ai-worker",
		EnvVar:         "AI_WORKER_API_KEY",
		RequiresAPIKey: true,
		Endpoint:       "http://192.168.1.134:8033/v1/chat/completions",
		DefaultModel:   "qwen3.6-27b",
		ContextSize:    200000,
	}

	// Make sure env var is unset (we explicitly want the "no credentials
	// configured" path to fire)
	t.Setenv("AI_WORKER_API_KEY", "")

	// Configure test-only credential backend so this test doesn't touch
	// the real keyring/file store.
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	credentials.ResetStorageBackend()

	reader := bufio.NewReader(strings.NewReader("n\n"))
	if err := runCustomModelAddKnown(reader, known); err != nil {
		t.Errorf("runCustomModelAddKnown returned error: %v", err)
	}
}

func TestRunCustomModelAddKnown_EmptyKey(t *testing.T) {
	// User says "y" to set, then submits an empty key. Should be a no-op.
	known := configuration.KnownProviderInfo{
		Source:         "custom",
		Name:           "ai-worker",
		DisplayName:    "ai-worker",
		EnvVar:         "AI_WORKER_API_KEY",
		RequiresAPIKey: true,
		Endpoint:       "http://192.168.1.134:8033/v1/chat/completions",
		DefaultModel:   "qwen3.6-27b",
	}

	t.Setenv("AI_WORKER_API_KEY", "")
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	credentials.ResetStorageBackend()

	// "y" + empty key — should not store anything.
	stubReadSecret(t, "")
	reader := bufio.NewReader(strings.NewReader("y\n"))
	if err := runCustomModelAddKnown(reader, known); err != nil {
		t.Errorf("runCustomModelAddKnown returned error: %v", err)
	}

	// Verify no credential was stored.
	resolved, err := credentials.ResolveProvider("ai-worker")
	if err == nil && strings.TrimSpace(resolved.Value) != "" {
		t.Errorf("Expected no credential for ai-worker, got %q", resolved.Value)
	}
}
func TestRunCustomModelAddKnown_UserAcceptsAndStoresKey(t *testing.T) {
	// User says "y" to "Set the API key now?" and provides a non-empty key.
	// The credential should land in the active backend so `/provider
	// <name>` will resolve it on the next try.
	known := configuration.KnownProviderInfo{
		Source:         "custom",
		Name:           "ai-worker",
		DisplayName:    "ai-worker",
		EnvVar:         "AI_WORKER_API_KEY",
		RequiresAPIKey: true,
		Endpoint:       "http://192.168.1.134:8033/v1/chat/completions",
		DefaultModel:   "qwen3.6-27b",
		ContextSize:    200000,
	}

	t.Setenv("AI_WORKER_API_KEY", "")
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	credentials.ResetStorageBackend()

	// "y" + a real-looking key. The wizard should:
	//   1. Print "Set the API key for ai-worker now? [Y/n]"
	//   2. Read "y\n"
	//   3. Read the key without echo ("API key (input hidden):")
	//   4. Store via credentials.SetToActiveBackend
	//   5. Print "Stored credential for ai-worker"
	calls := stubReadSecret(t, "sk-test-12345")
	reader := bufio.NewReader(strings.NewReader("y\n"))
	if err := runCustomModelAddKnown(reader, known); err != nil {
		t.Fatalf("runCustomModelAddKnown returned error: %v", err)
	}

	// Verify the credential was stored.
	resolved, err := credentials.ResolveProvider("ai-worker")
	if err != nil {
		t.Fatalf("ResolveProvider failed: %v", err)
	}
	if strings.TrimSpace(resolved.Value) != "sk-test-12345" {
		t.Errorf("Expected stored credential sk-test-12345, got %q", resolved.Value)
	}
	if *calls != 1 {
		t.Errorf("the key must be read through the hidden-input reader exactly once, got %d reads", *calls)
	}
}

// =============================================================================
// Test helpers
// =============================================================================

// setupMCPTestEnv creates a temp config dir and saves/restores relevant env vars.
// Returns the temp dir path and a cleanup function.
func setupMCPTestEnv(t *testing.T) (string, func()) {
	t.Helper()
	tmpDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", tmpDir)
	// Clear github token to prevent auto-discovery adding servers
	t.Setenv("GITHUB_PERSONAL_ACCESS_TOKEN", "")
	// Disable auto-discovery to ensure empty server list in tests
	t.Setenv("SPROUT_MCP_AUTO_DISCOVER", "false")
	return tmpDir, func() {}
}

// shouldSkipIfRealMCPConfigExists skips the test if ~/.config/sprout/mcp_config.json
// already exists. Tests that modify the real MCP config cannot be safely isolated
// because pkg/mcp/config.go:getConfigDir() reads from ~/.config/sprout/ and does not
// respect $SPROUT_CONFIG.
func shouldSkipIfRealMCPConfigExists(t *testing.T) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "sprout", "mcp_config.json")); err == nil {
		t.Skipf("skipping: ~/.config/sprout/mcp_config.json exists; this test reads/loads the real MCP config")
	}
}

// replaceStdinWithClosedPipe replaces os.Stdin with a pipe whose write end is
// immediately closed (simulating EOF). Returns a restore function.
func replaceStdinWithClosedPipe(t *testing.T) (restore func()) {
	t.Helper()
	oldStdin := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("failed to create pipe: %v", err)
	}
	w.Close() // Immediately close write end to simulate EOF
	os.Stdin = r
	return func() {
		r.Close()
		os.Stdin = oldStdin
	}
}

// Test 1: runMCPList
// =============================================================================

func TestRunMCPList(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	out := testutil.CaptureStdout(t, func() {
		if err := runMCPList(); err != nil {
			t.Fatalf("runMCPList returned error: %v", err)
		}
	})

	// Should always print header regardless of config content
	if !strings.Contains(out, "MCP Configuration") {
		t.Errorf("expected 'MCP Configuration' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "Enabled:") {
		t.Errorf("expected 'Enabled:' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "Total servers:") {
		t.Errorf("expected 'Total servers:' in output, got:\n%s", out)
	}
}

// =============================================================================
// Test 2: runMCPTest with empty servers
// =============================================================================

func TestRunMCPTest_EmptyServers(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	// Replace stdin with closed pipe in case the function tries to read
	restoreStdin := replaceStdinWithClosedPipe(t)
	defer restoreStdin()

	// The "No MCP servers configured" outcome line and the "sprout mcp add"
	// hint go to stderr per the output conventions (glyph outcome + hint),
	// while any interactive setup prompts that follow go to stdout —
	// capture both and assert on the combined visible output.
	out := testutil.CaptureStdoutAndStderr(t, func() {
		if err := runMCPTest(""); err != nil {
			t.Fatalf("runMCPTest returned error: %v", err)
		}
	})

	if !strings.Contains(out, "No MCP servers configured") {
		t.Errorf("expected 'No MCP servers configured' in output, got:\n%s", out)
	}
	if !strings.Contains(out, "sprout mcp add") {
		t.Errorf("expected 'sprout mcp add' in output, got:\n%s", out)
	}
}

// =============================================================================
// Test 3: runMCPRemove with no servers
// =============================================================================

func TestRunMCPRemove_NoServers(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	// Replace stdin with closed pipe in case the function tries to read
	restoreStdin := replaceStdinWithClosedPipe(t)
	defer restoreStdin()

	var rmErr error
	out := testutil.CaptureStdout(t, func() {
		rmErr = runMCPRemove("")
	})

	if rmErr != nil {
		t.Errorf("runMCPRemove with empty servers should return nil, got: %v", rmErr)
	}

	if !strings.Contains(out, "No MCP servers configured") {
		t.Errorf("expected 'No MCP servers configured' in output, got:\n%s", out)
	}
}

// =============================================================================
// Test 4: runMCPTest with non-existent server
// =============================================================================

func TestRunMCPTest_NonExistentServer(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	err := runMCPTest("xyz-nonexistent-server-12345")
	if err == nil {
		t.Fatal("expected error for non-existent server, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error, got: %v", err)
	}
}

// =============================================================================
// Test 5: runMCPRemove with non-existent server
// =============================================================================

func TestRunMCPRemove_NonExistentServer(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	err := runMCPRemove("xyz-nonexistent-server-12345")
	if err == nil {
		t.Fatal("expected error for non-existent server, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' in error, got: %v", err)
	}
}

// =============================================================================
// Test 6: MCP command registration
// =============================================================================

func TestMCPCommandRegistration(t *testing.T) {
	// Verify mcpCmd is properly configured
	if mcpCmd.Use != "mcp" {
		t.Errorf("expected mcpCmd.Use = 'mcp', got %q", mcpCmd.Use)
	}
	if mcpCmd.Short == "" {
		t.Error("expected mcpCmd.Short to be set")
	}

	// Verify parent-child relationships
	expectedSubcommands := map[string]bool{
		"add":    false,
		"remove": false,
		"list":   false,
		"test":   false,
	}

	for _, cmd := range mcpCmd.Commands() {
		if _, ok := expectedSubcommands[cmd.Name()]; ok {
			expectedSubcommands[cmd.Name()] = true
		}
	}

	for name, found := range expectedSubcommands {
		if !found {
			t.Errorf("expected subcommand %q to be registered under mcpCmd", name)
		}
	}
}

func TestMCPSubcommandProperties(t *testing.T) {
	tests := []struct {
		name string
		cmd  *cobra.Command
		use  string
	}{
		{
			name: "mcpAddCmd",
			cmd:  mcpAddCmd,
			use:  "add",
		},
		{
			name: "mcpRemoveCmd",
			cmd:  mcpRemoveCmd,
			use:  "remove [server-name]",
		},
		{
			name: "mcpListCmd",
			cmd:  mcpListCmd,
			use:  "list",
		},
		{
			name: "mcpTestCmd",
			cmd:  mcpTestCmd,
			use:  "test [server-name]",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.cmd == nil {
				t.Fatalf("command %q is nil", tt.name)
			}
			if tt.cmd.Use != tt.use {
				t.Errorf("expected Use = %q, got %q", tt.use, tt.cmd.Use)
			}
			if tt.cmd.Short == "" {
				t.Errorf("expected Short to be set for %q", tt.name)
			}
			if tt.cmd.Run == nil && tt.cmd.RunE == nil {
				t.Errorf("expected Run or RunE to be set for %q", tt.name)
			}
		})
	}
}

// =============================================================================
// Test 7: setupGitMCPServer with EOF stdin
// =============================================================================

func TestSetupGitMCPServer_EOFStdin(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	restoreStdin := replaceStdinWithClosedPipe(t)
	defer restoreStdin()

	mcpCfg := mcp.MCPConfig{
		Servers: make(map[string]mcp.MCPServerConfig),
		Enabled: true,
	}

	err := setupGitMCPServer(&mcpCfg, bufio.NewReader(os.Stdin))
	if err == nil {
		t.Fatal("expected error from setupGitMCPServer with EOF stdin, got nil")
	}
	errMsg := strings.ToLower(err.Error())
	if !strings.Contains(errMsg, "read") && !strings.Contains(errMsg, "eof") {
		t.Errorf("expected read/eof error, got: %v", err)
	}
}

// =============================================================================
// Test 9: setupCustomMCPServer with EOF stdin
// =============================================================================

func TestSetupCustomMCPServer_EOFStdin(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	restoreStdin := replaceStdinWithClosedPipe(t)
	defer restoreStdin()

	mcpCfg := mcp.MCPConfig{
		Servers: make(map[string]mcp.MCPServerConfig),
		Enabled: true,
	}
	registry := mcp.NewMCPServerRegistry()

	err := setupCustomMCPServer(&mcpCfg, bufio.NewReader(os.Stdin), registry)
	if err == nil {
		t.Fatal("expected error from setupCustomMCPServer with EOF stdin, got nil")
	}
	errMsg := strings.ToLower(err.Error())
	if !strings.Contains(errMsg, "read") && !strings.Contains(errMsg, "eof") {
		t.Errorf("expected read/eof error, got: %v", err)
	}
}

// =============================================================================
// guidedSetupFor dispatch tests
//
// These verify that the three rich guided setup functions (Git, Playwright,
// Chrome DevTools) are reachable from the `mcp add` flow — the picker shows
// these template IDs and runMCPAdd dispatches via guidedSetupFor. Each
// template ID that the registry exposes for these servers must map to the
// corresponding guided flow.
// =============================================================================

func TestGuidedSetupFor_AllTemplateIDsDispatched(t *testing.T) {
	// Every template ID that should route to a guided flow, mapped to the
	// function that must handle it. Both the canonical registry IDs and any
	// aliases (e.g. "git") are covered.
	cases := []struct {
		templateID string
	}{
		{"git"},
		{"git-uvx"},
		{"playwright"},
		{"chrome-devtools"},
	}
	for _, tc := range cases {
		t.Run(tc.templateID, func(t *testing.T) {
			fn, ok := guidedSetupFor(tc.templateID)
			if !ok {
				t.Fatalf("guidedSetupFor(%q) returned ok=false; this guided flow is unreachable from `mcp add`", tc.templateID)
			}
			if fn == nil {
				t.Fatalf("guidedSetupFor(%q) returned nil function", tc.templateID)
			}
		})
	}
}

func TestGuidedSetupFor_GenericTemplateIDsHaveNoGuidedFlow(t *testing.T) {
	// Generic templates route to the generic template-driven path, not a
	// guided flow, so guidedSetupFor must return ok=false for them.
	for _, id := range []string{"http-generic", "stdio-generic", "", "unknown"} {
		if _, ok := guidedSetupFor(id); ok {
			t.Errorf("guidedSetupFor(%q) should return ok=false", id)
		}
	}
}

func TestGuidedSetupFor_EveryGuidedSetupFunctionIsReachable(t *testing.T) {
	// All three guided setup functions must be reachable AND mapped to the
	// correct function. Build a set of the functions reached across all known
	// guided template IDs and confirm each of the three setup functions
	// appears at least once. We identify the function by a distinctive
	// install-method option string (printed via promptInstallMethod -> fmt,
	// which is reliably captured) rather than the banner, since the banner
	// is printed via differing mechanisms (console.GlyphInfo vs fmt.Println)
	// across flows.
	cases := []struct {
		templateID string
		wantOption string // distinctive substring in the captured install picker
		wantName   string // logical name for the seen-set
	}{
		{"git", "uvx (recommended)", "git"},
		{"playwright", "Official Playwright MCP Server", "playwright"},
		{"chrome-devtools", "Default settings (recommended)", "chrome-devtools"},
	}
	seen := map[string]bool{}
	for _, tc := range cases {
		fn, ok := guidedSetupFor(tc.templateID)
		if !ok || fn == nil {
			t.Fatalf("guidedSetupFor(%q) returned ok=%v fn=nil", tc.templateID, ok)
		}
		mcpCfg := mcp.MCPConfig{Servers: make(map[string]mcp.MCPServerConfig), Enabled: true}
		// "\n" advances past any pre-picker prompt (e.g. git reads the repo
		// path before its picker); the subsequent read hits EOF and the flow
		// returns an error/cancel, but the picker has already printed.
		out := testutil.CaptureStdout(t, func() {
			_ = fn(&mcpCfg, bufio.NewReader(strings.NewReader("\n")))
		})
		if !strings.Contains(out, tc.wantOption) {
			t.Errorf("guidedSetupFor(%q) did not show expected option %q; got:\n%s", tc.templateID, tc.wantOption, out)
		}
		seen[tc.wantName] = true
	}
	for _, name := range []string{"git", "playwright", "chrome-devtools"} {
		if !seen[name] {
			t.Errorf("guided setup function %q was never reached by any template ID", name)
		}
	}
}

// =============================================================================
// Direct coverage: setupPlaywrightMCPServer & setupChromeDevToolsMCPServer
// with EOF stdin (mirrors the existing setupGit EOF test).
// =============================================================================

func TestSetupPlaywrightMCPServer_EOFStdin(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	mcpCfg := mcp.MCPConfig{
		Servers: make(map[string]mcp.MCPServerConfig),
		Enabled: true,
	}

	err := setupPlaywrightMCPServer(&mcpCfg, bufio.NewReader(strings.NewReader("")))
	if err == nil {
		t.Fatal("expected error from setupPlaywrightMCPServer with EOF stdin, got nil")
	}
	errMsg := strings.ToLower(err.Error())
	if !strings.Contains(errMsg, "read") && !strings.Contains(errMsg, "eof") {
		t.Errorf("expected read/eof error, got: %v", err)
	}
}

func TestSetupChromeDevToolsMCPServer_EOFStdin(t *testing.T) {
	_, cleanup := setupMCPTestEnv(t)
	defer cleanup()

	shouldSkipIfRealMCPConfigExists(t)

	mcpCfg := mcp.MCPConfig{
		Servers: make(map[string]mcp.MCPServerConfig),
		Enabled: true,
	}

	err := setupChromeDevToolsMCPServer(&mcpCfg, bufio.NewReader(strings.NewReader("")))
	if err == nil {
		t.Fatal("expected error from setupChromeDevToolsMCPServer with EOF stdin, got nil")
	}
	errMsg := strings.ToLower(err.Error())
	if !strings.Contains(errMsg, "read") && !strings.Contains(errMsg, "eof") {
		t.Errorf("expected read/eof error, got: %v", err)
	}
}

// =============================================================================
// Registry: playwright template is present (needed so the picker shows it).
// =============================================================================

func TestNewMCPServerRegistry_HasPlaywrightTemplate(t *testing.T) {
	r := mcp.NewMCPServerRegistry()
	tmpl, ok := r.GetTemplate("playwright")
	if !ok {
		t.Fatal("expected 'playwright' template in registry so it appears in the mcp add picker")
	}
	if tmpl.Type != "stdio" {
		t.Errorf("expected playwright template type 'stdio', got %q", tmpl.Type)
	}
}

// The prompt is the shared composer label; the model is shown in the footer.
func TestBuildPromptPrefix(t *testing.T) {
	want := console.ComposerPrefix(console.ComposerIdle)
	for _, model := range []string{"", "claude-opus-4-7"} {
		if got := cliui.BuildPromptPrefix(model); got != want {
			t.Errorf("cliui.BuildPromptPrefix(%q) = %q, want %q", model, got, want)
		}
	}
}

// SP-048-5c
func TestCompactTokens(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		{-5, "0"},
		{0, "0"},
		{42, "42"},
		{999, "999"},
		{1000, "1.0k"},
		{1500, "1.5k"},
		{12345, "12.3k"},
	}
	for _, c := range cases {
		if got := cliui.CompactTokens(c.in); got != c.want {
			t.Errorf("cliui.CompactTokens(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

// SP-048-5c
func TestCompactTokens_Boundaries(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		// Exactly 10_000 → "10.0k"
		{10000, "10.0k"},
		// 99_999 → "100.0k" (rounded)
		{99999, "100.0k"},
		// 1_000_000 → "1000.0k"
		{1_000_000, "1000.0k"},
		// Precision: 1001 → "1.0k" (truncates to 1 decimal)
		{1001, "1.0k"},
		// Precision: 1009 → "1.0k"
		{1009, "1.0k"},
		// Precision: 1010 → "1.0k"
		{1010, "1.0k"},
		// Precision: 1050 → "1.1k" (rounds up)
		{1050, "1.1k"},
	}
	for _, c := range cases {
		if got := cliui.CompactTokens(c.in); got != c.want {
			t.Errorf("cliui.CompactTokens(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

// SP-048-5c
func TestCompactCost(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{-0.5, "$0.00"},
		{0.0, "$0.0000"},
		{0.0023, "$0.0023"},
		{0.05, "$0.050"},
		{0.999, "$0.999"},
		{1.0, "$1.00"},
		{12.34, "$12.34"},
	}
	for _, c := range cases {
		if got := cliui.CompactCost(c.in); got != c.want {
			t.Errorf("cliui.CompactCost(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// SP-048-5c
func TestCompactDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{200 * time.Millisecond, "200ms"},
		{999 * time.Millisecond, "999ms"},
		{time.Second, "1.0s"},
		{2500 * time.Millisecond, "2.5s"},
		{59*time.Second + 999*time.Millisecond, "60.0s"},
		{75 * time.Second, "1m15s"},
		{125 * time.Second, "2m5s"},
	}
	for _, c := range cases {
		if got := cliui.CompactDuration(c.in); got != c.want {
			t.Errorf("cliui.CompactDuration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// SP-048-5a
func TestHumanizeAge(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{30 * time.Second, "just now"},
		{2 * time.Minute, "2m ago"},
		{59 * time.Minute, "59m ago"},
		{2 * time.Hour, "2h ago"},
		{23 * time.Hour, "23h ago"},
		{25 * time.Hour, "1d ago"},
		{5 * 24 * time.Hour, "5d ago"},
	}
	for _, c := range cases {
		if got := humanizeAge(c.in); got != c.want {
			t.Errorf("humanizeAge(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// SP-048-5a
func TestShouldShowTurnStats(t *testing.T) {
	// In a test harness, stderr is not a TTY (no terminal attached), so
	// cliui.ShouldShowTurnStats() must return false. This is correct: the
	// function checks stderr (not stdout) because the turn summary
	// writes to os.Stderr.
	if cliui.ShouldShowTurnStats() {
		t.Error("cliui.ShouldShowTurnStats() should return false in a non-TTY test environment")
	}
}

// SP-048-5a
func TestTruncateLabel(t *testing.T) {
	cases := []struct {
		s    string
		max  int
		want string
	}{
		{"", 10, ""},
		{"short", 10, "short"},
		{"exactlyten", 10, "exactlyten"},
		{"over the limit by a lot", 10, "over the …"},
		{"x", 1, "x"},
		{"longer", 1, "l"},
	}
	for _, c := range cases {
		if got := truncateLabel(c.s, c.max); got != c.want {
			t.Errorf("truncateLabel(%q, %d) = %q, want %q", c.s, c.max, got, c.want)
		}
	}
}

// SP-048-5b
func TestFirstRunState_RoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	statePath := filepath.Join(tmpDir, ".sprout", "state.json")

	// Missing file → ReadFile error → nil state, error returned.
	if _, err := loadFirstRunState(statePath); err == nil {
		t.Error("loadFirstRunState should return an error when file doesn't exist")
	}

	// Save and reload.
	in := &sproutState{
		SeenFirstRunHint: []string{"/home/u/proj-a", "/home/u/proj-b"},
	}
	if err := saveFirstRunState(statePath, in); err != nil {
		t.Fatalf("saveFirstRunState: %v", err)
	}
	out, err := loadFirstRunState(statePath)
	if err != nil {
		t.Fatalf("loadFirstRunState: %v", err)
	}
	if len(out.SeenFirstRunHint) != 2 ||
		out.SeenFirstRunHint[0] != "/home/u/proj-a" ||
		out.SeenFirstRunHint[1] != "/home/u/proj-b" {
		t.Errorf("round-trip mismatch: %+v", out.SeenFirstRunHint)
	}

	// File should be valid JSON.
	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read raw: %v", err)
	}
	var verify map[string]any
	if err := json.Unmarshal(raw, &verify); err != nil {
		t.Errorf("file is not valid JSON: %v", err)
	}
}

// SP-048-5c
func TestCompactCost_Boundaries(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		// Exactly at the 0.01 threshold → switches from 4-decimal to 3-decimal
		{0.0099, "$0.0099"},
		{0.01, "$0.010"},
		{0.011, "$0.011"},
		// 0.9999 < 1.0 so uses $%.3f, which rounds to $1.000 (format rounding, not threshold)
		{0.9999, "$1.000"},
		// Exactly at the 1.0 threshold → switches from 3-decimal to 2-decimal
		{1.0, "$1.00"},
		{1.001, "$1.00"},
		// Large costs
		{100.50, "$100.50"},
		{999.99, "$999.99"},
		{1234.56, "$1234.56"},
	}
	for _, c := range cases {
		if got := cliui.CompactCost(c.in); got != c.want {
			t.Errorf("cliui.CompactCost(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// SP-048-5c
func TestCompactDuration_Boundaries(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		// Zero duration
		{0, "0ms"},
		// Negative duration: Milliseconds() returns negative value, not clamped
		{-1 * time.Second, "-1000ms"},
		// Exact 1000ms boundary: should render as "1.0s" not "1000ms"
		{1000 * time.Millisecond, "1.0s"},
		// 59.9s still seconds
		{59900 * time.Millisecond, "59.9s"},
		// Exactly 1 minute
		{60 * time.Second, "1m0s"},
		// Just over 1 minute
		{61 * time.Second, "1m1s"},
		// Large duration: hours with remainder
		{3*time.Hour + 30*time.Minute + 45*time.Second, "210m45s"},
	}
	for _, c := range cases {
		if got := cliui.CompactDuration(c.in); got != c.want {
			t.Errorf("cliui.CompactDuration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
