package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/sprout-foundry/sprout/pkg/buildinfo"
	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// ServerConfig configures a Server. The zero value serves ACP over the
// process's stdio, which is how an ACP client launches the agent.
type ServerConfig struct {
	In           io.Reader
	Out          io.Writer
	Err          io.Writer
	AgentInfo    Implementation
	UpdateBuffer int

	// Runner executes prompts. When nil, NewServer builds the real agent
	// runner; tests inject a fake so no model is ever called.
	Runner TurnRunner
	// GlobalDir is the global configuration directory the real runner layers
	// each session's project folder over. Ignored when Runner is set.
	GlobalDir string
	// Model overrides the model the real runner's agents use (empty means the
	// configured default). Ignored when Runner is set.
	Model string
}

// Server answers ACP requests read from In and writes every message to Out.
type Server struct {
	reader    *Reader
	out       *Writer
	logf      func(format string, args ...any)
	sessions  *Manager
	publisher *Publisher
	pending   *Pending
	info      Implementation
	runner    TurnRunner

	// turns holds the in-flight turn of each session (at most one) and the
	// context turns run under.
	turnsMu sync.Mutex
	turns   map[string]*turn
	ctx     context.Context

	initialized bool
}

// NewServer returns a server for cfg.
func NewServer(cfg ServerConfig) *Server {
	if cfg.In == nil {
		cfg.In = os.Stdin
	}
	if cfg.Out == nil {
		cfg.Out = os.Stdout
	}
	if cfg.Err == nil {
		cfg.Err = os.Stderr
	}
	if cfg.AgentInfo.Name == "" {
		cfg.AgentInfo = Implementation{Name: "sprout", Title: "Sprout", Version: buildinfo.Version}
	}

	logf := func(format string, args ...any) {
		_, _ = fmt.Fprintf(cfg.Err, "acp: "+format+"\n", args...)
	}
	sessions := NewSessionManager()
	writer := NewWriterWithLogger(cfg.Out, logf)

	opts := []PublisherOption{WithPublisherLogger(logf)}
	if cfg.UpdateBuffer > 0 {
		opts = append(opts, WithUpdateBuffer(cfg.UpdateBuffer))
	}

	s := &Server{
		reader:    NewReader(cfg.In),
		out:       writer,
		logf:      logf,
		sessions:  sessions,
		publisher: NewPublisher(writer, sessions, opts...),
		pending:   NewPending(),
		info:      cfg.AgentInfo,
		runner:    cfg.Runner,
		turns:     make(map[string]*turn),
	}
	if s.runner == nil {
		s.runner = NewAgentTurnRunner(cfg.GlobalDir, cfg.Model, s, logf)
	}
	return s
}

// Serve runs the ACP agent over the process's stdio. An optional config
// overrides the defaults; only the first one is used.
func Serve(ctx context.Context, cfg ...ServerConfig) error {
	var opts ServerConfig
	if len(cfg) > 0 {
		opts = cfg[0]
	}
	return NewServer(opts).Serve(ctx)
}

// Sessions exposes the live session manager, e.g. for the turn loop.
func (s *Server) Sessions() *Manager { return s.sessions }

// Publisher exposes the session/update publisher so anything in the agent can
// emit progress without holding a reference to the server.
func (s *Server) Publisher() *Publisher { return s.publisher }

// Runner exposes the turn runner this server drives.
func (s *Server) Runner() TurnRunner { return s.runner }

