package agent

// seed_registry_mcp.go — bridges direct MCP tools into the per-turn seed
// registry.
//
// The seed registry is built from handler-based tools only, and MCP tools
// never entered it: discovery (getMCPTools) produced api.Tool definitions
// for the model-facing roster, but nothing registered an executor for them,
// so a call the model made to mcp_<server>_<tool> never ran. The mcp_tools
// meta-tool remained as the only route, and a model that never learned
// about it saw a configured server it could not call at all.
//
// Registration happens per turn alongside the roster: the same filters
// decide both what is advertised and what is executable, so the model is
// never offered a tool it cannot call. Execution routes through
// executeMCPTool, which carries the persona MCP gate (SP-175) and the
// authorization prompt (SP-170) — the same gates a call would face on any
// other route — plus untrusted-content framing (SP-169).

import (
	"context"
	"strings"
	"time"

	core "github.com/sprout-foundry/seed/core"
)

// mcpBridgeCallCeiling bounds a bridged MCP call. The transport applies its
// own (config Timeout, default 2m) limit first; this ceiling only stops a
// wedged call from holding the turn open forever.
const mcpBridgeCallCeiling = 5 * time.Minute

// registerMCPTools adds each MCP tool the agent's roster advertises to the
// seed registry with a handler that executes through executeMCPTool, plus
// the mcp_tools meta-tool when the roster advertises it. The roster is the
// single filter point: a tool filtered out of the model's view is also not
// callable, and an advertised tool is always executable. The allowlist sets
// are the seed registry's own narrowing (LCM, persona, provider, query
// tools); they are applied again here so a direct registry execution cannot
// reach an MCP tool the agent's narrowing excludes.
func registerMCPTools(registry *core.ToolRegistry, agent *Agent,
	allowSet, personaSet, providerSet, querySet map[string]struct{}) {
	registerBridgedMCPFromRoster(registry, agent, allowSet, personaSet, providerSet, querySet)
	registerMCPMetaToolFromRoster(registry, agent, allowSet, personaSet, providerSet, querySet)
}

// mcpToolAdmitted reports whether every active narrowing admits the tool
// name. A nil set imposes no restriction, matching the handler-based loop
// in newSeedToolRegistryWithPublisher.
func mcpToolAdmitted(sets []map[string]struct{}, name string) bool {
	for _, set := range sets {
		if set != nil && !toolAllowed(set, name) {
			return false
		}
	}
	return true
}

// registerBridgedMCPFromRoster registers the MCP tools the agent's final
// roster advertises (getOptimizedToolDefinitions already applied the LCM,
// persona, provider and query-tool filters). Registering from the roster —
// not from the raw discovery list — is the invariant the seed registry
// tests pin: the model is never offered a tool it cannot call, and never
// gets a callable tool that was filtered out of its view.
func registerBridgedMCPFromRoster(registry *core.ToolRegistry, agent *Agent,
	allowSet, personaSet, providerSet, querySet map[string]struct{}) {
	sets := []map[string]struct{}{allowSet, personaSet, providerSet, querySet}
	sessionOwned := map[string]bool{}
	if !agent.personaOwnsToolSet() {
		for name := range agent.sessionOwnedMCPToolNames() {
			sessionOwned[name] = true
		}
	}
	for _, t := range agent.getOptimizedToolDefinitions(nil) {
		name := t.Function.Name
		if !strings.HasPrefix(name, "mcp_") || name == "mcp_tools" || name == "mcp_refresh" {
			continue
		}
		if !sessionOwned[name] && !mcpToolAdmitted(sets, name) {
			continue
		}
		if registry.HasTool(name) {
			continue
		}
		if err := registry.Register(core.ToolConfig{
			Name:            name,
			Description:     t.Function.Description,
			Parameters:      flatParamsFromSchema(t.Function.Parameters),
			Handler:         mcpBridgeHandler(agent, name),
			Timeout:         mcpBridgeCallCeiling,
			SafeForParallel: false,
		}); err != nil {
			if agent.debug {
				agent.Logger().Debug("failed to register MCP tool %s into the seed registry: %v", name, err)
			}
		}
	}
}

