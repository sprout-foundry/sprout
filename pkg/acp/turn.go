package acp

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/sprout-foundry/sprout/pkg/agent"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/events"
)

// TurnRunner executes one user query for a session. It is an interface so the
// server can be driven by a fake in tests: no test in this package may reach a
// model provider.
type TurnRunner interface {
	// Run executes ONE user query for the session. stopReason is
	// StopReasonEndTurn, StopReasonMaxTokens, StopReasonMaxTurnRequests or
	// StopReasonCancelled; err is non-nil when the turn failed (never on
	// interrupt).
	Run(ctx context.Context, session *Session, query string) (stopReason string, err error)
	// Interrupt cancels any turn in flight for the session. Safe to call
	// anytime, including when no turn is running.
	Interrupt(sessionID string)
}

// sessionReleaser is implemented by runners that keep per-session state. The
// server calls it on session/close so a closed session's agent is dropped.
type sessionReleaser interface {
	Release(sessionID string)
}

// sessionRestorer is implemented by runners that keep per-session state. The
// server calls it on session/load to re-create the agent and replay the
// transcript into it.
type sessionRestorer interface {
	RestoreSession(session *Session, messages []api.Message) error
}

// sessionTranscript is implemented by runners that keep the live transcript.
// The server reads it after each turn to persist the record.
type sessionTranscript interface {
	Messages(sessionID string) []api.Message
}

// updateSink is the part of the server the turn layer needs: a place to send
// session/update notifications and the subscribers that feed it.
type updateSink interface {
	startSubscriber(sessionID string, bus *events.EventBus) *subscriberHandle
	startPermissionSubscriber(sessionID string, bus *events.EventBus, agent acpPermissionAgent) *permissionSubscriber
	publishUpdate(sessionID string, update map[string]any) error
}

// sessionAgent is the lazily created state of one ACP session. Agents are
// never shared between sessions: each carries its own conversation state.
// The event bus is created once per session and reused across turns — each
// turn creates and tears down only its subscriber (the bus has no Close, so
// one dispatcher goroutine per session, not per turn).
type sessionAgent struct {
	Agent *agent.Agent
	Bus   *events.EventBus
}

// AgentTurnRunner is the production TurnRunner: it drives a real
// *agent.Agent per session and forwards the agent's event bus to
// session/update notifications.
type AgentTurnRunner struct {
	globalDir string
	model     string
	updates   updateSink
	logf      func(format string, args ...any)

	mu       sync.Mutex
	agents   map[string]*sessionAgent
	released map[string]bool
}

// NewAgentTurnRunner returns a runner that creates agents layered over
// globalDir with the project folder's own .sprout directory, and reports their
// events through updates.
func NewAgentTurnRunner(globalDir, model string, updates updateSink, logf func(format string, args ...any)) *AgentTurnRunner {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &AgentTurnRunner{
		globalDir: globalDir,
		model:     model,
		updates:   updates,
		logf:      logf,
		agents:    make(map[string]*sessionAgent),
		released:  make(map[string]bool),
	}
}

// Run drives one query through the session's agent.
func (r *AgentTurnRunner) Run(ctx context.Context, session *Session, query string) (string, error) {
	slot, err := r.agentFor(session)
	if err != nil {
		return "", err
	}

	// One bus per session; each turn creates and tears down only its
	// subscribers, so events from a previous turn never leak into the next.
	slot.Agent.SetEventBus(slot.Bus)
	sub := r.updates.startSubscriber(session.ID, slot.Bus)
	defer sub.stop()
	perm := r.updates.startPermissionSubscriber(session.ID, slot.Bus, slot.Agent)
	defer perm.stop()

	_, err = slot.Agent.ProcessQueryWithContinuityAs(agent.QuerySourceUnknown, query)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, agent.ErrRunInterrupted) {
			return StopReasonCancelled, nil
		}
		return "", fmt.Errorf("running query for session %s: %w", session.ID, err)
	}
	// A refused permission is a normal turn outcome, not a failure: the
	// client declined to let a tool run, and the turn stops with the
	// refusal stop reason. A security error that the model somehow surfaced
	// (e.g. from an unrelated path) is not treated as a refusal here.
	if perm != nil && perm.denied() {
		return StopReasonRefusal, nil
	}
	// A turn can end with a limit: the fleet token budget (fleet_budget_exceeded)
	// or the max-iteration cap (max_iterations). Both report success with a
	// truncated result, so the termination reason is the only place the limit
	// is visible. Surface it as the ACP stop reason rather than end_turn.
	return stopReasonForTermination(slot.Agent.GetLastRunTerminationReason()), nil
}

// stopReasonForTermination maps the agent's termination reason onto an ACP
// stop reason. A plain finish is end_turn; a limit stop is the matching
// limit stop reason.
func stopReasonForTermination(reason string) string {
	switch reason {
	case agent.RunTerminationFleetBudgetExceeded:
		return StopReasonMaxTokens
	case agent.RunTerminationMaxIterations:
		return StopReasonMaxTurnRequests
	}
	return StopReasonEndTurn
}

// Interrupt cancels the session's in-flight turn, if any.
func (r *AgentTurnRunner) Interrupt(sessionID string) {
	r.mu.Lock()
	slot := r.agents[sessionID]
	r.mu.Unlock()
	if slot == nil || slot.Agent == nil {
		return
	}
	slot.Agent.TriggerInterrupt()
}

