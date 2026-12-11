package agent

// Tests for the seed-registry MCP bridge: advertised MCP tools must be
// registered into the per-turn seed registry (so the model can actually
// call them) with execution routed through executeMCPTool, and the
// server's inputSchema must be overlaid onto the advertised definition.

import (
	"context"
	"strings"
	"testing"

	core "github.com/sprout-foundry/seed/core"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/mcp"
)

func TestSeedRegistryMCP_AdvertisedToolsAreRegistered(t *testing.T) {
	mgr := &listManager{servers: []mcp.MCPServer{
		&probeServer{
			name:    "testy",
			running: true,
			tools: []mcp.MCPTool{
				{Name: "echo", Description: "Echo text", ServerName: "testy"},
				{Name: "add", Description: "Add numbers", ServerName: "testy"},
			},
		},
	}}
	a := &Agent{mcpSub: NewAgentMCPManager()}
	a.mcpSub.SetManager(mgr)

	registry := NewSeedToolRegistry(a)
	if !registry.HasTool("mcp_testy_echo") {
		t.Fatal("mcp_testy_echo was not registered into the seed registry")
	}
	if !registry.HasTool("mcp_testy_add") {
		t.Fatal("mcp_testy_add was not registered into the seed registry")
	}
}

func TestSeedRegistryMCP_CallRoutesThroughExecuteMCPTool(t *testing.T) {
	rec := &callRecordingManager{result: &mcp.MCPToolCallResult{
		Content: []mcp.MCPContent{{Type: "text", Text: "echo: hi"}},
	}}
	mgr := &listManager{
		servers: []mcp.MCPServer{
			&probeServer{name: "testy", running: true, tools: []mcp.MCPTool{
				{Name: "echo", Description: "Echo text", ServerName: "testy"},
			}},
		},
		rec: rec,
	}
	// The seed registry must exist for the bridge; executeMCPTool talks to
	// the recording manager.
	a := &Agent{mcpSub: NewAgentMCPManager()}
	a.mcpSub.SetManager(mgr)

	// allowlist testy__echo so the SP-170 gate passes without a prompt.
	cfgMgr, cleanup := configuration.NewTestManager(t)
	defer cleanup()
	if err := cfgMgr.UpdateConfigNoSave(func(cfg *configuration.Config) error {
		cfg.ApprovedMCPTools = append(cfg.ApprovedMCPTools, "testy__echo")
		return nil
	}); err != nil {
		t.Fatalf("seed allowlist: %v", err)
	}
	a.configManager = cfgMgr

	registry := NewSeedToolRegistry(a)
	results := registry.Execute(context.Background(), []core.ToolCall{{
		ID: "call1",
		Function: core.ToolCallFunction{
			Name:      "mcp_testy_echo",
			Arguments: `{"text": "hi"}`,
		},
	}})
	if len(results) != 1 {
		t.Fatalf("expected one result, got %d", len(results))
	}
	if !strings.Contains(results[0].Content, "echo: hi") {
		t.Errorf("expected the server's reply, got %q", results[0].Content)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.lastTool != "echo" || rec.lastServer != "testy" {
		t.Errorf("call did not reach the manager as testy/echo: %s/%s", rec.lastServer, rec.lastTool)
	}
}

func TestSeedRegistryMCP_OverlayRestoresFullSchema(t *testing.T) {
	schema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"filter": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"status": map[string]interface{}{"type": "string", "enum": []string{"open", "closed"}},
				},
			},
			"tags": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
		},
		"required": []interface{}{"filter"},
	}
	mgr := &listManager{servers: []mcp.MCPServer{
		&probeServer{name: "testy", running: true, tools: []mcp.MCPTool{
			{Name: "query", Description: "Query", ServerName: "testy", InputSchema: schema},
		}},
	}}
	a := &Agent{mcpSub: NewAgentMCPManager()}
	a.mcpSub.SetManager(mgr)

	registry := NewSeedToolRegistry(a)
	// The production path advertises tools through the executor stack
	// (repeatGuardExecutor → steerFlush → registry), where the MCP schema
	// overlay runs; registry.GetTools() alone carries only the flat params.
	exec := newRepeatGuardExecutor(registry, a)
	list := exec.GetTools()
	var advertised *core.Tool
	for i := range list {
		if list[i].Function.Name == "mcp_testy_query" {
			advertised = &list[i]
			break
		}
	}
	if advertised == nil {
		t.Fatal("mcp_testy_query not advertised")
	}
	params, ok := advertised.Function.Parameters.(map[string]interface{})
	if !ok || params["properties"] == nil {
		t.Fatalf("expected the server's schema overlaid, got %v", advertised.Function.Parameters)
	}
	props := params["properties"].(map[string]interface{})
	filter, ok := props["filter"].(map[string]interface{})
	if !ok || filter["properties"] == nil {
		t.Errorf("nested schema lost: %v", props)
	}
	tags, ok := props["tags"].(map[string]interface{})
	if !ok || tags["items"] == nil {
		t.Errorf("array item schema lost: %v", props)
	}
}
