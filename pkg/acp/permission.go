package acp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sprout-foundry/sprout/pkg/events"
	"github.com/sprout-foundry/sprout/pkg/security"
)

// The permission gate maps the agent's risk gate onto ACP. When the agent's
// security approval manager publishes a tool approval request, the gate asks
// the client with `session/request_permission` and hands the answer back to
// the manager. The manager — not the gate — owns the wait, so the tool call
// blocks exactly as it does under any other surface. Grant persistence is the
// caller's job, exactly as under WebUI: an approved "always allow" writes the
// literal command or the allowlist entry through the existing callers.
//
// Fail closed at every step: a request nobody can answer (no manager, a write
// failure, a timeout, an unparsable answer) is a denial.

// permissionApprovalTimeout bounds the client's answer to one permission
// request. The gate's answer window is the authority on the turn: the
// approval manager's own timeout is deliberately longer (see agentFor), so
// the gate's deny reaches the manager first. It is a var, not a const, so
// tests can inject a short window and see the fail-closed path.
var permissionApprovalTimeout = 10 * time.Minute

// permissionCallHistory bounds the tool starts remembered for correlating an
// approval request with the tool_call update the client already received.
const permissionCallHistory = 128

// ErrPermissionTimeout reports a request the client never answered.
var ErrPermissionTimeout = errors.New("acp: permission request timed out")

// ErrPermissionAbandoned reports a request cut short because the connection
// or the turn ended before the client answered.
var ErrPermissionAbandoned = errors.New("acp: permission request abandoned: the turn ended")

// permissionSubscriberName is the bus subscriber that answers approval
// requests. Distinct from "acp" so the two never replace each other.
const permissionSubscriberName = "acp_permission"

// permissionToolStatusDenied is the status a denied call's tool_call update
// carries, so a client stops rendering it as in progress.
const permissionToolStatusDenied = "failed"

// acpPermissionAgent is the slice of the agent the gate needs. The runner
// supplies it per session; tests supply their own.
type acpPermissionAgent interface {
	// GetSecurityApprovalMgr returns the agent's approval manager, whose
	// pending map the decision is handed to.
	GetSecurityApprovalMgr() *security.ApprovalManager
}

// permissionRequester sends requests to the client. *Server implements it.
type permissionRequester interface {
	requestPermission(params PermissionRequestParams, gate *permissionGate) (*PermissionRequestResult, error)
}

// toolCallIdentity is what was remembered about one tool_start event.
type toolCallIdentity struct {
	toolName  string
	arguments string
	title     string
}

// permissionGate is one session's permission state. At most one request is
// open at a time: the turn is blocked at the gate while it waits.
type permissionGate struct {
	mu        sync.Mutex
	sessionID string
	calls     map[string]toolCallIdentity
	order     []string
	denied    bool
	request   string // the open request's approval-manager id
	agent     acpPermissionAgent
	requester permissionRequester
	done      chan struct{} // closed when the gate is released for this turn
}

// forgetTurn starts a new turn: nothing is open or denied, and tool calls
// from the previous turn are not correlated with this one. A fresh done
// channel unblocks any request the previous turn left waiting.
func (g *permissionGate) forgetTurn() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.done != nil {
		close(g.done)
	}
	g.denied = false
	g.request = ""
	g.calls = make(map[string]toolCallIdentity)
	g.order = nil
	g.done = make(chan struct{})
}

// install sets the session's agent and requester, and identifies the gate with
// its session for the denied tool_call update.
func (g *permissionGate) install(sessionID string, agent acpPermissionAgent, requester permissionRequester) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sessionID = sessionID
	g.agent = agent
	g.requester = requester
}

// abort closes the done channel so a request in flight unblocks with an
// abandonment error. The call log and denied flag survive: takeDenied may
// still report a refusal discovered before the abort.
func (g *permissionGate) abort() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.done != nil {
		close(g.done)
		g.done = nil
	}
}

// release ends the gate's turn and drops the session's agent and requester.
// A caller still waiting on the request it opened is unblocked and fails
// closed.
func (g *permissionGate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.done != nil {
		close(g.done)
		g.done = nil
	}
	g.sessionID = ""
	g.agent = nil
	g.requester = nil
}

// sessionID returns the session this gate belongs to.
func (g *permissionGate) session() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sessionID
}

// recordToolCall remembers a tool_start event, bounded to the most recent
// permissionCallHistory calls.
func (g *permissionGate) recordToolCall(toolCallID, toolName, arguments, title string) {
	if toolCallID == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.calls == nil {
		g.calls = make(map[string]toolCallIdentity)
	}
	g.calls[toolCallID] = toolCallIdentity{toolName: toolName, arguments: arguments, title: title}
	g.order = append(g.order, toolCallID)
	if len(g.order) > permissionCallHistory {
		oldest := g.order[0]
		g.order = g.order[1:]
		delete(g.calls, oldest)
	}
}

// matchToolCall finds the most recent started call whose tool name is one of
// names.
func (g *permissionGate) matchToolCall(names ...string) (string, toolCallIdentity, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := len(g.order) - 1; i >= 0; i-- {
		c := g.calls[g.order[i]]
		for _, name := range names {
			if c.toolName == name {
				return g.order[i], c, true
			}
		}
	}
	return "", toolCallIdentity{}, false
}

