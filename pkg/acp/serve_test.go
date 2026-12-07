package acp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestServeInitialize(t *testing.T) {
	msgs, errOut := serveLines(t, initializeLine(1))
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	if msgs[0]["id"] != float64(1) {
		t.Errorf("id = %v, want 1", msgs[0]["id"])
	}
	result := resultOf(t, msgs[0])

	if result["protocolVersion"] != float64(ProtocolVersion) {
		t.Errorf("protocolVersion = %v, want %d", result["protocolVersion"], ProtocolVersion)
	}
	info, ok := result["agentInfo"].(map[string]any)
	if !ok || info["name"] != "sprout" {
		t.Errorf("agentInfo = %v, want a sprout agent", result["agentInfo"])
	}
	authMethods, ok := result["authMethods"].([]any)
	if !ok {
		t.Fatalf("authMethods = %v, want an empty array", result["authMethods"])
	}
	if len(authMethods) != 0 {
		t.Errorf("authMethods = %v, want empty", authMethods)
	}

	caps, ok := result["agentCapabilities"].(map[string]any)
	if !ok {
		t.Fatalf("agentCapabilities missing: %v", result)
	}
	if caps["loadSession"] != true {
		t.Errorf("loadSession = %v, want true", caps["loadSession"])
	}
	mcpCaps, ok := caps["mcpCapabilities"].(map[string]any)
	if !ok {
		t.Fatalf("mcpCapabilities missing although session/new dials MCP servers: %v", caps)
	}
	// stdio is the ACP baseline and is never advertised; sprout dials no
	// HTTP or SSE servers, so both flags are false.
	for _, key := range []string{"http", "sse"} {
		if mcpCaps[key] != false {
			t.Errorf("mcpCapabilities.%s = %v, want false", key, mcpCaps[key])
		}
	}
	promptCaps, ok := caps["promptCapabilities"].(map[string]any)
	if !ok {
		t.Fatalf("promptCapabilities missing: %v", caps)
	}
	for _, key := range []string{"image", "audio", "embeddedContext"} {
		want := key == "image"
		if promptCaps[key] != want {
			t.Errorf("promptCapabilities.%s = %v, want %v", key, promptCaps[key], want)
		}
	}
	sessionCaps, ok := caps["sessionCapabilities"].(map[string]any)
	if !ok {
		t.Fatalf("sessionCapabilities missing: %v", caps)
	}
	for _, key := range []string{"close", "list"} {
		if _, present := sessionCaps[key]; !present {
			t.Errorf("sessionCapabilities.%s not advertised", key)
		}
	}
	if _, present := sessionCaps["delete"]; present {
		t.Error("sessionCapabilities.delete advertised but session/delete is not implemented")
	}

	if !strings.Contains(errOut, "zed") {
		t.Errorf("client info was not logged to stderr: %q", errOut)
	}
}