// Serve reads requests until stdin closes (nil), ctx is cancelled, or the
// protocol stream fails.
func (s *Server) Serve(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.setTurnContext(runCtx)
	s.publisher.Start(runCtx)
	// Deferred in reverse: in-flight turns are interrupted and awaited before
	// the publisher drains and shuts down, so their last updates still reach
	// the client.
	defer s.publisher.Shutdown()
	defer s.shutdownTurns()

	// stdin is read on a dedicated goroutine so cancellation (SIGINT,
	// SIGTERM via cmd) returns promptly instead of waiting on the caller to
	// finish a line. The goroutine parks inside ReadMessage after shutdown —
	// it cannot be unblocked without closing stdin, which the caller owns —
	// so it is not joinable; process exit reaps it.
	type readResult struct {
		msg *Message
		err error
	}
	msgCh := make(chan readResult, 1)
	go func() {
		for {
			msg, err := s.reader.ReadMessage()
			if err != nil {
				// A parse error is per-line and recoverable: the loop below
				// answers it and keeps reading. Everything else (EOF, a fatal
				// oversize line, a broken stream) ends the read.
				var parseErr *ParseError
				if errors.As(err, &parseErr) {
					msgCh <- readResult{nil, err}
					continue
				}
				msgCh <- readResult{nil, err}
				return
			}
			msgCh <- readResult{msg, nil}
		}
	}()

	for {
		select {
		case <-runCtx.Done():
			// Clean exit on cancellation; there is no protocol-level failure
			// to report (the client is gone).
			return nil
		case res := <-msgCh:
			if res.err != nil {
				if errors.Is(res.err, io.EOF) {
					return nil
				}
				var parseErr *ParseError
				if errors.As(res.err, &parseErr) {
					s.logf("%v", res.err)
					if werr := s.respondError(nil, CodeParseError, "Parse error", nil); werr != nil {
						return werr
					}
					continue
				}
				return fmt.Errorf("reading ACP message: %w", res.err)
			}
			if err := s.dispatch(res.msg); err != nil {
				return err
			}
		}
	}
}

func (s *Server) dispatch(msg *Message) error {
	if msg.IsResponse() {
		if !s.pending.Resolve(msg) {
			s.logf("ignoring response for unknown id %s", msg.ID)
		}
		return nil
	}
	if msg.Method == "" {
		return s.respondError(msg.ID, CodeInvalidRequest, "Invalid request", nil)
	}
	if msg.IsNotification() {
		if msg.Method == MethodSessionCancel {
			s.handleSessionCancel(msg)
			return nil
		}
		s.logf("ignoring notification %q", msg.Method)
		return nil
	}
	if msg.Method != MethodInitialize && !s.initialized {
		return s.respondError(msg.ID, CodeInvalidRequest, "Invalid request: initialize first", nil)
	}

	req := msg.AsRequest()
	switch req.Method {
	case MethodInitialize:
		return s.handleInitialize(req)
	case MethodSessionNew:
		return s.handleSessionNew(req)
	case MethodSessionList:
		return s.handleSessionList(req)
	case MethodSessionClose:
		return s.handleSessionClose(req)
	case MethodSessionPrompt:
		return s.handleSessionPrompt(req)
	default:
		return s.respondError(req.ID, CodeMethodNotFound, fmt.Sprintf("Method not found: %s", req.Method), nil)
	}
}

func (s *Server) handleInitialize(req Request) error {
	var params InitializeParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return s.respondError(req.ID, CodeInvalidParams, "Invalid params: initialize", nil)
		}
	}
	if params.ProtocolVersion < 1 {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: protocolVersion is required", nil)
	}
	if params.ClientInfo != nil {
		s.logf("client %s %s", params.ClientInfo.Name, params.ClientInfo.Version)
	}

	result := InitializeResult{
		ProtocolVersion:   negotiateVersion(params.ProtocolVersion),
		AgentCapabilities: agentCapabilities(),
		AgentInfo:         s.info,
		AuthMethods:       []any{},
	}
	s.initialized = true
	return s.respond(req.ID, result)
}

func (s *Server) handleSessionNew(req Request) error {
	var params SessionNewParams
	if len(req.Params) == 0 {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: cwd is required", nil)
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: session/new", nil)
	}
	if params.CWD == "" {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: cwd is required", nil)
	}
	if !filepath.IsAbs(params.CWD) {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: cwd must be an absolute path", nil)
	}
	// Dial the client's MCP servers for this session before it is registered,
	// so a session that is answered is always one whose servers were tried.
	// Failures are echoed per server, never fatal: a client that sends one bad
	// server still gets its session.
	mcpManager, mcpResults := dialSessionMCPServers(s.ctx, params.CWD, params.MCPServers, s.logf)

	sess, err := s.sessions.CreateSessionWithMCP(params.CWD, mcpManager, sessionMCPServersMap(mcpResults))
	if err != nil {
		s.closeMCPManager(mcpManager)
		s.logf("session/new: %v", err)
		return s.respondError(req.ID, CodeInternalError, "Internal error: create session", nil)
	}
	s.logf("session %s created for %s", sess.ID, sess.CWD)
	return s.respond(req.ID, SessionNewResult{SessionID: sess.ID, MCPServers: mcpResults})
}

