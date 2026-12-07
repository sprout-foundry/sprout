package acp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/console"
	"github.com/sprout-foundry/sprout/pkg/noninteractive"
)

// turnShutdownTimeout bounds how long Serve waits for in-flight turns to stop
// after they have been interrupted.
const turnShutdownTimeout = 5 * time.Second

// errSessionBusy is reported when a session already has a turn in flight.
var errSessionBusy = errors.New("acp: session already busy")

// turn is one in-flight `session/prompt`.
type turn struct {
	sessionID string
	done      chan struct{}
}

// handleSessionPrompt validates a prompt and hands the turn to a goroutine.
// Admission failures are answered here; the turn's own result is written by
// the goroutine, so the Serve loop never waits for a model.
func (s *Server) handleSessionPrompt(req Request) error {
	var params SessionPromptParams
	if len(req.Params) == 0 {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: sessionId is required", nil)
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: session/prompt", nil)
	}
	if params.SessionID == "" {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: sessionId is required", nil)
	}
	sess, ok := s.sessions.GetSession(params.SessionID)
	if !ok {
		return s.respondUnknownSession(req.ID, params.SessionID)
	}
	query, ignored, ok := promptContent(params.Prompt, sess.CWD)
	if !ok {
		return s.respondError(req.ID, CodeInvalidParams, "Invalid params: prompt has no text or image content", nil)
	}
	if ignored > 0 {
		s.logf("session %s: ignoring %d unsupported or unreadable prompt block(s)", params.SessionID, ignored)
	}

	t, err := s.beginTurn(params.SessionID)
	if err != nil {
		return s.respondError(req.ID, CodeInternalError, "Internal error: session already busy", nil)
	}
	go s.runTurn(t, req.ID, sess, query)
	return nil
}

// runTurn executes the turn and writes its single result. It owns the turn
// entry's lifetime.
func (s *Server) runTurn(t *turn, id json.RawMessage, sess *Session, query string) {
	defer s.endTurn(t)

	stopReason, err := s.runner.Run(s.turnContext(), sess, query)
	// All updates this turn produced must reach the client before the
	// result: the publisher can still be draining its queue when Run
	// returns. The prompt response is never ahead of its updates.
	s.publisher.Sync()
	// Activity, success or not, moves the session forward in the list.
	s.sessions.Touch(t.sessionID, time.Now())
	s.persistSession(t.sessionID)
	if err != nil {
		s.logf("turn for %s failed: %v", t.sessionID, err)
		if noninteractive.IsNoProviderConfigured(err) {
			// No usable provider/credentials: this is an authentication
			// problem the client can resolve (run the login flow), not an
			// unexpected failure. Report it distinctly so clients can show
			// the login path instead of a generic turn error.
			if werr := s.respondError(id, CodeAuthRequired, authRequiredMessage(), nil); werr != nil {
				s.logf("writing turn auth error: %v", werr)
			}
			return
		}
		// The client only sees this response, never the stderr log line above,
		// so the message carries the failure's reason.
		if werr := s.respondError(id, CodeInternalError, fmt.Sprintf("turn failed: %v", err), nil); werr != nil {
			s.logf("writing turn error: %v", werr)
		}
		return
	}
	if stopReason == "" {
		stopReason = StopReasonEndTurn
	}
	if werr := s.respond(id, SessionPromptResult{StopReason: stopReason}); werr != nil {
		s.logf("writing turn result for %s: %v", t.sessionID, werr)
	}
}

// persistSession writes the session record (id, cwd, times, transcript) to
// the store. It is best-effort: the turn has already happened, and a failed
// record must not fail the response. SaveRecordIfLive refuses to write when
// the session was closed mid-turn, so a close can never be undone by a late
// save.
func (s *Server) persistSession(sessionID string) {
	var msgs []api.Message
	if tr, ok := s.runner.(sessionTranscript); ok {
		msgs = tr.Messages(sessionID)
	}
	if sess, ok := s.sessions.GetSession(sessionID); ok {
		if err := s.sessions.SaveRecordIfLive(sess.ID, sess.CWD, sess.Title, sess.CreatedAt, sess.UpdatedAt, msgs); err != nil {
			s.logf("persist session %s: %v", sess.ID, err)
		}
	}
}

// authRequiredMessage is the user-facing message for an authentication
// failure. It names the login flow the client advertises (sprout's --login
// entry point), without leaking the underlying provider/credential details.
func authRequiredMessage() string {
	return "Authentication required: no provider is configured (or its API key is missing). Run the login flow (e.g. `sprout --login`) and retry."
}