// Release drops the session's agent and tears it down in the background.
// The session id is marked released so a late agentFor call for it (a close
// racing the agent-creation path) refuses instead of growing the map. A turn
// still running for the session keeps its own pointer and observes the
// interrupt on its own.
func (r *AgentTurnRunner) Release(sessionID string) {
	r.mu.Lock()
	r.released[sessionID] = true
	slot := r.agents[sessionID]
	delete(r.agents, sessionID)
	r.mu.Unlock()
	if slot == nil || slot.Agent == nil {
		return
	}
	go slot.Agent.Shutdown()
}

// RestoreSession re-registers the session's agent and replays the persisted
// transcript into it. A session released on this connection (closed) is
// allowed back: the release flag is cleared and a fresh agent is created.
// The flag is cleared before agentFor's bootstrap runs, so a Release that
// lands during the bootstrap is visible to the post-bootstrap check below;
// the slot is removed and the agent shut down so the caller never holds a
// session that was released out from under it.
func (r *AgentTurnRunner) RestoreSession(session *Session, messages []api.Message) error {
	if session == nil {
		return errors.New("acp: nil session")
	}
	r.mu.Lock()
	r.released[session.ID] = false
	r.mu.Unlock()
	slot, err := r.agentFor(session)
	if err != nil {
		return err
	}
	// The bootstrap above ran outside the lock, so a Release may have landed
	// while it was in progress: released[...] was set, but agentFor had already
	// cleared the flag and could have inserted the slot. Shut the agent down
	// and bail rather than hand a freed session's agent to the caller.
	r.mu.Lock()
	released := r.released[session.ID]
	r.mu.Unlock()
	if released {
		r.mu.Lock()
		delete(r.agents, session.ID)
		r.mu.Unlock()
		go slot.Agent.Shutdown()
		return fmt.Errorf("acp: session %s was closed during restore", session.ID)
	}
	slot.Agent.SetMessages(messages)
	return nil
}

// Messages returns the session's live transcript, or nil when the session has
// no live agent (nothing persisted yet).
func (r *AgentTurnRunner) Messages(sessionID string) []api.Message {
	r.mu.Lock()
	slot := r.agents[sessionID]
	r.mu.Unlock()
	if slot == nil || slot.Agent == nil {
		return nil
	}
	return slot.Agent.GetMessages()
}

// agentFor returns the session's agent, creating it on first use. The agent
// is created outside the runner lock so Interrupt/Release can proceed while
// the (potentially slow) provider bootstrap runs; the slot is only inserted
// under the lock, with a re-check for a released or concurrently created
// session.
func (r *AgentTurnRunner) agentFor(session *Session) (*sessionAgent, error) {
	r.mu.Lock()
	if r.released[session.ID] {
		r.mu.Unlock()
		return nil, fmt.Errorf("acp: session %s was closed", session.ID)
	}
	if slot, ok := r.agents[session.ID]; ok {
		r.mu.Unlock()
		return slot, nil
	}
	r.mu.Unlock()

	ag, err := agent.NewAgentWithLayersInProjectFolder(
		r.globalDir,
		filepath.Join(session.CWD, ".sprout"),
		session.CWD,
		r.model,
	)
	if err != nil {
		return nil, fmt.Errorf("creating agent for session %s: %w", session.ID, err)
	}
	// The permission gate is the session's approval surface: the agent's
	// security manager publishes tool approval requests on the bus, and the
	// subscriber installed per turn answers them. HasActiveWebUIClients()
	// is what makes the broker publish at all. The manager's own timeout is
	// deliberately LONGER than the request's answer window: the gate is the
	// authority on the turn, so the gate's deny must reach the manager first
	// and the manager must never resume the turn on its own while a client
	// is still being asked.
	ag.SetHasActiveWebUIClients(func() bool { return true })
	if mgr := ag.GetSecurityApprovalMgr(); mgr != nil {
		mgr.SetTimeout(permissionApprovalTimeout + time.Minute)
	}

	// Enable streaming with a no-op callback. Without streaming the provider
	// answers non-streaming, so no stream_chunk events exist and the client
	// never receives assistant text. The callback MUST be set: with none,
	// RouteStreamChunk writes chunks straight to os.Stdout, which would corrupt
	// the ACP channel. Chunks still flow to the event bus (and onward to the
	// client) through RouteStreamChunk.
	// Sessions that were given MCP servers at session/new hand their dialled
	// manager to the agent: its tools are then discovered and called under the
	// same SP-170 gate as the config's servers, and the agent stops the servers
	// on shutdown.
	if session.Manager != nil {
		ag.SetSessionMCPManager(session.Manager, session.SessionServers)
	}
	ag.EnableStreaming(func(string) {})
	// Silence the terminal entirely: the no-op writer absorbs every
	// writeTerminalMessage path (raw fallback, tool_log, PrintTerminalOnly,
	// async print lines), and the subscriber-active flag skips the remaining
	// non-tool_log raw write. The protocol channel is the only output.
	ag.SetTerminalWriter(func(string) {})
	if router := ag.OutputRouter(); router != nil {
		router.SetTerminalSubscriberActive(true)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.released[session.ID] {
		// Closed while the agent was being created; do not let it live on.
		go ag.Shutdown()
		return nil, fmt.Errorf("acp: session %s was closed", session.ID)
	}
	if existing, ok := r.agents[session.ID]; ok {
		// Another goroutine created the slot meanwhile; drop ours.
		go ag.Shutdown()
		return existing, nil
	}
	slot := &sessionAgent{Agent: ag, Bus: events.NewEventBus()}
	r.agents[session.ID] = slot
	r.logf("session %s: agent created for %s", session.ID, session.CWD)
	return slot, nil
}
