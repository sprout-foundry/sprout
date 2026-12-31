package agent

import (
	"testing"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPersonaToolsCatalogIsAuthoritative verifies the post-override-removal
// contract: GetSubagentType returns the catalog-defined AllowedTools for built-in
// personas. Users cannot persist a partial override; the catalog is the source
// of truth at load time.
func TestPersonaToolsCatalogIsAuthoritative(t *testing.T) {
	cfg := configuration.NewConfig()

	persona := cfg.GetSubagentType("orchestrator")
	require.NotNil(t, persona, "orchestrator persona should exist in catalog")

	// Verify the orchestrator carries its canonical aliases (SP-050 collapse).
	assert.Equal(t, []string{"orchestration", "repo_orchestrator", "repo_operator", "git_orchestrator"}, persona.Aliases)

	// Verify the catalog ships the full tool list, not a truncated one.
	expectedTools := []string{
		"shell_command",
		"git",
		"read_file",
		"write_file",
		"edit_file",
		"write_structured_file",
		"patch_structured_file",
		"search",
		"browse_url",
		"web_search",
		"fetch_url",
		"run_subagent",
		"run_parallel_subagents",
		"view_history",
		"rollback_changes",
		"list_skills",
		"activate_skill",
		// Registry names, not the display names used in the system prompt and
		// /help. The allowlist is matched against tool.Function.Name with an
		// exact string compare (filterToolsByName), and the handlers register
		// as todo_write / todo_read with no aliases — so the previous
		// "TodoWrite" / "TodoRead" entries matched nothing and filtered the
		// todo tools out of every persona, including the default orchestrator.
		// Verified: an allowlist of ["TodoWrite","TodoRead"] admits zero tools.
		"todo_write",
		"todo_read",
		"manage_memory",
		"browser_profile",
	}
	for _, tool := range expectedTools {
		assert.Contains(t, persona.AllowedTools, tool, "orchestrator catalog should include %s", tool)
	}
}

// TestBrowserProfileOfferedWhereBrowseURLIs pins the grant: browser_profile is
// a sibling of browse_url, so every catalog persona offered browse_url is
// offered browser_profile (the headed-profile lifecycle plus the profile
// argument browse_url takes). Without it the tool is filtered out of the
// turn's registry entirely — the model sees "not available" although the
// handler, registration and headed launch path are all in place. Confined
// personas keep browse_url but read-only (planner) or neither (dev_planner),
// and browser_profile is refused for them at execution too; read-only
// personas without browse_url keep neither.
func TestBrowserProfileOfferedWhereBrowseURLIs(t *testing.T) {
	cfg := configuration.NewConfig()
	for _, id := range []string{"orchestrator", "general", "coder", "tester", "researcher", "coordinator", "designer"} {
		persona := cfg.GetSubagentType(id)
		require.NotNil(t, persona, "%s persona should exist in catalog", id)
		assert.Contains(t, persona.AllowedTools, "browse_url", "%s should carry browse_url", id)
		assert.Contains(t, persona.AllowedTools, "browser_profile", "%s should carry browser_profile alongside browse_url", id)
	}
	for _, id := range []string{"planner", "dev_planner", "reviewer", "worker"} {
		persona := cfg.GetSubagentType(id)
		require.NotNil(t, persona, "%s persona should exist in catalog", id)
		assert.NotContains(t, persona.AllowedTools, "browser_profile", "%s must not carry browser_profile", id)
	}
}

// TestRuntimePersonaMutationVisibleViaGetSubagentType verifies that in-memory
// mutations of the SubagentTypes map (used by `sprout automate` workflow
// overrides and test fixtures) are visible to GetSubagentType. These mutations
// are not persisted to disk — they live only for the current process.
func TestRuntimePersonaMutationVisibleViaGetSubagentType(t *testing.T) {
	cfg := configuration.NewConfig()

	// Inject a runtime-only persona (the pattern used by workflow overrides
	// and unit tests that need a synthetic fixture).
	cfg.SubagentTypes["test_runtime_only"] = configuration.SubagentType{
		ID:           "test_runtime_only",
		Name:         "Runtime Only",
		Enabled:      true,
		AllowedTools: []string{"shell_command", "read_file"},
	}

	persona := cfg.GetSubagentType("test_runtime_only")
	require.NotNil(t, persona, "runtime-injected persona should be retrievable")
	assert.Equal(t, "Runtime Only", persona.Name)
	assert.Equal(t, []string{"shell_command", "read_file"}, persona.AllowedTools)
}

// TestPersonaAliasesResolveToSameEntry verifies aliases resolve consistently.
func TestPersonaAliasesResolveToSameEntry(t *testing.T) {
	cfg := configuration.NewConfig()

	primary := cfg.GetSubagentType("orchestrator")
	require.NotNil(t, primary)
	alias := cfg.GetSubagentType("repo_orchestrator")
	require.NotNil(t, alias, "legacy alias repo_orchestrator should resolve to orchestrator")

	assert.Equal(t, primary.ID, alias.ID)
	assert.Equal(t, primary.Name, alias.Name)
	assert.Equal(t, primary.AllowedTools, alias.AllowedTools)
}

// TestDisabledPersonaReturnsNil verifies that personas listed in
// Config.DisabledPersonas are filtered out by GetSubagentType.
func TestDisabledPersonaReturnsNil(t *testing.T) {
	cfg := configuration.NewConfig()

	require.NotNil(t, cfg.GetSubagentType("orchestrator"), "orchestrator should exist before disable")

	cfg.SetPersonaDisabled("orchestrator", true)
	assert.Nil(t, cfg.GetSubagentType("orchestrator"), "disabled persona should return nil")

	cfg.SetPersonaDisabled("orchestrator", false)
	assert.NotNil(t, cfg.GetSubagentType("orchestrator"), "re-enabled persona should return non-nil")
}