// handleSessionCancel interrupts whatever turn the session is running. It is a
// notification: it is never answered, and an unknown session is tolerated.
func (s *Server) handleSessionCancel(msg *Message) {
	var params SessionCancelParams
	if len(msg.Params) > 0 {
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			s.logf("ignoring notification %q: invalid params: %v", msg.Method, err)
			return
		}
	}
	if params.SessionID == "" {
		s.logf("ignoring notification %q: sessionId is required", msg.Method)
		return
	}
	if _, ok := s.sessions.GetSession(params.SessionID); !ok {
		s.logf("ignoring notification %q: unknown session %s", msg.Method, params.SessionID)
		return
	}
	s.runner.Interrupt(params.SessionID)
	s.logf("session %s: cancel requested", params.SessionID)
}

// beginTurn reserves the session's single turn slot.
func (s *Server) beginTurn(sessionID string) (*turn, error) {
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	if _, busy := s.turns[sessionID]; busy {
		return nil, errSessionBusy
	}
	t := &turn{sessionID: sessionID, done: make(chan struct{})}
	s.turns[sessionID] = t
	return t, nil
}

// endTurn frees the session's turn slot and signals anyone waiting on it.
func (s *Server) endTurn(t *turn) {
	s.turnsMu.Lock()
	if current, ok := s.turns[t.sessionID]; ok && current == t {
		delete(s.turns, t.sessionID)
	}
	s.turnsMu.Unlock()
	close(t.done)
}

// shutdownTurns interrupts every in-flight turn and waits a bounded time for
// them to finish. A turn that ignores the interrupt is abandoned: the process
// is going away either way.
func (s *Server) shutdownTurns() {
	s.turnsMu.Lock()
	inFlight := make([]*turn, 0, len(s.turns))
	for _, t := range s.turns {
		inFlight = append(inFlight, t)
	}
	s.turnsMu.Unlock()
	if len(inFlight) == 0 {
		return
	}
	for _, t := range inFlight {
		s.runner.Interrupt(t.sessionID)
	}
	deadline := time.After(turnShutdownTimeout)
	for _, t := range inFlight {
		select {
		case <-t.done:
		case <-deadline:
			s.logf("turn for %s did not stop within %s", t.sessionID, turnShutdownTimeout)
			return
		}
	}
}

// setTurnContext installs the context turns run under. Serve calls it once;
// cancelling it ends any turn still running after the interrupt grace period.
func (s *Server) setTurnContext(ctx context.Context) {
	s.turnsMu.Lock()
	s.ctx = ctx
	s.turnsMu.Unlock()
}

func (s *Server) turnContext() context.Context {
	s.turnsMu.Lock()
	defer s.turnsMu.Unlock()
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

// promptContent converts the prompt's content blocks into the query the agent
// runs. Text blocks are joined in order; image blocks are written into the
// session's pasted-images directory and represented as [image: <path>]
// placeholders, so the agent's existing image pipeline attaches them as
// multimodal content. Non-text/non-image blocks are counted and dropped.
// ok is false when the prompt carries neither text nor a valid image.
func promptContent(blocks []ContentBlock, cwd string) (query string, ignored int, ok bool) {
	var parts []string
	for _, block := range blocks {
		switch block.Type {
		case "text":
			parts = append(parts, block.Text)
		case "image":
			path, err := savePromptImage(block, cwd)
			if err != nil {
				// A block that cannot be loaded is dropped, not fatal: the
				// remaining text still defines the turn.
				ignored++
				continue
			}
			parts = append(parts, console.PastedImagePlaceholder(path))
		default:
			ignored++
		}
	}
	if len(parts) == 0 {
		return "", ignored, false
	}
	return strings.Join(parts, "\n"), ignored, true
}

// maxEncodedImageBytes bounds the base64 payload accepted before decoding.
// Base64 inflates a payload by ~4/3, so this is slightly larger than the
// decoded size cap — a block that decodes within the cap passes, one that
// would not is rejected without ever being allocated.
const maxEncodedImageBytes = (console.MaxPastedImageSize * 4 / 3) + 4

// savePromptImage decodes one image block's base64 payload and writes it into
// the session's pasted-images directory. It returns the relative path the
// agent's image pipeline expects. SavePastedImage validates the payload —
// magic detection and the decoded size cap — so a block that is not a real
// image is rejected rather than recorded as one.
func savePromptImage(block ContentBlock, cwd string) (string, error) {
	if block.Data == "" {
		return "", errors.New("image block has no data")
	}
	if len(block.Data) > maxEncodedImageBytes {
		return "", errors.New("image block exceeds maximum size")
	}
	data, err := base64.StdEncoding.DecodeString(block.Data)
	if err != nil {
		return "", fmt.Errorf("decode image data: %w", err)
	}
	return console.SavePastedImage(data, cwd)
}