// beginRequest opens the slot for requestID. ok is false when another request
// is already open.
func (g *permissionGate) beginRequest(requestID string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.request != "" {
		return false
	}
	g.request = requestID
	return true
}

// endRequest closes requestID's slot. A decision that is not an approval marks
// the turn denied. It reports whether requestID had the open slot.
func (g *permissionGate) endRequest(requestID string, decision security.ApprovalDecision) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.request != requestID {
		return false
	}
	if !decision.Approved() {
		g.denied = true
	}
	g.request = ""
	return true
}

// takeDenied reports and clears the turn's denied flag.
func (g *permissionGate) takeDenied() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	denied := g.denied
	g.denied = false
	return denied
}

// permissionSubscriber owns one turn's permission gate and its bus
// subscription.
type permissionSubscriber struct {
	bus     *events.EventBus
	gate    *permissionGate
	done    chan struct{}
	stopped bool
}

// stop aborts any in-flight request, unsubscribes and waits for the worker
// to exit. Safe to call twice. The gate's done channel is closed before the
// unsubscribe: the worker is typically blocked inside requestPermission, and
// unblocking it first lets it exit promptly so the turn does not hang.
func (s *permissionSubscriber) stop() {
	if s == nil || s.stopped {
		return
	}
	s.stopped = true
	if s.gate != nil {
		s.gate.abort()
	}
	s.bus.Unsubscribe(permissionSubscriberName)
	<-s.done
}

// denied reports (and clears) whether the turn was refused a permission.
func (s *permissionSubscriber) denied() bool {
	if s == nil || s.gate == nil {
		return false
	}
	return s.gate.takeDenied()
}

// startPermissionSubscriber resets the session's gate for a new turn, installs
// the session's agent, and starts the worker that answers its approval
// requests. agent may be nil: every request is then denied.
func (s *Server) startPermissionSubscriber(sessionID string, bus *events.EventBus, agent acpPermissionAgent) *permissionSubscriber {
	gate := s.sessionPermissionGate(sessionID)
	gate.forgetTurn()
	gate.install(sessionID, agent, s)

	ch := bus.Subscribe(permissionSubscriberName)
	sub := &permissionSubscriber{bus: bus, gate: gate, done: make(chan struct{})}
	go func() {
		defer close(sub.done)
		for ev := range ch {
			s.handlePermissionEvent(gate, ev)
		}
	}()
	return sub
}

// handlePermissionEvent feeds the gate from the agent's bus.
func (s *Server) handlePermissionEvent(gate *permissionGate, ev events.UIEvent) {
	data, _ := ev.Data.(map[string]interface{})
	switch ev.Type {
	case events.EventTypeToolStart:
		toolCallID, _ := data["tool_call_id"].(string)
		toolName, _ := data["tool_name"].(string)
		arguments, _ := data["arguments"].(string)
		title, _ := data["display_name"].(string)
		gate.recordToolCall(toolCallID, toolName, arguments, title)
	case events.EventTypeSecurityApprovalRequest:
		s.askPermission(gate, data)
	}
}

// askPermission puts one approval request to the client and answers the
// manager with the outcome. The gate's slot is closed before the manager is
// told, so the turn never resumes while a request is still open.
func (s *Server) askPermission(gate *permissionGate, data map[string]interface{}) {
	requestID, _ := data["request_id"].(string)
	if requestID == "" {
		// Not an approval request this gate can answer; the manager's own
		// timeout or a later answer resolves it.
		return
	}
	gate.mu.Lock()
	agent := gate.agent
	requester := gate.requester
	gate.mu.Unlock()
	if agent == nil || agent.GetSecurityApprovalMgr() == nil {
		s.logf("permission: no approval manager for request %s; denying", requestID)
		return
	}
	if !gate.beginRequest(requestID) {
		s.logf("permission: request %s arrived while another is open; denying it", requestID)
		agent.GetSecurityApprovalMgr().RespondToApprovalDecision(requestID, security.ApprovalDeny)
		return
	}

	toolName, _ := data["tool_name"].(string)
	decision := security.ApprovalDeny
	if requester != nil {
		params := s.permissionRequestParams(gate, data, toolName)
		s.logf("permission: asking the client about %s (request %s)", toolName, requestID)
		result, err := requester.requestPermission(params, gate)
		if err != nil {
			s.logf("permission: request %s unanswered (%v); denying", requestID, err)
		} else {
			decision = decisionForOutcome(result)
		}
	}
	if !decision.Approved() {
		s.publishDeniedToolCall(gate, gate.session(), toolName)
	}

	if gate.endRequest(requestID, decision) {
		agent.GetSecurityApprovalMgr().RespondToApprovalDecision(requestID, decision)
	}
}

