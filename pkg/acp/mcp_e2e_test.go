package acp

// mcp_e2e_test.go — one session, one MCP tool, all the way over the ACP
// stream: session/new names the fixture server (fixture_mcp_test.go), the
// agent discovers its echo tool, the model (mocked) calls it, the call runs
// against the real child process, and the call's progress reaches the client
// as session/update notifications. No provider and no network are involved.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/agent"
)

// mockToolCallReply scripts one model reply: prose followed by the fenced
// JSON tool call the agent loop's fallback parser recovers.
func mockToolCallReply(prose, name, argsJSON string) string {
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(argsJSON)
	return prose + "\n```json\n{\"tool_calls\":[{\"type\":\"function\",\"function\":{\"name\":\"" + name +
		"\",\"arguments\":\"" + esc + "\"}}]}\n```"
}

// mcpE2EServer starts a server with the real runner (so a session gets a real
// agent) and isolates configuration in a fresh global dir.
func mcpE2EServer(t *testing.T) *testClient {
	t.Helper()
	globalDir := t.TempDir()
	t.Setenv("SPROUT_CONFIG", globalDir)
	prevMock := agent.UseMockLLM
	agent.UseMockLLM = true
	t.Cleanup(func() { agent.UseMockLLM = prevMock })

	inR, inW := io.Pipe()
	c := &testClient{t: t, inW: inW, done: make(chan error, 1)}
	c.srv = NewServer(ServerConfig{In: inR, Out: &c.out, Err: &c.errOut, GlobalDir: globalDir, Model: "mock-model"})
	go func() { c.done <- c.srv.Serve(context.Background()) }()
	return c
}

// projectWithApprovedTool writes the project layer that allowlists one MCP
// tool. With no interactive surface the SP-170 gate denies an unlisted call,
// so the allowlist is what lets the call run unattended.
func projectWithApprovedTool(t *testing.T, cwd, entry string) {
	t.Helper()
	dir := filepath.Join(cwd, ".sprout")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create project config dir: %v", err)
	}
	body, err := json.Marshal(map[string]any{"approved_mcp_tools": []string{entry}})
	if err != nil {
		t.Fatalf("encode project config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.json"), body, 0o644); err != nil {
		t.Fatalf("write project config: %v", err)
	}
}

