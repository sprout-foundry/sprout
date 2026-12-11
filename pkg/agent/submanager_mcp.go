package agent

import (
	"sync"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// MCPSubManager manages all MCP-related state for an Agent.
type MCPSubManager interface {
	GetManager() mcp.MCPManager
	SetManager(mgr mcp.MCPManager)
	GetToolsCache() []api.Tool
	SetToolsCache(tools []api.Tool)
	IsInitialized() bool
	SetInitialized(initialized bool)
	GetInitError() error
	SetInitError(err error)
	LockInit()
	UnlockInit()
	// IsInherited reports whether this sub-manager shares another agent's
	// MCP manager instead of owning one. An inherited sub-manager must not
	// stop servers on shutdown: the servers belong to the parent, which is
	// still using them.
	IsInherited() bool
	SetInherited(inherited bool)
	// Disk-mtime of the last per-turn MCP config change check (Unix
	// nanoseconds; 0 = never checked).
	GetDiskMCPConfigMtime() int64
	SetDiskMCPConfigMtime(nano int64)
}

// SessionMCPOwner is implemented by sub-managers that also report the MCP
// servers a session dialled for this agent alone. Such servers are registered
// in the same manager as the config's, but they are not in any config file:
// initializeMCP and reconcileMCPServers must leave them exactly as they are.
type SessionMCPOwner interface {
	SessionOwnedMCPServers() map[string]bool
}

// AgentMCPManager implements MCPSubManager.
type AgentMCPManager struct {
	// managerMu guards manager. An inherited sub-manager shares its pointer
	// with the parent agent, so a read here can race with a write on another
	// agent — the pointer decides which server set a tool call reaches.
	managerMu    sync.RWMutex
	manager      mcp.MCPManager
	toolsCacheMu sync.RWMutex // protects toolsCache
	toolsCache   []api.Tool
	stateMu      sync.RWMutex // protects initialized + initErr + inherited
	initialized  bool
	initErr      error
	inherited    bool
	initMu       sync.Mutex
	// diskMCPConfigMtime is the mtime (Unix ns) of the mcp_config.json the
	// last per-turn change check reconciled against; 0 = never checked.
	// Guarded by stateMu.
	diskMCPConfigMtime int64
	// confirmEach holds "server/tool" for the tools whose server asks that
	// every call be approved (mcp.MCPTool.ConfirmEachCall); nil until the
	// tool list was read.
	confirmEachMu sync.RWMutex
	confirmEach   map[string]bool
	// sessionServers names the MCP servers this agent dialled for one ACP
	// session (nil for an agent that owns none). Guarded by stateMu.
	sessionServers map[string]bool
}

// SessionOwnedMCPServers returns the set of MCP server names the agent owns on
// behalf of its session, or nil when it owns none.
func (m *AgentMCPManager) SessionOwnedMCPServers() map[string]bool {
	m.stateMu.RLock()
	defer m.stateMu.RUnlock()
	return m.sessionServers
}

// setSessionServers records the session-owned server names.
func (m *AgentMCPManager) setSessionServers(servers map[string]bool) {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	m.sessionServers = servers
}

// setConfirmEachCall records which tools need approval on every call.
func (m *AgentMCPManager) setConfirmEachCall(tools []mcp.MCPTool) {
	set := make(map[string]bool)
	for _, t := range tools {
		if t.ConfirmEachCall() {
			set[t.ServerName+"/"+t.Name] = true
		}
	}
	m.confirmEachMu.Lock()
	m.confirmEach = set
	m.confirmEachMu.Unlock()
}

// confirmEachCall reports whether server/tool needs approval on every call;
// known is false until the tool list was read.
func (m *AgentMCPManager) confirmEachCall(server, tool string) (confirm, known bool) {
	m.confirmEachMu.RLock()
	defer m.confirmEachMu.RUnlock()
	if m.confirmEach == nil {
		return false, false
	}
	return m.confirmEach[server+"/"+tool], true
}

// NewAgentMCPManager creates a new AgentMCPManager with default values.
func NewAgentMCPManager() *AgentMCPManager {
	return &AgentMCPManager{
		manager:    mcp.NewMCPManager(nil),
		toolsCache: nil,
	}
}

func (m *AgentMCPManager) GetManager() mcp.MCPManager {
	m.managerMu.RLock()
	defer m.managerMu.RUnlock()
	return m.manager
}

func (m *AgentMCPManager) SetManager(mgr mcp.MCPManager) {
	m.managerMu.Lock()
	defer m.managerMu.Unlock()
	m.manager = mgr
}

func (m *AgentMCPManager) GetToolsCache() []api.Tool {
	m.toolsCacheMu.RLock()
	defer m.toolsCacheMu.RUnlock()
	return m.toolsCache
}

func (m *AgentMCPManager) SetToolsCache(tools []api.Tool) {
	m.toolsCacheMu.Lock()
	defer m.toolsCacheMu.Unlock()
	m.toolsCache = tools
}

func (m *AgentMCPManager) IsInitialized() bool {
	m.stateMu.RLock()
	defer m.stateMu.RUnlock()
	return m.initialized
}

func (m *AgentMCPManager) SetInitialized(initialized bool) {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	m.initialized = initialized
}

func (m *AgentMCPManager) GetInitError() error {
	m.stateMu.RLock()
	defer m.stateMu.RUnlock()
	return m.initErr
}

func (m *AgentMCPManager) SetInitError(err error) {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	m.initErr = err
}

func (m *AgentMCPManager) LockInit() {
	m.initMu.Lock()
}

func (m *AgentMCPManager) UnlockInit() {
	m.initMu.Unlock()
}

// IsInherited reports whether the manager is shared with another agent.
func (m *AgentMCPManager) IsInherited() bool {
	m.stateMu.RLock()
	defer m.stateMu.RUnlock()
	return m.inherited
}

// SetInherited records that the manager is shared with another agent.
func (m *AgentMCPManager) SetInherited(inherited bool) {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	m.inherited = inherited
}

// GetDiskMCPConfigMtime returns the mtime (Unix nanoseconds) of the MCP
// config file the last per-turn change check saw, or 0 when no check has
// run yet.
func (m *AgentMCPManager) GetDiskMCPConfigMtime() int64 {
	m.stateMu.RLock()
	defer m.stateMu.RUnlock()
	return m.diskMCPConfigMtime
}

// SetDiskMCPConfigMtime records the mtime a change check reconciled against.
func (m *AgentMCPManager) SetDiskMCPConfigMtime(nano int64) {
	m.stateMu.Lock()
	defer m.stateMu.Unlock()
	m.diskMCPConfigMtime = nano
}
