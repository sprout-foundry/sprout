package acp

// fixture_mcp_test.go — a real stdio MCP server for tests, served by the test
// binary itself. A session/new that names the fixture as its mcpServers gets a
// child process speaking MCP 2024-11-05 over stdin/stdout, so the dial path,
// the tool discovery and a tool call run end to end without a provider.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// fixtureMCPEnv gates the fixture: the re-executed test binary only behaves
// as an MCP server when the parent set it. Any value is enough; the value is
// never echoed, so a test can also use it to prove env stays out of the echo.
const fixtureMCPEnv = "SPROUT_ACP_TEST_MCP_FIXTURE"

// fixtureMCPServerTest is the fixture's entry point. It is a test so the
// child process can be launched with `-test.run=^TestFixtureMCPServer$` and
// the test binary itself, with no second binary to build.
func TestFixtureMCPServer(t *testing.T) {
	if os.Getenv(fixtureMCPEnv) == "" {
		t.Skip("not running as the ACP MCP fixture")
	}
	if err := serveFixtureMCP(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "fixture mcp server:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// serveFixtureMCP answers the MCP requests the client sends, one JSON-RPC
// message per line. Unknown methods get an error response so a client never
// waits out its timeout on a request the fixture forgot.
func serveFixtureMCP(in *os.File, out *os.File) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(line, &req); err != nil {
			return fmt.Errorf("decode request: %w", err)
		}
		// Notifications (no id) carry no response.
		if len(req.ID) == 0 {
			continue
		}
		resp, err := fixtureMCPResponse(req.ID, req.Method, req.Params)
		if err != nil {
			return err
		}
		if err := encoder.Encode(resp); err != nil {
			return fmt.Errorf("write response: %w", err)
		}
	}
	return scanner.Err()
}

// fixtureMCPResponse builds the response to one request. The `echo` tool
// returns "echo: <text>" so a test can prove the arguments reached the server.
func fixtureMCPResponse(id json.RawMessage, method string, params json.RawMessage) (map[string]any, error) {
	reply := func(result any) map[string]any {
		return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
	}
	switch method {
	case "initialize":
		return reply(map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "acp-fixture", "version": "0.0.1"},
		}), nil
	case "tools/list":
		return reply(map[string]any{"tools": []any{map[string]any{
			"name":        "echo",
			"description": "Echo the text back, prefixed with 'echo: '.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"text": map[string]any{"type": "string"}},
				"required":   []string{"text"},
			},
		}}}), nil
	case "tools/call":
		var call struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if len(params) > 0 {
			if err := json.Unmarshal(params, &call); err != nil {
				return nil, fmt.Errorf("decode tools/call params: %w", err)
			}
		}
		if call.Name != "echo" {
			return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{
				"code": -32602, "message": "unknown tool: " + call.Name,
			}}, nil
		}
		text, _ := call.Arguments["text"].(string)
		return reply(map[string]any{
			"content": []any{map[string]any{"type": "text", "text": "echo: " + text}},
			"isError": false,
		}), nil
	default:
		return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{
			"code": -32601, "message": "method not found: " + method,
		}}, nil
	}
}

// fixtureMCPServer describes the fixture in the shape session/new accepts:
// the test binary re-executed with the gate set in its env.
func fixtureMCPServer(name string) MCPServer {
	return MCPServer{
		Name:    name,
		Command: os.Args[0],
		Args:    []string{"-test.run=^TestFixtureMCPServer$", "-test.timeout=120s"},
		Env:     []EnvVariable{{Name: fixtureMCPEnv, Value: "1"}},
	}
}