// publishDeniedToolCall closes the refused call's tool_call update, so a
// client that rendered it as running does not leave it that way after the
// turn ends. Best-effort: nothing else reports the refusal to the client.
func (s *Server) publishDeniedToolCall(gate *permissionGate, sessionID, toolName string) {
	if sessionID == "" {
		return
	}
	id, _, ok := gate.matchToolCall(permissionToolMatchNames(toolName)...)
	if !ok {
		return
	}
	if err := s.publishUpdate(sessionID, map[string]any{
		"sessionUpdate": updateToolCallUpdate,
		"toolCallId":    id,
		"status":        permissionToolStatusDenied,
	}); err != nil {
		s.logf("permission: denied tool_call update for %s: %v", sessionID, err)
	}
}

// permissionRequestParams builds the `session/request_permission` params.
func (s *Server) permissionRequestParams(gate *permissionGate, data map[string]interface{}, toolName string) PermissionRequestParams {
	return PermissionRequestParams{
		SessionID: gate.session(),
		ToolCall:  permissionToolCall(gate, data, toolName),
		Options:   permissionOptions(),
	}
}

// permissionToolCall describes the call the request is about. When the turn
// saw the matching tool_start, the client already holds that call's update, so
// the request carries its toolCallId, title and rawInput. When it did not (the
// approval runs before the tool_start event, or the tool is an MCP call the
// agent authorizes before dispatch), the request carries the tool identity in
// title/kind/_meta and no toolCallId; the client renders it on its own.
func permissionToolCall(gate *permissionGate, data map[string]interface{}, toolName string) PermissionToolCallUpdate {
	update := PermissionToolCallUpdate{
		Title:  permissionToolTitle(toolName),
		Kind:   toolKind(toolName),
		Status: permissionToolStatusPending,
		Meta:   permissionMeta(data),
	}
	id, call, ok := gate.matchToolCall(permissionToolMatchNames(toolName)...)
	if !ok {
		return update
	}
	update.ToolCallID = id
	if call.title != "" {
		update.Title = call.title
	}
	update.RawInput = rawInputField(call.arguments)
	return update
}

// permissionToolMatchNames lists the names a request for toolName may arrive
// under: the manager names an MCP call "mcp:<server>/<tool>", while the
// dispatch announces the model-facing "mcp_<server>_<tool>".
func permissionToolMatchNames(toolName string) []string {
	names := []string{toolName}
	if server, tool, ok := splitMCPToolName(toolName); ok {
		names = append(names, "mcp_"+server+"_"+tool)
	}
	return names
}

// splitMCPToolName splits "mcp:<server>/<tool>" into its parts. ok is false
// for every other tool name, including the model-facing "mcp_<server>_<tool>"
// form, which cannot be split back unambiguously.
func splitMCPToolName(toolName string) (server, tool string, ok bool) {
	rest, found := strings.CutPrefix(toolName, "mcp:")
	if !found {
		return "", "", false
	}
	server, tool, found = strings.Cut(rest, "/")
	if !found || server == "" || tool == "" {
		return "", "", false
	}
	return server, tool, true
}

// permissionToolTitle is the request's title when the call is not matched to a
// tool_start.
func permissionToolTitle(toolName string) string {
	if server, tool, ok := splitMCPToolName(toolName); ok {
		return "MCP tool " + server + "/" + tool
	}
	if toolName == "" {
		return "Tool call"
	}
	return toolName
}

// permissionMeta carries the gate's own context: the risk level and the reason
// the agent's gate asked.
func permissionMeta(data map[string]interface{}) map[string]any {
	meta := map[string]any{}
	if risk, _ := data["risk_level"].(string); risk != "" {
		meta["risk_level"] = risk
	}
	if reasoning, _ := data["reasoning"].(string); reasoning != "" {
		meta["reasoning"] = reasoning
	}
	if len(meta) == 0 {
		return nil
	}
	return meta
}

// requestPermission sends one request to the client and waits for its answer.
// Every failure — encoding, a write error, the connection ending, the timeout —
// returns an error, which the caller turns into a denial.
func (s *Server) requestPermission(params PermissionRequestParams, gate *permissionGate) (*PermissionRequestResult, error) {
	id := json.RawMessage(strconv.FormatInt(s.outboundID.Add(1), 10))
	ch, err := s.pending.Register(id)
	if err != nil {
		return nil, fmt.Errorf("register permission request: %w", err)
	}
	defer s.pending.Forget(id)

	raw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode permission request: %w", err)
	}
	msg := &Message{JSONRPC: JSONRPCVersion, ID: id, Method: MethodRequestPermission, Params: raw}
	if err := s.out.WriteMessage(msg); err != nil {
		return nil, fmt.Errorf("write permission request: %w", err)
	}

	timer := time.NewTimer(permissionApprovalTimeout)
	defer timer.Stop()
	var gateDone <-chan struct{}
	if gate != nil {
		gate.mu.Lock()
		gateDone = gate.done
		gate.mu.Unlock()
	}
	select {
	case resp := <-ch:
		return decodePermissionResult(resp)
	case <-s.turnContext().Done():
		return nil, ErrPermissionAbandoned
	case <-gateDone:
		return nil, ErrPermissionAbandoned
	case <-timer.C:
		return nil, ErrPermissionTimeout
	}
}