func TestServeInitializeNegotiatesVersion(t *testing.T) {
	msgs, _ := serveLines(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":99}}`)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	result := resultOf(t, msgs[0])
	if result["protocolVersion"] != float64(ProtocolVersion) {
		t.Errorf("protocolVersion = %v, want the agent's latest (%d)", result["protocolVersion"], ProtocolVersion)
	}
}

func TestServeInitializeRequiresProtocolVersion(t *testing.T) {
	msgs, _ := serveLines(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if code := errorOf(t, msgs[0])["code"]; code != float64(CodeInvalidParams) {
		t.Errorf("error code = %v, want %d", code, CodeInvalidParams)
	}
}

func TestServeRejectsRequestsBeforeInitialize(t *testing.T) {
	msgs, _ := serveLines(t, `{"jsonrpc":"2.0","id":1,"method":"session/new","params":{"cwd":"/tmp"}}`)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	if code := errorOf(t, msgs[0])["code"]; code != float64(CodeInvalidRequest) {
		t.Errorf("error code = %v, want %d", code, CodeInvalidRequest)
	}
}

func TestServeSessionNewValidatesCWD(t *testing.T) {
	cases := map[string]string{
		"missing cwd":  `{"cwd":""}`,
		"no params":    `{}`,
		"relative cwd": `{"cwd":"relative/dir"}`,
	}
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			msgs, _ := serveLines(t, initializeLine(1),
				fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"session/new","params":%s}`, params))
			if len(msgs) != 2 {
				t.Fatalf("got %d messages, want 2: %v", len(msgs), msgs)
			}
			if code := errorOf(t, msgs[1])["code"]; code != float64(CodeInvalidParams) {
				t.Errorf("error code = %v, want %d", code, CodeInvalidParams)
			}
		})
	}
}

func TestServeSessionListRejectsCursor(t *testing.T) {
	msgs, _ := serveLines(t, initializeLine(1),
		`{"jsonrpc":"2.0","id":2,"method":"session/list","params":{"cursor":"cGFnZTI="}}`)
	if code := errorOf(t, msgs[1])["code"]; code != float64(CodeInvalidParams) {
		t.Errorf("error code = %v, want %d", code, CodeInvalidParams)
	}
}

func TestServeSessionListRequiresAbsoluteCWD(t *testing.T) {
	msgs, _ := serveLines(t, initializeLine(1),
		`{"jsonrpc":"2.0","id":2,"method":"session/list","params":{"cwd":"relative"}}`)
	if code := errorOf(t, msgs[1])["code"]; code != float64(CodeInvalidParams) {
		t.Errorf("error code = %v, want %d", code, CodeInvalidParams)
	}
}

func TestServeUnknownSession(t *testing.T) {
	msgs, _ := serveLines(t,
		initializeLine(1),
		`{"jsonrpc":"2.0","id":2,"method":"session/list","params":{"sessionId":"sess_missing"}}`,
	)
	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want 2", len(msgs))
	}
	errObj := errorOf(t, msgs[1])
	if errObj["code"] != float64(CodeResourceNotFound) {
		t.Errorf("error code = %v, want %d", errObj["code"], CodeResourceNotFound)
	}
	data, ok := errObj["data"].(map[string]any)
	if !ok || data["sessionId"] != "sess_missing" {
		t.Errorf("error data = %v, want the requested sessionId", errObj["data"])
	}
}

func TestServeMethodNotFound(t *testing.T) {
	msgs, _ := serveLines(t,
		initializeLine(1),
		`{"jsonrpc":"2.0","id":2,"method":"session/delete","params":{"sessionId":"sess_1"}}`,
		// session/cancel is a notification; a request-form cancel is not a
		// method this agent serves.
		`{"jsonrpc":"2.0","id":3,"method":"session/cancel","params":{"sessionId":"sess_1"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"_custom/thing","params":{}}`,
	)
	for _, msg := range msgs[1:] {
		if code := errorOf(t, msg)["code"]; code != float64(CodeMethodNotFound) {
			t.Errorf("error code = %v, want %d for %v", code, CodeMethodNotFound, msg)
		}
	}
}

func TestServeParseErrorKeepsConnection(t *testing.T) {
	msgs, errOut := serveLines(t,
		`this is not JSON`,
		initializeLine(1),
	)
	if len(msgs) != 2 {
		t.Fatalf("got %d messages, want a parse error then a response", len(msgs))
	}
	if code := errorOf(t, msgs[0])["code"]; code != float64(CodeParseError) {
		t.Errorf("first error code = %v, want %d", code, CodeParseError)
	}
	if id, present := msgs[0]["id"]; !present || id != nil {
		t.Errorf("parse error id = %v, want an explicit null", msgs[0]["id"])
	}
	if _, ok := msgs[1]["result"]; !ok {
		t.Errorf("connection did not recover after a parse error: %v", msgs[1])
	}
	if !strings.Contains(errOut, "parse JSON-RPC message") {
		t.Errorf("parse error was not logged: %q", errOut)
	}
}

func TestServeIgnoresClientNotifications(t *testing.T) {
	msgs, errOut := serveLines(t,
		initializeLine(1),
		`{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"sess_1"}}`,
	)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want only the initialize response", len(msgs))
	}
	if !strings.Contains(errOut, "ignoring notification") {
		t.Errorf("ignored notification was not logged: %q", errOut)
	}
}

func TestServeInvalidRequest(t *testing.T) {
	msgs, _ := serveLines(t, `{"jsonrpc":"2.0","id":1}`)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	if code := errorOf(t, msgs[0])["code"]; code != float64(CodeInvalidRequest) {
		t.Errorf("error code = %v, want %d", code, CodeInvalidRequest)
	}
}

func TestServeCorrelatesClientResponses(t *testing.T) {
	c := startServer(t)
	defer c.stop()

	ch, err := c.srv.pending.Register(json.RawMessage(`77`))
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	c.send(`{"jsonrpc":"2.0","id":77,"result":{"ok":true}}`)

	select {
	case msg := <-ch:
		if string(msg.ID) != "77" {
			t.Errorf("resolved id = %s, want 77", msg.ID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("client response was not correlated with the pending request")
	}
	if msgs := decodeLines(t, c.out.String()); len(msgs) != 0 {
		t.Errorf("server answered a response with %v", msgs)
	}
}

func TestServeStdoutCarriesOnlyProtocolMessages(t *testing.T) {
	dir := t.TempDir()
	msgs, errOut := serveLines(t,
		"",
		initializeLine(1),
		"",
		`not json at all`,
		fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":%q}}`, dir),
		`{"jsonrpc":"2.0","id":3,"method":"session/list","params":{}}`,
		`{"jsonrpc":"2.0","id":4,"method":"session/close","params":{"sessionId":"sess_absent"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"session/nope","params":{}}`,
	)
	// decodeLines has already asserted every line is a JSON-RPC 2.0 message;
	// pinning the count catches stray diagnostics written to stdout.
	if len(msgs) != 6 {
		t.Fatalf("got %d stdout messages, want 6: %v", len(msgs), msgs)
	}
	if errOut == "" {
		t.Error("expected diagnostics on stderr")
	}
}