// registerMCPMetaToolFromRoster registers the mcp_tools meta-tool when the
// roster advertises it (BuildToolDefinitions adds it as a synthetic entry,
// and the persona/LCM/provider filters decide whether it survives). It has
// no handler in the tool registry, so without this registration a model
// calling it got "unknown tool".
func registerMCPMetaToolFromRoster(registry *core.ToolRegistry, agent *Agent,
	allowSet, personaSet, providerSet, querySet map[string]struct{}) {
	advertised := false
	for _, t := range agent.getOptimizedToolDefinitions(nil) {
		if t.Function.Name == "mcp_tools" {
			advertised = true
			break
		}
	}
	if !advertised || registry.HasTool("mcp_tools") {
		return
	}
	if !mcpToolAdmitted([]map[string]struct{}{allowSet, personaSet, providerSet, querySet}, "mcp_tools") {
		return
	}
	err := registry.Register(core.ToolConfig{
		Name:        "mcp_tools",
		Description: "Access MCP server tools. Use action=\"list\" to discover available servers and their tools; use action=\"status\" to check server health; use action=\"call\" with server+tool+arguments to invoke one.",
		Parameters: []core.ParameterConfig{
			{Name: "action", Type: "string", Required: true, Description: "Action to perform: 'list' to discover tools, 'call' to execute"},
			{Name: "server", Type: "string", Description: "Server name (optional for list, required for call)"},
			{Name: "tool", Type: "string", Description: "Tool name (required for call action)"},
			{Name: "arguments", Type: "object", Description: "Arguments for the tool (required for call action)"},
		},
		Handler: func(ctx context.Context, args map[string]interface{}) (string, error) {
			// The seed turn's context governs the probe/call: list fans out
			// a tools/list per server, call reaches the server itself.
			return agent.handleMCPToolsCommandContext(ctx, args)
		},
		Timeout:         mcpBridgeCallCeiling,
		SafeForParallel: false,
	})
	if err != nil && agent.debug {
		agent.Logger().Debug("failed to register mcp_tools into the seed registry: %v", err)
	}
}

// mcpBridgeHandler builds the seed handler for one advertised MCP tool.
// The handler delegates to executeMCPTool so the call passes the same
// persona and authorization gates as every other MCP route, and its result
// is framed as untrusted content when the server's setting asks for it.
// The seed context is passed through so an interrupted or timed-out turn
// cancels the in-flight server call instead of waiting out the transport
// timeout.
func mcpBridgeHandler(agent *Agent, toolName string) core.ToolHandler {
	return func(ctx context.Context, args map[string]interface{}) (string, error) {
		return agent.executeMCPToolContext(ctx, toolName, args)
	}
}

// schemaParams extracts the flat parameter view of a JSON-schema parameters
// object: top-level property names, types, descriptions and required flags.
// Anything the flat form cannot express stays for the schema overlay.
func flatParamsFromSchema(params interface{}) []core.ParameterConfig {
	schema, ok := params.(map[string]interface{})
	if !ok {
		return nil
	}
	props, ok := schema["properties"].(map[string]interface{})
	if !ok {
		return nil
	}
	required := map[string]bool{}
	if reqList, ok := schema["required"].([]interface{}); ok {
		for _, r := range reqList {
			if name, ok := r.(string); ok {
				required[name] = true
			}
		}
	}
	out := make([]core.ParameterConfig, 0, len(props))
	for name, raw := range props {
		prop, ok := raw.(map[string]interface{})
		if !ok {
			out = append(out, core.ParameterConfig{Name: name})
			continue
		}
		pType, _ := prop["type"].(string)
		pDesc, _ := prop["description"].(string)
		out = append(out, core.ParameterConfig{
			Name:        name,
			Type:        pType,
			Description: pDesc,
			Required:    required[name],
		})
	}
	return out
}

// mcpSchemasForOverlay returns the advertised parameter schemas of the
// agent's MCP tools, keyed by tool name, for the schema overlay in
// repeatGuardExecutor.GetTools.
func (a *Agent) mcpSchemasForOverlay() map[string]interface{} {
	tools := a.getMCPTools()
	out := make(map[string]interface{}, len(tools))
	for _, t := range tools {
		out[t.Function.Name] = t.Function.Parameters
	}
	return out
}
