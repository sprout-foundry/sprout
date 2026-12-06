package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/events"
	"github.com/sprout-foundry/sprout/pkg/security"
)

// fakePermissionAgent is the slice of the agent the permission gate reads.
// It carries a real approval manager — the object the subscriber answers —
// and no conversation state, so the test can drive the gate without a model.
type fakePermissionAgent struct {
	mgr *security.ApprovalManager
}

func (f *fakePermissionAgent) GetSecurityApprovalMgr() *security.ApprovalManager {
	return f.mgr
}

// permissionHarness wires one session's real server, bus, manager and gate
// exactly the way the production AgentTurnRunner wires them, and blocks the
// turn at the gate so the test can answer the request by id.
type permissionHarness struct {
	t       *testing.T
	server  *testClient
	session string
	bus     *events.EventBus
	manager *security.ApprovalManager
	agent   *fakePermissionAgent

	// turnStarted closes when the runner is inside the permission flow.
	turnStarted chan struct{}
	// endTurn closes once the turn's runner has returned.
	endTurn chan struct{}
	// decision, the manager's answer for the turn (not persisted —
	// persistence is the existing caller's job).
	decision atomic.Int32
}

// startPermissionHarness builds the server and the agent triple (bus +
// manager + fake agent) and fires a prompt, returning before the turn is
// answered — the caller must answer the permission request and then read the
// prompt response.
func startPermissionHarness(t *testing.T) *permissionHarness {
	t.Helper()
	h := &permissionHarness{t: t}
	h.bus = events.NewEventBus()
	h.manager = security.NewApprovalManager()
	// The manager's own window must never exceed the request's: the gate
	// denies first and the manager resolves for the turn to finish.
	// The manager's own window is deliberately LONGER than the gate's
	// answer window — the gate is the authority on the turn — so the
	// harness uses a small window to keep the deny path fast without
	// letting the manager resume the turn early.
	wait := permissionApprovalTimeout + time.Minute
	if wait < time.Second {
		wait = time.Second
	}
	h.manager.SetTimeout(wait)
	h.agent = &fakePermissionAgent{mgr: h.manager}
	h.turnStarted = make(chan struct{})
	h.endTurn = make(chan struct{})

	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		defer close(h.endTurn)
		// Mirror the production turn: the permission subscriber owns the
		// gate, and the agent publishes its tool_start before the gate
		// asks the client. The request blocks the turn exactly as the
		// broker does.
		perm := h.server.srv.startPermissionSubscriber(session.ID, h.bus, h.agent)
		defer perm.stop()

		// The tool starts; the subscriber remembers it.
		h.bus.Publish(events.EventTypeToolStart, events.ToolStartEvent("shell_command", "call_1", `{"command":"ls"}`, "List directory", "", false, "", 0))

		close(h.turnStarted)
		// The gate publishes the request and blocks until the client
		// answers; allow or deny both end the tool wait.
		h.decision.Store(int32(h.manager.RequestToolApprovalDecision(h.bus, "", "", "shell_command", "medium", "listed as risky", map[string]string{"command": "ls"})))
		// A refused permission is the turn's refusal, not an error; the
		// production runner reads the gate's denied flag for that. A
		// refused MCP approval (not a shell one) is the only approval the
		// production path treats differently, and the runner records it.
		if perm.denied() {
			return StopReasonRefusal, nil
		}
		return StopReasonEndTurn, nil
	}

	c := startServerWithRunner(t, runner)
	h.server = c
	h.session = c.openSession()

	// The runner needs the server pointer before it can read the gate;
	// startPermissionSubscriber is only called from inside Run, after the
	// server is fully up.
	c.sendRequest(3, MethodSessionPrompt, promptParams(h.session, "run it"))

	select {
	case <-h.turnStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the turn never reached the permission gate")
	}
	return h
}

