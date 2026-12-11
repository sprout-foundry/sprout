package agent

import "github.com/sprout-foundry/sprout/pkg/mcp"

// SetSessionMCPManager adopts a manager whose servers were dialled for one
// session by the caller (the ACP layer), instead of the agent's own config.
//
// The agent keeps its config's servers: initializeMCP still walks mcp_config
// and config.MCP into the same manager, and the session's servers take part in
// tool discovery and calls exactly like them. The names in sessionServers mark
// those servers as session-owned, so initializeMCP never re-adds them under a
// colliding config name and reconcileMCPServers never removes or restarts them
// (no config file describes them). The agent stops them on Shutdown along with
// every other server in the manager.
//
// Call before the first query: it swaps the manager and marks the sub-manager
// as not inherited.
func (a *Agent) SetSessionMCPManager(mgr mcp.MCPManager, sessionServers map[string]bool) {
	if a == nil || a.mcpSub == nil || mgr == nil {
		return
	}
	owned := make(map[string]bool, len(sessionServers))
	for name := range sessionServers {
		owned[name] = true
	}
	if owner, ok := a.mcpSub.(*AgentMCPManager); ok {
		owner.setSessionServers(owned)
	}
	a.mcpSub.LockInit()
	defer a.mcpSub.UnlockInit()
	a.mcpSub.SetManager(mgr)
	a.mcpSub.SetInherited(false)
	a.mcpSub.SetInitialized(false)
	a.mcpSub.SetToolsCache(nil)
}

// sessionOwnedMCPServers returns the session-owned server names, or nil.
func (a *Agent) sessionOwnedMCPServers() map[string]bool {
	owner, ok := a.mcpSub.(SessionMCPOwner)
	if !ok {
		return nil
	}
	return owner.SessionOwnedMCPServers()
}

// sessionOwnedMCPToolNames returns the advertised MCP tool names whose server
// is session-owned. A session-owned server's tools are dialled for one session
// by the caller (the ACP layer) and carry no config file behind them, so the
// persona roster must not narrow them the way it narrows config-registered
// servers: for a core persona, an allowed_tools entry is simply unavailable.
// A custom persona is still held to its `mcp` selectors (SP-175), the same
// rule that gates config-registered servers. The SP-170 authorization gate
// still decides whether a call runs.
func (a *Agent) sessionOwnedMCPToolNames() map[string]struct{} {
	owned := a.sessionOwnedMCPServers()
	if len(owned) == 0 {
		return nil
	}
	custom := a.customPersonaActive()
	out := make(map[string]struct{})
	for _, t := range a.getMCPTools() {
		name := t.Function.Name
		server, actualTool, err := a.resolveMCPToolIdentity(name)
		if err != nil {
			continue
		}
		if !owned[server] {
			continue
		}
		if custom && !a.personaMCPAllows(server, actualTool) {
			continue
		}
		out[name] = struct{}{}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