func terminalAuthLine(id int) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{"auth":{"terminal":true}},"clientInfo":{"name":"zed","title":"Zed","version":"0.200.0"}}}`, id)
}

func TestServeInitializeAdvertisesTerminalAuthToSupportingClient(t *testing.T) {
	lines := []struct {
		name string
		line string
	}{
		{"RFD auth.terminal", terminalAuthLine(1)},
		{"registry _meta.terminal-auth", fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{"terminal":true,"fs":{"readTextFile":true,"writeTextFile":true},"_meta":{"terminal_output":true,"terminal-auth":true}},"clientInfo":{"name":"registry-validator","version":"1.0.0"}}}`)},
	}
	for _, tt := range lines {
		t.Run(tt.name, func(t *testing.T) {
			assertTerminalAuthAdvertised(t, tt.line)
		})
	}
}

func assertTerminalAuthAdvertised(t *testing.T, line string) {
	msgs, _ := serveLines(t, line)
	if len(msgs) != 1 {
		t.Fatalf("got %d messages, want 1", len(msgs))
	}
	result := resultOf(t, msgs[0])

	methods, ok := result["authMethods"].([]any)
	if !ok {
		t.Fatalf("authMethods = %v, want an array", result["authMethods"])
	}
	if len(methods) != 1 {
		t.Fatalf("authMethods = %v, want 1 terminal method", methods)
	}
	method, ok := methods[0].(map[string]any)
	if !ok {
		t.Fatalf("authMethod = %v, want an object", methods[0])
	}
	if method["id"] != "terminal-login" {
		t.Errorf("id = %v, want terminal-login", method["id"])
	}
	if method["type"] != "terminal" {
		t.Errorf("type = %v, want terminal", method["type"])
	}
	args, ok := method["args"].([]any)
	if !ok || len(args) != 1 || args[0] != "--login" {
		t.Errorf("args = %v, want [--login]", method["args"])
	}
	if method["name"] == nil || method["name"] == "" {
		t.Error("authMethod is missing a human-readable name")
	}
	env, ok := method["env"].(map[string]any)
	if !ok {
		t.Fatalf("env = %v, want an object", method["env"])
	}
	if env["ACP_INTERACTIVE_LOGIN"] != "1" {
		t.Errorf("env.ACP_INTERACTIVE_LOGIN = %v, want \"1\"", env["ACP_INTERACTIVE_LOGIN"])
	}
}

func TestServeInitializeHidesTerminalAuthFromNonSupportingClient(t *testing.T) {
	// A client without the auth.terminal capability (or a malformed one)
	// must not be shown the method.
	for _, name := range []string{"no capabilities", "terminal false", "garbage"} {
		t.Run(name, func(t *testing.T) {
			var line string
			switch name {
			case "no capabilities":
				line = fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1}}`)
			case "terminal false":
				line = fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{"auth":{"terminal":false}}}}`)
			case "garbage":
				line = fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":"not-an-object"}}`)
			}
			msgs, _ := serveLines(t, line)
			if len(msgs) != 1 {
				t.Fatalf("got %d messages, want 1", len(msgs))
			}
			result := resultOf(t, msgs[0])
			methods, ok := result["authMethods"].([]any)
			if !ok {
				t.Fatalf("authMethods = %v, want an array", result["authMethods"])
			}
			if len(methods) != 0 {
				t.Errorf("authMethods = %v, want empty", methods)
			}
		})
	}
}
