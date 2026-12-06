package agent

// Session-owned servers: dialled for one session by the ACP layer. They
// live in the agent's manager alongside config servers, but carry no config
// file behind them, so initializeMCP never re-adds them under a colliding
// config name and reconcileMCPServers never removes or restarts them.

import (
	"context"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// writeSessionConfig writes a minimal temp config whose MCP servers are the
// given set, and returns the manager. The caller must t.Setenv("SPROUT_CONFIG")
// is handled by the helper.
func writeSessionConfig(t *testing.T, servers map[string]mcp.MCPServerConfig) *configuration.Manager {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", dir)
	// Auto-discovery would add servers this test never accounted for.
	t.Setenv("SPROUT_MCP_AUTO_DISCOVER", "false")

	mgr, err := configuration.NewManagerWithDir(dir)
	if err != nil {
		t.Fatalf("NewManagerWithDir: %v", err)
	}
	if err := mgr.UpdateConfig(func(c *configuration.Config) error {
		c.MCP.Enabled = true
		c.MCP.AutoDiscover = false
		c.MCP.Servers = servers
		return nil
	}); err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	return mgr
}

// SetSessionMCPManager swaps the manager, marks ownership, and resets the
// init/cache state so initializeMCP re-runs and the first getMCPTools reads
// the session's servers, not a stale cache.
func TestSetSessionMCPManagerSwapsManagerAndMarksOwnership(t *testing.T) {
	a := newIsolatedTestAgent(t)
	defer a.Shutdown()

	mgr := &listManager{servers: []mcp.MCPServer{
		&probeServer{name: "fixture", running: true, tools: []mcp.MCPTool{
			{Name: "echo", Description: "Echo", ServerName: "fixture"},
		}},
	}}
	a.SetSessionMCPManager(mgr, map[string]bool{"fixture": true})

	if got := a.mcpSub.GetManager(); got != mgr {
		t.Fatalf("manager = %v, want the session manager", got)
	}
	if got := a.sessionOwnedMCPServers(); !got["fixture"] || len(got) != 1 {
		t.Fatalf("sessionOwnedMCPServers = %v, want fixture only", got)
	}
	if a.mcpSub.IsInherited() {
		t.Error("the session manager must not look inherited")
	}
	if a.mcpSub.IsInitialized() {
		t.Error("the session manager must start uninitialized")
	}
	if a.mcpSub.GetToolsCache() != nil {
		t.Error("the tool cache must be cleared")
	}

	// The roster carries the session's tool, through the same path the
	// model sees.
	tools := a.getMCPTools()
	if len(tools) != 1 || tools[0].Function.Name != "mcp_fixture_echo" {
		t.Fatalf("getMCPTools = %+v, want mcp_fixture_echo", tools)
	}
}

// A session-owned server is not re-added by initializeMCP when a config
// entry of the same name exists: the session dial is the authority.
func TestInitializeMCPSkipsSessionOwnedCollision(t *testing.T) {
	mgr := newMockMCPManager()
	a := newIsolatedTestAgent(t)
	defer a.Shutdown()
	a.configManager = writeSessionConfig(t, map[string]mcp.MCPServerConfig{
		"fixture": {Name: "fixture", Type: "stdio", Command: "sprout-no-such-mcp-binary"},
	})
	a.SetSessionMCPManager(mgr, map[string]bool{"fixture": true})

	if err := a.initializeMCP(); err != nil {
		t.Fatalf("initializeMCP: %v", err)
	}
	if len(mgr.servers) != 0 {
		t.Fatalf("initializeMCP re-added the session-owned server: %v", mgr.servers)
	}
}

// reconcileMCPServers leaves a session-owned server alone: it is neither
// removed for being "no longer in config" nor restarted.
func TestReconcileKeepsSessionOwnedServer(t *testing.T) {
	a := newIsolatedTestAgent(t)
	defer a.Shutdown()
	a.configManager = writeSessionConfig(t, map[string]mcp.MCPServerConfig{})

	mock := newMockMCPManager()
	mock.servers["fixture"] = mcp.MCPServerConfig{Name: "fixture", Type: "stdio", Command: "sprout-no-such-mcp-binary"}
	a.SetSessionMCPManager(mock, map[string]bool{"fixture": true})

	if err := a.reconcileMCPServers(context.Background()); err != nil {
		t.Fatalf("reconcileMCPServers: %v", err)
	}
	if _, exists := mock.servers["fixture"]; !exists {
		t.Fatalf("session-owned server was removed by reconcile: %v", mock.servers)
	}
	if mock.removeCalls.Load() != 0 {
		t.Errorf("reconcile removed the session-owned server (%d remove calls)", mock.removeCalls.Load())
	}
	if mock.addCalls.Load() != 0 {
		t.Errorf("reconcile re-added the session-owned server (%d add calls)", mock.addCalls.Load())
	}
}