// closeMCPManager stops every server a per-session manager owns. It is
// best-effort and safe to call on a nil manager or after a close.
func (s *Server) closeMCPManager(mgr *mcp.DefaultMCPManager) {
	if mgr == nil {
		return
	}
	if err := mgr.StopAll(s.ctx); err != nil {
		s.logf("stopping session MCP servers: %v", err)
	}
}

func (s *Server) handleSessionList(req Request) error {
	var params SessionListParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return s.respondError(req.ID, CodeInvalidParams, "Invalid params: session/list", nil)
		}
	}
	if params.Cursor != "" {
		// This agent never paginates, so every cursor is stale.
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: unknown cursor", nil)
	}
	if params.CWD != "" && !filepath.IsAbs(params.CWD) {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: cwd must be an absolute path", nil)
	}

	if params.SessionID != "" {
		sess, ok := s.sessions.GetSession(params.SessionID)
		if !ok {
			return s.respondUnknownSession(req.ID, params.SessionID)
		}
		return s.respond(req.ID, SessionListResult{Sessions: []SessionInfo{sess.Info()}})
	}

	sessions := s.sessions.ListSessions()
	if params.CWD != "" {
		filtered := make([]SessionInfo, 0, len(sessions))
		for _, info := range sessions {
			if info.CWD == params.CWD {
				filtered = append(filtered, info)
			}
		}
		sessions = filtered
	}
	if sessions == nil {
		sessions = []SessionInfo{}
	}
	return s.respond(req.ID, SessionListResult{Sessions: sessions})
}

func (s *Server) handleSessionClose(req Request) error {
	var params SessionCloseParams
	if len(req.Params) == 0 {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: sessionId is required", nil)
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: session/close", nil)
	}
	if params.SessionID == "" {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: sessionId is required", nil)
	}
	// Closing is idempotent: an absent session still succeeds. A turn in
	// flight is interrupted, not waited for: the turn goroutine observes the
	// interrupt and reports "cancelled" on its own.
	s.runner.Interrupt(params.SessionID)
	// The session's MCP servers were dialled for it alone; stop them here
	// rather than relying on the agent's shutdown, since a session that never
	// prompted has no agent.
	if sess, ok := s.sessions.GetSession(params.SessionID); ok {
		s.closeMCPManager(sess.Manager)
	}
	if s.sessions.CloseSession(params.SessionID) {
		s.logf("session %s closed", params.SessionID)
	}
	if releaser, ok := s.runner.(sessionReleaser); ok {
		releaser.Release(params.SessionID)
	}
	return s.respond(req.ID, struct{}{})
}

func (s *Server) respond(id json.RawMessage, result any) error {
	msg, err := NewResponse(id, result)
	if err != nil {
		s.logf("%v", err)
		return s.respondError(id, CodeInternalError, "Internal error: encode response", nil)
	}
	return s.writeResponse(msg)
}

func (s *Server) respondError(id json.RawMessage, code int, message string, data any) error {
	return s.writeResponse(NewErrorResponse(id, code, message, data))
}

func (s *Server) respondUnknownSession(id json.RawMessage, sessionID string) error {
	return s.respondError(id, CodeResourceNotFound, "Resource not found", map[string]any{"sessionId": sessionID})
}

func (s *Server) writeResponse(msg *Message) error {
	if err := s.out.WriteMessage(msg); err != nil {
		return fmt.Errorf("writing ACP response: %w", err)
	}
	return nil
}

// negotiateVersion echoes the client's version when this agent supports it and
// otherwise offers its latest. Only version 1 exists today.
func negotiateVersion(requested int) int {
	if requested == ProtocolVersion {
		return requested
	}
	return ProtocolVersion
}

// agentCapabilities reports only what this phase actually implements.
func agentCapabilities() AgentCapabilities {
	return AgentCapabilities{
		LoadSession: false,
		PromptCapabilities: &PromptCapabilities{
			Image:           false,
			Audio:           false,
			EmbeddedContext: false,
		},
		// stdio is the ACP baseline and is not advertised; sprout dials no
		// HTTP or SSE servers today, so only those flags are reported.
		MCPCapabilities:     &MCPCapabilities{HTTP: false, SSE: false},
		SessionCapabilities: &SessionCapabilities{List: &struct{}{}, Close: &struct{}{}},
	}
}