// awaitUpdates waits until a session/update notification matches match, and
// returns every session/update notification seen so far.
func (c *testClient) awaitUpdates(match func(update map[string]any) bool, timeout time.Duration) []map[string]any {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		updates := c.updates()
		for _, u := range updates {
			if match(u) {
				return updates
			}
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("timed out waiting for a session/update; got %d: %s", len(updates), c.out.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// updates returns the update objects carried by session/update notifications.
func (c *testClient) updates() []map[string]any {
	c.t.Helper()
	var updates []map[string]any
	for _, msg := range decodeLines(c.t, c.out.String()) {
		if msg["method"] != NotificationSessionUpdate {
			continue
		}
		params, _ := msg["params"].(map[string]any)
		if update, ok := params["update"].(map[string]any); ok {
			updates = append(updates, update)
		}
	}
	return updates
}

// awaitResponseWithTimeout is awaitResponse with a turn-sized deadline: a
// real agent bootstrap and a tool round-trip take longer than a fake turn.
func (c *testClient) awaitResponseWithTimeout(id int, timeout time.Duration) map[string]any {
	c.t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, msg := range decodeLines(c.t, c.out.String()) {
			if msg["id"] == float64(id) && (msg["result"] != nil || msg["error"] != nil) {
				return msg
			}
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("timed out waiting for the response to id %d: %s", id, c.out.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSessionNewMCPToolIsCallableOverACP(t *testing.T) {
	if testing.Short() {
		t.Skip("drives a real agent turn and a child MCP process")
	}
	const separator = "\n---MOCK-LIGHTWEIGHT-TURN---\n"
	t.Setenv("SPROUT_MOCK_LLM_QUEUE",
		mockToolCallReply("Calling the fixture.", "mcp_fixture_echo", `{"text":"hello-over-acp"}`)+separator+
			"The fixture answered.")

	c := mcpE2EServer(t)
	defer c.stop()
	cwd := t.TempDir()
	projectWithApprovedTool(t, cwd, "fixture__echo")

	c.request(MethodInitialize, `{"protocolVersion":1}`)

	params, err := json.Marshal(map[string]any{"cwd": cwd, "mcpServers": []MCPServer{fixtureMCPServer("fixture")}})
	if err != nil {
		t.Fatalf("encode session/new params: %v", err)
	}
	newResp := c.request(MethodSessionNew, string(params))
	if errObj, isErr := newResp["error"]; isErr && errObj != nil {
		t.Fatalf("session/new failed: %v", newResp)
	}
	newResult := resultOf(t, newResp)
	sessionID, _ := newResult["sessionId"].(string)
	if sessionID == "" {
		t.Fatalf("session/new returned no sessionId: %v", newResult)
	}
	echoed, _ := newResult["mcpServers"].([]any)
	if len(echoed) != 1 {
		t.Fatalf("mcpServers echo = %v, want one entry", newResult["mcpServers"])
	}
	entry, _ := echoed[0].(map[string]any)
	if entry["name"] != "fixture" || entry["status"] != string(SessionServerStatusConnected) {
		t.Fatalf("mcpServers echo = %v, want fixture connected: %s", entry, c.errOut.String())
	}

	promptID := 3
	c.nextID = promptID
	c.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`,
		promptID, MethodSessionPrompt, promptParams(sessionID, "please echo hello")))
	// The tool call is the proof the session's agent reached the server; the
	// response is the proof the turn completed once it did.
	c.awaitUpdates(func(u map[string]any) bool {
		return u["sessionUpdate"] == updateToolCallUpdate && u["status"] == "completed"
	}, 60*time.Second)
	promptResp := c.awaitResponseWithTimeout(promptID, 60*time.Second)
	if errObj, isErr := promptResp["error"]; isErr && errObj != nil {
		t.Fatalf("session/prompt failed: %v\n%s", promptResp, c.errOut.String())
	}
	if stop := resultOf(t, promptResp)["stopReason"]; stop != StopReasonEndTurn {
		t.Fatalf("stopReason = %v, want %q; stderr %s", stop, StopReasonEndTurn, c.errOut.String())
	}

	updates := c.updates()
	var callID string
	for _, u := range updates {
		if u["sessionUpdate"] != updateToolCall {
			continue
		}
		if title, _ := u["title"].(string); !strings.Contains(title, "echo") && !strings.Contains(fmt.Sprint(u["rawInput"]), "hello-over-acp") {
			t.Errorf("tool_call update does not name the fixture tool: %v", u)
		}
		callID, _ = u["toolCallId"].(string)
	}
	if callID == "" {
		t.Fatalf("no tool_call update for the MCP tool; updates: %v", updates)
	}

	var completed bool
	for _, u := range updates {
		if u["sessionUpdate"] != updateToolCallUpdate || u["toolCallId"] != callID {
			continue
		}
		if u["status"] != "completed" {
			t.Errorf("tool_call_update status = %v, want completed (rawOutput %v)", u["status"], u["rawOutput"])
			continue
		}
		completed = true
		rawOutput, _ := u["rawOutput"].(string)
		if !strings.Contains(rawOutput, "echo: hello-over-acp") {
			t.Errorf("rawOutput = %q, want the fixture's reply", rawOutput)
		}
	}
	if !completed {
		t.Fatalf("the MCP tool call never completed; updates: %v\n%s", updates, c.errOut.String())
	}

	// Closing the session stops the fixture process with it.
	if resp := c.request(MethodSessionClose, fmt.Sprintf(`{"sessionId":%q}`, sessionID)); resp["error"] != nil {
		t.Fatalf("session/close failed: %v", resp)
	}
}
