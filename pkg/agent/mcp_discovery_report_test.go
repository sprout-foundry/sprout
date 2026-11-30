package agent

// Tests for MCP discovery diagnostics: mcp_refresh list must report what
// each server actually serves (tool counts, discovery errors) instead of
// only the configuration, and mcp_tools list must distinguish "no servers"
// from "servers failing discovery" so an agent can tell a wrong URL or
// rejected auth from an empty server.

import (
	"context"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// probeServer is a minimal mcp.MCPServer whose tool list and health are
// scripted per test.
type probeServer struct {
	name      string
	running   bool
	autoStart bool
	tools     []mcp.MCPTool
	listErr   error
}

func (s *probeServer) Start(ctx context.Context) error { return nil }
func (s *probeServer) Stop(ctx context.Context) error  { return nil }
func (s *probeServer) IsRunning() bool                 { return s.running }
func (s *probeServer) GetName() string                 { return s.name }
func (s *probeServer) GetConfig() mcp.MCPServerConfig {
	return mcp.MCPServerConfig{Name: s.name, AutoStart: s.autoStart}
}
func (s *probeServer) Initialize(ctx context.Context) error { return nil }
func (s *probeServer) ListTools(ctx context.Context) ([]mcp.MCPTool, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.tools, nil
}
func (s *probeServer) CallTool(ctx context.Context, request mcp.MCPToolCallRequest) (*mcp.MCPToolCallResult, error) {
	return &mcp.MCPToolCallResult{}, nil
}
func (s *probeServer) ListResources(ctx context.Context) ([]mcp.MCPResource, error) {
	return nil, nil
}
func (s *probeServer) ReadResource(ctx context.Context, uri string) (*mcp.MCPContent, error) {
	return nil, nil
}
func (s *probeServer) ListPrompts(ctx context.Context) ([]mcp.MCPPrompt, error) {
	return nil, nil
}
func (s *probeServer) GetPrompt(ctx context.Context, name string, args map[string]interface{}) (*mcp.MCPContent, error) {
	return nil, nil
}

// listManager returns a fixed server set from ListServers, and routes
// GetAllTools/CallTool through those servers (GetAllTools) or a recording
// manager (CallTool, when rec is set).
type listManager struct {
	servers []mcp.MCPServer
	rec     *callRecordingManager
}

func (m *listManager) AddServer(config mcp.MCPServerConfig) error  { return nil }
func (m *listManager) RemoveServer(name string) error              { return nil }
func (m *listManager) GetServer(name string) (mcp.MCPServer, bool) { return nil, false }
func (m *listManager) ListServers() []mcp.MCPServer                { return m.servers }
func (m *listManager) StartAll(ctx context.Context) error          { return nil }
func (m *listManager) StopAll(ctx context.Context) error           { return nil }
func (m *listManager) GetAllTools(ctx context.Context) ([]mcp.MCPTool, error) {
	var out []mcp.MCPTool
	for _, srv := range m.servers {
		if !srv.IsRunning() {
			continue
		}
		tools, err := srv.ListTools(ctx)
		if err != nil {
			continue
		}
		out = append(out, tools...)
	}
	return out, nil
}
func (m *listManager) CallTool(ctx context.Context, serverName, toolName string, args map[string]interface{}) (*mcp.MCPToolCallResult, error) {
	if m.rec != nil {
		return m.rec.CallTool(ctx, serverName, toolName, args)
	}
	return nil, nil
}

func TestMCPList_ReportsToolCountsAndDiscoveryErrors(t *testing.T) {
	mgr := &listManager{servers: []mcp.MCPServer{
		&probeServer{
			name:    "healthy",
			running: true,
			tools: []mcp.MCPTool{
				{Name: "create_business", Description: "create one"},
				{Name: "list_businesses", Description: "list them"},
			},
		},
		&probeServer{
			name:    "broken",
			running: true,
			listErr: context.DeadlineExceeded,
		},
		&probeServer{name: "stopped", running: false},
	}}
	a := &Agent{mcpSub: NewAgentMCPManager()}
	a.mcpSub.SetManager(mgr)

	out, err := handleMCPList(context.Background(), a)
	if err != nil {
		t.Fatalf("handleMCPList failed: %v", err)
	}

	for _, want := range []string{
		`"tool_count": 2`,
		`"tools": [`,
		"create_business",
		`"tools_error": "context deadline exceeded"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("list output missing %q:\n%s", want, out)
		}
	}
	// The stopped server is reported as not running, without a tools error.
	if strings.Contains(out, `"name": "stopped"`) && strings.Contains(out, `"tools_error": ""`) {
		t.Errorf("stopped server should carry no tools_error:\n%s", out)
	}
	if !strings.Contains(out, `context deadline exceeded`) {
		t.Errorf("the broken server's error should appear:\n%s", out)
	}
}

func TestMCPToolsList_NoServersVsBrokenServers(t *testing.T) {
	t.Run("no servers configured", func(t *testing.T) {
		a := &Agent{mcpSub: NewAgentMCPManager()}
		out, err := a.handleMCPToolsCommand(map[string]interface{}{"action": "list"})
		if err != nil {
			t.Fatalf("list failed: %v", err)
		}
		if !strings.Contains(out, "No MCP servers configured") {
			t.Errorf("expected the no-servers message, got %q", out)
		}
	})

	t.Run("running server with failed discovery names the failure", func(t *testing.T) {
		mgr := &listManager{servers: []mcp.MCPServer{
			&probeServer{name: "budget-thing", running: true, listErr: context.DeadlineExceeded},
		}}
		a := &Agent{mcpSub: NewAgentMCPManager()}
		a.mcpSub.SetManager(mgr)

		out, err := a.handleMCPToolsCommand(map[string]interface{}{"action": "list"})
		if err != nil {
			t.Fatalf("list failed: %v", err)
		}
		if !strings.Contains(out, "budget-thing: running but tools/list failed") {
			t.Errorf("expected the per-server failure to be named, got %q", out)
		}
		if !strings.Contains(out, "mcp_refresh refresh") {
			t.Errorf("expected the recovery hint, got %q", out)
		}
	})

	t.Run("stopped auto_start server says how to start it", func(t *testing.T) {
		mgr := &listManager{servers: []mcp.MCPServer{
			&probeServer{name: "stopped-srv", running: false, autoStart: true},
		}}
		a := &Agent{mcpSub: NewAgentMCPManager()}
		a.mcpSub.SetManager(mgr)

		out, err := a.handleMCPToolsCommand(map[string]interface{}{"action": "list"})
		if err != nil {
			t.Fatalf("list failed: %v", err)
		}
		if !strings.Contains(out, "stopped-srv: stopped") {
			t.Errorf("expected the stopped server named, got %q", out)
		}
	})
}