// drainPermissionRequest reads the outbound `session/request_permission`
// message — the agent-side request the client must answer — and returns its
// id and params. The response is never seen here: the test answers it once
// it is read.
func drainPermissionRequest(t *testing.T, c *testClient) (float64, map[string]any) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		for _, msg := range decodeLines(t, c.out.String()) {
			if msg["method"] == MethodRequestPermission && msg["id"] != nil {
				params, _ := msg["params"].(map[string]any)
				return msg["id"].(float64), params
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s: %s", MethodRequestPermission, c.out.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// answerPermission answers the request by id: the client picks one of the
// four options (or cancels the request).
func answerPermission(t *testing.T, c *testClient, id float64, outcome, optionID string) {
	t.Helper()
	c.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%.0f,"result":{"outcome":{"outcome":%q,"optionId":%q}}}`, id, outcome, optionID))
}

func TestPermissionAllowOnceRunsTool(t *testing.T) {
	h := startPermissionHarness(t)
	defer h.server.stop()

	id, params := drainPermissionRequest(t, h.server)

	if params["sessionId"] != h.session {
		t.Errorf("sessionId = %v, want %s", params["sessionId"], h.session)
	}
	toolCall, ok := params["toolCall"].(map[string]any)
	if !ok {
		t.Fatalf("toolCall missing: %v", params)
	}
	if toolCall["toolCallId"] != "call_1" {
		t.Errorf("toolCallId = %v, want call_1", toolCall["toolCallId"])
	}
	if toolCall["status"] != "pending" {
		t.Errorf("status = %v, want pending", toolCall["status"])
	}
	if toolCall["title"] != "List directory" {
		t.Errorf("title = %v, want the display name", toolCall["title"])
	}
	raw, ok := toolCall["rawInput"].(map[string]any)
	if !ok || raw["command"] != "ls" {
		t.Errorf("rawInput = %v, want the tool arguments as an object", toolCall["rawInput"])
	}
	if _, ok := toolCall["kind"].(string); !ok {
		t.Errorf("kind missing: %v", toolCall)
	}
	options, ok := params["options"].([]any)
	if !ok || len(options) != 4 {
		t.Fatalf("options = %v, want exactly 4", params["options"])
	}
	ids := map[string]bool{}
	for _, opt := range options {
		m, _ := opt.(map[string]any)
		ids[m["optionId"].(string)] = true
	}
	for _, want := range []string{"allow_once", "allow_always", "reject_once", "reject_always"} {
		if !ids[want] {
			t.Errorf("missing option %s", want)
		}
	}
	meta, _ := toolCall["_meta"].(map[string]any)
	if meta["risk_level"] != "medium" {
		t.Errorf("_meta risk_level = %v, want medium", meta["risk_level"])
	}
	if meta["reasoning"] != "listed as risky" {
		t.Errorf("_meta reasoning = %v", meta["reasoning"])
	}

	answerPermission(t, h.server, id, "selected", "allow_once")

	<-h.endTurn
	if got := security.ApprovalDecision(h.decision.Load()); got != security.ApprovalApproveOnce {
		t.Errorf("manager decision = %v, want approve_once", got)
	}
	resp := h.server.awaitResponse(3)
	if errObj, isErr := resp["error"]; isErr && errObj != nil {
		t.Fatalf("turn returned an error: %v", resp)
	}
	if result := resultOf(t, resp); result["stopReason"] != StopReasonEndTurn {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonEndTurn)
	}
}

func TestPermissionDenyStopsTheTool(t *testing.T) {
	h := startPermissionHarness(t)
	defer h.server.stop()

	id, _ := drainPermissionRequest(t, h.server)
	answerPermission(t, h.server, id, "selected", "reject_once")

	<-h.endTurn
	if got := security.ApprovalDecision(h.decision.Load()); got != security.ApprovalDeny {
		t.Errorf("manager decision = %v, want deny", got)
	}
	resp := h.server.awaitResponse(3)
	if errObj, isErr := resp["error"]; isErr && errObj != nil {
		t.Fatalf("turn returned an error: %v", resp)
	}
	if result := resultOf(t, resp); result["stopReason"] != StopReasonRefusal {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonRefusal)
	}
}

func TestPermissionCancelledDenies(t *testing.T) {
	h := startPermissionHarness(t)
	defer h.server.stop()

	id, _ := drainPermissionRequest(t, h.server)
	answerPermission(t, h.server, id, "cancelled", "")

	<-h.endTurn
	resp := h.server.awaitResponse(3)
	if result := resultOf(t, resp); result["stopReason"] != StopReasonRefusal {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonRefusal)
	}
}

func TestPermissionUnknownOptionDenies(t *testing.T) {
	h := startPermissionHarness(t)
	defer h.server.stop()

	id, _ := drainPermissionRequest(t, h.server)
	answerPermission(t, h.server, id, "selected", "allow_everything")

	<-h.endTurn
	resp := h.server.awaitResponse(3)
	if result := resultOf(t, resp); result["stopReason"] != StopReasonRefusal {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonRefusal)
	}
}

func TestPermissionNoAnswerDenies(t *testing.T) {
	// A short answer window: the client never answers and the turn must
	// deny rather than hang.
	savedTimeout := permissionApprovalTimeout
	permissionApprovalTimeout = 100 * time.Millisecond
	t.Cleanup(func() { permissionApprovalTimeout = savedTimeout })

	h := startPermissionHarness(t)
	defer h.server.stop()

	// Read the request, then never answer it.
	_, _ = drainPermissionRequest(t, h.server)

	<-h.endTurn
	resp := h.server.awaitResponse(3)
	if result := resultOf(t, resp); result["stopReason"] != StopReasonRefusal {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonRefusal)
	}
}

func TestPermissionAllowAlwaysPassesThrough(t *testing.T) {
	h := startPermissionHarness(t)
	defer h.server.stop()

	id, _ := drainPermissionRequest(t, h.server)
	answerPermission(t, h.server, id, "selected", "allow_always")

	<-h.endTurn
	if got := security.ApprovalDecision(h.decision.Load()); got != security.ApprovalApproveAlways {
		t.Errorf("manager decision = %v, want approve_always", got)
	}
	resp := h.server.awaitResponse(3)
	if result := resultOf(t, resp); result["stopReason"] != StopReasonEndTurn {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonEndTurn)
	}
}

// unit tests for the pure helpers

func TestDecisionForOutcome(t *testing.T) {
	cases := []struct {
		name   string
		result *PermissionRequestResult
		want   security.ApprovalDecision
	}{
		{"nil result", nil, security.ApprovalDeny},
		{"cancelled", &PermissionRequestResult{Outcome: PermissionOutcome{Outcome: "cancelled"}}, security.ApprovalDeny},
		{"no option selected", &PermissionRequestResult{Outcome: PermissionOutcome{Outcome: "selected"}}, security.ApprovalDeny},
		{"allow once", &PermissionRequestResult{Outcome: PermissionOutcome{Outcome: "selected", OptionID: "allow_once"}}, security.ApprovalApproveOnce},
		{"allow always", &PermissionRequestResult{Outcome: PermissionOutcome{Outcome: "selected", OptionID: "allow_always"}}, security.ApprovalApproveAlways},
		{"reject once", &PermissionRequestResult{Outcome: PermissionOutcome{Outcome: "selected", OptionID: "reject_once"}}, security.ApprovalDeny},
		{"reject always", &PermissionRequestResult{Outcome: PermissionOutcome{Outcome: "selected", OptionID: "reject_always"}}, security.ApprovalDeny},
		{"unknown option", &PermissionRequestResult{Outcome: PermissionOutcome{Outcome: "selected", OptionID: "whatever"}}, security.ApprovalDeny},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := decisionForOutcome(tc.result); got != tc.want {
				t.Errorf("decisionForOutcome(%v) = %v, want %v", tc.result, got, tc.want)
			}
		})
	}
}

func TestDecodePermissionResult(t *testing.T) {
	// An error response is reported as an error, never as a decision.
	errMsg := &Message{JSONRPC: JSONRPCVersion, ID: json.RawMessage(`"1"`), Error: &Error{Code: -32601, Message: "nope"}}
	if _, err := decodePermissionResult(errMsg); err == nil {
		t.Error("decodePermissionResult accepted an error response")
	}
	// A malformed result is an error too.
	bad := &Message{JSONRPC: JSONRPCVersion, ID: json.RawMessage(`"1"`), Result: json.RawMessage(`not json`)}
	if _, err := decodePermissionResult(bad); err == nil {
		t.Error("decodePermissionResult accepted a malformed result")
	}
	// A nil message is an error.
	if _, err := decodePermissionResult(nil); err == nil {
		t.Error("decodePermissionResult accepted nil")
	}
}

func TestPermissionGateMatching(t *testing.T) {
	gate := &permissionGate{calls: make(map[string]toolCallIdentity)}
	gate.forgetTurn()
	gate.recordToolCall("id_a", "shell_command", `{"command":"ls"}`, "List")
	gate.recordToolCall("id_b", "mcp:srv/tool", `{"path":"."}`, "Fetch")
	gate.recordToolCall("id_c", "mcp_srv_tool", `{"path":"."}`, "Fetch")

	// An MCP request matches both the name the manager uses and the
	// model-facing name.
	for _, name := range []string{"mcp:srv/tool", "mcp_srv_tool"} {
		id, _, ok := gate.matchToolCall(permissionToolMatchNames(name)...)
		if !ok {
			t.Errorf("matchToolCall(%s) failed", name)
			continue
		}
		if id != "id_c" && id != "id_b" {
			t.Errorf("matchToolCall(%s) matched %s", name, id)
		}
	}

	// The shell request matches the most recent shell_command call.
	id, call, ok := gate.matchToolCall("shell_command")
	if !ok {
		t.Fatal("matchToolCall(shell_command) failed")
	}
	if id != "id_a" || call.arguments != `{"command":"ls"}` {
		t.Errorf("matched %s %v, want id_a", id, call)
	}

	// Forgetting the turn drops the call log.
	gate.forgetTurn()
	if _, _, ok := gate.matchToolCall("shell_command"); ok {
		t.Error("matchToolCall still matched after forgetTurn")
	}
}

func TestPermissionGateDeniedFlag(t *testing.T) {
	gate := &permissionGate{calls: make(map[string]toolCallIdentity)}
	gate.forgetTurn()
	gate.beginRequest("req-1")
	if gate.endRequest("req-1", security.ApprovalDeny) != true {
		t.Error("endRequest should report having owned the slot")
	}
	if !gate.takeDenied() {
		t.Error("expected denied=true after a deny")
	}
	if gate.takeDenied() {
		t.Error("takeDenied should clear the flag")
	}

	gate.beginRequest("req-2")
	gate.endRequest("req-2", security.ApprovalApproveOnce)
	if gate.takeDenied() {
		t.Error("expected denied=false after an approval")
	}
}

func TestPermissionGateSlotSerialisesRequests(t *testing.T) {
	gate := &permissionGate{calls: make(map[string]toolCallIdentity)}
	gate.forgetTurn()
	if !gate.beginRequest("req-1") {
		t.Error("first beginRequest should succeed")
	}
	if gate.beginRequest("req-2") {
		t.Error("second beginRequest should be refused while the first is open")
	}
	// Ending a request that is not open is a no-op.
	if gate.endRequest("req-other", security.ApprovalDeny) {
		t.Error("endRequest(other) should be a no-op")
	}
	if !gate.endRequest("req-1", security.ApprovalApproveOnce) {
		t.Error("endRequest(req-1) should own the slot")
	}
	if !gate.beginRequest("req-2") {
		t.Error("beginRequest after end should succeed")
	}
}

// The denied tool_call update is published for a matched call.
func TestPermissionDeniedToolCallUpdate(t *testing.T) {
	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()
	sessionID := c.openSession()

	gate := c.srv.sessionPermissionGate(sessionID)
	gate.forgetTurn()
	gate.recordToolCall("call_9", "shell_command", `{"command":"ls"}`, "List")
	gate.install(sessionID, nil, c.srv)

	c.srv.publishDeniedToolCall(gate, sessionID, "shell_command")

	deadline := time.Now().Add(2 * time.Second)
	for {
		for _, msg := range decodeLines(t, c.out.String()) {
			if msg["method"] == NotificationSessionUpdate {
				params, _ := msg["params"].(map[string]any)
				update, _ := params["update"].(map[string]any)
				if update != nil && update["toolCallId"] == "call_9" && update["status"] == "failed" {
					return
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for denied tool_call update: %s", c.out.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// The wire shape: the params carry the tool call and the four options.
func TestPermissionRequestParamsShape(t *testing.T) {
	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()
	sessionID := c.openSession()

	gate := c.srv.sessionPermissionGate(sessionID)
	gate.forgetTurn()
	gate.recordToolCall("call_1", "shell_command", `{"command":"ls"}`, "List")
	gate.install(sessionID, nil, c.srv)

	params := c.srv.permissionRequestParams(gate, map[string]any{
		"request_id": "req_1",
		"tool_name":  "shell_command",
		"risk_level": "high",
		"reasoning":  "dangerous",
	}, "shell_command")
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal params: %v", err)
	}
	if decoded["sessionId"] != sessionID {
		t.Errorf("sessionId = %v", decoded["sessionId"])
	}
	options, ok := decoded["options"].([]any)
	if !ok || len(options) != 4 {
		t.Fatalf("options = %v, want 4 entries", decoded["options"])
	}
	ids := map[string]bool{}
	for _, opt := range options {
		m, _ := opt.(map[string]any)
		ids[m["optionId"].(string)] = true
	}
	for _, want := range []string{"allow_once", "allow_always", "reject_once", "reject_always"} {
		if !ids[want] {
			t.Errorf("missing option %s", want)
		}
	}
	toolCall, _ := decoded["toolCall"].(map[string]any)
	if toolCall == nil || toolCall["toolCallId"] != "call_1" {
		t.Errorf("toolCall = %v", decoded["toolCall"])
	}
}

// Split helpers for the two names MCP requests arrive under.
func TestPermissionToolMatchNames(t *testing.T) {
	if got := permissionToolMatchNames("mcp:srv/tool"); len(got) != 2 || got[0] != "mcp:srv/tool" || got[1] != "mcp_srv_tool" {
		t.Errorf("names = %v", got)
	}
	if got := permissionToolMatchNames("shell_command"); len(got) != 1 || got[0] != "shell_command" {
		t.Errorf("names = %v", got)
	}
	if server, tool, ok := splitMCPToolName("mcp:srv/tool"); !ok || server != "srv" || tool != "tool" {
		t.Errorf("split = %q %q %v", server, tool, ok)
	}
	if _, _, ok := splitMCPToolName("shell_command"); ok {
		t.Error("splitMCPToolName should reject non-MCP names")
	}
	if _, _, ok := splitMCPToolName("mcp:"); ok {
		t.Error("splitMCPToolName should reject a partial MCP name")
	}
}

// The timeout path: an unanswerable request is a denial.
func TestRequestPermissionTimeoutFailsClosed(t *testing.T) {
	savedTimeout := permissionApprovalTimeout
	permissionApprovalTimeout = 50 * time.Millisecond
	defer func() { permissionApprovalTimeout = savedTimeout }()

	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()

	gate := c.srv.sessionPermissionGate("sess_timeout")
	gate.forgetTurn()
	gate.install("sess_timeout", nil, c.srv)

	result, err := c.srv.requestPermission(PermissionRequestParams{
		SessionID: "sess_timeout",
		ToolCall:  PermissionToolCallUpdate{Title: "x", Kind: "other", Status: "pending"},
		Options:   permissionOptions(),
	}, gate)
	if err == nil {
		t.Fatalf("requestPermission = %v, want timeout error", result)
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("err = %v, want a timeout error", err)
	}
}

// The requester is supplied by the server; the test must not answer its own
// request. The waiter is registered before the write, and the dispatch loop
// routes an answer to it; this test asserts the registration is visible by
// sending an answer with an unknown id (a no-op) and confirming the server
// stays up.
func TestPermissionRequesterUnknownAnswerIgnored(t *testing.T) {
	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()
	c.request(MethodInitialize, `{"protocolVersion":1}`)
	c.send(`{"jsonrpc":"2.0","id":999,"result":{}}`)
	// Session list still works.
	if result := resultOf(t, c.request(MethodSessionList, `{}`)); result == nil {
		t.Error("server unhealthy after an unknown answer")
	}
}

// The agent's denied flag must flow through the subscriber's denied(), not
// only through the gate.
func TestPermissionSubscriberDeniedFlows(t *testing.T) {
	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()
	sessionID := c.openSession()

	gate := c.srv.sessionPermissionGate(sessionID)
	gate.forgetTurn()
	gate.install(sessionID, nil, c.srv)

	sub := c.srv.startPermissionSubscriber(sessionID, events.NewEventBus(), nil)
	defer sub.stop()
	// The gate was already denied; takeDenied is on the gate, and the
	// subscriber's denied() forwards it.
	gate = c.srv.sessionPermissionGate(sessionID)
	gate.beginRequest("req_1")
	gate.endRequest("req_1", security.ApprovalDeny)
	if !sub.denied() {
		t.Error("subscriber denied() did not forward the gate's denial")
	}
}

// The bus-level path: the subscriber answers an approval request on the bus,
// and the manager resolves.
func TestPermissionBusFlow(t *testing.T) {
	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()
	sessionID := c.openSession()

	bus := events.NewEventBus()
	manager := security.NewApprovalManager()
	manager.SetTimeout(5 * time.Second)
	agent := &fakePermissionAgent{mgr: manager}

	sub := c.srv.startPermissionSubscriber(sessionID, bus, agent)
	defer sub.stop()

	type result struct {
		d security.ApprovalDecision
		o security.ApprovalOutcome
	}
	done := make(chan result, 1)
	go func() {
		d, o := manager.RequestToolApprovalDecisionWithOutcome(bus, "", "", "shell_command", "medium", "because", nil)
		done <- result{d, o}
	}()

	// The subscriber must receive the request on the bus, ask the client,
	// and the client answers; the manager resolves.
	id, params := drainPermissionRequest(t, c)
	if params["sessionId"] != sessionID {
		t.Errorf("sessionId = %v, want %s", params["sessionId"], sessionID)
	}
	answerPermission(t, c, id, "selected", "allow_once")

	select {
	case got := <-done:
		if got.d != security.ApprovalApproveOnce {
			t.Errorf("decision = %v, want approve_once", got.d)
		}
		if got.o != security.ApprovalOutcomeResponded {
			t.Errorf("outcome = %v, want Responded", got.o)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the manager never resolved")
	}
}

// The same bus-level path when the client never answers: the manager times
// out and the gate's deny path is exercised (the manager's own timeout fires
// first, but the request must not hang the server either).
func TestPermissionBusFlowUnanswered(t *testing.T) {
	savedTimeout := permissionApprovalTimeout
	permissionApprovalTimeout = 150 * time.Millisecond
	t.Cleanup(func() { permissionApprovalTimeout = savedTimeout })

	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()
	sessionID := c.openSession()

	bus := events.NewEventBus()
	manager := security.NewApprovalManager()
	manager.SetTimeout(permissionApprovalTimeout - 50*time.Millisecond)
	agent := &fakePermissionAgent{mgr: manager}

	sub := c.srv.startPermissionSubscriber(sessionID, bus, agent)
	defer sub.stop()

	done := make(chan security.ApprovalDecision, 1)
	go func() {
		d, _ := manager.RequestToolApprovalDecisionWithOutcome(bus, "", "", "shell_command", "medium", "because", nil)
		done <- d
	}()

	// Read the request and never answer it.
	_, _ = drainPermissionRequest(t, c)

	select {
	case d := <-done:
		if d != security.ApprovalDeny {
			t.Errorf("decision = %v, want deny", d)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the manager never resolved")
	}
}
